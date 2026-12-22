package storage

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/fzdwx/rex-board/internal/domain"
)

func TestOpenCreatesRuntimeSessionSchema(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "rex-board.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if err := store.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"agent_runtimes", "runtime_sessions", "tasks", "task_runs", "task_run_events"} {
		var count int
		if err := store.database.QueryRowContext(context.Background(), "SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("table %q was not created", table)
		}
	}
}

func TestStoreListsRuntimesSessionsAndRunEvents(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "rex-board.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	runtime, err := store.RegisterRuntime(ctx, domain.AgentRuntime{
		Provider: domain.RuntimeProviderCodex,
		Name:     "local codex",
		Host:     "localhost",
	})
	if err != nil {
		t.Fatal(err)
	}
	session, err := store.UpsertSession(ctx, domain.RuntimeSession{
		RuntimeID:         runtime.ID,
		ProviderSessionID: "thread-1",
		Status:            domain.SessionStatusIdle,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := store.ListRuntimes(ctx); err != nil || len(got) != 1 || got[0].ID != runtime.ID {
		t.Fatalf("unexpected runtimes %#v, %v", got, err)
	}
	if got, err := store.ListSessions(ctx, runtime.ID); err != nil || len(got) != 1 || got[0].ID != session.ID {
		t.Fatalf("unexpected sessions %#v, %v", got, err)
	}
	task, err := store.CreateTask(ctx, domain.Task{Title: "task"})
	if err != nil {
		t.Fatal(err)
	}
	run, err := store.CreateRun(ctx, domain.TaskRun{TaskID: task.ID, RuntimeID: runtime.ID, SessionID: session.ID, Prompt: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	event, err := store.RecordRunEvent(ctx, domain.TaskRunEvent{RunID: run.ID, Sequence: 1, Type: "agent_message", RawJSON: `{"text":"hello"}`, Text: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	events, err := store.ListRunEvents(ctx, run.ID)
	if err != nil || len(events) != 1 || events[0].ID != event.ID || events[0].Text != "hello" {
		t.Fatalf("unexpected events %#v, %v", events, err)
	}
}

func TestConcurrentConfirmation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "board.sqlite")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := t.Context()
	runtime, err := store.RegisterRuntime(ctx, domain.AgentRuntime{Provider: domain.RuntimeProviderCodex})
	if err != nil {
		t.Fatal(err)
	}
	session, err := store.FindOrCreateSession(ctx, runtime, "demo", "")
	if err != nil {
		t.Fatal(err)
	}
	err = store.SetPolicy(ctx, domain.Policy{Scope: "session", ID: session.ID, Mode: domain.Confirm})
	if err != nil {
		t.Fatal(err)
	}
	draft, err := store.Intake(ctx, domain.Intake{SessionID: session.ID, RequestID: "unique", Title: "Feature"})
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 8)
	for range 8 {
		go func() {
			_, err := store.Decide(ctx, draft.ID, "created")
			results <- err
		}()
	}
	for range 8 {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	if _, err = store.Decide(ctx, draft.ID, "discarded"); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	tasks, err := reopened.ListTasks(ctx)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("tasks=%v, %v", tasks, err)
	}
	policy, err := reopened.Policy(ctx, session.ID)
	if err != nil || policy.Mode != domain.Confirm {
		t.Fatalf("policy=%v, %v", policy, err)
	}
}
