package storage

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/fzdwx/rex-board/internal/domain"
)

var ErrConflict = errors.New("state has changed")
var ErrInput = errors.New("invalid tracking input")

// Attach a live CLI conversation without resetting its execution state or metadata.
func (store *Store) FindOrCreateSession(ctx context.Context, runtime domain.AgentRuntime, thread, workspace string) (domain.RuntimeSession, error) {
	if runtime.Workspace != "" {
		workspace = runtime.Workspace
	}
	if workspace != "" && !filepath.IsAbs(workspace) {
		return domain.RuntimeSession{}, ErrInput
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var id string
	err := store.database.QueryRowContext(ctx, `INSERT INTO runtime_sessions
        (id,runtime_id,provider_session_id,workspace,status,started_at,last_seen_at)
        VALUES(?,?,?,?,'idle',?,?)
        ON CONFLICT(runtime_id,provider_session_id) DO UPDATE SET last_seen_at=excluded.last_seen_at
        RETURNING id`, newID("session"), runtime.ID, thread, workspace, now, now).Scan(&id)
	if err != nil {
		return domain.RuntimeSession{}, err
	}
	return store.GetSession(ctx, id)
}

func (store *Store) LinkActiveRun(ctx context.Context, runID string, session domain.RuntimeSession) error {
	result, err := store.database.ExecContext(ctx, `UPDATE task_runs SET session_id=?
        WHERE id=? AND runtime_id=? AND status='running' AND (session_id IS NULL OR session_id=?)`,
		session.ID, runID, session.RuntimeID, session.ID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrConflict
	}
	return nil
}

// Resolve against the stored session to prevent mismatched runtime overrides.
func effectivePolicy(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, sessionID string) (domain.Policy, error) {
	var policy domain.Policy
	err := db.QueryRowContext(ctx, `
		SELECT COALESCE(s.scope,r.scope,p.scope,'global'),
		       COALESCE(s.id,r.id,p.id,''),
		       COALESCE(s.mode,r.mode,p.mode,g.mode,'auto')
		FROM runtime_sessions rs JOIN agent_runtimes ar ON ar.id=rs.runtime_id
		LEFT JOIN tracking_policies s ON s.scope='session' AND s.id=rs.id
		LEFT JOIN tracking_policies r ON r.scope='runtime' AND r.id=ar.id
		LEFT JOIN tracking_policies p ON p.scope='provider' AND p.id=ar.provider
		LEFT JOIN tracking_policies g ON g.scope='global' AND g.id=''
		WHERE rs.id=?`, sessionID).Scan(&policy.Scope, &policy.ID, &policy.Mode)
	return policy, err
}

func (store *Store) Policy(ctx context.Context, sessionID string) (domain.Policy, error) {
	return effectivePolicy(ctx, store.database, sessionID)
}

func (store *Store) Policies(ctx context.Context) ([]domain.Policy, error) {
	rows, err := store.database.QueryContext(ctx, `
		SELECT 'global','',COALESCE((SELECT mode FROM tracking_policies WHERE scope='global'),'auto')
		UNION ALL SELECT scope,id,mode FROM tracking_policies WHERE scope!='global'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var policies []domain.Policy
	for rows.Next() {
		var p domain.Policy
		if err := rows.Scan(&p.Scope, &p.ID, &p.Mode); err != nil {
			return nil, err
		}
		policies = append(policies, p)
	}
	return policies, rows.Err()
}

func (store *Store) SetPolicy(ctx context.Context, p domain.Policy) error {
	switch p.Scope {
	case "global":
		if p.ID != "" {
			return ErrInput
		}
	case "provider":
		if p.ID != "codex" && p.ID != "agy" {
			return ErrInput
		}
	case "runtime":
		if _, err := store.GetRuntime(ctx, p.ID); err != nil {
			return err
		}
	case "session":
		if _, err := store.GetSession(ctx, p.ID); err != nil {
			return err
		}
	default:
		return ErrInput
	}
	switch p.Mode {
	case "inherit":
		_, err := store.database.ExecContext(ctx, "DELETE FROM tracking_policies WHERE scope=? AND id=?", p.Scope, p.ID)
		return err
	case domain.Manual, domain.Confirm, domain.Automatic:
		_, err := store.database.ExecContext(ctx, `INSERT INTO tracking_policies(scope,id,mode) VALUES(?,?,?)
			ON CONFLICT(scope,id) DO UPDATE SET mode=excluded.mode`, p.Scope, p.ID, p.Mode)
		return err
	default:
		return ErrInput
	}
}

const proposalFields = "id,session_id,request_id,title,description,state,COALESCE(task_id,'')"

func scanProposal(row interface{ Scan(...any) error }) (domain.Proposal, error) {
	var p domain.Proposal
	err := row.Scan(&p.ID, &p.SessionID, &p.RequestID, &p.Title, &p.Description, &p.State, &p.TaskID)
	return p, err
}

func (store *Store) Drafts(ctx context.Context) ([]domain.Proposal, error) {
	rows, err := store.database.QueryContext(ctx, "SELECT "+proposalFields+" FROM proposals WHERE state='draft' ORDER BY rowid")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	drafts := []domain.Proposal{}
	for rows.Next() {
		p, err := scanProposal(rows)
		if err != nil {
			return nil, err
		}
		drafts = append(drafts, p)
	}
	return drafts, rows.Err()
}

// BEGIN IMMEDIATE serializes retries with approval and changes of policy.
func (store *Store) Intake(ctx context.Context, input domain.Intake) (domain.Proposal, error) {
	input.Title = strings.TrimSpace(input.Title)
	if input.Title == "" || strings.TrimSpace(input.RequestID) == "" || input.SessionID == "" {
		return domain.Proposal{}, ErrInput
	}
	tx, err := store.database.BeginTx(ctx, nil)
	if err != nil {
		return domain.Proposal{}, err
	}
	defer tx.Rollback()
	p, err := scanProposal(tx.QueryRowContext(ctx, "SELECT "+proposalFields+" FROM proposals WHERE session_id=? AND request_id=?", input.SessionID, input.RequestID))
	if err == nil {
		if p.Title != input.Title || p.Description != input.Description {
			return p, ErrConflict
		}
		return p, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return p, err
	}
	policy, err := effectivePolicy(ctx, tx, input.SessionID)
	if err != nil {
		return p, err
	}
	if policy.Mode == domain.Manual && !input.Explicit {
		return domain.Proposal{State: "skipped"}, nil
	}
	p = domain.Proposal{ID: newID("proposal"), Intake: input, State: "draft"}
	_, err = tx.ExecContext(ctx, `INSERT INTO proposals(id,session_id,request_id,title,description,state)
		VALUES(?,?,?,?,?,'draft')`, p.ID, p.SessionID, p.RequestID, p.Title, p.Description)
	if err != nil {
		return p, err
	}
	if input.Explicit || policy.Mode == domain.Automatic {
		return resolveDraft(ctx, tx, p, "created")
	}
	return p, tx.Commit()
}

func (store *Store) Decide(ctx context.Context, id, decision string) (domain.Proposal, error) {
	if decision != "created" && decision != "discarded" {
		return domain.Proposal{}, ErrInput
	}
	tx, err := store.database.BeginTx(ctx, nil)
	if err != nil {
		return domain.Proposal{}, err
	}
	defer tx.Rollback()
	p, err := scanProposal(tx.QueryRowContext(ctx, "SELECT "+proposalFields+" FROM proposals WHERE id=?", id))
	if err != nil {
		return p, err
	}
	if p.State == decision {
		return p, nil
	}
	if p.State != "draft" {
		return p, ErrConflict
	}
	return resolveDraft(ctx, tx, p, decision)
}

func resolveDraft(ctx context.Context, tx *sql.Tx, p domain.Proposal, decision string) (domain.Proposal, error) {
	if decision == "created" {
		task, err := insertTask(ctx, tx, domain.Task{Title: p.Title, Description: p.Description})
		if err != nil {
			return p, err
		}
		p.TaskID = task.ID
		if err = addUpdate(ctx, tx, task.ID, domain.Update{SessionID: p.SessionID, State: "todo"}); err != nil {
			return p, err
		}
	}
	p.State = decision
	_, err := tx.ExecContext(ctx, "UPDATE proposals SET state=?,task_id=NULLIF(?,'') WHERE id=?", p.State, p.TaskID, p.ID)
	if err != nil {
		return p, err
	}
	return p, tx.Commit()
}

func addUpdate(ctx context.Context, tx *sql.Tx, id string, u domain.Update) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := tx.ExecContext(ctx, `INSERT INTO task_updates(task_id,session_id,state,message,created_at)
		VALUES(?,NULLIF(?,''),?,?,?)`, id, u.SessionID, u.State, u.Message, now)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE tasks SET updated_at=? WHERE id=?", now, id)
	return err
}

func (store *Store) UpdateTask(ctx context.Context, id string, u domain.Update) error {
	tx, err := store.database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var last domain.Update
	err = tx.QueryRowContext(ctx, `SELECT state,message,COALESCE(session_id,'') FROM task_updates
		WHERE task_id=? ORDER BY id DESC LIMIT 1`, id).Scan(&last.State, &last.Message, &last.SessionID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if last.State != "" && last.State == u.State && last.Message == u.Message && last.SessionID == u.SessionID {
		return nil
	}
	switch u.State {
	case "in_progress", "review":
		if u.SessionID == "" || (u.State == "review" && strings.TrimSpace(u.Message) == "") {
			return ErrInput
		}
		var linked bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM task_updates WHERE task_id=? AND session_id=?
			UNION ALL SELECT 1 FROM task_runs WHERE task_id=? AND session_id=?)`, id, u.SessionID, id, u.SessionID).Scan(&linked)
		if err != nil {
			return err
		}
		if !linked || last.State == "done" {
			return ErrConflict
		}
	case "done":
		if last.State != "review" || u.SessionID != "" {
			return ErrConflict
		}
	default:
		return ErrInput
	}
	if err = addUpdate(ctx, tx, id, u); err != nil {
		return err
	}
	return tx.Commit()
}

func (store *Store) Updates(ctx context.Context) (map[string][]domain.Update, error) {
	rows, err := store.database.QueryContext(ctx, "SELECT task_id,state,message,COALESCE(session_id,''),created_at FROM task_updates ORDER BY id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	updates := make(map[string][]domain.Update)
	for rows.Next() {
		var id string
		var u domain.Update
		if err := rows.Scan(&id, &u.State, &u.Message, &u.SessionID, &u.CreatedAt); err != nil {
			return nil, err
		}
		updates[id] = append(updates[id], u)
	}
	return updates, rows.Err()
}
