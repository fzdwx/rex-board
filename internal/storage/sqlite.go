package storage

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/fzdwx/rex-board/internal/domain"
	_ "github.com/mattn/go-sqlite3"
)

type Store struct {
	database *sql.DB
}

var ErrNotFound = sql.ErrNoRows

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

func (store *Store) RegisterRuntime(ctx context.Context, runtime domain.AgentRuntime) (domain.AgentRuntime, error) {
	now := time.Now().UTC()
	if runtime.ID == "" {
		runtime.ID = newID("runtime")
	}
	if runtime.CreatedAt.IsZero() {
		runtime.CreatedAt = now
	}
	runtime.UpdatedAt = now
	if runtime.Status == "" {
		runtime.Status = domain.RuntimeStatusAvailable
	}
	capabilities, err := json.Marshal(runtime.Capabilities)
	if err != nil {
		return domain.AgentRuntime{}, fmt.Errorf("encode runtime capabilities: %w", err)
	}
	_, err = store.database.ExecContext(ctx, `
		INSERT INTO agent_runtimes (id, provider, name, executable, version, workspace, host, capabilities_json, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET provider=excluded.provider, name=excluded.name, executable=excluded.executable,
		version=excluded.version, workspace=excluded.workspace, host=excluded.host, capabilities_json=excluded.capabilities_json,
		status=excluded.status, updated_at=excluded.updated_at`,
		runtime.ID, runtime.Provider, runtime.Name, runtime.Executable, runtime.Version, runtime.Workspace,
		runtime.Host, string(capabilities), runtime.Status, runtime.CreatedAt.Format(time.RFC3339Nano), runtime.UpdatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return domain.AgentRuntime{}, fmt.Errorf("save runtime: %w", err)
	}
	return runtime, nil
}

func (store *Store) GetRuntime(ctx context.Context, id string) (domain.AgentRuntime, error) {
	var runtime domain.AgentRuntime
	var capabilities string
	var createdAt, updatedAt string
	err := store.database.QueryRowContext(ctx, `SELECT id, provider, name, executable, version, workspace, host, capabilities_json, status, created_at, updated_at FROM agent_runtimes WHERE id = ?`, id).
		Scan(&runtime.ID, &runtime.Provider, &runtime.Name, &runtime.Executable, &runtime.Version, &runtime.Workspace, &runtime.Host, &capabilities, &runtime.Status, &createdAt, &updatedAt)
	if err != nil {
		return domain.AgentRuntime{}, err
	}
	if err := json.Unmarshal([]byte(capabilities), &runtime.Capabilities); err != nil {
		return domain.AgentRuntime{}, fmt.Errorf("decode runtime capabilities: %w", err)
	}
	runtime.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return domain.AgentRuntime{}, err
	}
	runtime.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt)
	return runtime, err
}

func (store *Store) UpsertSession(ctx context.Context, session domain.RuntimeSession) (domain.RuntimeSession, error) {
	now := time.Now().UTC()
	if session.ID == "" {
		session.ID = newID("session")
	}
	if session.StartedAt.IsZero() {
		session.StartedAt = now
	}
	if session.LastSeenAt.IsZero() {
		session.LastSeenAt = now
	}
	if session.Status == "" {
		session.Status = domain.SessionStatusRunning
	}
	metadata, err := json.Marshal(session.Metadata)
	if err != nil {
		return domain.RuntimeSession{}, fmt.Errorf("encode session metadata: %w", err)
	}
	_, err = store.database.ExecContext(ctx, `
		INSERT INTO runtime_sessions (id, runtime_id, provider_session_id, title, workspace, status, metadata_json, started_at, last_seen_at, ended_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(runtime_id, provider_session_id) DO UPDATE SET title=excluded.title, workspace=excluded.workspace,
		status=excluded.status, metadata_json=excluded.metadata_json, last_seen_at=excluded.last_seen_at, ended_at=excluded.ended_at`,
		session.ID, session.RuntimeID, session.ProviderSessionID, session.Title, session.Workspace, session.Status,
		string(metadata), session.StartedAt.Format(time.RFC3339Nano), session.LastSeenAt.Format(time.RFC3339Nano), nullableTime(session.EndedAt))
	if err != nil {
		return domain.RuntimeSession{}, fmt.Errorf("save runtime session: %w", err)
	}
	if session.ID == "" {
		return session, nil
	}
	var savedID string
	if err := store.database.QueryRowContext(ctx, `SELECT id FROM runtime_sessions WHERE runtime_id = ? AND provider_session_id = ?`, session.RuntimeID, session.ProviderSessionID).Scan(&savedID); err == nil {
		session.ID = savedID
	}
	return session, nil
}

func (store *Store) GetSession(ctx context.Context, id string) (domain.RuntimeSession, error) {
	var session domain.RuntimeSession
	var metadata, startedAt, lastSeenAt string
	var endedAt sql.NullString
	err := store.database.QueryRowContext(ctx, `SELECT id, runtime_id, provider_session_id, title, workspace, status, metadata_json, started_at, last_seen_at, ended_at FROM runtime_sessions WHERE id = ?`, id).
		Scan(&session.ID, &session.RuntimeID, &session.ProviderSessionID, &session.Title, &session.Workspace, &session.Status, &metadata, &startedAt, &lastSeenAt, &endedAt)
	if err != nil {
		return domain.RuntimeSession{}, err
	}
	if err := json.Unmarshal([]byte(metadata), &session.Metadata); err != nil {
		return domain.RuntimeSession{}, err
	}
	session.StartedAt, err = time.Parse(time.RFC3339Nano, startedAt)
	if err != nil {
		return domain.RuntimeSession{}, err
	}
	session.LastSeenAt, err = time.Parse(time.RFC3339Nano, lastSeenAt)
	if err != nil {
		return domain.RuntimeSession{}, err
	}
	if endedAt.Valid {
		parsed, parseErr := time.Parse(time.RFC3339Nano, endedAt.String)
		if parseErr != nil {
			return domain.RuntimeSession{}, parseErr
		}
		session.EndedAt = &parsed
	}
	return session, nil
}

