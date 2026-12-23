package preview

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTerminalPreview(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	img.Set(0, 1, color.RGBA{B: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	result, err := Terminal(bytes.NewReader(buf.Bytes()))
	if err != nil || result.Kind != "image" || len(result.Rows) != 8 || !strings.HasPrefix(result.Rows[0], "ff0000") || !strings.HasPrefix(result.Rows[7], "0000ff") {
		t.Fatal(result, err)
	}
	for input, kind := range map[string]string{"多行\ntext": "text", strings.Repeat("a", textLimit+1): "browser", "%PDF-1.4": "browser", "\x00\x01": "browser"} {
		result, err := Terminal(strings.NewReader(input))
		if err != nil || result.Kind != kind {
			t.Fatal(result, err)
		}
	}
}

func TestBrowserPreview(t *testing.T) {
	payload := "<script>test()</script>"
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		Serve(w, httptest.NewRequest(http.MethodGet, path, nil), strings.NewReader(payload), "a<b.html", int64(len(payload)), "secret", "zh-CN")
		return w
	}
	for _, path := range []string{"/", "/api/tasks", "/wrong", "/preview/secret/file", "/preview/secret/other"} {
		if w := get(path); w.Code != 404 {
			t.Fatalf("unexpected access to %s", path)
		}
	}
	page := get("/preview/secret")
	if page.Code != 200 || !strings.Contains(page.Body.String(), "下载原文件") || strings.Contains(page.Body.String(), "<script>") || !strings.Contains(page.Body.String(), "&lt;script&gt;") {
		t.Fatal(page.Body.String())
	}
	download := get("/preview/secret/download")
	if download.Body.String() != payload || !strings.HasPrefix(download.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal(download)
	}
	pdf := "%PDF-1.4"
	request := httptest.NewRequest(http.MethodGet, "/preview/secret/file", nil)
	request.Header.Set("Range", "bytes=0-3")
	w := httptest.NewRecorder()
	Serve(w, request, strings.NewReader(pdf), "doc.pdf", int64(len(pdf)), "secret", "en")
	if w.Code != 206 || w.Body.String() != "%PDF" || w.Header().Get("Content-Type") != "application/pdf" {
		t.Fatal(w)
	}
}

func TestRenderedAttachments(t *testing.T) {
	for _, test := range []struct {
		name, input string
		want        []string
	}{
		{"示例.MD", "# 标题\n\n- [x] Done\n\n|a|b|\n|---|---|\n|1|2|\n\n<script>test()</script>\n\n[link](javascript:alert(1))", []string{"<h1 id=", "<table>", "checkbox", "源码"}},
		{"example.json", "{\"a\": [true, null, 9007199254740993], \"a\": \"<script>\"}", []string{"<details open>", "9007199254740993", "class=\"literal\"", "&lt;script&gt;"}},
		{"invalid.json", "{1", []string{"JSON 格式有误", "{1"}},
		{"file.csv", "name,place\n\"a,b\",<script>", []string{"<td>a,b</td>", "<td>&lt;script&gt;</td>"}},
		{"file.tsv", "a\tb\nx\ty", []string{"<td>y</td>"}},
		{"file.py", "print(\"<script>\")", []string{"class=\"chroma\"", "&lt;script&gt;"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			Serve(w, httptest.NewRequest("GET", "/preview/test", nil), strings.NewReader(test.input), test.name, int64(len(test.input)), "test", "zh-CN")
			body := w.Body.String()
			for _, expected := range test.want {
				if !strings.Contains(body, expected) {
					t.Errorf("missing %q in %s", expected, body[max(0, len(body)-1300):])
				}
			}
			if strings.Contains(body, "<script>") || strings.Contains(body, "href=\"javascript:") || !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'none'") {
				t.Fatal("unsafe preview")
			}
		})
	}
}
