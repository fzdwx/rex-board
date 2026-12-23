package storage

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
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

func TestMigrateRuntimeProviders(t *testing.T) {
	path := filepath.Join(t.TempDir(), "board.sqlite")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	legacy := strings.Replace(schema, providerColumn, "provider TEXT NOT NULL CHECK (provider IN ('codex', 'agy'))", 1)
	_, err = db.Exec(legacy + `
	INSERT INTO agent_runtimes(id,provider,name,executable,host,status,created_at,updated_at)
	VALUES('old','agy','Agy','agy','localhost','available','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');
	INSERT INTO runtime_sessions(id,runtime_id,provider_session_id,status,started_at,last_seen_at)
	VALUES('session','old','thread','idle','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := t.Context()
	for _, provider := range []domain.RuntimeProvider{"pi", "opencode"} {
		if _, err := store.RegisterRuntime(ctx, domain.AgentRuntime{Provider: provider}); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	var provider string
	err = store.database.QueryRow("SELECT provider FROM agent_runtimes r JOIN runtime_sessions s ON r.id=s.runtime_id WHERE s.id='session'").Scan(&provider)
	if err != nil || provider != "agy" {
		t.Fatalf("old session: %s %v", provider, err)
	}
	if _, err := store.RegisterRuntime(ctx, domain.AgentRuntime{Provider: "unknown"}); err == nil {
		t.Fatal("missing provider constraint")
	}
}

func TestMigrateDropsAssignee(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "board.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := t.Context()
	task, err := store.CreateTask(ctx, domain.Task{Title: "Ticket", Project: "Mobile"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.database.Exec(`ALTER TABLE task_fields ADD COLUMN assignee TEXT NOT NULL DEFAULT '';
		UPDATE task_fields SET assignee='old', priority='P1', labels='ui', due='2026-12-24'`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := store.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := store.database.QueryRow("SELECT count(*) FROM pragma_table_info('task_fields') WHERE name='assignee'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("unexpected column count %d: %v", count, err)
	}
	tasks, err := store.ListTasks(ctx)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("tasks after migration: %v, %v", tasks, err)
	}
	got := tasks[0]
	if got.ID != task.ID || got.Number != task.Number || got.Project != task.Project || got.Priority != "P1" || got.Labels != "ui" || got.Due != "2026-12-24" {
		t.Fatalf("lost task fields: %+v", got)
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
	draft, err := store.Intake(ctx, domain.Intake{SessionID: session.ID, RequestID: "unique", Title: "Feature", Draft: true})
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
	again, err := reopened.Intake(ctx, draft.Intake)
	if err != nil || again.TaskID != tasks[0].ID || again.State != "created" {
		t.Fatalf("replay=%v, %v", again, err)
	}
}

func TestMigrateUngroupedTasks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.sqlite")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE tasks(id TEXT PRIMARY KEY, title TEXT, description TEXT, created_at TEXT, updated_at TEXT);
		INSERT INTO tasks VALUES('old','Legacy','','2025-01-01T00:00:00Z','2025-01-01T00:00:00Z');
		CREATE TABLE proposals(id TEXT PRIMARY KEY, session_id TEXT, request_id TEXT, title TEXT, description TEXT, state TEXT, task_id TEXT);
		INSERT INTO proposals VALUES('draft','s','key','Draft','','draft',NULL);`)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	tasks, err := store.ListTasks(t.Context())
	if err != nil || len(tasks) != 1 || tasks[0].ID != "old" || tasks[0].Project != "" {
		t.Fatalf("legacy tasks: %+v %v", tasks, err)
	}
	drafts, err := store.Drafts(t.Context())
	if err != nil || len(drafts) != 1 || drafts[0].Project != "" {
		t.Fatalf("legacy drafts: %+v %v", drafts, err)
	}
	if _, err = store.SetProject(t.Context(), "old", " Personal  Tasks "); err != nil {
		t.Fatal(err)
	}
	if err = store.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	tasks, err = store.ListTasks(t.Context())
	if err != nil || len(tasks) != 1 || tasks[0].Project != "Personal Tasks" {
		t.Fatalf("migrated tasks: %+v %v", tasks, err)
	}
}
func TestConcurrentTaskEdit(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	task, err := store.CreateTask(t.Context(), domain.Task{Title: "Before"})
	if err != nil {
		t.Fatal(err)
	}

	const writers = 8
	start := make(chan struct{})
	results := make(chan error, writers)
	for range writers {
		go func() {
			<-start
			_, err := store.ChangeTask(t.Context(), task.ID, domain.Action{
				Action: "comment", Revision: task.Revision, Value: "Only one edit can win",
			})
			results <- err
		}()
	}
	close(start)
	var saved int
	for range writers {
		err := <-results
		if err == nil {
			saved++
		} else if !errors.Is(err, ErrConflict) {
			t.Errorf("unexpected edit error: %v", err)
		}
	}
	details, err := store.Details(t.Context())
	if err != nil || saved != 1 || len(details.Activity) != 1 {
		t.Fatalf("saved %d edits, activity %v, error %v", saved, details.Activity, err)
	}
}

