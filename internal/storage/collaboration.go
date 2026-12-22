package storage

import (
	"context"
	"database/sql"
	"regexp"
	"slices"
	"strings"

	"github.com/fzdwx/rex-board/internal/domain"
)

func (s *Store) ChangeTask(ctx context.Context, id string, a domain.Action) (domain.Task, error) {
	if a.Action == "move" && a.ID == "review" {
		a.ID = "in_review"
	}
	return s.mutate(ctx, id, a, func(tx *sql.Tx, t domain.Task) error {
		switch a.Action {
		case "edit":
			return editTask(ctx, tx, t, a)
		case "move":
			if err := checkTransition(ctx, tx, id, t.ColumnID, a.ID); err != nil {
				return err
			}
			return moveTask(ctx, tx, t, a)
		case "archive", "restore":
			archived := a.Action != "restore"
			if t.Archived == archived {
				return ErrConflict
			}
			return archiveTree(ctx, tx, id, archived)
		case "return", "accept":
			if t.ColumnID != "in_review" {
				return ErrConflict
			}
			state := "done"
			if a.Action == "return" {
				if strings.TrimSpace(a.Value) == "" {
					return ErrInput
				}
				state = "in_progress"
			}
			if err := checkTransition(ctx, tx, id, t.ColumnID, state); err != nil {
				return err
			}
			return addUpdate(ctx, tx, id, domain.Update{State: state, Message: a.Value})
		case "link", "unlink":
			if err := checkSession(ctx, tx, a.ID); err != nil {
				return err
			}
			role := a.Kind
			if a.Action == "unlink" {
				role = ""
			} else if !slices.Contains([]string{"origin", "executor", "reviewer", "related"}, role) {
				return ErrInput
			}
			// Empty roles suppress inferred links while preserving the original history.
			_, err := tx.ExecContext(ctx, `INSERT INTO session_links(task_id,session_id,role) VALUES(?,?,?)
 ON CONFLICT(task_id,session_id) DO UPDATE SET role=excluded.role`, id, a.ID, role)
			return err
		case "relate", "unrelate":
			return relation(ctx, tx, id, a)
		case "subtask":
			return addSubtask(ctx, tx, t, a)
		case "comment":
			if strings.TrimSpace(a.Value) == "" && len(a.Attachments) == 0 {
				return ErrInput
			}
			_, err := tx.ExecContext(ctx, "UPDATE task_fields SET archived=0 WHERE task_id=?", id)
			return err
		case "edit_comment", "delete_comment":
			query := "DELETE FROM activity WHERE task_id=? AND id=? AND kind='comment'"
			args := []any{id, a.ID}
			if a.Action == "edit_comment" {
				if strings.TrimSpace(a.Value) == "" {
					return ErrInput
				}
				query = "UPDATE activity SET body=? WHERE task_id=? AND id=? AND kind='comment'"
				args = []any{a.Value, id, a.ID}
			}
			var changed string
			return tx.QueryRowContext(ctx, query+" RETURNING id", args...).Scan(&changed)
		default:
			return ErrInput
		}
	})
}

