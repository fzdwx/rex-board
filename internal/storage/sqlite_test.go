package storage

import (
	"context"
	"path/filepath"
	"testing"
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
	for _, table := range []string{"agent_runtimes", "runtime_sessions", "tasks", "task_runs"} {
		var count int
		if err := store.database.QueryRowContext(context.Background(), "SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("table %q was not created", table)
		}
	}
}
