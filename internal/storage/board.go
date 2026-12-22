package storage

import (
	"context"
	"database/sql"
	_ "embed"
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
	b.Columns = fixedColumns()
	err := row.Scan(&b.ID, &b.Name, &b.Revision)
	return b, err
}

func loadBoard(ctx context.Context, tx *sql.Tx, id string) (domain.Board, error) {
	return readBoard(tx.QueryRowContext(ctx, "SELECT id,name,revision FROM boards WHERE id=?", id))
}

func (s Reader) Boards(ctx context.Context) ([]domain.Board, error) {
	rows, err := s.query.QueryContext(ctx, "SELECT id,name,revision FROM boards ORDER BY rowid")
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
		if a.Action != "rename" || name == "" {
			return b, ErrInput
		}
		_, err = tx.ExecContext(ctx, "UPDATE boards SET name=?,revision=revision+1 WHERE id=?", name, id)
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

const taskQuery = `SELECT t.id,t.title,t.description,t.project,t.created_at,t.updated_at,
 f.number,f.revision,f.board_id, f.column_id,f.status_reason,f.position,f.archived,f.priority,f.labels,f.due
 FROM tasks t JOIN task_fields f ON t.id=f.task_id`

func readTask(row scanner) (domain.Task, error) {
	var t domain.Task
	var created, updated string
	err := row.Scan(&t.ID, &t.Title, &t.Description, &t.Project, &created, &updated, &t.Number, &t.Revision, &t.BoardID, &t.ColumnID, &t.StatusReason, &t.Position, &t.Archived, &t.Priority, &t.Labels, &t.Due)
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
	_, err = tx.ExecContext(ctx, "UPDATE task_fields SET priority=?,labels=?,due=? WHERE task_id=?", t.Priority, t.Labels, t.Due, t.ID)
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
	if columnIndex(b, a.ID) < 0 {
		return ErrInput
	}

	rows, err := tx.QueryContext(ctx, `SELECT f.task_id FROM task_fields f JOIN tasks t ON t.id=f.task_id
 WHERE f.board_id=? AND f.archived=0 AND f.task_id<>? AND
 f.column_id=?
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
			_, err = tx.ExecContext(ctx, "UPDATE task_fields SET status_reason=CASE WHEN column_id=? THEN status_reason ELSE '' END,active_run=CASE WHEN column_id=? THEN active_run ELSE '' END,archived=0,board_id=?,column_id=?,position=? WHERE task_id=?", a.ID, a.ID, board, a.ID, j+1, id)
		} else {
			_, err = tx.ExecContext(ctx, "UPDATE task_fields SET position=?,revision=revision+1 WHERE task_id=? AND position<>?", j+1, id, j+1)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
