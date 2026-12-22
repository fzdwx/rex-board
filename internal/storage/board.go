package storage

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/fzdwx/rex-board/internal/domain"
	"github.com/mattn/go-sqlite3"
)

//go:embed board.sql
var boardSchema string

type scanner interface{ Scan(...any) error }

func nowStamp() string { return time.Now().UTC().Format(time.RFC3339Nano) }

func constraint(err error) error {
	var e sqlite3.Error
	if errors.As(err, &e) && e.Code == sqlite3.ErrConstraint {
		return ErrConflict
	}
	return err
}

func readBoard(row scanner) (domain.Board, error) {
	var b domain.Board
	var raw string
	err := row.Scan(&b.ID, &b.Name, &b.Revision, &raw)
	if err == nil {
		err = json.Unmarshal([]byte(raw), &b.Columns)
	}
	return b, err
}

func loadBoard(ctx context.Context, tx *sql.Tx, id string) (domain.Board, error) {
	return readBoard(tx.QueryRowContext(ctx, "SELECT id,name,revision,columns_json FROM boards WHERE id=?", id))
}

func (s Reader) Boards(ctx context.Context) ([]domain.Board, error) {
	rows, err := s.query.QueryContext(ctx, "SELECT id,name,revision,columns_json FROM boards ORDER BY rowid")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var boards []domain.Board
	for rows.Next() {
		b, err := readBoard(rows)
		if err != nil {
			return nil, err
		}
		boards = append(boards, b)
	}
	return boards, rows.Err()
}

func columnIndex(b domain.Board, id string) int {
	return slices.IndexFunc(b.Columns, func(col domain.Column) bool { return col.ID == id })
}

func (s *Store) ChangeBoard(ctx context.Context, id string, a domain.Action) (domain.Board, error) {
	var b domain.Board
	tx, err := s.database.BeginTx(ctx, nil)
	if err != nil {
		return b, err
	}
	defer tx.Rollback()
	name := domain.ProjectName(a.Value)
	if id == "" {
		if name == "" {
			return b, ErrInput
		}
		id = newID("board")
		if _, err = tx.ExecContext(ctx, "INSERT INTO boards(id,name) VALUES(?,?)", id, name); err != nil {
			return b, constraint(err)
		}
	} else {
		b, err = loadBoard(ctx, tx, id)
		if err != nil {
			return b, err
		}
		if b.Revision != a.Revision {
			return b, ErrConflict
		}
		i := columnIndex(b, a.ID)
		switch a.Action {
		case "rename":
			if name == "" {
				return b, ErrInput
			}
			b.Name = name
		case "add":
			if name == "" {
				return b, ErrInput
			}
			b.Columns = append(b.Columns, domain.Column{ID: newID("col"), Name: name})
		case "column":
			if i < 0 || name == "" {
				return b, ErrInput
			}
			b.Columns[i].Name = name
		case "remove":
			if i < 0 || !strings.HasPrefix(a.ID, "col_") {
				return b, ErrInput
			}
			var used bool
			err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM task_fields WHERE board_id=? AND column_id=?)", id, a.ID).Scan(&used)
			if err != nil {
				return b, err
			}
			if used {
				return b, ErrConflict
			}
			b.Columns = slices.Delete(b.Columns, i, i+1)
		case "move":
			if i < 0 {
				return b, ErrInput
			}
			col := b.Columns[i]
			b.Columns = slices.Delete(b.Columns, i, i+1)
			j := len(b.Columns)
			if a.Before != "" {
				j = columnIndex(b, a.Before)
			}
			if j < 0 {
				return b, ErrInput
			}
			b.Columns = slices.Insert(b.Columns, j, col)
		default:
			return b, ErrInput
		}
		raw, err := json.Marshal(b.Columns)
		if err != nil {
			return b, err
		}
		_, err = tx.ExecContext(ctx, "UPDATE boards SET name=?,columns_json=?,revision=revision+1 WHERE id=?", b.Name, string(raw), id)
		if err != nil {
			return b, constraint(err)
		}
	}
	b, err = loadBoard(ctx, tx, id)
	if err != nil {
		return b, err
	}
	return b, tx.Commit()
}

