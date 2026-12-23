package preview

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"html/template"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

//go:embed browser.html
var browserHTML string
var page = template.Must(template.New("attachment").Parse(browserHTML))

type document struct {
	Name, Size, Kind, Content, Token string
	Chinese, Partial, InvalidJSON    bool
	Rendered                         template.HTML
	Tree                             *jsonNode
	Rows                             [][]string
}

func media(data []byte, name string) (string, string) {
	typ := http.DetectContentType(data)
	switch typ {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/bmp":
		return "image", typ
	case "application/pdf":
		return "pdf", typ
	case "audio/mpeg", "audio/wave", "audio/ogg", "audio/aiff":
		return "audio", typ
	case "video/mp4", "video/webm", "video/ogg":
		return "video", typ
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".svg":
		return "image", "image/svg+xml"
	case ".avif":
		return "image", "image/avif"
	case ".m4a":
		return "audio", "audio/mp4"
	case ".mov":
		return "video", "video/quicktime"
	}
	return "", ""
}

func describe(data []byte, name, token, locale string, size int64) document {
	doc := document{Name: name, Token: token, Chinese: locale == "zh-CN", Size: fmt.Sprintf("%d B", size)}
	if size >= 1<<20 {
		doc.Size = fmt.Sprintf("%.1f MB", float64(size)/(1<<20))
	} else if size >= 1024 {
		doc.Size = fmt.Sprintf("%.1f KB", float64(size)/1024)
	}
	kind, _ := media(data, name)
	if kind != "" {
		doc.Kind = kind
	} else if isText(data) {
		doc.renderText(data)
	} else if archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err == nil {
		doc.Kind, doc.Content, doc.Partial = archivePreview(archive)
	} else {
		doc.Kind = "hex"
		doc.Content = hex.Dump(data[:min(4096, len(data))])
		doc.Partial = len(data) > 4096
	}
	return doc
}

// Read only the XML text in common Office documents. Never extract entries
// onto the filesystem, follow links or run embedded objects.
func archivePreview(archive *zip.Reader) (string, string, bool) {
	var listing, body strings.Builder
	var partial bool
	budget := int64(4 << 20)
	for i, f := range archive.File {
		if i < 1000 && listing.Len() < 1<<20 {
			fmt.Fprintf(&listing, "%10d B    %s\n", f.UncompressedSize64, f.Name)
		}
		if f.Name != "word/document.xml" && !(strings.HasPrefix(f.Name, "ppt/slides/slide") && strings.HasSuffix(f.Name, ".xml")) {
			continue
		}
		if budget <= 0 {
			partial = true
			break
		}
		src, err := f.Open()
		if err != nil {
			continue
		}
		limited := &io.LimitedReader{R: src, N: budget}
		decoder := xml.NewDecoder(limited)
		inText := false
		for {
			token, err := decoder.Token()
			if err != nil {
				partial = partial || err != io.EOF || limited.N == 0
				break
			}
			switch t := token.(type) {
			case xml.StartElement:
				if t.Name.Local == "t" {
					inText = true
				}
			case xml.CharData:
				if inText {
					body.Write(t)
				}
			case xml.EndElement:
				if t.Name.Local == "t" {
					inText = false
				}
				if t.Name.Local == "p" || t.Name.Local == "br" {
					body.WriteByte('\n')
				}
			}
		}
		src.Close()
		budget = limited.N
	}
	if body.Len() > 0 {
		return "office", body.String(), partial
	}
	return "zip", listing.String(), len(archive.File) > 1000 || listing.Len() >= 1<<20
}

// Serve streams original bytes for downloads and range requests. Only a
// document page needs to read more than the MIME signature.
func Serve(w http.ResponseWriter, r *http.Request, file io.ReadSeeker, name string, size int64, token, locale string) {
	root := "/preview/" + token
	if r.Method != "GET" && r.Method != "HEAD" {
		http.NotFound(w, r)
		return
	}
	if r.URL.Path == root+"/download" {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
		http.ServeContent(w, r, name, time.Time{}, file)
		return
	}

	data, err := io.ReadAll(io.LimitReader(file, 512))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	_, typ := media(data, name)
	switch r.URL.Path {
	case root + "/file":
		if typ == "" {
			http.NotFound(w, r)
			return
		}
		if typ == "image/svg+xml" {
			w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'")
		}
		w.Header().Set("Content-Type", typ)
		w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": name}))
		http.ServeContent(w, r, name, time.Time{}, file)
	case root:
		if typ == "" {
			if _, err = file.Seek(0, io.SeekStart); err == nil {
				data, err = io.ReadAll(io.LimitReader(file, size))
			}
			if err != nil {
				http.NotFound(w, r)
				return
			}
		}
		doc := describe(data, name, token, locale, size)
		policy := "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"
		if typ != "" {
			policy += "; img-src 'self'; media-src 'self'; frame-src 'self'"
		}
		w.Header().Set("Content-Security-Policy", policy)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		page.Execute(w, doc)
	default:
		http.NotFound(w, r)
	}
}
