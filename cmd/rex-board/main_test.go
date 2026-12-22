package main

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/fzdwx/rex-board/internal/domain"
	"github.com/fzdwx/rex-board/internal/httpapi"
	"github.com/fzdwx/rex-board/internal/storage"
)

func TestAgentTracking(t *testing.T) {
	store, err := storage.Open(filepath.Join(t.TempDir(), "board.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := httptest.NewServer((&httpapi.Server{Store: store}).Handler())
	defer server.Close()
	t.Setenv("REX_BOARD_URL", server.URL)
	for _, key := range []string{"REX_BOARD_RUNTIME_ID", "REX_BOARD_TASK_ID", "REX_BOARD_PROVIDER", "REX_BOARD_RUN_ID", "ANTIGRAVITY_CONVERSATION_ID"} {
		t.Setenv(key, "")
	}
	t.Setenv("CODEX_THREAD_ID", "thread-1")

	call := func(args ...string) map[string]any {
		t.Helper()
		result, err := run(args)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		data, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		var response map[string]any
		if err = json.Unmarshal(data, &response); err != nil {
			t.Fatal(err)
		}
		return response
	}
	check := func(key, want string, args ...string) {
		t.Helper()
		if got := call(args...)[key]; got != want {
			t.Fatalf("%v returned %v, want %v", args, got, want)
		}
	}
	ctx := call("context")
	if ctx["session_id"] == nil || ctx["runtime_id"] == nil || ctx["policy"] != nil {
		t.Fatal(ctx)
	}
	if _, err := run([]string{"mode", "manual"}); err == nil {
		t.Fatal("unexpected mode command")
	}
	task := call("track", "item1", "实现搜索")["task_id"].(string)
	check("task_id", task, "track", "item1", "实现搜索")
	check("state", "in_progress", "progress", task, "开始")
	check("state", "review", "review", task, "完成")
	check("state", "done", "accept", task)
	if _, err := run([]string{"progress", task, "late update"}); err == nil {
		t.Fatal("accepted task reopened")
	}
	check("state", "created", "create", "item2", "下一项")
	draft := call("draft", "item3", "先确认")
	check("state", "draft", "draft", "item3", "先确认")
	check("state", "discarded", "discard", draft["id"].(string))
	check("state", "discarded", "draft", "item3", "先确认")
	t.Setenv("REX_BOARD_TASK_ID", task)
	check("task_id", task, "track", "child", "原任务")
	check("state", "created", "create", "child", "子任务")
	t.Setenv("REX_BOARD_TASK_ID", "")
	t.Setenv("CODEX_THREAD_ID", "")
	t.Setenv("ANTIGRAVITY_CONVERSATION_ID", "thread-1")
	p := call("draft", "item1", "Agy")
	check("state", "created", "confirm", p["id"].(string))
	manual, err := store.CreateTask(t.Context(), domain.Task{Title: "手动创建"})
	if err != nil {
		t.Fatal(err)
	}
	check("state", "review", "review", manual.ID, "Agy 完成")
	check("state", "in_progress", "--provider", "codex", "--thread", "thread-1", "progress", manual.ID, "Codex 继续")
	list, err := run([]string{"list"})
	if err != nil || len(list.([]map[string]string)) != 2 {
		t.Fatalf("list=%v %v", list, err)
	}
}
