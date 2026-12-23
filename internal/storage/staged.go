package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/fzdwx/rex-board/internal/domain"
)

// Staged and published files share a path. Only ownership changes at commit.
func (s *Store) StageAttachment(ctx context.Context, name string, body io.Reader) (domain.Attachment, error) {
	file, err := s.saveFile(name, body)
	if err != nil {
		return file, err
	}
	_, err = s.database.ExecContext(ctx, "INSERT INTO staged_attachments(id,name,size,sha256,expires) VALUES(?,?,?,?,?)",
		file.ID, file.Name, file.Size, file.SHA256, time.Now().Add(24*time.Hour).Unix())
	if err != nil {
		os.Remove(filepath.Join(s.attachmentDir, file.ID))
	}
	return file, err
}

// Discard only files still owned by staging, even if creation was retried
// after a lost response. Expiration also handles disconnected clients.
func (s *Store) DiscardStaged(ctx context.Context, ids []string) error {
	for _, id := range ids {
		// Mark the file unavailable before unlinking. An interrupted cleanup
		// can then be retried by the expiry sweep, never by a new task.
		var removed string
		err := s.database.QueryRowContext(ctx, "UPDATE staged_attachments SET expires=0 WHERE id=? RETURNING id", id).Scan(&removed)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return err
		}
		if err = os.Remove(filepath.Join(s.attachmentDir, removed)); err != nil && !os.IsNotExist(err) {
			return err
		}
		if _, err = s.database.ExecContext(ctx, "DELETE FROM staged_attachments WHERE id=? AND expires=0", removed); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ExpireStaged(ctx context.Context) error {
	rows, err := s.database.QueryContext(ctx, "SELECT id FROM staged_attachments WHERE expires<=?", time.Now().Unix())
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil || len(ids) == 0 {
		return err
	}
	return s.DiscardStaged(ctx, ids)
}

func stagedFiles(ctx context.Context, tx *sql.Tx, ids []string) ([]domain.Attachment, error) {
	var files []domain.Attachment
	for _, id := range ids {
		f := domain.Attachment{ID: id}
		err := tx.QueryRowContext(ctx, "SELECT name,size,sha256 FROM staged_attachments WHERE id=? AND expires>?", id, time.Now().Unix()).Scan(&f.Name, &f.Size, &f.SHA256)
		if err == sql.ErrNoRows {
			return nil, ErrConflict
		}
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, nil
}

func publishFiles(ctx context.Context, tx *sql.Tx, taskID, sessionID string, files []domain.Attachment) error {
	actor := activityActor(domain.Action{Actor: "user", SessionID: sessionID})
	for _, file := range files {
		var removed string
		err := tx.QueryRowContext(ctx, "DELETE FROM staged_attachments WHERE id=? RETURNING id", file.ID).Scan(&removed)
		if err == sql.ErrNoRows {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		file.TaskID, file.CreatedAt = taskID, nowStamp()
		if err = insertAttachment(ctx, tx, file); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO activity(id,task_id,kind,body,created_at,actor,session_id) VALUES(?,?,'upload',?,?,?,NULLIF(?,''))",
			newID("event"), taskID, file.Name, file.CreatedAt, actor, sessionID)
		if err != nil {
			return err
		}
	}
	return nil
}

func fingerprint(values ...any) string {
	data, _ := json.Marshal(values)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// CLI retries upload fresh copies, so compare their original names and content.
func fileFingerprint(files []domain.Attachment) string {
	var manifest [][2]string
	for _, file := range files {
		manifest = append(manifest, [2]string{file.Name, file.SHA256})
	}
	if len(manifest) == 0 {
		return ""
	}
	return fingerprint(manifest)
}

func receipt(ctx context.Context, tx *sql.Tx, key, expected string) (string, error) {
	var id, saved string
	err := tx.QueryRowContext(ctx, "SELECT task_id,fingerprint FROM creation_receipts WHERE request_id=?", key).Scan(&id, &saved)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err == nil && saved != expected {
		return "", ErrConflict
	}
	return id, err
}

func saveReceipt(ctx context.Context, tx *sql.Tx, key, taskID, value string) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO creation_receipts(request_id,task_id,fingerprint) VALUES(?,?,?)", key, taskID, value)
	return err
}