func (s *Store) mutate(ctx context.Context, id string, a domain.Action, apply func(*sql.Tx, domain.Task) error) (domain.Task, error) {
	var t domain.Task
	tx, err := s.database.BeginTx(ctx, nil)
	if err != nil {
		return t, err
	}
	defer tx.Rollback()
	t, err = readTask(tx.QueryRowContext(ctx, taskQuery+" WHERE t.id=?", id))
	if err != nil {
		return t, err
	}
	// Browser uploads append to the bound task even if another file just arrived.
	if t.Revision != a.Revision && !(a.Action == "upload" && a.Revision == 0) {
		return t, ErrConflict
	}
	if err = apply(tx, t); err != nil {
		return t, constraint(err)
	}
	now := nowStamp()
	_, err = tx.ExecContext(ctx, "UPDATE task_fields SET revision=? WHERE task_id=?", t.Revision+1, id)
	if err != nil {
		return t, err
	}
	_, err = tx.ExecContext(ctx, "UPDATE tasks SET updated_at=? WHERE id=?", now, id)
	if err != nil {
		return t, err
	}
	text := a.Value
	switch a.Action {
	case "edit_comment", "delete_comment":
		text = ""
	case "link", "unlink", "relate", "unrelate", "move":
		text = strings.TrimSpace(a.Kind + " " + a.ID)
	}
	eventID := newID("event")
	actor := activityActor(a)
	_, err = tx.ExecContext(ctx, "INSERT INTO activity(id,task_id,kind,body,created_at,actor,session_id) VALUES(?,?,?,?,?,?,NULLIF(?,''))", eventID, id, a.Action, text, now, actor, a.SessionID)
	if err != nil {
		return t, constraint(err)
	}
	if a.Action == "comment" {
		for _, key := range a.Attachments {
			var saved string
			err = tx.QueryRowContext(ctx, "UPDATE attachments SET comment_id=? WHERE task_id=? AND id=? AND comment_id IS NULL RETURNING id", eventID, id, key).Scan(&saved)
			if err == sql.ErrNoRows {
				return t, ErrConflict
			}
			if err != nil {
				return t, err
			}
		}
	}
	switch a.Action {
	case "move", "accept", "return", "relate", "unrelate", "subtask":
		if err = reconcile(ctx, tx, a.Action == "relate" || a.Action == "subtask"); err != nil {
			return t, err
		}
	}
	t, err = readTask(tx.QueryRowContext(ctx, taskQuery+" WHERE t.id=?", id))
	if err != nil {
		return t, err
	}
	return t, tx.Commit()
}

func activityActor(a domain.Action) string {
	if a.SessionID != "" {
		return "agent"
	}
	if a.Actor == "user" {
		return "user"
	}
	return "api"
}

func addSubtask(ctx context.Context, tx *sql.Tx, parent domain.Task, a domain.Action) error {
	child := domain.Task{
		Fields:  domain.Fields{BoardID: parent.BoardID, ColumnID: a.ColumnID},
		Project: parent.Project,
		Title:   strings.TrimSpace(a.Value),
	}
	if child.Title == "" || parent.Archived || a.ID == parent.ID {
		return ErrInput
	}
	if a.Description != nil {
		child.Description = *a.Description
	}
	child, err := insertTask(ctx, tx, child)
	if err != nil {
		return err
	}
	if err := relation(ctx, tx, parent.ID, domain.Action{Action: "relate", Kind: "parent", ID: child.ID, Actor: a.Actor, SessionID: a.SessionID}); err != nil {
		return err
	}
	if a.ID != "" {
		return relation(ctx, tx, child.ID, domain.Action{Action: "relate", Kind: "blocked_by", ID: a.ID, RequireDone: a.RequireDone, Actor: a.Actor, SessionID: a.SessionID})
	}
	return nil
}

