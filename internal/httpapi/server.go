package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/fzdwx/rex-board/internal/agent"
	"github.com/fzdwx/rex-board/internal/domain"
	"github.com/fzdwx/rex-board/internal/storage"
)

type Server struct {
	Store  *storage.Store
	Runner agent.Runner
	Host   string
}

func (server *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/runtimes", server.createRuntime)
	mux.HandleFunc("POST /api/tasks", server.createTask)
	mux.HandleFunc("POST /api/tasks/{taskID}/runs", server.createRun)
	mux.HandleFunc("GET /api/tasks/{taskID}/runs", server.listRuns)
	mux.HandleFunc("GET /api/runs/{runID}", server.getRun)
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
	Title       string `json:"title"`
	Description string `json:"description"`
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
	task, err := server.Store.CreateTask(request.Context(), domain.Task{Title: input.Title, Description: input.Description})
	if err != nil {
		writeError(response, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(response, http.StatusCreated, task)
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
	}
	run, err := server.Store.CreateRun(request.Context(), domain.TaskRun{TaskID: request.PathValue("taskID"), RuntimeID: runtime.ID, SessionID: input.SessionID, Prompt: input.Prompt})
	if err != nil {
		writeError(response, http.StatusInternalServerError, err.Error())
		return
	}
	if err := server.Store.StartRun(request.Context(), run.ID, time.Now().UTC()); err != nil {
		writeError(response, http.StatusInternalServerError, err.Error())
		return
	}
	go server.executeRun(run, runtime, existingSession)
	writeJSON(response, http.StatusAccepted, run)
}

func (server *Server) executeRun(run domain.TaskRun, runtime domain.AgentRuntime, existingSession *domain.RuntimeSession) {
	ctx := context.Background()
	result, err := server.Runner.Execute(ctx, agent.ExecutionRequest{Runtime: runtime, ExistingSession: existingSession, Prompt: run.Prompt})
	if result.ProviderSessionID != "" {
		session := domain.RuntimeSession{RuntimeID: runtime.ID, ProviderSessionID: result.ProviderSessionID, Workspace: runtime.Workspace, Status: domain.SessionStatusIdle}
		if existingSession != nil {
			session.ID = existingSession.ID
			session.StartedAt = existingSession.StartedAt
		}
		if saved, saveErr := server.Store.UpsertSession(ctx, session); saveErr == nil {
			_ = server.Store.AssignRunSession(ctx, run.ID, saved.ID)
		}
	}
	status := domain.RunStatusSuccess
	errorText := ""
	if err != nil {
		status = domain.RunStatusFailed
		errorText = err.Error()
	}
	_ = server.Store.FinishRun(ctx, run.ID, status, result.ResultText, errorText, time.Now().UTC())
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
