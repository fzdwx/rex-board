package httpapi

import (
	"crypto/rand"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/fzdwx/rex-board/internal/preview"
	"github.com/fzdwx/rex-board/internal/storage"
)

type previewLink struct {
	task, file, locale string
	expires            time.Time
}

func (s *Server) createPreviewLink(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Locale string `json:"locale"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	a, _, err := s.Store.Attachment(r.Context(), r.PathValue("taskID"), r.PathValue("file"))
	if err != nil {
		trackingResponse(w, nil, err)
		return
	}
	const lifetime = 10 * time.Minute
	token := rand.Text()
	locale := "en"
	if input.Locale == "zh-CN" {
		locale = input.Locale
	}
	s.previews.Store(token, previewLink{a.TaskID, a.ID, locale, time.Now().Add(lifetime)})
	time.AfterFunc(lifetime, func() { s.previews.Delete(token) })
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"url": strings.TrimRight(s.PreviewURL, "/") + "/preview/" + token})
}

func (s *Server) servePreview(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	token := r.PathValue("token")
	value, ok := s.previews.Load(token)
	link, _ := value.(previewLink)
	if !ok || !time.Now().Before(link.expires) {
		http.Error(w, "链接已失效，请从 Rex Board 重新打开。\nLink expired. Reopen the attachment from Rex Board.", http.StatusNotFound)
		return
	}
	// Recheck membership on every request, including downloads and media ranges.
	a, path, err := s.Store.Attachment(r.Context(), link.task, link.file)
	if err != nil || a.Size > storage.MaxUpload {
		http.NotFound(w, r)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	preview.Serve(w, r, file, a.Name, a.Size, token, link.locale)
}
