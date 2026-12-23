//go:build rex_integration

package rexplugin

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fzdwx/rex-board/internal/domain"
	"github.com/fzdwx/rex-board/internal/httpapi"
	"github.com/fzdwx/rex-board/internal/storage"
)

// Exercise the preview Lua callbacks in a real, isolated Rex process. The Go
// plugin protocol tests cannot detect incompatible changes to rex.tui.
func TestLuaBoard(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../plugin")); err != nil {
		t.Fatal(err)
	}
	// Capture the URL passed to the desktop app in this headless Rex session.
	adapter := filepath.Join(dir, "rex-board", "clipboard.lua")
	lua, err := os.ReadFile(adapter)
	if err != nil {
		t.Fatal(err)
	}
	handoff := filepath.Join(dir, "opened-url")
	script := strings.Replace(string(lua), "local function ownerID(block)", "local function ownerID(block)\n  if true then return 'test' end", 1)
	script = strings.Replace(script, "local function openWindow(owner, window)", fmt.Sprintf("local function openWindow(owner, window)\n  if true then rex.exec({'tee', %q}, {stdin=window.url}) return end", handoff), 1)
	if err := os.WriteFile(adapter, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", dir)
	config := filepath.Join(dir, "init.lua")
	store, err := storage.Open(filepath.Join(dir, "board.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	api := httptest.NewServer((&httpapi.Server{Store: store}).Handler())
	defer api.Close()
	initLua := fmt.Sprintf(`rex.plugin { name = "rex-board", module = "rex-board" }
require("rex-board.shortcuts").register({api_url = %q, locale = "en"})`, api.URL)
	if err := os.WriteFile(config, []byte(initLua), 0600); err != nil {
		t.Fatal(err)
	}

	socket := "unix://" + filepath.Join(dir, "rex.sock")
	command := func(args ...string) *exec.Cmd {
		args = append([]string{"-S", socket, "--autostart=false"}, args...)
		return exec.Command("rex", args...)
	}
	rex := func(args ...string) string {
		t.Helper()
		output, err := command(args...).CombinedOutput()
		if err != nil {
			t.Fatalf("rex %v: %v\n%s", args, err, output)
		}
		return string(output)
	}

	t.Setenv("REX_BOARD_LOCALE", "zh_CN.UTF-8")
	rex("server", "start", "--state-dir", filepath.Join(dir, "state"), "--config", config, "--restore=false", "--json")
	defer rex("server", "stop")
	waitFor := func(needle string, args ...string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			output, err := command(args...).CombinedOutput()
			if err == nil && strings.Contains(string(output), needle) {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("expected %q in %s", needle, output)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}

	waitFor(FlavorName, "block", "types", "--json")
	newBoard := func(url, locale string) []string {
		t.Helper()
		layout := fmt.Sprintf(`{"initial_windows":[{"layout":{"block":{"flavor":%q,"options":{"api_url":%q,"locale":%q}}}}]}`, FlavorName, url, locale)
		var session struct {
			ID      string `json:"session_id"`
			Windows []struct {
				Blocks []string `json:"block_ids"`
			} `json:"initial_windows"`
		}
		if err := json.Unmarshal([]byte(rex("api", "call", "session.create", layout)), &session); err != nil {
			t.Fatal(err)
		}
		return []string{"-s", session.ID, "-b", session.Windows[0].Blocks[0]}
	}
	chinese := newBoard(api.URL, "")
	target := chinese
	screen := func(text string) {
		t.Helper()
		waitFor(text, append([]string{"capture", "--trim"}, target...)...)
	}
	checkProjectCounts := func(rows ...string) {
		t.Helper()
		screen("Filter by project")
		capture := rex(append([]string{"capture", "--trim"}, target...)...)
		lines := strings.Split(capture, "\n")
		for i, line := range lines {
			lines[i] = " " + strings.Join(strings.Fields(line), " ") + " "
		}
		normalized := strings.Join(lines, "\n")
		for _, row := range rows {
			if !strings.Contains(normalized, " "+row+" ") {
				t.Fatalf("expected project row %q in %s", row, capture)
			}
		}
	}
	keys := func(names ...string) {
		t.Helper()
		rex(append(append([]string{"send-key"}, target...), names...)...)
	}
	click := func(x, y int) {
		t.Helper()
		event := fmt.Sprintf(`{"block_id":%q,"event":{"type":"mouse","payload":{"kind":"press","button":"left","x":%d,"y":%d}}}`, target[3], x, y)
		rex("api", "call", "-s", target[1], "block.event", event)
	}
	resize := func(width, height int) {
		t.Helper()
		size := fmt.Sprintf(`{"columns":%d,"rows":%d}`, width, height)
		rex(append(append([]string{"block", "call"}, target...), "resize", size)...)
	}

	resize(148, 45)
	screen("暂无待办任务")
	target = newBoard(api.URL, "en-US")
	resize(148, 45)
	screen("No tasks to do")
	screen("In progress")
	screen("In review")

	// Change the host theme on the same block so cached styles must adapt.
	setTheme := func(scheme string, backgrounds ...string) {
		t.Helper()
		vt := append([]string{"capture", "--format=vt", "--trim"}, target...)
		payload := fmt.Sprintf("{\"scheme\":%q}", scheme)
		rex(append(append([]string{"block", "call"}, target...), "set_theme", payload)...)
		for _, bg := range backgrounds {
			waitFor("\x1b[48;5;"+bg+"m", vt...)
		}
		frame := rex(vt...)
		// The upper half of Rex's grayscale ramp is close to the text color.
		for bg := 244; bg <= 255; bg++ {
			if strings.Contains(frame, fmt.Sprintf("48;5;%dm", bg)) {
				t.Fatalf("low-contrast Rex background %d in %s mode", bg, scheme)
			}
		}
		if strings.Contains(frame, "38;2;") || strings.Contains(frame, "48;2;") {
			t.Fatalf("board overrides Rex palette in %s mode", scheme)
		}
	}
	setTheme("dark", "237", "234", "235")
	setTheme("light", "232", "233", "234")
	keys("t")
	waitFor("\x1b[48;5;232m", append([]string{"capture", "--format=vt", "--trim"}, target...)...)
	setTheme("dark", "237", "234", "235")
	keys("y")
	resize(210, 45)
	screen("Blocked")
	screen("Backlog")
	screen("Cancelled")
	keys("b")
	screen("Rename board")
	if strings.Contains(rex(append([]string{"capture", "--trim"}, target...)...), "Add column") {
		t.Fatal("editable columns")
	}
	keys("esc", "y")
	resize(34, 10)
	screen("Doing")
	screen("Review")
	keys("n", "enter")
	screen("Enter a task title")
	screen("Description (optional)")
	keys("esc")
	target = chinese
	keys("y")
	keys("m")
	screen("暂无待办任务")
	keys("n", "enter")
	screen("请填写任务标题")
	rex(append([]string{"send", "检查会话"}, target...)...)
	keys("tab")
	rex(append([]string{"send", "--submit", "验证中文输入"}, target...)...)
	screen("已创建任务")
	screen("验证中文输入")
	tasks, err := store.ListTasks(t.Context())
	if err != nil || len(tasks) != 1 || tasks[0].Title != "检查会话" || tasks[0].Description != "验证中文输入" {
		t.Fatalf("unexpected tasks in SQLite: %+v, %v", tasks, err)
	}
	for i, status := range []domain.RunStatus{domain.RunStatusFailed, domain.RunStatusSuccess} {
		_, err := store.CreateRun(t.Context(), domain.TaskRun{
			TaskID: tasks[0].ID, Status: status, CreatedAt: time.Unix(100+int64(i), 0).UTC(),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	keys("r")
	screen("1 / 1 完成")
	keys("enter")
	screen("任务详情 · 已完成")
	screen("执行失败")
	keys("esc", "l")
	screen("1 / 1 done")
	keys("enter")
	screen("Details · Done")
	screen("Failed")
	screen("验证中文输入")
	keys("esc", "/")
	rex(append([]string{"send", "--submit", "已完成"}, target...)...)
	screen("检查会话")
	keys("l")
	screen("1 / 1 完成")
	keys("esc", "/")
	rex(append([]string{"send", "--submit", "找不到"}, target...)...)
	screen("没有匹配的任务")
	keys("esc")
	resize(50, 18)
	screen("检查会话")

	runtime, err := store.RegisterRuntime(t.Context(), domain.AgentRuntime{Provider: domain.RuntimeProviderCodex, Name: "Codex Test"})
	if err != nil {
		t.Fatal(err)
	}
	thread, err := store.UpsertSession(t.Context(), domain.RuntimeSession{RuntimeID: runtime.ID, ProviderSessionID: "demo-thread"})
	if err != nil {
		t.Fatal(err)
	}
	proposal, err := store.Intake(t.Context(), domain.Intake{SessionID: thread.ID, RequestID: "plan", Title: "确认后建卡", Draft: true})
	if err != nil || proposal.State != "draft" {
		t.Fatalf("draft: %+v, %v", proposal, err)
	}
	keys("r", "d")
	screen("待确认草稿")
	keys("esc", "l", "p")
	checkProjectCounts("All projects Drafts 1 1", "Ungrouped Drafts 1 1")
	keys("esc", "d")
	screen("Pending drafts")
	screen("Enter Confirm")
	keys("enter")
	screen("demo-thread")
	tasks, err = store.ListTasks(t.Context())
	if err != nil || len(tasks) != 2 {
		t.Fatalf("confirmation: %+v, %v", tasks, err)
	}
	err = store.UpdateTask(t.Context(), tasks[0].ID, domain.Update{State: "in_progress", SessionID: thread.ID, Message: "检查窗口\n布局"})
	if err != nil {
		t.Fatal(err)
	}
	keys("r")
	screen("Update · 检查窗口 布局")
	keys("/")
	rex(append([]string{"send", "--submit", "检查窗口"}, target...)...)
	screen("Doing 1")
	screen("Done 0")
	keys("esc")
	err = store.UpdateTask(t.Context(), tasks[0].ID, domain.Update{State: "review", SessionID: thread.ID, Message: "验收说明"})
	if err != nil {
		t.Fatal(err)
	}
	keys("r")
	screen("Result · 验收说明")
	keys("enter")
	resize(34, 10)
	screen("Details · In review")
	screen("Y Copy task ID")
	screen("A Accept")
	resize(50, 18)
	keys("esc", "l", "enter")
	screen("任务详情 · 待验收")
	screen("A 验收通过")
	keys("a")
	resize(148, 45)
	screen("2 / 2 完成")
	screen("执行结果 · 验收说明")
	keys("l")
	screen("2 / 2 done")
	rex("config", "reload")
	waitFor(`"locale":"en"`, append(append([]string{"block", "call"}, target...), "status", "{}")...)
	resize(148, 45)
	screen("2 / 2 done")

	// Move an existing task, then combine the per-block filter with search.
	keys("enter", "p")
	screen("Edit project")
	rex(append([]string{"send", "--submit", "搜索组"}, target...)...)
	screen("搜索组")
	keys("p")
	screen("Filter by project")
	screen("Ungrouped")
	keys("down", "down", "enter")
	screen("1 / 1 done")
	keys("/")
	rex(append([]string{"send", "--submit", "搜索组"}, target...)...)
	screen("1 / 1 done")
	keys("p")
	checkProjectCounts("All projects 1", "Ungrouped 0", "搜索组 1")
	keys("esc", "esc", "n")
	screen("Project (optional)")
	screen("搜索组")
	rex(append([]string{"send", "--submit", "跟进搜索"}, target...)...)
	screen("1 / 2 done")
	// Change the entry point to force a plugin restart, then wait for the
	// new implementation before checking the persisted language and filter.
	entry := filepath.Join(dir, "rex-board.lua")
	code, err := os.ReadFile(entry)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(code), "rex-board-lua/", "reloaded/", 1)
	if err = os.WriteFile(entry, []byte(changed), 0600); err != nil {
		t.Fatal(err)
	}
	rex("config", "reload")
	waitFor("reloaded/", append(append([]string{"block", "call"}, target...), "ping", "{}")...)
	resize(148, 45)
	screen("1 / 2 done")
	screen("跟进搜索")
	resize(34, 10)
	keys("p")
	screen("Filter by project")
	keys("up", "enter")
	resize(148, 45)
	screen("1 / 1 done")
	keys("p", "up", "enter")
	screen("2 / 3 done")
	keys("n")
	rex(append([]string{"send", "自定义分组"}, target...)...)
	keys("shift+tab")
	rex(append([]string{"send", "--submit", "Alpha"}, target...)...)
	screen("2 / 4 done")
	screen("Alpha")
	// The picker searches independently from the board and dismisses on outside click.
	resize(34, 10)
	screen("P All")
	click(3, 0)
	screen("Filter by project")
	rex(append([]string{"send", "missing"}, target...)...)
	screen("No matching projects")
	keys("enter")
	screen("No matching projects")
	click(32, 9)
	screen("P All")
	keys("p")
	rex(append([]string{"send", "--submit", "LPH"}, target...)...)
	resize(148, 45)
	screen("0 / 1 done")
	screen("自定义分组")
	click(33, 1)
	screen("2 / 4 done")
	// The project label on the first To do card applies the same filter.
	click(21, 9)
	screen("0 / 1 done")
	click(33, 1)
	screen("2 / 4 done")
	_, err = store.Intake(t.Context(), domain.Intake{SessionID: thread.ID, RequestID: "doc", Title: "补充文档", Project: "Docs", Draft: true})
	if err != nil {
		t.Fatal(err)
	}
	keys("r", "p")
	checkProjectCounts("All projects Drafts 1 4", "Ungrouped 1", "Alpha 1", "Docs Drafts 1 0", "搜索组 2")
	keys("down", "down", "down", "enter")
	screen("Docs")
	screen("0 / 0 done")
	keys("d")
	screen("补充文档")
	screen("Docs")
	keys("enter")
	screen("0 / 1 done")
	keys("enter", "p", "ctrl+u", "enter")
	screen("Ungrouped")
	screen("1 / 2 done")
	keys("l", "p")
	screen("按项目筛选")
	screen("全部项目")

	// Follow selection between two real blocks and submit through the menus.
	target = newBoard(api.URL, "en")
	resize(152, 46)
	screen("2 / 5 done")
	submit := func(value string) {
		t.Helper()
		rex(append([]string{"send", "--submit", value}, target...)...)
	}
	keys("h")
	screen("Edit task")
	keys("esc", "shift+/")
	screen("Edit task")
	keys("esc", "n")
	submit("First ticket")
	screen("First ticket")
	keys("n")
	submit("Second ticket")
	keys("e", "ctrl+u")
	submit("Edited ticket")
	screen("Edited ticket")
	keys("v")
	waitFor("com.fzdwx.rex-board.detail", "block", "ls", "-s", target[1], "--json")
	var split struct {
		Blocks []struct {
			ID string `json:"block_id"`
		} `json:"blocks"`
	}
	if err := json.Unmarshal([]byte(rex("block", "ls", "-s", target[1], "--json")), &split); err != nil || len(split.Blocks) != 2 {
		t.Fatalf("detail split: %+v %v", split, err)
	}
	main := target
	for _, pane := range split.Blocks {
		if pane.ID != main[3] {
			target = []string{"-s", main[1], "-b", pane.ID}
		}
	}
	resize(78, 44)
	screen("Edited ticket")
	setTheme("light", "234")
	setTheme("dark", "237")
	detail := target
	target = main
	keys("down")
	target = detail
	screen("First ticket")
	target = main
	keys("right")
	target = detail
	screen("No task selected")
	keys("x")
	screen("No task selected")
	target = main
	keys("left", "home", "c")
	screen("Enter to send")
	screen("J Link session")
	pasteText := func(value string) {
		t.Helper()
		payload := fmt.Sprintf(`{"block_id":%q,"event":{"type":"paste","payload":{"text":%q}}}`, target[3], value)
		rex("api", "call", "-s", target[1], "block.event", payload)
	}
	pasteText("Check this comment\n第二行")
	keys("backspace", "shift+enter")
	submit("尾行")
	screen("Check this comment")
	screen("尾行")
	screen("Write a comment")
	keys("c", "a", "b", "c", "esc", "o", "enter", "enter")
	screen("Enter  Save")
	keys("ctrl+a")
	pasteText("Check this comment\nRevised")
	keys("enter")
	screen("Revised")
	screen("abc")
	keys("esc")
	keys("s", "enter", "down", "enter", "down", "enter")
	keys("g", "down", "down", "enter", "enter")
	keys("enter")
	screen("Check this comment")
	screen("Blocks")
	screen("demo-thread")
	keys("esc", "m", "down", "enter", "z")
	screen("Request changes")
	submit("Please revise")
	screen("Please revise")
	const png = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="
	keys("f", "down", "enter")
	paste := fmt.Sprintf(`{"block_id":%q,"event":{"type":"paste","payload":{"text":"data:image/png;base64,%s"}}}`, target[3], png)
	rex("api", "call", "-s", target[1], "block.event", paste)
	screen("clipboard.png")
	keys("enter")
	screen("2 / 7 done")
	keys("f")
	screen("clipboard.png")
	keys("down", "down", "enter", "enter")
	screen("Download to a new path")
	dest := filepath.Join(dir, "saved image.png")
	submit(dest)
	// The board behind the modal already contains the progress counter.
	// Wait for the atomic download to be published after the submit event.
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(dest); err == nil || time.Now().After(deadline) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	data, err := os.ReadFile(dest)
	if err != nil || base64.StdEncoding.EncodeToString(data) != png {
		t.Fatalf("download: %v (%d bytes)\n%s", err, len(data), rex(append([]string{"capture", "--trim"}, target...)...))
	}
	keys("f", "down", "down", "enter", "enter")
	screen("Download to a new path")
	submit(dest)
	screen("Check file path or size")
	keys("esc")
	keys("x", "enter")
	screen("2 / 6 done")
	keys("p")
	checkProjectCounts("All projects 6")
	keys("esc", "u", "enter")
	screen("2 / 7 done")
	keys("b", "down", "enter")
	submit("Release")
	screen("0 / 0 done")
	keys("p")
	checkProjectCounts("All projects 0", "Ungrouped 0")
	keys("esc", "b", "enter")
	screen("2 / 7 done")
	var terminal struct {
		Window string   `json:"window_id"`
		Blocks []string `json:"block_ids"`
	}
	output := rex("window", "new", "-s", target[1], "--json", "--shell=none", "--", "sh", "-c", `printf '\033]0;Linked title\007' && sleep 60`)
	if err := json.Unmarshal([]byte(output), &terminal); err != nil || len(terminal.Blocks) != 1 {
		t.Fatalf("terminal: %v, %s", err, output)
	}
	rex("focus", "-s", target[1], "1")
	keys("s", "enter")
	submit("Set Rex terminal")
	screen(terminal.Blocks[0])
	keys("enter")
	screen("2 / 7 done")
	keys("r", "s")
	screen("Linked title")
	screen("2 / 7 done")
	keys("enter")
	screen("Go to Rex block")
	keys("enter")
	waitFor(`"active_window_id": "`+terminal.Window+`"`, "session", "inspect", target[1], "--json")

	// Exercise the visible session button and task relationships from the drawer.
	rex("focus", "-s", target[1], "1")
	resize(182, 43)
	var current struct {
		ID string `json:"task_id"`
	}
	if err := json.Unmarshal([]byte(rex("block", "call", "-s", target[1], "-b", target[3], "status", "{}")), &current); err != nil {
		t.Fatal(err)
	}
	tasks, err = store.ListTasks(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, task := range tasks {
		if task.ID == current.ID {
			_, err = store.ChangeTask(t.Context(), task.ID, domain.Action{
				Action: "link", ID: thread.ID, Kind: "executor", Revision: task.Revision,
			})
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	keys("r", "enter")
	screen("J Open session")
	screen("Linked title")
	pasteText("draft to keep")
	screen("draft to keep")
	keys("ctrl+g")
	screen("Comment only")
	screen("demo-thread")
	keys("down", "enter")
	screen("Also send to")
	keys("ctrl+g", "enter")
	screen("draft to keep")
	upload := func(id, file string, size int) string {
		t.Helper()
		args := fmt.Sprintf(`{"task":%q,"name":%q,"token":"transfer","offset":0,"size":%d,"data":"YQ=="}`, id, file, size)
		return rex("block", "call", "-s", target[1], "-b", target[3], "clipboard_upload", args)
	}
	if !strings.Contains(upload("wrong", "wrong.zip", 1), "target") {
		t.Fatal("upload accepted after changing task")
	}
	if !strings.Contains(upload(current.ID, "oversize.zip", 33554433), "fileError") {
		t.Fatal("upload accepted an oversized file")
	}
	if !strings.Contains(upload(current.ID, "资料 1.zip", 1), `"ok":true`) {
		t.Fatal("attachment rejected")
	}
	screen("Uploaded  资料 1.zip")
	screen("draft to keep")
	pasteText("data:image/png;base64," + png)
	screen("Uploaded  clipboard.png")
	keys("esc", "s")
	screen("Type to filter")
	click(1, 1)
	screen("draft to keep")
	click(114, 4)
	waitFor(`"active_window_id": "`+terminal.Window+`"`, "session", "inspect", target[1], "--json")
	rex("focus", "-s", target[1], "1")
	keys("q")
	waitFor("com.fzdwx.rex-board.session", "api", "call", "-s", target[1], "session.list_blocks", "{}")
	waitFor(`"active_window_id": "`+terminal.Window+`"`, "session", "inspect", target[1], "--json")
	rex("focus", "-s", target[1], "1")
	keys("k")
	screen("New subtask")
	submit("First subtask")
	screen("Subtasks  0/1")
	keys("k")
	rex(append([]string{"send", "Next subtask"}, target...)...)
	keys("tab", "tab")
	submit("RB-008")
	screen("Step 2")
	screen("Waiting RB-008")
	keys("esc", "home")
	screen("Parent RB-")
	screen("Waiting RB-008")

	// Reopen the same session pane from the menu, then from the terminal.
	other, err := store.ChangeBoard(t.Context(), "", domain.Action{Value: "Mobile"})
	if err != nil {
		t.Fatal(err)
	}
	sideTask, err := store.CreateTask(t.Context(), domain.Task{Title: "Sidebar ticket", Fields: domain.Fields{BoardID: other.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateTask(t.Context(), sideTask.ID, domain.Update{SessionID: thread.ID, State: "in_progress", Message: "Checking layout"}); err != nil {
		t.Fatal(err)
	}
	keys("esc", "s", "enter")
	submit("Session tasks")
	sidebar := func() string {
		t.Helper()
		var list struct {
			Blocks []struct {
				ID     string `json:"block_id"`
				Flavor string `json:"flavor"`
				Window string `json:"window_id"`
			} `json:"blocks"`
		}
		raw := rex("api", "call", "-s", target[1], "session.list_blocks", "{}")
		if err := json.Unmarshal([]byte(raw), &list); err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, block := range list.Blocks {
			if block.Flavor == "com.fzdwx.rex-board.session" && block.Window == terminal.Window {
				ids = append(ids, block.ID)
			}
		}
		if len(ids) != 1 {
			t.Fatalf("session panes: %v", ids)
		}
		return ids[0]
	}
	waitFor("com.fzdwx.rex-board.session", "api", "call", "-s", target[1], "session.list_blocks", "{}")
	target = []string{"-s", target[1], "-b", sidebar()}
	resize(56, 43)
	screen("Session tasks")
	screen("Linked title")
	screen("Mobile")
	screen("Checking layout")
	setTheme("light", "233")
	setTheme("dark", "235")
	keys("/", "s", "i", "d", "e", "enter")
	screen("1 / 1")
	click(6, 8)
	screen("Details · In progress")
	screen("J Terminal")
	keys("1")
	waitFor(`"focused_block_id":"`+terminal.Blocks[0]+`"`, "api", "call", "-s", target[1], "session.view", "{}")
	rex("do", "-b", terminal.Blocks[0], "rex_board_session_tasks")
	if sidebar() != target[3] {
		t.Fatal("terminal action did not reuse the session pane")
	}
	waitFor(`"focused_block_id":"`+target[3]+`"`, "api", "call", "-s", target[1], "session.view", "{}")
	keys("esc", "esc", "home", "enter", "r")
	screen("Sidebar ticket")
	items, err := store.ListTasks(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.ID == sideTask.ID {
			if _, err := store.ChangeTask(t.Context(), item.ID, domain.Action{Action: "unlink", ID: thread.ID, Revision: item.Revision}); err != nil {
				t.Fatal(err)
			}
		}
	}
	keys("r", "/", "s", "i", "d", "e", "enter")
	screen("No matching tasks")
	keys("esc", "j")
	waitFor(`"focused_block_id":"`+terminal.Blocks[0]+`"`, "api", "call", "-s", target[1], "session.view", "{}")

	// Switching the agent in the same terminal must replace the list even in details.
	keys("enter")
	screen("J Terminal")
	nextThread, err := store.UpsertSession(t.Context(), domain.RuntimeSession{RuntimeID: runtime.ID, ProviderSessionID: "other-thread"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.BindBlock(t.Context(), nextThread.ID, terminal.Blocks[0]); err != nil {
		t.Fatal(err)
	}
	keys("r")
	resize(34, 10)
	screen("No tasks linked to this session")
	keys("l")
	screen("这个会话还没有关联任务")

	target = newBoard(api.URL, "en")
	resize(110, 30)
	screen("New task")
	targetID := func() string {
		t.Helper()
		var status struct {
			ID string `json:"comment_task_id"`
		}
		if err := json.Unmarshal([]byte(rex("block", "call", "-s", target[1], "-b", target[3], "status", "{}")), &status); err != nil || status.ID == "" {
			t.Fatalf("missing clipboard target: %+v %v", status, err)
		}
		return status.ID
	}
	countFiles := func() int {
		t.Helper()
		entries, err := os.ReadDir(filepath.Join(dir, "board.sqlite.attachments"))
		if err != nil {
			t.Fatal(err)
		}
		return len(entries)
	}
	before := countFiles()
	keys("n")
	cancelled := targetID()
	if !strings.Contains(upload(cancelled, "temporary.tmp", 1), `"ok":true`) {
		t.Fatal("paste rejected")
	}
	screen("✓ temporary.tmp")
	keys("esc")
	screen("New task")
	if countFiles() != before {
		t.Fatal("cancelled file left on disk")
	}
	keys("n")
	active := targetID()
	if !strings.Contains(upload(cancelled, "old.zip", 1), "target") {
		t.Fatal("accepted stale upload")
	}
	pasteText("Create with files")
	keys("tab")
	pasteText("first line\r\n第二行")
	keys("shift+enter")
	pasteText("third line")
	screen("第二行")
	screen("third line")
	keys("ctrl+o")
	missing := filepath.Join(dir, "retry.txt")
	pasteText(missing)
	keys("enter")
	screen("Retry")
	keys("enter")
	screen("Retry or remove failed files")
	if err := os.WriteFile(missing, []byte("retry"), 0600); err != nil {
		t.Fatal(err)
	}
	keys("ctrl+r")
	screen("✓ retry.txt")
	pasteText("data:image/png;base64," + png)
	screen("✓ clipboard.png")
	if !strings.Contains(upload(active, "remove.txt", 1), `"ok":true`) {
		t.Fatal("cannot add file")
	}
	screen("✓ remove.txt")
	keys("ctrl+d")
	chunk := func(offset int) {
		t.Helper()
		args := fmt.Sprintf(`{"task":%q,"name":"资料目录.zip","token":"zip","offset":%d,"size":393216,"data":"%s"}`, active, offset, strings.Repeat("YWFh", 65536))
		cmd := command("block", "call", "-s", target[1], "-b", target[3], "clipboard_upload", "-")
		cmd.Stdin = strings.NewReader(args)
		if output, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(output), `"ok":true`) {
			t.Fatalf("chunk %d: %v %.200s", offset, err, output)
		}
	}
	chunk(0)
	screen("Uploading 50%")
	keys("enter")
	screen("Uploading 50%")
	chunk(262144)
	screen("✓ 资料目录.zip")
	screen("384.0 KB")
	keys("enter")
	screen("Task created")
	tasks, err = store.ListTasks(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var created string
	for _, task := range tasks {
		if task.Title == "Create with files" {
			if created != "" || task.Description != "first line\n第二行\nthird line" {
				t.Fatal(task)
			}
			created = task.ID
		}
	}
	details, err := store.Details(t.Context())
	if err != nil || created == "" || countFiles() != before+3 {
		t.Fatalf("creation %q: %v, files: %d", created, err, countFiles()-before)
	}
	attached := map[string]bool{}
	for _, file := range details.Attachments {
		if file.TaskID == created {
			attached[file.Name] = true
		}
	}
	if len(attached) != 3 || !attached["资料目录.zip"] || !attached["clipboard.png"] || !attached["retry.txt"] {
		t.Fatal(attached)
	}
	resize(158, 49)
	screen("📎 3")
	keys("enter")
	screen("Attachments  3")
	screen("384.0 KB")
	screen("Preview")
	screen("▀")
	screen("Uploaded · User")
	openPreview := func(name, suffix string) []byte {
		t.Helper()
		keys("f")
		screen("资料目录.zip")
		pasteText(name)
		keys("enter", "down", "enter")
		screen("Attachments  3")
		link, err := os.ReadFile(handoff)
		if err != nil || !strings.HasPrefix(string(link), api.URL+"/preview/") {
			t.Fatalf("preview handoff: %s %v", link, err)
		}
		if err := os.Remove(handoff); err != nil {
			t.Fatal(err)
		}
		resp, err := http.Get(string(link) + suffix)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("preview %s: %v", resp.Status, err)
		}
		return data
	}
	if base64.StdEncoding.EncodeToString(openPreview("clipboard.png", "/file")) != png {
		t.Fatal("image preview mismatch")
	}
	if !strings.Contains(string(openPreview("retry.txt", "")), ">retry</pre>") {
		t.Fatal("missing text preview")
	}

	target = newBoard("invalid", "zh-CN")
	resize(100, 20)
	screen("请检查 api_url 地址")
	keys("l")
	screen("Check api_url")

	// Hold each response until we can read the frame that precedes it.
	requests := make(chan chan string)
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reply := make(chan string, 1)
		select {
		case requests <- reply:
		case <-r.Context().Done():
			return
		}
		select {
		case title := <-reply:
			fmt.Fprintf(w, `{"generated_at":"2026-01-01T00:00:00Z","tasks":[{"id":"task_test","title":%q}],"sessions":[],"runtimes":[]}`, title)
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()
	nextRequest := func() chan string {
		t.Helper()
		select {
		case reply := <-requests:
			return reply
		case <-time.After(2 * time.Second):
			t.Fatal("expected a request before the five-second poll")
			return nil
		}
	}
	target = newBoard(slow.URL, "en")
	resize(148, 45)
	initial := nextRequest()
	screen("Loading tasks")
	initial <- "Cached task"
	screen("Cached task")
	rex("window", "new", "-s", target[1], "--shell=none", "--", "sleep", "15")
	time.Sleep(1100 * time.Millisecond) // Allow the refresh coalescing interval to pass.
	rex("focus", "-s", target[1], "1")
	refresh := nextRequest()
	screen("Cached task")
	refresh <- "Updated task"
	screen("Updated task")
}
