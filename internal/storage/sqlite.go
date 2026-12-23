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

type Reader struct {
	query interface {
		QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	}
}

// Snapshot pins all components of a board response to the same SQLite revision.
func (s *Store) Snapshot(ctx context.Context) (Reader, func(), error) {
	tx, err := s.database.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Reader{}, nil, err
	}
	return Reader{query: tx}, func() { tx.Rollback() }, nil
}

type Store struct {
	Reader
	database      *sql.DB
	attachmentDir string
}

var ErrNotFound = sql.ErrNoRows

func Open(path string) (*Store, error) {
	if path == "" {
		return nil, fmt.Errorf("database path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create database directory: %w", err)
	}

	database, err := sql.Open("sqlite3", path+"?_foreign_keys=on&_journal_mode=WAL&_txlock=immediate")
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}
	store := &Store{Reader: Reader{query: database}, database: database, attachmentDir: path + ".attachments"}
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
	tx, err := store.database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("migrate sqlite database: %w", err)
	}
	if err := migrateRuntimeProviders(ctx, tx); err != nil {
		return fmt.Errorf("migrate runtime providers: %w", err)
	}
	for _, table := range []string{"tasks", "proposals"} {
		var present bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pragma_table_info(?) WHERE name='project')`, table).Scan(&present); err != nil {
			return err
		}
		if !present {
			if _, err = tx.ExecContext(ctx, "ALTER TABLE "+table+" ADD COLUMN project TEXT NOT NULL DEFAULT ''"); err != nil {
				return fmt.Errorf("add project to %s: %w", table, err)
			}
		}
	}
	if err = migrateWorkflow(ctx, tx); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, boardSchema); err != nil {
		return fmt.Errorf("migrate board: %w", err)
	}
	var hasAssignee bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pragma_table_info('task_fields') WHERE name='assignee')`).Scan(&hasAssignee); err != nil {
		return err
	}
	if hasAssignee {
		if _, err = tx.ExecContext(ctx, "ALTER TABLE task_fields DROP COLUMN assignee"); err != nil {
			return fmt.Errorf("remove task assignee: %w", err)
		}
	}
	if err = migratePlacements(ctx, tx); err != nil {
		return err
	}
	if err = reconcile(ctx, tx, false); err != nil {
		return err
	}
	return tx.Commit()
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

