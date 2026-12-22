CREATE TABLE IF NOT EXISTS boards (
 id TEXT PRIMARY KEY,
 name TEXT NOT NULL COLLATE NOCASE UNIQUE,
 revision INTEGER NOT NULL DEFAULT 1,
 columns_json TEXT NOT NULL DEFAULT '[{"id":"todo"},{"id":"in_progress"},{"id":"review"},{"id":"done"}]'
);
INSERT OR IGNORE INTO boards(id,name) SELECT 'default','Rex Board' WHERE NOT EXISTS (SELECT 1 FROM boards WHERE id='default');

CREATE TABLE IF NOT EXISTS task_fields (
 number INTEGER PRIMARY KEY AUTOINCREMENT,
 task_id TEXT NOT NULL UNIQUE REFERENCES tasks(id) ON DELETE CASCADE,
 revision INTEGER NOT NULL DEFAULT 1,
 board_id TEXT NOT NULL DEFAULT 'default' REFERENCES boards(id),
 column_id TEXT NOT NULL DEFAULT '',
 position INTEGER NOT NULL DEFAULT 0,
 archived INTEGER NOT NULL DEFAULT 0,
 priority TEXT NOT NULL DEFAULT '',
 labels TEXT NOT NULL DEFAULT '',
 assignee TEXT NOT NULL DEFAULT '',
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
 created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS activity_task ON activity(task_id,created_at);
CREATE TABLE IF NOT EXISTS attachments (
 id TEXT PRIMARY KEY,
 task_id TEXT NOT NULL REFERENCES tasks(id),
 name TEXT NOT NULL,
 size INTEGER NOT NULL,
 sha256 TEXT NOT NULL,
 created_at TEXT NOT NULL
);
CREATE TRIGGER IF NOT EXISTS fields_for_new_task AFTER INSERT ON tasks BEGIN
 INSERT INTO task_fields(task_id) VALUES(new.id);
END;
CREATE TRIGGER IF NOT EXISTS fields_for_update AFTER INSERT ON task_updates BEGIN
 UPDATE task_fields SET revision=revision+1,
 position=CASE WHEN column_id=new.state THEN position ELSE 0 END,
 column_id=new.state WHERE task_id=new.task_id;
END;
CREATE TRIGGER IF NOT EXISTS fields_for_project AFTER UPDATE OF project ON tasks
WHEN old.project<>new.project BEGIN
 UPDATE task_fields SET revision=revision+1 WHERE task_id=new.id;
END;