func TestSubtaskWithPrerequisite(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "board.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := t.Context()
	board, err := store.ChangeBoard(ctx, "", domain.Action{Value: "Release"})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := store.CreateTask(ctx, domain.Task{
		Fields: domain.Fields{BoardID: board.ID}, Title: "Sign in", Project: "Atlas",
	})
	if err != nil {
		t.Fatal(err)
	}
	first, err := store.CreateTask(ctx, domain.Task{Title: "Layout"})
	if err != nil {
		t.Fatal(err)
	}
	action := domain.Action{Revision: parent.Revision, Action: "subtask", Value: "Keyboard", ID: "missing"}
	if _, err := store.ChangeTask(ctx, parent.ID, action); err == nil {
		t.Fatal("created child with missing prerequisite")
	}
	action.ID = first.ID
	if _, err := store.ChangeTask(ctx, parent.ID, action); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ChangeTask(ctx, parent.ID, action); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate submit: %v", err)
	}
	tasks, err := store.ListTasks(ctx)
	if err != nil || len(tasks) != 3 {
		t.Fatalf("expected one new task, got %v, %v", tasks, err)
	}
	var child domain.Task
	for _, task := range tasks {
		if task.Title == action.Value {
			child = task
		}
	}
	if child.BoardID != board.ID || child.Project != parent.Project || child.ColumnID != "todo" {
		t.Fatalf("unexpected subtask: %+v", child)
	}
	details, err := store.Details(ctx)
	if err != nil || len(details.Relations) != 2 {
		t.Fatalf("relations: %+v, %v", details.Relations, err)
	}
	sources := map[string]string{"parent": parent.ID, "blocks": first.ID}
	for _, edge := range details.Relations {
		if edge.Target != child.ID || edge.Source != sources[edge.Kind] {
			t.Fatalf("unexpected edge: %+v", edge)
		}
		delete(sources, edge.Kind)
	}
}

func TestCreateWithStagedFiles(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "board.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := t.Context()
	stage := func() string {
		t.Helper()
		file, err := store.StageAttachment(ctx, "测试.txt", strings.NewReader("payload"))
		if err != nil {
			t.Fatal(err)
		}
		return file.ID
	}
	id := stage()
	input := domain.Task{Title: "Files"}
	if _, err = store.CreateWithFiles(ctx, input, "create", []string{id, id}); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate attachment: %v", err)
	}
	if tasks, err := store.ListTasks(ctx); err != nil || len(tasks) > 0 {
		t.Fatal(tasks, err)
	}
	task, err := store.CreateWithFiles(ctx, input, "create", []string{id})
	if err != nil {
		t.Fatal(err)
	}
	again, err := store.CreateWithFiles(ctx, input, "create", []string{id})
	if err != nil || again.ID != task.ID {
		t.Fatal(again, err)
	}
	if _, err = store.CreateWithFiles(ctx, input, "another", []string{id}); !errors.Is(err, ErrConflict) {
		t.Fatalf("reused attachment: %v", err)
	}
	if _, err = store.CreateWithFiles(ctx, input, "create", nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("different creation payload: %v", err)
	}
	expired := stage()
	if _, err = store.database.Exec("UPDATE staged_attachments SET expires=1 WHERE id=?", expired); err != nil {
		t.Fatal(err)
	}
	if err = store.ExpireStaged(ctx); err != nil {
		t.Fatal(err)
	}
	if err = store.DiscardStaged(ctx, []string{expired, id}); err != nil {
		t.Fatal(err)
	}
	_, path, err := store.Attachment(ctx, task.ID, id)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "payload" {
		t.Fatal(string(data), err)
	}
	if _, err = os.Stat(filepath.Join(store.attachmentDir, expired)); !os.IsNotExist(err) {
		t.Fatalf("expired upload: %v", err)
	}
}
