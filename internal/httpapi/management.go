package httpapi

import (
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"strconv"

	"github.com/fzdwx/rex-board/internal/domain"
	"github.com/fzdwx/rex-board/internal/preview"
	"github.com/fzdwx/rex-board/internal/storage"
)

func changed(w http.ResponseWriter, value any, err error) {
	if errors.Is(err, storage.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "conflict", "current": value})
		return
	}
	trackingResponse(w, value, err)
}

func (s *Server) management(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/sessions/{sessionID}/block", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			BlockID string `json:"block_id"`
		}
		if !decodeJSON(w, r, &input) {
			return
		}
		err := s.Store.BindBlock(r.Context(), r.PathValue("sessionID"), input.BlockID)
		trackingResponse(w, input, err)
	})
	mux.HandleFunc("GET /api/boards", func(w http.ResponseWriter, r *http.Request) {
		boards, err := s.Store.Boards(r.Context())
		trackingResponse(w, boards, err)
	})
	board := func(w http.ResponseWriter, r *http.Request) {
		var a domain.Action
		if !decodeJSON(w, r, &a) {
			return
		}
		b, err := s.Store.ChangeBoard(r.Context(), r.PathValue("boardID"), a)
		changed(w, b, err)
	}
	mux.HandleFunc("POST /api/boards", board)
	mux.HandleFunc("POST /api/boards/{boardID}/actions", board)
	mux.HandleFunc("POST /api/tasks/{taskID}/actions", func(w http.ResponseWriter, r *http.Request) {
		var a domain.Action
		if !decodeJSON(w, r, &a) {
			return
		}
		t, err := s.Store.ChangeTask(r.Context(), r.PathValue("taskID"), a)
		if err == nil {
			s.stopFinishedRuns()
		}
		changed(w, t, err)
	})
	mux.HandleFunc("POST /api/tasks/staged-files", s.upload)
	mux.HandleFunc("POST /api/tasks/staged-files/discard", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			IDs []string `json:"ids"`
		}
		if !decodeJSON(w, r, &input) {
			return
		}
		err := s.Store.DiscardStaged(r.Context(), input.IDs)
		trackingResponse(w, struct{}{}, err)
	})
	mux.HandleFunc("POST /api/tasks/{taskID}/upload-window", s.openUploadWindow)
	mux.HandleFunc("POST /api/tasks/{taskID}/attachments", s.upload)
	mux.HandleFunc("GET /api/tasks/{taskID}/attachments/{file}/preview", s.previewAttachment)
	mux.HandleFunc("POST /api/tasks/{taskID}/attachments/{file}/preview-link", s.createPreviewLink)
	mux.HandleFunc("GET /preview/{token}", s.servePreview)
	mux.HandleFunc("GET /preview/{token}/file", s.servePreview)
	mux.HandleFunc("GET /preview/{token}/download", s.servePreview)
	mux.HandleFunc("GET /api/tasks/{taskID}/attachments/{file}", func(w http.ResponseWriter, r *http.Request) {
		a, path, err := s.Store.Attachment(r.Context(), r.PathValue("taskID"), r.PathValue("file"))
		if err != nil {
			trackingResponse(w, nil, err)
			return
		}
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": a.Name}))
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeFile(w, r, path)
	})
	mux.HandleFunc("POST /api/tasks/{taskID}/attachments/{file}/delete", func(w http.ResponseWriter, r *http.Request) {
		var a domain.Action
		if !decodeJSON(w, r, &a) {
			return
		}
		t, err := s.Store.DeleteAttachment(r.Context(), r.PathValue("taskID"), r.PathValue("file"), a.Revision)
		changed(w, t, err)
	})
}

func (s *Server) previewAttachment(w http.ResponseWriter, r *http.Request) {
	_, path, err := s.Store.Attachment(r.Context(), r.PathValue("taskID"), r.PathValue("file"))
	if err != nil {
		trackingResponse(w, nil, err)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		trackingResponse(w, nil, storage.ErrNotFound)
		return
	}
	defer file.Close()
	summary, err := preview.Terminal(file)
	w.Header().Set("Cache-Control", "no-store")
	trackingResponse(w, summary, err)
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	var body io.Reader = http.MaxBytesReader(w, r.Body, storage.MaxUpload*2)
	if r.Header.Get("Content-Transfer-Encoding") == "base64" {
		body = base64.NewDecoder(base64.StdEncoding, body)
	}
	var file domain.Attachment
	var err error
	name := r.URL.Query().Get("name")
	if id := r.PathValue("taskID"); id == "" {
		file, err = s.Store.StageAttachment(r.Context(), name, body)
	} else {
		rev, parseErr := strconv.ParseInt(r.URL.Query().Get("revision"), 10, 64)
		if parseErr != nil {
			trackingResponse(w, nil, storage.ErrInput)
			return
		}
		file, err = s.Store.UploadAs(r.Context(), id, rev, name, body, r.URL.Query().Get("actor"))
	}
	var bad base64.CorruptInputError
	if errors.As(err, &bad) || errors.Is(err, io.ErrUnexpectedEOF) {
		err = storage.ErrInput
	}
	trackingResponse(w, file, err)
}
