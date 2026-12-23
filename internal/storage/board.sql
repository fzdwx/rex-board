CREATE TABLE IF NOT EXISTS boards (
 id TEXT PRIMARY KEY,
 name TEXT NOT NULL COLLATE NOCASE UNIQUE,
 revision INTEGER NOT NULL DEFAULT 1
);
INSERT OR IGNORE INTO boards(id,name) SELECT 'default','Rex Board' WHERE NOT EXISTS (SELECT 1 FROM boards WHERE id='default');

CREATE TABLE IF NOT EXISTS task_fields (
 number INTEGER PRIMARY KEY AUTOINCREMENT,
 task_id TEXT NOT NULL UNIQUE REFERENCES tasks(id) ON DELETE CASCADE,
 revision INTEGER NOT NULL DEFAULT 1,
 board_id TEXT NOT NULL DEFAULT 'default' REFERENCES boards(id),
 column_id TEXT NOT NULL DEFAULT 'todo',
 status_reason TEXT NOT NULL DEFAULT '',
 active_run TEXT NOT NULL DEFAULT '',
 position INTEGER NOT NULL DEFAULT 0,
 archived INTEGER NOT NULL DEFAULT 0,
 priority TEXT NOT NULL DEFAULT '',
 labels TEXT NOT NULL DEFAULT '',
 due TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS task_order ON task_fields(board_id, column_id, position);
INSERT INTO task_fields(task_id,column_id)
 SELECT t.id,COALESCE((SELECT state FROM task_updates WHERE task_id=t.id ORDER BY id DESC LIMIT 1),'')
 FROM tasks t LEFT JOIN task_fields f ON f.task_id=t.id WHERE f.task_id IS NULL ORDER BY t.rowid;

CREATE TABLE IF NOT EXISTS session_links (
 task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
 session_id TEXT NOT NULL REFERENCES runtime_sessions(id),
 role TEXT NOT NULL,
 PRIMARY KEY(task_id,session_id)
);
CREATE TABLE IF NOT EXISTS session_blocks (
 session_id TEXT PRIMARY KEY REFERENCES runtime_sessions(id),
 block_id TEXT NOT NULL UNIQUE
);
CREATE TABLE IF NOT EXISTS relations (
 source TEXT NOT NULL REFERENCES tasks(id),
 target TEXT NOT NULL REFERENCES tasks(id),
 kind TEXT NOT NULL CHECK(kind IN ('parent','blocks','related')),
 require_done INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(source,target,kind),
 CHECK(source<>target)
);
CREATE UNIQUE INDEX IF NOT EXISTS one_parent ON relations(target) WHERE kind='parent';
CREATE INDEX IF NOT EXISTS relation_target ON relations(target);
CREATE TABLE IF NOT EXISTS activity (
 id TEXT PRIMARY KEY,
 task_id TEXT NOT NULL REFERENCES tasks(id),
 kind TEXT NOT NULL,
 body TEXT NOT NULL,
 actor TEXT NOT NULL DEFAULT '',
 session_id TEXT REFERENCES runtime_sessions(id),
 created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS activity_task ON activity(task_id,created_at);
CREATE TABLE IF NOT EXISTS attachments (
 id TEXT PRIMARY KEY,
 task_id TEXT NOT NULL REFERENCES tasks(id),
 name TEXT NOT NULL,
 size INTEGER NOT NULL,
 sha256 TEXT NOT NULL,
 comment_id TEXT REFERENCES activity(id) ON DELETE SET NULL,
 upload_id TEXT NOT NULL DEFAULT '',
 created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS staged_attachments (
 id TEXT PRIMARY KEY,
 name TEXT NOT NULL,
 size INTEGER NOT NULL,
 sha256 TEXT NOT NULL,
 expires INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS creation_receipts (
 request_id TEXT PRIMARY KEY,
 task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
 fingerprint TEXT NOT NULL
);
CREATE TRIGGER IF NOT EXISTS fields_for_new_task AFTER INSERT ON tasks BEGIN
 INSERT INTO task_fields(task_id,column_id) VALUES(new.id,'todo');
END;
DROP TRIGGER IF EXISTS fields_for_update;
CREATE TRIGGER fields_for_update AFTER INSERT ON task_updates BEGIN
 UPDATE task_fields SET revision=revision+1,
 position=CASE WHEN column_id=new.state THEN position ELSE 0 END,
 archived=0,status_reason='',
 active_run=CASE WHEN new.state='in_progress' THEN active_run ELSE '' END,column_id=new.state WHERE task_id=new.task_id;
END;
CREATE TRIGGER IF NOT EXISTS fields_for_project AFTER UPDATE OF project ON tasks
WHEN old.project<>new.project BEGIN
 UPDATE task_fields SET revision=revision+1 WHERE task_id=new.id;
END;
CREATE TRIGGER IF NOT EXISTS stop_finished_runs AFTER UPDATE OF column_id ON task_fields
WHEN new.column_id<>old.column_id AND new.column_id IN ('done','cancelled') BEGIN
 UPDATE task_runs SET status='canceled',finished_at=strftime('%Y-%m-%dT%H:%M:%fZ','now')
 WHERE task_id=new.task_id AND status IN ('queued','running');
END;
