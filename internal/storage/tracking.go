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

const proposalFields = "id,session_id,request_id,title,description,project,state,COALESCE(task_id,'')"

func scanProposal(row interface{ Scan(...any) error }) (domain.Proposal, error) {
	var p domain.Proposal
	err := row.Scan(&p.ID, &p.SessionID, &p.RequestID, &p.Title, &p.Description, &p.Project, &p.State, &p.TaskID)
	p.Draft = p.State == "draft"
	return p, err
}

func (store Reader) Drafts(ctx context.Context) ([]domain.Proposal, error) {
	rows, err := store.query.QueryContext(ctx, "SELECT "+proposalFields+" FROM proposals WHERE state='draft' ORDER BY rowid")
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

func checkSession(ctx context.Context, tx *sql.Tx, id string) error {
	var sessionID string
	return tx.QueryRowContext(ctx, "SELECT id FROM runtime_sessions WHERE id=?", id).Scan(&sessionID)
}

// BEGIN IMMEDIATE serializes submissions and decisions for the same request key.
func (store *Store) Intake(ctx context.Context, input domain.Intake) (domain.Proposal, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Project = domain.ProjectName(input.Project)
	if (input.Draft && len(input.StagedFiles) > 0) || input.Title == "" || strings.TrimSpace(input.RequestID) == "" || input.SessionID == "" {
		return domain.Proposal{}, ErrInput
	}
	tx, err := store.database.BeginTx(ctx, nil)
	if err != nil {
		return domain.Proposal{}, err
	}
	defer tx.Rollback()
	files, err := stagedFiles(ctx, tx, input.StagedFiles)
	if err != nil {
		return domain.Proposal{}, err
	}
	input.StagedFiles = nil
	p, err := scanProposal(tx.QueryRowContext(ctx, "SELECT "+proposalFields+" FROM proposals WHERE session_id=? AND request_id=?", input.SessionID, input.RequestID))
	if err == nil {
		if p.Title != input.Title || p.Description != input.Description || p.Project != input.Project {
			return p, ErrConflict
		}
		existing, err := receipt(ctx, tx, p.ID, fileFingerprint(files))
		if err == nil && existing == "" && len(files) > 0 {
			return p, ErrConflict
		}
		return p, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return p, err
	}
	if err := checkSession(ctx, tx, input.SessionID); err != nil {
		return p, err
	}
	p = domain.Proposal{ID: newID("proposal"), Intake: input, State: "draft"}
	_, err = tx.ExecContext(ctx, `INSERT INTO proposals(id,session_id,request_id,title,description,project,state)
		VALUES(?,?,?,?,?,?,'draft')`, p.ID, p.SessionID, p.RequestID, p.Title, p.Description, p.Project)
	if err != nil {
		return p, err
	}
	if !input.Draft {
		return resolveDraft(ctx, tx, p, "created", files)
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
	return resolveDraft(ctx, tx, p, decision, nil)
}

func resolveDraft(ctx context.Context, tx *sql.Tx, p domain.Proposal, decision string, files []domain.Attachment) (domain.Proposal, error) {
	if decision == "created" {
		task, err := insertTask(ctx, tx, domain.Task{Title: p.Title, Description: p.Description, Project: p.Project})
		if err != nil {
			return p, err
		}
		p.TaskID = task.ID
		if len(files) > 0 {
			if err = publishFiles(ctx, tx, task.ID, p.SessionID, files); err != nil {
				return p, err
			}
			if err = saveReceipt(ctx, tx, p.ID, task.ID, fileFingerprint(files)); err != nil {
				return p, err
			}
		}
		if err = addUpdate(ctx, tx, task.ID, domain.Update{SessionID: p.SessionID, State: "todo"}); err != nil {
			return p, err
		}
	}
	p.State = decision
	p.Draft = false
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
	if u.State == "review" {
		u.State = "in_review"
	}
	var last domain.Update
	err = tx.QueryRowContext(ctx, `SELECT f.column_id,COALESCE(u.message,''),COALESCE(u.session_id,'')
        FROM tasks t JOIN task_fields f ON f.task_id=t.id LEFT JOIN task_updates u ON u.task_id=t.id
        WHERE t.id=? ORDER BY u.id DESC LIMIT 1`, id).Scan(&last.State, &last.Message, &last.SessionID)
	if err != nil {
		return err
	}
	if last.State != "" && last.State == u.State && last.Message == u.Message && last.SessionID == u.SessionID {
		return nil
	}
	switch u.State {
	case "in_progress", "in_review", "blocked":
		if u.SessionID == "" || (u.State == "in_review" && strings.TrimSpace(u.Message) == "") {
			return ErrInput
		}
		if last.State == "done" || last.State == "cancelled" {
			return ErrConflict
		}
		if err := checkSession(ctx, tx, u.SessionID); err != nil {
			return err
		}
	case "done":
		if last.State != "in_review" || u.SessionID != "" {
			return ErrConflict
		}
	default:
		return ErrInput
	}
	if err = checkTransition(ctx, tx, id, last.State, u.State); err != nil {
		return err
	}
	if err = addUpdate(ctx, tx, id, u); err != nil {
		return err
	}
	if err = reconcile(ctx, tx, false); err != nil {
		return err
	}
	return tx.Commit()
}

func (store Reader) Updates(ctx context.Context) (map[string][]domain.Update, error) {
	rows, err := store.query.QueryContext(ctx, "SELECT task_id,state,message,COALESCE(session_id,''),created_at FROM task_updates ORDER BY id DESC")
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
