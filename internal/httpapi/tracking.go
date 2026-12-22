package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/fzdwx/rex-board/internal/domain"
	"github.com/fzdwx/rex-board/internal/storage"
)

func trackingResponse(w http.ResponseWriter, result any, err error) {
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, result)
	case errors.Is(err, storage.ErrInput):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, storage.ErrNotFound):
		writeError(w, http.StatusNotFound, "tracking record not found")
	case errors.Is(err, storage.ErrConflict):
		writeError(w, http.StatusConflict, "check session, request ID or current task state")
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func (s *Server) trackingRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/tracking/context", s.trackingContext)
	mux.HandleFunc("POST /api/tracking/intake", func(w http.ResponseWriter, r *http.Request) {
		var input domain.Intake
		if !decodeJSON(w, r, &input) {
			return
		}
		p, err := s.Store.Intake(r.Context(), input)
		trackingResponse(w, p, err)
	})
	mux.HandleFunc("POST /api/tracking/drafts/{id}", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			State string `json:"state"`
		}
		if !decodeJSON(w, r, &input) {
			return
		}
		p, err := s.Store.Decide(r.Context(), r.PathValue("id"), input.State)
		trackingResponse(w, p, err)
	})
	mux.HandleFunc("POST /api/tasks/{taskID}/updates", func(w http.ResponseWriter, r *http.Request) {
		var u domain.Update
		if !decodeJSON(w, r, &u) {
			return
		}
		if u.State == "review" {
			u.State = "in_review"
		}
		err := s.Store.UpdateTask(r.Context(), r.PathValue("taskID"), u)
		if err == nil {
			s.stopFinishedRuns()
		}
		trackingResponse(w, u, err)
	})
}

func (s *Server) trackingContext(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Provider  domain.RuntimeProvider `json:"provider"`
		RuntimeID string                 `json:"runtime_id"`
		BlockID   string                 `json:"block_id"`
		RunID     string                 `json:"run_id"`
		Thread    string                 `json:"provider_session_id"`
		Host      string                 `json:"host"`
		Workspace string                 `json:"workspace"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if (input.Provider != domain.RuntimeProviderCodex && input.Provider != domain.RuntimeProviderAgy) || strings.TrimSpace(input.Thread) == "" {
		trackingResponse(w, nil, storage.ErrInput)
		return
	}
	ctx := r.Context()
	host := firstNonEmpty(input.Host, s.Host)
	provider := string(input.Provider)
	local := input.RuntimeID == ""
	if local {
		input.RuntimeID = "local:" + provider + ":" + host
	}
	runtime, err := s.Store.GetRuntime(ctx, input.RuntimeID)
	if local && errors.Is(err, storage.ErrNotFound) {
		runtime, err = s.Store.RegisterRuntime(ctx, domain.AgentRuntime{
			ID: input.RuntimeID, Provider: input.Provider, Name: provider + " · " + host, Host: host, Executable: provider,
		})
	}
	if err != nil {
		trackingResponse(w, nil, err)
		return
	}
	if runtime.Provider != input.Provider {
		trackingResponse(w, nil, storage.ErrInput)
		return
	}
	session, err := s.Store.FindOrCreateSession(ctx, runtime, input.Thread, input.Workspace)
	if err != nil {
		trackingResponse(w, nil, err)
		return
	}
	if input.BlockID != "" {
		if err := s.Store.BindBlock(ctx, session.ID, input.BlockID); err != nil {
			trackingResponse(w, nil, err)
			return
		}
	}
	if input.RunID != "" {
		if err := s.Store.LinkActiveRun(ctx, input.RunID, session); err != nil {
			trackingResponse(w, nil, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"session_id": session.ID, "runtime_id": runtime.ID})
}
