package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fzdwx/rex-board/internal/domain"
	"github.com/fzdwx/rex-board/internal/storage"
)

func TestRunPersistsRuntimeSessionAndEvents(t *testing.T) {
	script := writeExecutable(t, "#!/bin/sh\nprintf '%s\\n' '{\"type\":\"thread.started\",\"thread_id\":\"thread-http-1\"}'\nprintf '%s\\n' '{\"type\":\"item.completed\",\"item\":{\"type\":\"agent_message\",\"text\":\"finished\"}}'\n")
	store := openTestStore(t)
	server := httptest.NewServer((&Server{Store: store, Host: "test-host"}).Handler())
	defer server.Close()

	runtime := postJSON[domain.AgentRuntime](t, server.URL+"/api/runtimes", map[string]any{
		"provider": "codex", "name": "test codex", "executable": script,
	})
	task := postJSON[domain.Task](t, server.URL+"/api/tasks", map[string]any{"title": "Ship board"})
	run := postJSON[domain.TaskRun](t, server.URL+"/api/tasks/"+task.ID+"/runs", map[string]any{
		"runtime_id": runtime.ID, "prompt": "run it",
	})

	finished := waitForRun(t, server.URL+"/api/runs/"+run.ID, domain.RunStatusSuccess)
	if finished.RuntimeID != runtime.ID || finished.SessionID == "" || finished.ResultText != "finished" {
		t.Fatalf("unexpected finished run %#v", finished)
	}
	events := getJSON[[]domain.TaskRunEvent](t, server.URL+"/api/runs/"+run.ID+"/events")
	if len(events) != 2 || events[0].ProviderSessionID != "thread-http-1" {
		t.Fatalf("unexpected run events %#v", events)
	}
	session := getJSON[domain.RuntimeSession](t, server.URL+"/api/sessions/"+finished.SessionID)
	if session.RuntimeID != runtime.ID || session.ProviderSessionID != "thread-http-1" || session.Status != domain.SessionStatusIdle {
		t.Fatalf("unexpected session %#v", session)
	}
	board := getJSON[map[string]any](t, server.URL+"/api/board")
	if len(board["tasks"].([]any)) != 1 || board["tasks"].([]any)[0].(map[string]any)["column_id"] != "in_review" {
		t.Fatalf("unexpected board %#v", board)
	}
}

func TestRunCanBeCanceled(t *testing.T) {
	script := writeExecutable(t, "#!/bin/sh\ntrap 'exit 0' TERM INT\nprintf '%s\\n' '{\"type\":\"thread.started\",\"thread_id\":\"thread-cancel-1\"}'\nsleep 2\n")
	store := openTestStore(t)
	server := httptest.NewServer((&Server{Store: store, Host: "test-host"}).Handler())
	defer server.Close()
	runtime := postJSON[domain.AgentRuntime](t, server.URL+"/api/runtimes", map[string]any{
		"provider": "codex", "name": "cancel codex", "executable": script,
	})
	task := postJSON[domain.Task](t, server.URL+"/api/tasks", map[string]any{"title": "Cancel me"})
	run := postJSON[domain.TaskRun](t, server.URL+"/api/tasks/"+task.ID+"/runs", map[string]any{
		"runtime_id": runtime.ID, "prompt": "wait",
	})

	req, err := http.NewRequest(http.MethodPost, server.URL+"/api/runs/"+run.ID+"/cancel", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("unexpected cancel status %d", response.StatusCode)
	}
	finished := waitForRun(t, server.URL+"/api/runs/"+run.ID, domain.RunStatusCanceled)
	if finished.Status != domain.RunStatusCanceled {
		t.Fatalf("unexpected canceled run %#v", finished)
	}
}

func TestAgyRunPersistsConversationSession(t *testing.T) {
	script := writeExecutable(t, "#!/bin/sh\nprintf '%s\\n' '{\"type\":\"conversation.started\",\"conversation_id\":\"conversation-http-1\"}'\nprintf '%s\\n' '{\"type\":\"response\",\"response\":\"agy finished\"}'\n")
	store := openTestStore(t)
	server := httptest.NewServer((&Server{Store: store, Host: "test-host"}).Handler())
	defer server.Close()
	runtime := postJSON[domain.AgentRuntime](t, server.URL+"/api/runtimes", map[string]any{
		"provider": "agy", "name": "test agy", "executable": script,
	})
	task := postJSON[domain.Task](t, server.URL+"/api/tasks", map[string]any{"title": "Run with Agy"})
	run := postJSON[domain.TaskRun](t, server.URL+"/api/tasks/"+task.ID+"/runs", map[string]any{
		"runtime_id": runtime.ID, "prompt": "run it",
	})

	finished := waitForRun(t, server.URL+"/api/runs/"+run.ID, domain.RunStatusSuccess)
	if finished.SessionID == "" || finished.ResultText != "agy finished" {
		t.Fatalf("unexpected finished Agy run %#v", finished)
	}
	session := getJSON[domain.RuntimeSession](t, server.URL+"/api/sessions/"+finished.SessionID)
	if session.RuntimeID != runtime.ID || session.ProviderSessionID != "conversation-http-1" {
		t.Fatalf("unexpected Agy session %#v", session)
	}
}

func openTestStore(t *testing.T) *storage.Store {
	t.Helper()
	store, err := storage.Open(filepath.Join(t.TempDir(), "rex-board.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func writeExecutable(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fake-agent")
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func postJSON[T any](t *testing.T, url string, value any) T {
	t.Helper()
	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.Post(url, "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		t.Fatalf("POST %s returned %d", url, response.StatusCode)
	}
	var result T
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	return result
}

func getJSON[T any](t *testing.T, url string) T {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET %s returned %d", url, response.StatusCode)
	}
	var result T
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	return result
}

func waitForRun(t *testing.T, url string, status domain.RunStatus) domain.TaskRun {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		run := getJSON[domain.TaskRun](t, url)
		if run.Status == status {
			return run
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("run did not reach %s", status)
	return domain.TaskRun{}
}
