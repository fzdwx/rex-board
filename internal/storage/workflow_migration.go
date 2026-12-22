package storage

import (
	"context"
	"database/sql"
)

func migrateWorkflow(ctx context.Context, tx *sql.Tx) error {
	var legacy bool
	if err := tx.QueryRowContext(ctx, `SELECT instr(sql,'''review''')>0 FROM sqlite_master WHERE name='task_updates'`).Scan(&legacy); err != nil {
		return err
	}
	if legacy {
		_, err := tx.ExecContext(ctx, `DROP TRIGGER IF EXISTS fields_for_update;
  ALTER TABLE task_updates RENAME TO old_updates;
  DROP INDEX IF EXISTS task_updates_task_idx;`+updateSchema+`
  INSERT INTO task_updates(id,task_id,session_id,state,message,created_at)
  SELECT id,task_id,session_id,CASE state WHEN 'review' THEN 'in_review' ELSE state END,message,created_at FROM old_updates;
  DROP TABLE old_updates;`)
		if err != nil {
			return err
		}
	}
	for _, change := range []struct {
		table, field, sql string
		present           bool
	}{
		{"activity", "actor", "ALTER TABLE activity ADD COLUMN actor TEXT NOT NULL DEFAULT ''", false},
		{"activity", "session_id", "ALTER TABLE activity ADD COLUMN session_id TEXT REFERENCES runtime_sessions(id)", false},
		{"attachments", "comment_id", "ALTER TABLE attachments ADD COLUMN comment_id TEXT REFERENCES activity(id) ON DELETE SET NULL", false},
		{"attachments", "upload_id", "ALTER TABLE attachments ADD COLUMN upload_id TEXT NOT NULL DEFAULT ''", false},
		{"boards", "columns_json", "ALTER TABLE boards DROP COLUMN columns_json", true},
		{"relations", "require_done", "ALTER TABLE relations ADD COLUMN require_done INTEGER NOT NULL DEFAULT 0", false},
		{"task_fields", "status_reason", "ALTER TABLE task_fields ADD COLUMN status_reason TEXT NOT NULL DEFAULT ''", false},
		{"task_fields", "active_run", `ALTER TABLE task_fields ADD COLUMN active_run TEXT NOT NULL DEFAULT '';
  DROP TRIGGER IF EXISTS fields_for_new_task;
  DROP TRIGGER IF EXISTS fields_for_update;`, false},
	} {
		var exists, present bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name=?),
   EXISTS(SELECT 1 FROM pragma_table_info(?) WHERE name=?)`, change.table, change.table, change.field).Scan(&exists, &present)
		if err != nil {
			return err
		}
		if exists && present == change.present {
			if _, err = tx.ExecContext(ctx, change.sql); err != nil {
				return err
			}
		}
	}
	return nil
}

// Materialize legacy placements once, keeping historical successful runs completed.
func migratePlacements(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `UPDATE task_fields SET column_id='in_review' WHERE column_id='review';
 UPDATE task_fields SET column_id='todo' WHERE column_id LIKE 'col\_%' ESCAPE '\';
 UPDATE task_fields SET column_id=COALESCE((SELECT CASE status
 WHEN 'success' THEN 'done' WHEN 'queued' THEN 'in_progress' WHEN 'running' THEN 'in_progress'
 WHEN 'failed' THEN 'blocked' ELSE 'todo' END
 FROM task_runs WHERE task_id=task_fields.task_id ORDER BY created_at DESC,rowid DESC LIMIT 1),'todo')
 WHERE column_id='';`)
	return err
}