func relation(ctx context.Context, tx *sql.Tx, id string, a domain.Action) error {
	source, target := id, a.ID
	kind := a.Kind
	switch kind {
	case "child":
		source, target, kind = target, source, "parent"
	case "blocked_by":
		source, target, kind = target, source, "blocks"
	case "related":
		if source > target {
			source, target = target, source
		}
	case "parent", "blocks":
	default:
		return ErrInput
	}
	if source == target || a.ID == "" {
		return ErrInput
	}
	if a.Action == "unrelate" {
		var removed string
		err := tx.QueryRowContext(ctx, "DELETE FROM relations WHERE source=? AND target=? AND kind=? RETURNING source", source, target, kind).Scan(&removed)
		if err != nil {
			return err
		}
	} else {
		if kind == "blocks" {
			var cancelled bool
			if err := tx.QueryRowContext(ctx, `SELECT column_id='cancelled' FROM task_fields WHERE task_id=?`, source).Scan(&cancelled); err != nil {
				return err
			}
			if cancelled {
				return ErrConflict
			}
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO relations(source,target,kind,require_done) VALUES(?,?,?,?)", source, target, kind, kind == "blocks" && a.RequireDone); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, "UPDATE task_fields SET revision=revision+1 WHERE task_id=?", a.ID)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO activity(id,task_id,kind,body,created_at,actor,session_id) VALUES(?,?,?,?,?,?,NULLIF(?,''))", newID("event"), a.ID, a.Action, kind+" "+id, nowStamp(), activityActor(a), a.SessionID)
	return err
}

var blockID = regexp.MustCompile(`^block:[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

func (s *Store) BindBlock(ctx context.Context, session, block string) error {
	if !blockID.MatchString(block) {
		return ErrInput
	}
	return s.database.QueryRowContext(ctx, `INSERT OR REPLACE INTO session_blocks(session_id,block_id)
 SELECT id,? FROM runtime_sessions WHERE id=? RETURNING session_id`, block, session).Scan(&session)
}

type Details struct {
	Links       map[string][]domain.Link `json:"links"`
	Relations   []domain.Relation        `json:"relations"`
	Activity    []domain.Activity        `json:"activity"`
	Attachments []domain.Attachment      `json:"attachments"`
}

func (s Reader) Details(ctx context.Context) (Details, error) {
	d := Details{Links: map[string][]domain.Link{}}
	queries := []struct {
		sql     string
		collect func(*sql.Rows) error
	}{
		{`WITH associations AS (
 SELECT task_id,session_id,1 AS rank FROM task_updates WHERE state='todo'
 UNION ALL SELECT task_id,session_id,2 FROM task_updates
 UNION ALL SELECT task_id,session_id,2 FROM task_runs
 UNION ALL SELECT task_id,session_id,3 FROM session_links)
 SELECT a.task_id,a.session_id,COALESCE(l.role,CASE MIN(rank) WHEN 1 THEN 'origin' ELSE 'executor' END)
 FROM associations a LEFT JOIN session_links l USING(task_id,session_id)
 WHERE a.session_id IS NOT NULL GROUP BY a.task_id,a.session_id HAVING COALESCE(l.role,'x')<>''`, func(rows *sql.Rows) error {
			var id string
			var link domain.Link
			err := rows.Scan(&id, &link.SessionID, &link.Role)
			d.Links[id] = append(d.Links[id], link)
			return err
		}},
		{"SELECT source,target,kind,require_done FROM relations", func(rows *sql.Rows) error {
			var item domain.Relation
			err := rows.Scan(&item.Source, &item.Target, &item.Kind, &item.RequireDone)
			d.Relations = append(d.Relations, item)
			return err
		}},
		{"SELECT id,task_id,kind,body,created_at,actor,COALESCE(session_id,'') FROM activity ORDER BY rowid DESC", func(rows *sql.Rows) error {
			var item domain.Activity
			err := rows.Scan(&item.ID, &item.TaskID, &item.Kind, &item.Text, &item.CreatedAt, &item.Actor, &item.SessionID)
			d.Activity = append(d.Activity, item)
			return err
		}},
		{"SELECT id,task_id,name,size,sha256,created_at,COALESCE(comment_id,''),upload_id FROM attachments ORDER BY rowid DESC", func(rows *sql.Rows) error {
			var item domain.Attachment
			err := rows.Scan(&item.ID, &item.TaskID, &item.Name, &item.Size, &item.SHA256, &item.CreatedAt, &item.CommentID, &item.UploadID)
			d.Attachments = append(d.Attachments, item)
			return err
		}},
	}
	for _, q := range queries {
		rows, err := s.query.QueryContext(ctx, q.sql)
		if err != nil {
			return d, err
		}
		for rows.Next() {
			if err = q.collect(rows); err != nil {
				rows.Close()
				return d, err
			}
		}
		rows.Close()
		if err = rows.Err(); err != nil {
			return d, err
		}
	}
	return d, nil
}
