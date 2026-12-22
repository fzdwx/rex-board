package httpapi

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	_ "embed"
	"html/template"
	"io"
	"io/fs"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/fzdwx/rex-board/internal/domain"
	"github.com/fzdwx/rex-board/internal/storage"
)

//go:embed upload.html
var uploadHTML string
var uploadPage = template.Must(template.New("upload").Parse(uploadHTML))

// Rex forwards a whole port to the client. Give the browser only a short-lived,
// task-scoped handler on its own loopback listener, separate from the board API.
func (s *Server) openUploadWindow(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Locale string `json:"locale"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	task, err := s.Store.UploadTarget(r.Context(), r.PathValue("taskID"))
	if err != nil {
		trackingResponse(w, nil, err)
		return
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		trackingResponse(w, nil, err)
		return
	}
	token, uploadID := rand.Text(), rand.Text()
	server := &http.Server{
		Handler:           s.uploadWindow(task, in.Locale, token, uploadID),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       2 * time.Minute,
		IdleTimeout:       30 * time.Second,
	}
	go func() {
		expiry := time.AfterFunc(10*time.Minute, func() { server.Close() })
		defer expiry.Stop()
		server.Serve(listener)
	}()
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"url": "http://" + listener.Addr().String() + "/" + token, "upload_id": uploadID})
}

func (s *Server) uploadWindow(task domain.Task, locale, token, uploadID string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /"+token, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		uploadPage.Execute(w, struct {
			Task    domain.Task
			Chinese bool
		}{task, locale == "zh-CN"})
	})
	mux.HandleFunc("POST /"+token, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Rex-Upload") != "1" {
			http.Error(w, "Invalid request", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, storage.MaxUpload+(2<<20))
		name := r.URL.Query().Get("name")
		var body io.Reader = r.Body
		if r.URL.Query().Has("folder") {
			archive, err := zipFolder(r)
			if err != nil {
				trackingResponse(w, nil, storage.ErrInput)
				return
			}
			body = archive
		}
		f, err := s.Store.UploadFromBrowser(r.Context(), task.ID, name, uploadID, body)
		trackingResponse(w, f, err)
	})
	return mux
}

func zipFolder(r *http.Request) (io.Reader, error) {
	reader, err := r.MultipartReader()
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	archive := zip.NewWriter(&buf)
	var total int64
	seen := map[string]bool{}
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		path := part.FormName()
		if !fs.ValidPath(path) || path == "." || strings.ContainsAny(path, "\\:\x00\r\n") || seen[path] || len(seen) >= 4096 {
			return nil, storage.ErrInput
		}
		seen[path] = true
		entry, err := archive.Create(path)
		if err != nil {
			return nil, err
		}
		size, err := io.Copy(entry, io.LimitReader(part, storage.MaxUpload+1-total))
		total += size
		if err != nil || total > storage.MaxUpload {
			return nil, storage.ErrInput
		}
	}
	if len(seen) == 0 {
		return nil, storage.ErrInput
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return &buf, nil
}