func (store *Store) CreateTask(ctx context.Context, task domain.Task) (domain.Task, error) {
	now := time.Now().UTC()
	if task.ID == "" {
		task.ID = newID("task")
	}
	if task.CreatedAt.IsZero() {
		task.CreatedAt = now
	}
	task.UpdatedAt = now
	_, err := store.database.ExecContext(ctx, `INSERT INTO tasks (id, title, description, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, task.ID, task.Title, task.Description, task.CreatedAt.Format(time.RFC3339Nano), task.UpdatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return domain.Task{}, fmt.Errorf("save task: %w", err)
	}
	return task, nil
}

func (store *Store) CreateRun(ctx context.Context, run domain.TaskRun) (domain.TaskRun, error) {
	if run.ID == "" {
		run.ID = newID("run")
	}
	if run.Status == "" {
		run.Status = domain.RunStatusQueued
	}
	if run.CreatedAt.IsZero() {
		run.CreatedAt = time.Now().UTC()
	}
	_, err := store.database.ExecContext(ctx, `INSERT INTO task_runs (id, task_id, runtime_id, session_id, status, prompt, result_text, error_text, started_at, finished_at, created_at) VALUES (?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?)`, run.ID, run.TaskID, run.RuntimeID, run.SessionID, run.Status, run.Prompt, run.ResultText, run.ErrorText, nullableTime(run.StartedAt), nullableTime(run.FinishedAt), run.CreatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return domain.TaskRun{}, fmt.Errorf("save task run: %w", err)
	}
	return run, nil
}

func (store *Store) StartRun(ctx context.Context, id string, startedAt time.Time) error {
	_, err := store.database.ExecContext(ctx, `UPDATE task_runs SET status = ?, started_at = ? WHERE id = ?`, domain.RunStatusRunning, startedAt.Format(time.RFC3339Nano), id)
	return err
}

func (store *Store) AssignRunSession(ctx context.Context, runID, sessionID string) error {
	_, err := store.database.ExecContext(ctx, `UPDATE task_runs SET session_id = ? WHERE id = ?`, sessionID, runID)
	return err
}

func (store *Store) FinishRun(ctx context.Context, id string, status domain.RunStatus, resultText, errorText string, finishedAt time.Time) error {
	_, err := store.database.ExecContext(ctx, `UPDATE task_runs SET status = ?, result_text = ?, error_text = ?, finished_at = ? WHERE id = ?`, status, resultText, errorText, finishedAt.Format(time.RFC3339Nano), id)
	return err
}

func (store *Store) ListTaskRuns(ctx context.Context, taskID string) ([]domain.TaskRun, error) {
	rows, err := store.database.QueryContext(ctx, `SELECT id, task_id, COALESCE(runtime_id, ''), COALESCE(session_id, ''), status, prompt, result_text, error_text, started_at, finished_at, created_at FROM task_runs WHERE task_id = ? ORDER BY created_at DESC`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var runs []domain.TaskRun
	for rows.Next() {
		var run domain.TaskRun
		var startedAt, finishedAt sql.NullString
		var createdAt string
		if err := rows.Scan(&run.ID, &run.TaskID, &run.RuntimeID, &run.SessionID, &run.Status, &run.Prompt, &run.ResultText, &run.ErrorText, &startedAt, &finishedAt, &createdAt); err != nil {
			return nil, err
		}
		if startedAt.Valid {
			parsed, parseErr := time.Parse(time.RFC3339Nano, startedAt.String)
			if parseErr != nil {
				return nil, parseErr
			}
			run.StartedAt = &parsed
		}
		if finishedAt.Valid {
			parsed, parseErr := time.Parse(time.RFC3339Nano, finishedAt.String)
			if parseErr != nil {
				return nil, parseErr
			}
			run.FinishedAt = &parsed
		}
		var parseErr error
		run.CreatedAt, parseErr = time.Parse(time.RFC3339Nano, createdAt)
		if parseErr != nil {
			return nil, parseErr
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

func (store *Store) GetRun(ctx context.Context, id string) (domain.TaskRun, error) {
	var run domain.TaskRun
	var startedAt, finishedAt sql.NullString
	var createdAt string
	err := store.database.QueryRowContext(ctx, `SELECT id, task_id, COALESCE(runtime_id, ''), COALESCE(session_id, ''), status, prompt, result_text, error_text, started_at, finished_at, created_at FROM task_runs WHERE id = ?`, id).
		Scan(&run.ID, &run.TaskID, &run.RuntimeID, &run.SessionID, &run.Status, &run.Prompt, &run.ResultText, &run.ErrorText, &startedAt, &finishedAt, &createdAt)
	if err != nil {
		return domain.TaskRun{}, err
	}
	if startedAt.Valid {
		parsed, parseErr := time.Parse(time.RFC3339Nano, startedAt.String)
		if parseErr != nil {
			return domain.TaskRun{}, parseErr
		}
		run.StartedAt = &parsed
	}
	if finishedAt.Valid {
		parsed, parseErr := time.Parse(time.RFC3339Nano, finishedAt.String)
		if parseErr != nil {
			return domain.TaskRun{}, parseErr
		}
		run.FinishedAt = &parsed
	}
	run.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	return run, err
}

func nullableTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return value.Format(time.RFC3339Nano)
}

func newID(prefix string) string {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		panic(err)
	}
	return prefix + "_" + hex.EncodeToString(bytes)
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
