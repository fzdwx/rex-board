package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fzdwx/rex-board/internal/domain"
	"github.com/fzdwx/rex-board/internal/storage"
)

func TestBoardManagement(t *testing.T) {
	store := openTestStore(t)
	defer store.Close()
	server := httptest.NewServer((&Server{Store: store}).Handler())
	defer server.Close()
	base := server.URL + "/api"
	board := postJSON[domain.Board](t, base+"/boards", map[string]string{"value": "Research"})
	changeBoard := base + "/boards/" + board.ID + "/actions"
	board = postJSON[domain.Board](t, changeBoard, domain.Action{Action: "rename", Revision: board.Revision, Value: "QA"})
	if len(board.Columns) != 7 || board.Columns[2].ID != "in_review" {
		t.Fatal(board)
	}
	col := "backlog"
	create := func(title string) domain.Task {
		return postJSON[domain.Task](t, base+"/tasks", taskInput{Title: title, BoardID: board.ID, Project: "Research"})
	}
	a, b := create("First"), create("Second")
	path := func(id string) string { return base + "/tasks/" + id }
	load := func(id string) boardTask { return getJSON[boardTask](t, path(id)) }
	change := func(id string, action domain.Action) domain.Task {
		t.Helper()
		action.Revision = load(id).Revision
		return postJSON[domain.Task](t, path(id)+"/actions", action)
	}
	conflict := func(endpoint string, action domain.Action) {
		t.Helper()
		data, _ := json.Marshal(action)
		resp, err := http.Post(endpoint, "application/json", bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusConflict {
			t.Fatalf("%+v: %d", action, resp.StatusCode)
		}
	}
	labels := "UI, Docs"
	change(a.ID, domain.Action{Action: "edit", Labels: &labels})
	conflict(path(a.ID)+"/actions", domain.Action{Action: "edit", Revision: a.Revision, Title: &labels})
	change(b.ID, domain.Action{Action: "move", ID: col})
	change(a.ID, domain.Action{Action: "move", ID: col, Before: b.ID})
	conflict(changeBoard, domain.Action{Action: "rename", Value: "Old", Revision: board.Revision - 1})
	view := getJSON[boardSnapshot](t, base+"/board?board_id="+board.ID)
	if len(view.Tasks) != 2 || view.Tasks[0].ID != a.ID || view.Tasks[0].Labels != labels || view.Tasks[0].Title != a.Title {
		t.Fatal(view)
	}
	for _, kind := range []string{"blocks", "related"} {
		change(a.ID, domain.Action{Action: "relate", ID: b.ID, Kind: kind})
		conflict(path(b.ID)+"/actions", domain.Action{Revision: load(b.ID).Revision, Action: "relate", ID: a.ID, Kind: kind})
	}
	change(b.ID, domain.Action{Action: "unrelate", ID: a.ID, Kind: "blocked_by"})
	change(a.ID, domain.Action{Action: "relate", Kind: "parent", ID: b.ID})
	conflict(path(b.ID)+"/actions", domain.Action{Action: "relate", Revision: load(b.ID).Revision, Kind: "blocks", ID: a.ID})
	change(a.ID, domain.Action{Action: "archive"})
	if len(getJSON[boardSnapshot](t, base+"/board").Tasks) != 0 {
		t.Fatal("archive remained visible")
	}
	if change(a.ID, domain.Action{Action: "restore"}).Number != a.Number {
		t.Fatal("number changed")
	}
	change(a.ID, domain.Action{Action: "unrelate", Kind: "parent", ID: b.ID})
	change(a.ID, domain.Action{Action: "comment", Value: "first comment"})
	comment := load(a.ID).Activity[0]
	change(a.ID, domain.Action{Action: "edit_comment", ID: comment.ID, Value: "revised"})
	if load(a.ID).Activity[1].Text != "revised" {
		t.Fatal("comment edit")
	}
	change(a.ID, domain.Action{Action: "delete_comment", ID: comment.ID})
	for _, e := range load(a.ID).Activity {
		if e.ID == comment.ID {
			t.Fatal("comment deletion")
		}
	}
	session := postJSON[map[string]string](t, base+"/tracking/context", map[string]string{"provider": "codex", "provider_session_id": "abc", "block_id": "block:01234567-1234-4567-8901-012345678912"})
	sid := session["session_id"]
	change(a.ID, domain.Action{Action: "link", Kind: "reviewer", ID: sid})
	if load(a.ID).Links[0].Role != "reviewer" {
		t.Fatal("role")
	}
	review := domain.Update{State: "review", SessionID: sid, Message: "ready"}
	postJSON[domain.Update](t, path(a.ID)+"/updates", review)
	change(a.ID, domain.Action{Action: "return", Value: "please revise"})
	if got := load(a.ID); got.Updates[0].Message != "please revise" || got.ColumnID != "in_progress" {
		t.Fatal(got)
	}
	postJSON[domain.Update](t, path(a.ID)+"/updates", review)
	change(a.ID, domain.Action{Action: "accept"})
	change(a.ID, domain.Action{Action: "unlink", ID: sid})
	if got := load(a.ID); len(got.Links) != 0 || len(got.Updates) != 4 || got.ColumnID != "done" {
		t.Fatal(got)
	}
}

func TestAttachmentCommit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db")
	store, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := httptest.NewServer((&Server{Store: store}).Handler())
	defer server.Close()
	task := postJSON[domain.Task](t, server.URL+"/api/tasks", taskInput{Title: "Attachment"})
	endpoint := server.URL + "/api/tasks/" + task.ID + "/attachments"
	post := func(name string, want int) domain.Attachment {
		t.Helper()
		resp, err := http.Post(fmt.Sprintf("%s?name=%s&revision=%d", endpoint, name, task.Revision), "application/octet-stream", bytes.NewBufferString("payload"))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatal(resp.StatusCode)
		}
		var file domain.Attachment
		if want == 200 {
			if err = json.NewDecoder(resp.Body).Decode(&file); err != nil {
				t.Fatal(err)
			}
		}
		return file
	}
	post("..%2Fbad", 400)
	file := post("test.bin", 200)
	post("again", 409)
	files, err := os.ReadDir(path + ".attachments")
	if err != nil || len(files) != 1 {
		t.Fatalf("orphaned upload %v %v", files, err)
	}
	resp, err := http.Get(endpoint + "/" + file.ID)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || string(data) != "payload" || file.Size != 7 || len(file.SHA256) != 64 {
		t.Fatal(file, err)
	}
	postJSON[domain.Task](t, endpoint+"/"+file.ID+"/delete", domain.Action{Revision: task.Revision + 1})
	files, err = os.ReadDir(path + ".attachments")
	if err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}