func (store Reader) ListRuntimes(ctx context.Context) ([]domain.AgentRuntime, error) {
	rows, err := store.query.QueryContext(ctx, `SELECT id, provider, name, executable, version, workspace, host, capabilities_json, status, created_at, updated_at FROM agent_runtimes ORDER BY name, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var runtimes []domain.AgentRuntime
	for rows.Next() {
		var runtime domain.AgentRuntime
		var capabilities, createdAt, updatedAt string
		if err := rows.Scan(&runtime.ID, &runtime.Provider, &runtime.Name, &runtime.Executable, &runtime.Version, &runtime.Workspace, &runtime.Host, &capabilities, &runtime.Status, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(capabilities), &runtime.Capabilities); err != nil {
			return nil, err
		}
		var err error
		runtime.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
		if err != nil {
			return nil, err
		}
		runtime.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt)
		if err != nil {
			return nil, err
		}
		runtimes = append(runtimes, runtime)
	}
	return runtimes, rows.Err()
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

const sessionQuery = `SELECT id, runtime_id, provider_session_id, title, workspace, status, metadata_json,
 started_at, last_seen_at, ended_at, COALESCE(block_id,'')
 FROM runtime_sessions LEFT JOIN session_blocks ON session_id=id`

func (store *Store) GetSession(ctx context.Context, id string) (domain.RuntimeSession, error) {
	var session domain.RuntimeSession
	var metadata, startedAt, lastSeenAt string
	var endedAt sql.NullString
	err := store.database.QueryRowContext(ctx, sessionQuery+" WHERE id = ?", id).
		Scan(&session.ID, &session.RuntimeID, &session.ProviderSessionID, &session.Title, &session.Workspace, &session.Status, &metadata, &startedAt, &lastSeenAt, &endedAt, &session.BlockID)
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

func (store Reader) ListSessions(ctx context.Context, runtimeID string) ([]domain.RuntimeSession, error) {
	query := sessionQuery
	args := []any{}
	if runtimeID != "" {
		query += ` WHERE runtime_id = ?`
		args = append(args, runtimeID)
	}
	query += ` ORDER BY last_seen_at DESC, id`
	rows, err := store.query.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var sessions []domain.RuntimeSession
	for rows.Next() {
		var session domain.RuntimeSession
		var metadata, startedAt, lastSeenAt string
		var endedAt sql.NullString
		if err := rows.Scan(&session.ID, &session.RuntimeID, &session.ProviderSessionID, &session.Title, &session.Workspace, &session.Status, &metadata, &startedAt, &lastSeenAt, &endedAt, &session.BlockID); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(metadata), &session.Metadata); err != nil {
			return nil, err
		}
		var err error
		session.StartedAt, err = time.Parse(time.RFC3339Nano, startedAt)
		if err != nil {
			return nil, err
		}
		session.LastSeenAt, err = time.Parse(time.RFC3339Nano, lastSeenAt)
		if err != nil {
			return nil, err
		}
		if endedAt.Valid {
			parsed, err := time.Parse(time.RFC3339Nano, endedAt.String)
			if err != nil {
				return nil, err
			}
			session.EndedAt = &parsed
		}
		sessions = append(sessions, session)
	}
	return sessions, rows.Err()
}

func (store *Store) SetProject(ctx context.Context, taskID, project string) (string, error) {
	var saved string
	project = domain.ProjectName(project)
	err := store.database.QueryRowContext(ctx, `UPDATE tasks SET project=?,
		updated_at=CASE WHEN project=? THEN updated_at ELSE ? END WHERE id=? RETURNING project`,
		project, project, time.Now().UTC().Format(time.RFC3339Nano), taskID).Scan(&saved)
	return saved, err
}

func (store *Store) CreateTask(ctx context.Context, task domain.Task) (domain.Task, error) {
	return store.CreateWithFiles(ctx, task, "", nil)
}

func (store *Store) CreateWithFiles(ctx context.Context, task domain.Task, requestID string, ids []string) (domain.Task, error) {
	tx, err := store.database.BeginTx(ctx, nil)
	if err != nil {
		return task, err
	}
	defer tx.Rollback()
	key := "ui:" + requestID
	var signature string
	if requestID != "" {
		signature = fingerprint(task.Title, task.Description, task.Project, task.ColumnID, task.BoardID, ids)
		existing, err := receipt(ctx, tx, key, signature)
		if err != nil {
			return task, err
		}
		if existing != "" {
			return readTask(tx.QueryRowContext(ctx, taskQuery+" WHERE t.id=?", existing))
		}
	}
	files, err := stagedFiles(ctx, tx, ids)
	if err != nil {
		return task, err
	}
	task, err = insertTask(ctx, tx, task)
	if err != nil {
		return task, err
	}
	if err = publishFiles(ctx, tx, task.ID, "", files); err != nil {
		return task, err
	}
	if requestID != "" {
		if err = saveReceipt(ctx, tx, key, task.ID, signature); err != nil {
			return task, err
		}
	}
	return task, tx.Commit()
}

func insertTask(ctx context.Context, db *sql.Tx, task domain.Task) (domain.Task, error) {
	now := time.Now().UTC()
	if task.ID == "" {
		task.ID = newID("task")
	}
	if task.CreatedAt.IsZero() {
		task.CreatedAt = now
	}
	task.UpdatedAt = now
	task.Project = domain.ProjectName(task.Project)
	_, err := db.ExecContext(ctx, `INSERT INTO tasks (id, title, description, project, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`, task.ID, task.Title, task.Description, task.Project,
		task.CreatedAt.Format(time.RFC3339Nano), task.UpdatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return domain.Task{}, fmt.Errorf("save task: %w", err)
	}
	if task.ColumnID != "" && task.ColumnID != "todo" {
		if task.ColumnID != "backlog" {
			return task, ErrInput
		}
		if _, err = db.ExecContext(ctx, "UPDATE task_fields SET column_id=? WHERE task_id=?", task.ColumnID, task.ID); err != nil {
			return task, err
		}
	}
	if task.BoardID != "" && task.BoardID != "default" {
		if _, err = loadBoard(ctx, db, task.BoardID); err != nil {
			return task, err
		}
		if _, err = db.ExecContext(ctx, "UPDATE task_fields SET board_id=? WHERE task_id=?", task.BoardID, task.ID); err != nil {
			return task, err
		}
	}
	return readTask(db.QueryRowContext(ctx, taskQuery+" WHERE t.id=?", task.ID))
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
	tx, err := store.database.BeginTx(ctx, nil)
	if err != nil {
		return run, err
	}
	defer tx.Rollback()
	live := run.Status == domain.RunStatusQueued || run.Status == domain.RunStatusRunning
	if live {
		nodes, err := loadGraph(ctx, tx)
		if err != nil {
			return run, err
		}
		n := nodes[run.TaskID]
		if n == nil {
			return run, ErrNotFound
		}
		waiting, broken := n.gate()
		if len(n.children) > 0 || waiting || broken || n.state == "done" || n.state == "cancelled" || n.state == "backlog" {
			return run, ErrConflict
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO task_runs (id, task_id, runtime_id, session_id, status, prompt, result_text, error_text, started_at, finished_at, created_at) VALUES (?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?)`, run.ID, run.TaskID, run.RuntimeID, run.SessionID, run.Status, run.Prompt, run.ResultText, run.ErrorText, nullableTime(run.StartedAt), nullableTime(run.FinishedAt), run.CreatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return domain.TaskRun{}, fmt.Errorf("save task run: %w", err)
	}
	if live {
		if _, err = tx.ExecContext(ctx, "UPDATE task_fields SET active_run=?,archived=0 WHERE task_id=?", run.ID, run.TaskID); err != nil {
			return run, err
		}
		if err = runTransition(ctx, tx, run.ID, "in_progress", "", false); err != nil {
			return run, err
		}
	} else {
		// Importing a completed execution only establishes the initial placement.
		_, err = tx.ExecContext(ctx, `UPDATE task_fields SET column_id=CASE ? WHEN 'success' THEN 'done' WHEN 'failed' THEN 'blocked' ELSE 'todo' END
   WHERE task_id=? AND revision=1 AND column_id<>'backlog' AND ?=(SELECT id FROM task_runs WHERE task_id=? ORDER BY created_at DESC,rowid DESC LIMIT 1)`, run.Status, run.TaskID, run.ID, run.TaskID)
		if err != nil {
			return run, err
		}
		if err = reconcile(ctx, tx, false); err != nil {
			return run, err
		}
	}
	return run, tx.Commit()
}

func (store *Store) StartRun(ctx context.Context, id string, startedAt time.Time) error {
	var runID string
	err := store.database.QueryRowContext(ctx, `UPDATE task_runs SET status=?,started_at=? WHERE id=? AND status='queued' RETURNING id`, domain.RunStatusRunning, startedAt.Format(time.RFC3339Nano), id).Scan(&runID)
	if err == sql.ErrNoRows {
		return ErrConflict
	}
	return err
}

func (store *Store) AssignRunSession(ctx context.Context, runID, sessionID string) error {
	_, err := store.database.ExecContext(ctx, `UPDATE task_runs SET session_id = ? WHERE id = ?`, sessionID, runID)
	return err
}

func (store *Store) FinishRun(ctx context.Context, id string, status domain.RunStatus, resultText, errorText string, finishedAt time.Time) error {
	tx, err := store.database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE task_runs SET status = ?, result_text = ?, error_text = ?, finished_at = ? WHERE id = ? AND status IN ('queued','running')`, status, resultText, errorText, finishedAt.Format(time.RFC3339Nano), id)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil || changed == 0 {
		return err
	}
	state, reason := "todo", ""
	switch status {
	case domain.RunStatusSuccess:
		state = "in_review"
	case domain.RunStatusFailed:
		state, reason = "blocked", "run_failed"
	case domain.RunStatusCanceled:
	default:
		return ErrInput
	}
	if err = runTransition(ctx, tx, id, state, reason, true); err != nil {
		return err
	}
	return tx.Commit()
}

func (store *Store) RecordRunEvent(ctx context.Context, event domain.TaskRunEvent) (domain.TaskRunEvent, error) {
	if event.CreatedAt.IsZero() {
		event.CreatedAt = time.Now().UTC()
	}
	result, err := store.database.ExecContext(ctx, `
		INSERT INTO task_run_events (run_id, sequence, type, raw_json, text, provider_session_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(run_id, sequence) DO UPDATE SET type=excluded.type, raw_json=excluded.raw_json,
		text=excluded.text, provider_session_id=excluded.provider_session_id`,
		event.RunID, event.Sequence, event.Type, event.RawJSON, event.Text, event.ProviderSessionID, event.CreatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return domain.TaskRunEvent{}, fmt.Errorf("save task run event: %w", err)
	}
	if event.ID == 0 {
		if id, idErr := result.LastInsertId(); idErr == nil {
			event.ID = id
		}
	}
	if event.ID == 0 {
		_ = store.database.QueryRowContext(ctx, `SELECT id FROM task_run_events WHERE run_id = ? AND sequence = ?`, event.RunID, event.Sequence).Scan(&event.ID)
	}
	return event, nil
}

func (store *Store) ListRunEvents(ctx context.Context, runID string) ([]domain.TaskRunEvent, error) {
	rows, err := store.database.QueryContext(ctx, `SELECT id, run_id, sequence, type, raw_json, text, provider_session_id, created_at FROM task_run_events WHERE run_id = ? ORDER BY sequence`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []domain.TaskRunEvent
	for rows.Next() {
		var event domain.TaskRunEvent
		var createdAt string
		if err := rows.Scan(&event.ID, &event.RunID, &event.Sequence, &event.Type, &event.RawJSON, &event.Text, &event.ProviderSessionID, &createdAt); err != nil {
			return nil, err
		}
		var err error
		event.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func (store Reader) ListTaskRuns(ctx context.Context, taskID string) ([]domain.TaskRun, error) {
	return store.runs(ctx, " WHERE task_id=?", taskID)
}
func (store Reader) AllRuns(ctx context.Context) ([]domain.TaskRun, error) {
	return store.runs(ctx, "")
}
func (store Reader) runs(ctx context.Context, where string, args ...any) ([]domain.TaskRun, error) {
	rows, err := store.query.QueryContext(ctx, `SELECT id, task_id, COALESCE(runtime_id, ''), COALESCE(session_id, ''), status, prompt, result_text, error_text, started_at, finished_at, created_at FROM task_runs`+where+" ORDER BY created_at DESC,rowid DESC", args...)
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

// Replace only the checked column. Sessions and runs have RESTRICT references
// to agent_runtimes, so dropping and recreating that table would break upgrades.
func migrateRuntimeProviders(ctx context.Context, tx *sql.Tx) error {
	var current bool
	if err := tx.QueryRowContext(ctx, `SELECT instr(sql,'''opencode''')>0 FROM sqlite_master WHERE name='agent_runtimes'`).Scan(&current); err != nil {
		return err
	}
	if current {
		return nil
	}
	_, err := tx.ExecContext(ctx, `
		ALTER TABLE agent_runtimes RENAME COLUMN provider TO previous_provider;
		ALTER TABLE agent_runtimes ADD COLUMN `+providerColumn+`;
		UPDATE agent_runtimes SET provider=previous_provider;
		ALTER TABLE agent_runtimes DROP COLUMN previous_provider;`)
	return err
}

const providerColumn = `provider TEXT NOT NULL DEFAULT 'codex' CHECK (provider IN ('codex', 'agy', 'pi', 'opencode'))`

const schema = `
CREATE TABLE IF NOT EXISTS agent_runtimes (
    id TEXT PRIMARY KEY,
    ` + providerColumn + `,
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

CREATE TABLE IF NOT EXISTS task_run_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    run_id TEXT NOT NULL REFERENCES task_runs(id) ON DELETE CASCADE,
    sequence INTEGER NOT NULL,
    type TEXT NOT NULL,
    raw_json TEXT NOT NULL DEFAULT '',
    text TEXT NOT NULL DEFAULT '',
    provider_session_id TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    UNIQUE (run_id, sequence)
);

CREATE INDEX IF NOT EXISTS task_run_events_run_id_idx ON task_run_events(run_id, sequence);

CREATE TABLE IF NOT EXISTS proposals (
    id TEXT PRIMARY KEY,
    session_id TEXT NOT NULL REFERENCES runtime_sessions(id),
    request_id TEXT NOT NULL,
    title TEXT NOT NULL,
    description TEXT NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('draft','created','discarded')),
    task_id TEXT REFERENCES tasks(id),
    UNIQUE (session_id,request_id)
);

` + updateSchema

const updateSchema = `CREATE TABLE IF NOT EXISTS task_updates (
    id INTEGER PRIMARY KEY,
    task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    session_id TEXT REFERENCES runtime_sessions(id),
    state TEXT NOT NULL CHECK (state IN ('todo','in_progress','in_review','blocked','done','backlog','cancelled')),
    message TEXT NOT NULL,
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS task_updates_task_idx ON task_updates(task_id,id);
`
