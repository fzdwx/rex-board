package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fzdwx/rex-board/internal/domain"
	"github.com/fzdwx/rex-board/internal/httpapi"
	"github.com/fzdwx/rex-board/internal/storage"
)

func TestReadCommentsAndDownload(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "board.sqlite")
	store, err := storage.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := httptest.NewServer((&httpapi.Server{Store: store}).Handler())
	defer server.Close()
	t.Setenv("REX_BOARD_URL", server.URL)
	t.Setenv("CODEX_THREAD_ID", "")
	t.Setenv("ANTIGRAVITY_CONVERSATION_ID", "")
	t.Setenv("PI_SESSION_ID", "")
	t.Setenv("OPENCODE_SESSION_ID", "")
	call := func(args ...string) any {
		t.Helper()
		result, err := run(args)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return result
	}
	ctx := t.Context()
	task, err := store.CreateTask(ctx, domain.Task{Title: "反馈"})
	if err != nil {
		t.Fatal(err)
	}
	ref := fmt.Sprintf("RB-%03d", task.Number)
	for _, op := range []string{"comments", "attachments"} {
		if data, err := json.Marshal(call(op, ref)); err != nil || string(data) != "[]" {
			t.Fatalf("%s: %s %v", op, data, err)
		}
	}
	content := "截图\x00"
	file, err := store.Upload(ctx, task.ID, task.Revision, "截图 1.png", strings.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	task, err = store.ChangeTask(ctx, task.ID, domain.Action{
		Action: "comment", Revision: task.Revision + 1, Actor: "user", Attachments: []string{file.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Upload(ctx, task.ID, task.Revision, "截图 1.png", strings.NewReader("other")); err != nil {
		t.Fatal(err)
	}
	call("--provider", "codex", "--thread", "test", "comment", task.ID, "已收到")
	comments := call("comments", ref).([]comment)
	if len(comments) != 2 || comments[0].Text != "已收到" || comments[0].SessionID == "" || len(comments[0].Attachments) != 0 {
		t.Fatal(comments)
	}
	user := comments[1]
	if user.Actor != "user" || user.Text != "" || len(user.Attachments) != 1 || user.Attachments[0].ID != file.ID || user.Attachments[0].CommentID != user.ID {
		t.Fatal(user)
	}
	if files := call("attachments", task.ID).([]domain.Attachment); len(files) != 2 {
		t.Fatal(files)
	}
	dest := filepath.Join(t.TempDir(), "测试 文件.png")
	call("download", ref, file.ID, dest)
	if _, err := run([]string{"download", task.ID, file.ID, dest}); !os.IsExist(err) {
		t.Fatalf("existing destination: %v", err)
	}
	if data, err := os.ReadFile(dest); err != nil || string(data) != content {
		t.Fatalf("downloaded %q: %v", data, err)
	}
	if err := os.WriteFile(filepath.Join(db+".attachments", file.ID), []byte("1234567"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"download", task.ID, file.ID, dest + ".corrupt"},
		{"download", ref, "missing", dest + ".missing"},
		{"download", ref, file.ID},
		{"comments", "RB-999"},
	} {
		if _, err := run(args); err == nil {
			t.Fatalf("unexpected success for %v", args)
		}
	}
	if files, err := os.ReadDir(filepath.Dir(dest)); err != nil || len(files) != 1 {
		t.Fatalf("leftover downloads: %v %v", files, err)
	}
}