func TestScopedUploadAndComment(t *testing.T) {
	store := openTestStore(t)
	defer store.Close()
	server := &Server{Store: store}
	api := httptest.NewServer(server.Handler())
	defer api.Close()
	base := api.URL + "/api/tasks"
	task := postJSON[domain.Task](t, base, taskInput{Title: "设计图", ColumnID: "backlog"})
	other := postJSON[domain.Task](t, base, taskInput{Title: "Other"})
	window := httptest.NewServer(server.uploadWindow(task, "zh-CN", "test-token", "batch"))
	defer window.Close()
	res, err := http.Get(window.URL + "/api/tasks")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 404 {
		t.Fatalf("unexpected access to API: %d", res.StatusCode)
	}
	for i := 0; i < 2; i++ {
		req, err := http.NewRequest("POST", window.URL+"/test-token?name=test.png", bytes.NewBufferString("payload"))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Rex-Upload", "1")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatal(res.Status)
		}
	}
	path := base + "/" + task.ID
	snapshot := getJSON[boardTask](t, path)
	if len(snapshot.Attachments) != 2 || snapshot.ColumnID != "backlog" {
		t.Fatal(snapshot)
	}
	action := domain.Action{Action: "comment", Actor: "user", Value: "Please review"}
	for _, f := range snapshot.Attachments {
		if f.UploadID != "batch" {
			t.Fatal(f)
		}
		action.Attachments = append(action.Attachments, f.ID)
	}
	action.Revision = other.Revision
	if _, err = store.ChangeTask(t.Context(), other.ID, action); err != storage.ErrConflict {
		t.Fatal(err)
	}
	action.Revision = snapshot.Revision
	postJSON[domain.Task](t, path+"/actions", action)
	snapshot = getJSON[boardTask](t, path)
	event := snapshot.Activity[0]
	if event.Actor != "user" || event.Kind != "comment" {
		t.Fatal(event)
	}
	for _, f := range snapshot.Attachments {
		if f.CommentID != event.ID {
			t.Fatal(f)
		}
	}
}

func TestBoardPreviewLink(t *testing.T) {
	store := openTestStore(t)
	defer store.Close()
	server := &Server{Store: store, PreviewURL: "https://board.example/"}
	api := httptest.NewServer(server.Handler())
	defer api.Close()
	task := postJSON[domain.Task](t, api.URL+"/api/tasks", taskInput{Title: "Test"})
	file, err := store.Upload(t.Context(), task.ID, task.Revision, "readme.md", strings.NewReader("# Example"))
	if err != nil {
		t.Fatal(err)
	}
	base := api.URL + "/api/tasks/" + task.ID + "/attachments/" + file.ID
	link := postJSON[map[string]string](t, base+"/preview-link", map[string]string{"locale": "zh-CN"})["url"]
	if !strings.HasPrefix(link, "https://board.example/preview/") {
		t.Fatal(link)
	}
	path := strings.TrimPrefix(link, "https://board.example")
	get := func(path string, status int) string {
		t.Helper()
		resp, err := http.Get(api.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != status {
			t.Fatal(path, resp.StatusCode, err)
		}
		return string(data)
	}
	if !strings.Contains(get(path, 200), "下载原文件") || get(path+"/download", 200) != "# Example" {
		t.Fatal("unexpected response")
	}
	get(path+"/file", 404)
	get(path+"other", 404)
	server.previews.Store("expired", previewLink{task.ID, file.ID, "en", time.Now().Add(-time.Minute)})
	get("/preview/expired/download", 404)
	if _, err := store.DeleteAttachment(t.Context(), task.ID, file.ID, task.Revision+1); err != nil {
		t.Fatal(err)
	}
	get(path, 404)
	get(path+"/download", 404)
}
