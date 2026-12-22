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
	"testing"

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
	board = postJSON[domain.Board](t, changeBoard, domain.Action{Action: "add", Revision: board.Revision, Value: "QA"})
	col := board.Columns[4].ID
	board = postJSON[domain.Board](t, changeBoard, domain.Action{Action: "move", ID: col, Before: "todo", Revision: board.Revision})
	if board.Columns[0].ID != col {
		t.Fatal(board)
	}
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
	conflict(changeBoard, domain.Action{Action: "remove", ID: col, Revision: board.Revision})
	view := getJSON[boardSnapshot](t, base+"/board?board_id="+board.ID)
	if len(view.Tasks) != 2 || view.Tasks[0].ID != a.ID || view.Tasks[0].Labels != labels || view.Tasks[0].Title != a.Title {
		t.Fatal(view)
	}
	for _, kind := range []string{"parent", "blocks", "related"} {
		change(a.ID, domain.Action{Action: "relate", ID: b.ID, Kind: kind})
		conflict(path(b.ID)+"/actions", domain.Action{Revision: load(b.ID).Revision, Action: "relate", ID: a.ID, Kind: kind})
	}
	change(b.ID, domain.Action{Action: "unrelate", ID: a.ID, Kind: "blocked_by"})
	change(a.ID, domain.Action{Action: "archive"})
	if len(getJSON[boardSnapshot](t, base+"/board").Tasks) != 1 {
		t.Fatal("archive remained visible")
	}
	if change(a.ID, domain.Action{Action: "restore"}).Number != a.Number {
		t.Fatal("number changed")
	}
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
