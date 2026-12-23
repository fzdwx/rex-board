package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fzdwx/rex-board/internal/agent"
	"github.com/fzdwx/rex-board/internal/domain"
	"github.com/fzdwx/rex-board/internal/storage"
)

type Server struct {
	Store      *storage.Store
	Runner     agent.Runner
	Host       string
	PreviewURL string
	previews   sync.Map
	mu         sync.Mutex
	activeRuns map[string]context.CancelFunc
}

func (server *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	server.trackingRoutes(mux)
	server.management(mux)
	mux.HandleFunc("POST /api/runtimes", server.createRuntime)
	mux.HandleFunc("GET /api/runtimes", server.listRuntimes)
	mux.HandleFunc("GET /api/runtimes/{runtimeID}", server.getRuntime)
	mux.HandleFunc("GET /api/sessions", server.listSessions)
	mux.HandleFunc("GET /api/sessions/{sessionID}", server.getSession)
	mux.HandleFunc("POST /api/tasks", server.createTask)
	mux.HandleFunc("GET /api/tasks", server.listTasks)
	mux.HandleFunc("GET /api/tasks/{taskID}", server.getBoard)
	mux.HandleFunc("POST /api/tasks/{taskID}/project", server.setProject)
	mux.HandleFunc("GET /api/board", server.getBoard)
	mux.HandleFunc("POST /api/tasks/{taskID}/runs", server.createRun)
	mux.HandleFunc("GET /api/tasks/{taskID}/runs", server.listRuns)
	mux.HandleFunc("GET /api/runs/{runID}", server.getRun)
	mux.HandleFunc("GET /api/runs/{runID}/events", server.listRunEvents)
	mux.HandleFunc("POST /api/runs/{runID}/cancel", server.cancelRun)
	return mux
}

type runtimeInput struct {
	ID           string                 `json:"id"`
	Provider     domain.RuntimeProvider `json:"provider"`
	Name         string                 `json:"name"`
	Executable   string                 `json:"executable"`
	Version      string                 `json:"version"`
	Workspace    string                 `json:"workspace"`
	Host         string                 `json:"host"`
	Capabilities map[string]any         `json:"capabilities"`
}