// Empty placement preserves the legacy run-based view until the first explicit move or update.
const effectiveColumn = `COALESCE(NULLIF(f.column_id,''),(SELECT CASE status
 WHEN 'success' THEN 'done' WHEN 'queued' THEN 'in_progress' WHEN 'running' THEN 'in_progress' ELSE 'todo' END
 FROM task_runs WHERE task_id=t.id ORDER BY created_at DESC,rowid DESC LIMIT 1),'todo')`

const taskQuery = `SELECT t.id,t.title,t.description,t.project,t.created_at,t.updated_at,
 f.number,f.revision,f.board_id, ` + effectiveColumn + `,f.position,f.archived,f.priority,f.labels,f.assignee,f.due
 FROM tasks t JOIN task_fields f ON t.id=f.task_id`

func readTask(row scanner) (domain.Task, error) {
	var t domain.Task
	var created, updated string
	err := row.Scan(&t.ID, &t.Title, &t.Description, &t.Project, &created, &updated, &t.Number, &t.Revision, &t.BoardID, &t.ColumnID, &t.Position, &t.Archived, &t.Priority, &t.Labels, &t.Assignee, &t.Due)
	if err != nil {
		return t, err
	}
	t.CreatedAt, err = time.Parse(time.RFC3339Nano, created)
	if err != nil {
		return t, err
	}
	t.UpdatedAt, err = time.Parse(time.RFC3339Nano, updated)
	return t, err
}

func (s Reader) ListTasks(ctx context.Context) ([]domain.Task, error) {
	rows, err := s.query.QueryContext(ctx, taskQuery+" ORDER BY f.position,t.updated_at DESC,t.id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tasks := []domain.Task{}
	for rows.Next() {
		t, err := readTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, rows.Err()
}

func editTask(ctx context.Context, tx *sql.Tx, t domain.Task, a domain.Action) error {
	assign := func(dest *string, value *string) {
		if value != nil {
			*dest = strings.TrimSpace(*value)
		}
	}
	assign(&t.Title, a.Title)
	assign(&t.Description, a.Description)
	assign(&t.Project, a.Project)
	assign(&t.Priority, a.Priority)
	assign(&t.Labels, a.Labels)
	assign(&t.Assignee, a.Assignee)
	assign(&t.Due, a.Due)
	if t.Title == "" || !slices.Contains([]string{"", "P0", "P1", "P2", "P3"}, t.Priority) {
		return ErrInput
	}
	if t.Due != "" {
		if _, err := time.Parse(time.DateOnly, t.Due); err != nil {
			return ErrInput
		}
	}
	_, err := tx.ExecContext(ctx, "UPDATE tasks SET title=?,description=?,project=? WHERE id=?", t.Title, t.Description, domain.ProjectName(t.Project), t.ID)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE task_fields SET priority=?,labels=?,assignee=?,due=? WHERE task_id=?", t.Priority, t.Labels, t.Assignee, t.Due, t.ID)
	return err
}

func moveTask(ctx context.Context, tx *sql.Tx, t domain.Task, a domain.Action) error {
	board := t.BoardID
	if a.Value != "" {
		board = a.Value
	}
	b, err := loadBoard(ctx, tx, board)
	if err != nil {
		return err
	}
	if columnIndex(b, a.ID) < 0 || t.Archived {
		return ErrInput
	}
	// Materialize the order including legacy cards which have only execution history.
	rows, err := tx.QueryContext(ctx, `SELECT f.task_id FROM task_fields f JOIN tasks t ON t.id=f.task_id
 WHERE f.board_id=? AND f.archived=0 AND f.task_id<>? AND
 `+effectiveColumn+`=?
 ORDER BY f.position,t.updated_at DESC,t.id`, board, t.ID, a.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	i := len(ids)
	if a.Before != "" {
		i = slices.Index(ids, a.Before)
		if i < 0 {
			return ErrConflict
		}
	}
	ids = slices.Insert(ids, i, t.ID)
	for j, id := range ids {
		if id == t.ID {
			_, err = tx.ExecContext(ctx, "UPDATE task_fields SET board_id=?,column_id=?,position=? WHERE task_id=?", board, a.ID, j+1, id)
		} else {
			_, err = tx.ExecContext(ctx, "UPDATE task_fields SET position=?,revision=revision+1 WHERE task_id=? AND position<>?", j+1, id, j+1)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
