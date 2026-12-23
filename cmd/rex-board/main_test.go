package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/fzdwx/rex-board/internal/domain"
	"github.com/fzdwx/rex-board/internal/httpapi"
	"github.com/fzdwx/rex-board/internal/storage"
)

func TestAgentTracking(t *testing.T) {
	storeDir := t.TempDir()
	store, err := storage.Open(filepath.Join(storeDir, "board.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := httptest.NewServer((&httpapi.Server{Store: store}).Handler())
	defer server.Close()
	t.Setenv("REX_BOARD_URL", server.URL)
	for _, key := range []string{"REX_BOARD_RUNTIME_ID", "REX_BOARD_TASK_ID", "REX_BOARD_PROVIDER", "REX_BOARD_RUN_ID", "ANTIGRAVITY_CONVERSATION_ID", "AI_AGENT", "PI_SESSION_ID", "OPENCODE_SESSION_ID"} {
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
	const pane = "block:01234567-1234-4567-8901-012345678912"
	t.Setenv("REX_BLOCK", pane)
	call("context")
	other := call("--thread", "thread-2", "context")
	checkBlock := func(id any, want string) {
		t.Helper()
		session, err := store.GetSession(t.Context(), id.(string))
		if err != nil || session.BlockID != want {
			t.Fatalf("session %v: block %q, want %q: %v", id, session.BlockID, want, err)
		}
	}
	checkBlock(ctx["session_id"], pane)
	checkBlock(other["session_id"], "")
	call("--thread", "thread-2", "--block", pane, "context")
	checkBlock(other["session_id"], pane)
	t.Setenv("REX_BLOCK", "")
	task := call("track", "item1", "实现搜索")["task_id"].(string)
	check("task_id", task, "track", "item1", "实现搜索")
	check("state", "blocked", "blocked", task, "等待权限")
	call("comment", task, "权限已恢复")
	comment := call("show", task)["activity"].([]any)[0].(map[string]any)
	if comment["session_id"] != ctx["session_id"] || comment["actor"] != "agent" {
		t.Fatal(comment)
	}
	check("state", "in_progress", "progress", task, "开始")
	check("state", "in_review", "review", task, "完成")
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
	check("state", "in_review", "review", manual.ID, "Agy 完成")
	check("state", "in_progress", "--provider", "codex", "--thread", "thread-1", "progress", manual.ID, "Codex 继续")
	list, err := run([]string{"list"})
	if err != nil || len(list.([]map[string]string)) != 2 {
		t.Fatalf("list=%v %v", list, err)
	}

	project := "发布 / R&D"
	card := call("--project", project, "create", "release", "发布说明")
	check("project", project, "--project", project, "create", "release", "发布说明")
	if _, err = run([]string{"--project", "Other", "create", "release", "发布说明"}); err == nil {
		t.Fatal("request key unexpectedly reused across projects")
	}
	draft = call("--project", project, "draft", "prepare", "准备发布")
	checkList := func(name string, count int) {
		t.Helper()
		result, err := run([]string{"--project", name, "list"})
		if err != nil {
			t.Fatal(err)
		}
		items := result.([]map[string]string)
		if len(items) != count {
			t.Fatalf("project %q: %v", name, items)
		}
		for _, item := range items {
			if item["project"] != name {
				t.Fatalf("unexpected project: %v", item)
			}
		}
	}
	checkList(project, 2)
	checkList("", 2)
	checkList("Other", 0)
	check("project", project, "confirm", draft["id"].(string))
	checkList(project, 2)
	check("project", "Other", "project", card["task_id"].(string), " Other ")
	checkList("Other", 1)
	checkList(project, 1)
	check("project", "", "project", card["task_id"].(string), "")
	checkList("", 3)

	dir := t.TempDir()
	first, second := filepath.Join(dir, "截图 1.png"), filepath.Join(dir, "notes.md")
	if err = os.WriteFile(first, []byte("png"), 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--project", project, "create", "files", "任务", "one\ntwo", "--attach", first, "--attach", second}
	if _, err = run(args); err == nil {
		t.Fatal("accepted missing file")
	}
	checkList(project, 1)
	if err = os.WriteFile(second, []byte("notes"), 0600); err != nil {
		t.Fatal(err)
	}
	id := call(args...)["task_id"].(string)
	check("task_id", id, args...)
	checkList(project, 2)
	shown := call("show", id)
	if len(shown["attachments"].([]any)) != 2 || shown["description"] != "one\ntwo" {
		t.Fatal(shown)
	}
	for _, record := range shown["activity"].([]any) {
		event := record.(map[string]any)
		if event["kind"] == "upload" && (event["actor"] != "agent" || event["session_id"] == "") {
			t.Fatal(event)
		}
	}
	if err = os.WriteFile(second, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = run(args); err == nil {
		t.Fatal("request key reused with different files")
	}
	if _, err = run(args[:6]); err == nil {
		t.Fatal("request key reused without files")
	}
	if _, err = run([]string{"create", "key", "title", "--attach"}); err == nil {
		t.Fatal("missing attachment path")
	}
	files, err := os.ReadDir(filepath.Join(storeDir, "board.sqlite.attachments"))
	if err != nil || len(files) != 2 {
		t.Fatalf("files after retries: %v %v", files, err)
	}
}

func TestAgentSessionDetection(t *testing.T) {
	store, err := storage.Open(filepath.Join(t.TempDir(), "board.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := httptest.NewServer((&httpapi.Server{Store: store}).Handler())
	defer server.Close()
	t.Setenv("REX_BOARD_URL", server.URL)
	for _, key := range []string{"REX_BOARD_PROVIDER", "REX_BOARD_RUN_ID", "REX_BOARD_RUNTIME_ID", "CODEX_THREAD_ID", "ANTIGRAVITY_CONVERSATION_ID", "AI_AGENT", "OPENCODE_SESSION_ID", "PI_SESSION_ID"} {
		t.Setenv(key, "")
	}
	context := func(want domain.RuntimeProvider, args ...string) string {
		t.Helper()
		value, err := run(append(args, "context"))
		if err != nil {
			t.Fatal(err)
		}
		session := value.(sessionContext)
		runtime, err := store.GetRuntime(t.Context(), session.RuntimeID)
		if err != nil || runtime.Provider != want {
			t.Fatalf("got %v %v, want %s", runtime, err, want)
		}
		return session.SessionID
	}
	const pane = "block:01234567-1234-4567-8901-012345678912"
	t.Setenv("REX_BLOCK", pane)
	t.Setenv("PI_SESSION_ID", "shared")
	pi := context("pi")
	t.Setenv("PI_SESSION_ID", "")
	t.Setenv("OPENCODE_SESSION_ID", "shared")
	oc := context("opencode")
	if pi == oc {
		t.Fatal("provider session IDs collided")
	}
	t.Setenv("PI_SESSION_ID", "shared")
	if _, err := run([]string{"context"}); err == nil {
		t.Fatal("ambiguous provider accepted")
	}
	t.Setenv("AI_AGENT", "pi")
	if context("pi") != pi || context("opencode", "--provider", "OpenCode") != oc {
		t.Fatal("lost session on resume")
	}
	other := context("pi", "--provider", "pi", "--thread", "other")
	session, err := store.GetSession(t.Context(), other)
	if err != nil || session.BlockID != "" {
		t.Fatalf("unrelated thread inherited pane: %v %v", session, err)
	}
}