func (server *Server) createRuntime(response http.ResponseWriter, request *http.Request) {
	var input runtimeInput
	if !decodeJSON(response, request, &input) {
		return
	}
	if input.Provider != domain.RuntimeProviderCodex && input.Provider != domain.RuntimeProviderAgy {
		writeError(response, http.StatusBadRequest, "provider must be codex or agy")
		return
	}
	runtime, err := server.Store.RegisterRuntime(request.Context(), domain.AgentRuntime{
		ID: input.ID, Provider: input.Provider, Name: input.Name, Executable: input.Executable,
		Version: input.Version, Workspace: input.Workspace, Host: firstNonEmpty(input.Host, server.Host), Capabilities: input.Capabilities,
	})
	if err != nil {
		writeError(response, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(response, http.StatusCreated, runtime)
}

type taskInput struct {
	StagedFiles []string `json:"staged_files"`
	RequestID   string   `json:"request_id"`
	ColumnID    string   `json:"column_id"`
	BoardID     string   `json:"board_id"`
	Project     string   `json:"project"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
}

func (server *Server) createTask(response http.ResponseWriter, request *http.Request) {
	var input taskInput
	if !decodeJSON(response, request, &input) {
		return
	}
	if strings.TrimSpace(input.Title) == "" {
		writeError(response, http.StatusBadRequest, "title is required")
		return
	}
	task, err := server.Store.CreateWithFiles(request.Context(), domain.Task{
		Fields: domain.Fields{BoardID: input.BoardID, ColumnID: input.ColumnID},
		Title:  input.Title, Description: input.Description, Project: input.Project,
	}, input.RequestID, input.StagedFiles)
	if err != nil {
		trackingResponse(response, nil, err)
		return
	}
	writeJSON(response, http.StatusCreated, task)
}

func (server *Server) setProject(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Project *string `json:"project"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.Project == nil {
		writeError(w, http.StatusBadRequest, "project is required")
		return
	}
	id := r.PathValue("taskID")
	project, err := server.Store.SetProject(r.Context(), id, *input.Project)
	trackingResponse(w, map[string]string{"task_id": id, "project": project}, err)
}

// An absent project includes everything. An explicit empty value means ungrouped.
func filteredTasks(reader storage.Reader, r *http.Request) ([]domain.Task, error) {
	tasks, err := reader.ListTasks(r.Context())
	query := r.URL.Query()
	if err == nil {
		tasks = slices.DeleteFunc(tasks, func(t domain.Task) bool {
			if r.PathValue("taskID") != "" {
				return t.ID != r.PathValue("taskID")
			}
			return (query.Get("archived") != "all" && t.Archived != (query.Get("archived") == "true")) || (query.Get("board_id") != "" && query.Get("board_id") != t.BoardID)
		})
	}
	if err == nil && query.Has("project") {
		project := domain.ProjectName(query.Get("project"))
		tasks = slices.DeleteFunc(tasks, func(task domain.Task) bool { return task.Project != project })
		if tasks == nil {
			tasks = []domain.Task{}
		}
	}
	return tasks, err
}

func (server *Server) listTasks(response http.ResponseWriter, request *http.Request) {
	tasks, err := filteredTasks(server.Store.Reader, request)
	if err != nil {
		writeError(response, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(response, http.StatusOK, tasks)
}

type boardTask struct {
	Links       []domain.Link       `json:"links"`
	Activity    []domain.Activity   `json:"activity,omitempty"`
	Attachments []domain.Attachment `json:"attachments,omitempty"`
	domain.Task
	Updates []domain.Update  `json:"updates,omitempty"`
	Runs    []domain.TaskRun `json:"runs"`
}

type boardSnapshot struct {
	Boards      []domain.Board          `json:"boards"`
	Relations   []domain.Relation       `json:"relations,omitempty"`
	Drafts      []domain.Proposal       `json:"drafts"`
	GeneratedAt time.Time               `json:"generated_at"`
	Tasks       []boardTask             `json:"tasks"`
	Runtimes    []domain.AgentRuntime   `json:"runtimes"`
	Sessions    []domain.RuntimeSession `json:"sessions"`
}

func (server *Server) getBoard(response http.ResponseWriter, request *http.Request) {
	board, err := server.snapshot(request)
	if err != nil {
		trackingResponse(response, nil, err)
		return
	}
	if request.PathValue("taskID") != "" {
		if len(board.Tasks) == 0 {
			trackingResponse(response, nil, storage.ErrNotFound)
			return
		}
		writeJSON(response, http.StatusOK, struct {
			boardTask
			Relations []domain.Relation `json:"relations,omitempty"`
		}{board.Tasks[0], board.Relations})
		return
	}
	writeJSON(response, http.StatusOK, board)
}

func (server *Server) snapshot(request *http.Request) (boardSnapshot, error) {
	reader, closeSnapshot, err := server.Store.Snapshot(request.Context())
	if err != nil {
		return boardSnapshot{}, err
	}
	defer closeSnapshot()
	tasks, err := filteredTasks(reader, request)
	if err != nil {
		return boardSnapshot{}, err
	}
	board := boardSnapshot{
		GeneratedAt: time.Now().UTC(),
		Tasks:       make([]boardTask, 0, len(tasks)),
		Runtimes:    make([]domain.AgentRuntime, 0),
		Sessions:    make([]domain.RuntimeSession, 0),
	}
	board.Drafts, err = reader.Drafts(request.Context())
	if err != nil {
		return boardSnapshot{}, err
	}
	if query := request.URL.Query(); query.Has("project") {
		project := domain.ProjectName(query.Get("project"))
		board.Drafts = slices.DeleteFunc(board.Drafts, func(d domain.Proposal) bool { return d.Project != project })
	}
	updates, err := reader.Updates(request.Context())
	if err != nil {
		return boardSnapshot{}, err
	}
	board.Boards, err = reader.Boards(request.Context())
	if err != nil {
		return boardSnapshot{}, err
	}
	details, err := reader.Details(request.Context())
	if err != nil {
		return boardSnapshot{}, err
	}

	allRuns, err := reader.AllRuns(request.Context())
	if err != nil {
		return boardSnapshot{}, err
	}
	byID := map[string]*boardTask{}
	for _, task := range tasks {
		links := details.Links[task.ID]
		if links == nil {
			links = []domain.Link{}
		}
		board.Tasks = append(board.Tasks, boardTask{Task: task, Updates: updates[task.ID], Links: links, Runs: []domain.TaskRun{}})
		byID[task.ID] = &board.Tasks[len(board.Tasks)-1]
	}
	for _, edge := range details.Relations {
		if byID[edge.Source] != nil || byID[edge.Target] != nil {
			board.Relations = append(board.Relations, edge)
		}
	}
	for _, run := range allRuns {
		if t := byID[run.TaskID]; t != nil {
			t.Runs = append(t.Runs, run)
		}
	}
	for _, event := range details.Activity {
		if t := byID[event.TaskID]; t != nil {
			t.Activity = append(t.Activity, event)
		}
	}
	for _, file := range details.Attachments {
		if t := byID[file.TaskID]; t != nil {
			t.Attachments = append(t.Attachments, file)
		}
	}
	board.Runtimes, err = reader.ListRuntimes(request.Context())
	if err != nil {
		return boardSnapshot{}, err
	}
	if board.Runtimes == nil {
		board.Runtimes = make([]domain.AgentRuntime, 0)
	}
	board.Sessions, err = reader.ListSessions(request.Context(), "")
	if err != nil {
		return boardSnapshot{}, err
	}
	if board.Sessions == nil {
		board.Sessions = make([]domain.RuntimeSession, 0)
	}
	return board, nil
}

type runInput struct {
	RuntimeID string `json:"runtime_id"`
	SessionID string `json:"session_id"`
	Prompt    string `json:"prompt"`
}

func (server *Server) createRun(response http.ResponseWriter, request *http.Request) {
	var input runInput
	if !decodeJSON(response, request, &input) {
		return
	}
	if strings.TrimSpace(input.RuntimeID) == "" || strings.TrimSpace(input.Prompt) == "" {
		writeError(response, http.StatusBadRequest, "runtime_id and prompt are required")
		return
	}
	runtime, err := server.Store.GetRuntime(request.Context(), input.RuntimeID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeError(response, http.StatusNotFound, "runtime not found")
		} else {
			writeError(response, http.StatusInternalServerError, err.Error())
		}
		return
	}
	var existingSession *domain.RuntimeSession
	if input.SessionID != "" {
		session, sessionErr := server.Store.GetSession(request.Context(), input.SessionID)
		if sessionErr != nil {
			writeError(response, http.StatusNotFound, "session not found")
			return
		}
		if session.RuntimeID != runtime.ID {
			writeError(response, http.StatusBadRequest, "session does not belong to runtime")
			return
		}
		existingSession = &session
		if runtime.Workspace == "" {
			runtime.Workspace = session.Workspace
		}
	}
	started := time.Now().UTC()
	run, err := server.Store.CreateRun(request.Context(), domain.TaskRun{StartedAt: &started, Status: domain.RunStatusRunning, TaskID: request.PathValue("taskID"), RuntimeID: runtime.ID, SessionID: input.SessionID, Prompt: input.Prompt})
	if err != nil {
		trackingResponse(response, nil, err)
		return
	}
	server.startRun(run, runtime, existingSession)
	writeJSON(response, http.StatusAccepted, run)
}

func (server *Server) startRun(run domain.TaskRun, runtime domain.AgentRuntime, existingSession *domain.RuntimeSession) {
	ctx, cancel := context.WithCancel(context.Background())
	server.mu.Lock()
	if server.activeRuns == nil {
		server.activeRuns = make(map[string]context.CancelFunc)
	}
	server.activeRuns[run.ID] = cancel
	server.mu.Unlock()
	server.stopFinishedRuns()
	go server.executeRun(ctx, run, runtime, existingSession)
}

// Only the daemon owns these processes. An attached Rex terminal has no
// entry in activeRuns, even when it reports progress on the same task.
func (server *Server) stopFinishedRuns() {
	server.mu.Lock()
	ids := make([]string, 0, len(server.activeRuns))
	for id := range server.activeRuns {
		ids = append(ids, id)
	}
	server.mu.Unlock()
	for _, id := range ids {
		run, err := server.Store.GetRun(context.Background(), id)
		if err == nil && run.Status == domain.RunStatusCanceled {
			server.mu.Lock()
			cancel := server.activeRuns[id]
			server.mu.Unlock()
			if cancel != nil {
				cancel()
			}
		}
	}
}

func (server *Server) executeRun(ctx context.Context, run domain.TaskRun, runtime domain.AgentRuntime, existingSession *domain.RuntimeSession) {
	defer server.removeActiveRun(run.ID)
	result, err := server.Runner.ExecuteWithEvents(ctx, agent.ExecutionRequest{
		RunID: run.ID, TaskID: run.TaskID, Runtime: runtime,
		ExistingSession: existingSession, Prompt: run.Prompt,
	}, func(event agent.Event) {
		_, _ = server.Store.RecordRunEvent(context.Background(), domain.TaskRunEvent{
			RunID: run.ID, Sequence: event.Sequence, Type: event.Type, RawJSON: event.RawJSON,
			Text: event.Text, ProviderSessionID: event.ProviderSessionID,
		})
	})
	if result.ProviderSessionID != "" {
		status := domain.SessionStatusIdle
		if err != nil && !errors.Is(err, context.Canceled) {
			status = domain.SessionStatusError
		}
		session := domain.RuntimeSession{RuntimeID: runtime.ID, ProviderSessionID: result.ProviderSessionID, Workspace: runtime.Workspace, Status: status}
		if existingSession != nil {
			session.ID = existingSession.ID
			session.StartedAt = existingSession.StartedAt
		}
		if saved, saveErr := server.Store.UpsertSession(context.Background(), session); saveErr == nil {
			_ = server.Store.AssignRunSession(context.Background(), run.ID, saved.ID)
		}
	}
	status := domain.RunStatusSuccess
	errorText := ""
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
			status = domain.RunStatusCanceled
		} else {
			status = domain.RunStatusFailed
			errorText = err.Error()
		}
	}
	_ = server.Store.FinishRun(context.Background(), run.ID, status, result.ResultText, errorText, time.Now().UTC())
}

func (server *Server) removeActiveRun(runID string) {
	server.mu.Lock()
	delete(server.activeRuns, runID)
	server.mu.Unlock()
}

func (server *Server) listRuntimes(response http.ResponseWriter, request *http.Request) {
	runtimes, err := server.Store.ListRuntimes(request.Context())
	if err != nil {
		writeError(response, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(response, http.StatusOK, runtimes)
}

func (server *Server) getRuntime(response http.ResponseWriter, request *http.Request) {
	runtime, err := server.Store.GetRuntime(request.Context(), request.PathValue("runtimeID"))
	if err != nil {
		writeError(response, http.StatusNotFound, "runtime not found")
		return
	}
	writeJSON(response, http.StatusOK, runtime)
}

func (server *Server) listSessions(response http.ResponseWriter, request *http.Request) {
	sessions, err := server.Store.ListSessions(request.Context(), request.URL.Query().Get("runtime_id"))
	if err != nil {
		writeError(response, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(response, http.StatusOK, sessions)
}

func (server *Server) getSession(response http.ResponseWriter, request *http.Request) {
	session, err := server.Store.GetSession(request.Context(), request.PathValue("sessionID"))
	if err != nil {
		writeError(response, http.StatusNotFound, "session not found")
		return
	}
	writeJSON(response, http.StatusOK, session)
}

func (server *Server) listRuns(response http.ResponseWriter, request *http.Request) {
	runs, err := server.Store.ListTaskRuns(request.Context(), request.PathValue("taskID"))
	if err != nil {
		writeError(response, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(response, http.StatusOK, runs)
}

func (server *Server) getRun(response http.ResponseWriter, request *http.Request) {
	run, err := server.Store.GetRun(request.Context(), request.PathValue("runID"))
	if err != nil {
		writeError(response, http.StatusNotFound, "run not found")
		return
	}
	writeJSON(response, http.StatusOK, run)
}

func (server *Server) listRunEvents(response http.ResponseWriter, request *http.Request) {
	events, err := server.Store.ListRunEvents(request.Context(), request.PathValue("runID"))
	if err != nil {
		writeError(response, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(response, http.StatusOK, events)
}

func (server *Server) cancelRun(response http.ResponseWriter, request *http.Request) {
	runID := request.PathValue("runID")
	run, err := server.Store.GetRun(request.Context(), runID)
	if err != nil {
		writeError(response, http.StatusNotFound, "run not found")
		return
	}
	if run.Status == domain.RunStatusSuccess || run.Status == domain.RunStatusFailed || run.Status == domain.RunStatusCanceled {
		writeError(response, http.StatusConflict, "run has already finished")
		return
	}
	server.mu.Lock()
	cancel, active := server.activeRuns[runID]
	server.mu.Unlock()
	if !active {
		writeError(response, http.StatusConflict, "run is not active")
		return
	}
	cancel()
	writeJSON(response, http.StatusAccepted, map[string]string{"run_id": runID, "status": string(domain.RunStatusCanceled)})
}

func decodeJSON(response http.ResponseWriter, request *http.Request, target any) bool {
	if err := json.NewDecoder(request.Body).Decode(target); err != nil {
		writeError(response, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

func writeJSON(response http.ResponseWriter, status int, value any) {
	response.Header().Set("Content-Type", "application/json")
	response.WriteHeader(status)
	_ = json.NewEncoder(response).Encode(value)
}
func writeError(response http.ResponseWriter, status int, message string) {
	writeJSON(response, status, map[string]string{"error": message})
}
func firstNonEmpty(value, fallback string) string {
	if strings.TrimSpace(value) != "" {
		return value
	}
	return fallback
}
