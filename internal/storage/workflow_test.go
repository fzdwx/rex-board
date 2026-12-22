package storage

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/fzdwx/rex-board/internal/domain"
)

func TestWorkflow(t *testing.T) {
	ctx := t.Context()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, action := range []string{"add", "remove", "column", "move"} {
		if _, err = s.ChangeBoard(ctx, "default", domain.Action{Action: action, Value: "QA", Revision: 1}); !errors.Is(err, ErrInput) {
			t.Fatal(action, err)
		}
	}
	for _, id := range []string{"root", "parent", "a", "b", "pre", "next"} {
		if _, err = s.CreateTask(ctx, domain.Task{ID: id, Title: id, Fields: domain.Fields{ColumnID: "backlog"}}); err != nil {
			t.Fatal(err)
		}
	}
	read := func(id string) domain.Task {
		t.Helper()
		task, err := readTask(s.database.QueryRow(taskQuery+" WHERE t.id=?", id))
		if err != nil {
			t.Fatal(err)
		}
		return task
	}
	act := func(id string, a domain.Action, want error) {
		t.Helper()
		a.Revision = read(id).Revision
		if _, err := s.ChangeTask(ctx, id, a); !errors.Is(err, want) {
			t.Fatalf("%s %v: %v", id, a, err)
		}
	}
	move := func(id, state string) { t.Helper(); act(id, domain.Action{Action: "move", ID: state}, nil) }
	check := func(id, state, reason string) {
		t.Helper()
		got := read(id)
		if got.ColumnID != state || got.StatusReason != reason {
			t.Fatalf("%s: got %s %s, want %s %s", id, got.ColumnID, got.StatusReason, state, reason)
		}
	}
	for _, pair := range [][2]string{{"root", "parent"}, {"parent", "a"}, {"parent", "b"}} {
		act(pair[0], domain.Action{Action: "relate", ID: pair[1], Kind: "parent"}, nil)
	}
	act("parent", domain.Action{Action: "move", ID: "done"}, ErrConflict)
	act("a", domain.Action{Action: "relate", Kind: "parent", ID: "root"}, ErrConflict)
	act("pre", domain.Action{Action: "relate", Kind: "blocks", ID: "root"}, nil)
	act("a", domain.Action{Action: "relate", Kind: "blocks", ID: "pre"}, ErrConflict)
	act("parent", domain.Action{Action: "relate", Kind: "blocks", ID: "next", RequireDone: true}, nil)
	move("a", "todo")
	check("root", "todo", "")
	move("pre", "cancelled")
	check("a", "blocked", "dependency_cancelled")
	check("b", "backlog", "")
	move("b", "blocked")
	move("pre", "todo")
	check("a", "todo", "")
	check("b", "blocked", "")
	move("a", "in_progress")
	check("root", "in_progress", "")
	move("a", "in_review")
	check("root", "blocked", "")
	move("b", "done")
	check("root", "in_review", "")
	move("next", "todo")
	launch := func(id string) (domain.TaskRun, error) { return s.CreateRun(ctx, domain.TaskRun{TaskID: id}) }
	if _, err = launch("next"); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if _, err = launch("a"); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	move("pre", "in_review")
	r, err := launch("a")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.FinishRun(ctx, r.ID, domain.RunStatusFailed, "", "error", time.Now()); err != nil {
		t.Fatal(err)
	}
	check("a", "blocked", "run_failed")
	move("a", "done")
	check("root", "done", "")
	r, err = launch("next")
	if err != nil {
		t.Fatal(err)
	}
	move("next", "cancelled")
	if err = s.FinishRun(ctx, r.ID, domain.RunStatusSuccess, "ok", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	check("next", "cancelled", "")
	if finished, err := s.GetRun(ctx, r.ID); err != nil || finished.Status != domain.RunStatusCanceled {
		t.Fatal(finished, err)
	}
	move("a", "todo")
	move("root", "cancelled")
	check("a", "cancelled", "")
	check("b", "done", "")
	move("parent", "todo")
	check("parent", "done", "")
	move("b", "cancelled")
	check("parent", "blocked", "all_cancelled")
	check("root", "cancelled", "")
	if err = s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	check("parent", "blocked", "all_cancelled")
}
