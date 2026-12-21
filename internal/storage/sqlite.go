package storage

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "github.com/mattn/go-sqlite3"
)

type Store struct {
	database *sql.DB
}

func Open(path string) (*Store, error) {
	if path == "" {
		return nil, fmt.Errorf("database path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create database directory: %w", err)
	}

	database, err := sql.Open("sqlite3", path+"?_foreign_keys=on&_journal_mode=WAL")
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}
	store := &Store{database: database}
	if err := store.Migrate(context.Background()); err != nil {
		_ = database.Close()
		return nil, err
	}
	return store, nil
}

func (store *Store) Close() error {
	return store.database.Close()
}

func (store *Store) Ping(ctx context.Context) error {
	return store.database.PingContext(ctx)
}

func (store *Store) Migrate(ctx context.Context) error {
	_, err := store.database.ExecContext(ctx, schema)
	if err != nil {
		return fmt.Errorf("migrate sqlite database: %w", err)
	}
	return nil
}

const schema = `
CREATE TABLE IF NOT EXISTS agent_runtimes (
    id TEXT PRIMARY KEY,
    provider TEXT NOT NULL CHECK (provider IN ('codex', 'agy')),
    name TEXT NOT NULL,
    executable TEXT NOT NULL,
    version TEXT NOT NULL DEFAULT '',
    workspace TEXT NOT NULL DEFAULT '',
    host TEXT NOT NULL,
    capabilities_json TEXT NOT NULL DEFAULT '{}',
    status TEXT NOT NULL CHECK (status IN ('available', 'offline')),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS runtime_sessions (
    id TEXT PRIMARY KEY,
    runtime_id TEXT NOT NULL REFERENCES agent_runtimes(id) ON DELETE RESTRICT,
    provider_session_id TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    workspace TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL CHECK (status IN ('running', 'idle', 'ended', 'error')),
    metadata_json TEXT NOT NULL DEFAULT '{}',
    started_at TEXT NOT NULL,
    last_seen_at TEXT NOT NULL,
    ended_at TEXT,
    UNIQUE (runtime_id, provider_session_id)
);

CREATE INDEX IF NOT EXISTS runtime_sessions_runtime_id_idx
    ON runtime_sessions(runtime_id);
CREATE INDEX IF NOT EXISTS runtime_sessions_status_idx
    ON runtime_sessions(status);

CREATE TABLE IF NOT EXISTS tasks (
    id TEXT PRIMARY KEY,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS task_runs (
    id TEXT PRIMARY KEY,
    task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    runtime_id TEXT REFERENCES agent_runtimes(id) ON DELETE RESTRICT,
    session_id TEXT REFERENCES runtime_sessions(id) ON DELETE RESTRICT,
    status TEXT NOT NULL CHECK (status IN ('queued', 'running', 'success', 'failed', 'canceled')),
    prompt TEXT NOT NULL,
    result_text TEXT NOT NULL DEFAULT '',
    error_text TEXT NOT NULL DEFAULT '',
    started_at TEXT,
    finished_at TEXT,
    created_at TEXT NOT NULL,
    CHECK (session_id IS NULL OR runtime_id IS NOT NULL)
);

CREATE INDEX IF NOT EXISTS task_runs_task_id_idx ON task_runs(task_id, created_at DESC);
CREATE INDEX IF NOT EXISTS task_runs_session_id_idx ON task_runs(session_id, created_at DESC);
`
