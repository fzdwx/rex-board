package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/fzdwx/rex-board/internal/domain"
)

const MaxUpload = domain.MaxAttachmentSize

func (s *Store) Upload(ctx context.Context, id string, revision int64, name string, body io.Reader) (domain.Attachment, error) {
	return s.UploadAs(ctx, id, revision, name, body, "api")
}

func (s *Store) UploadAs(ctx context.Context, id string, revision int64, name string, body io.Reader, actor string) (domain.Attachment, error) {
	if revision < 1 {
		return domain.Attachment{}, ErrInput
	}
	return s.upload(ctx, id, revision, name, body, "", actor)
}

func (s *Store) UploadFromBrowser(ctx context.Context, id, name, uploadID string, body io.Reader) (domain.Attachment, error) {
	if uploadID == "" {
		return domain.Attachment{}, ErrInput
	}
	return s.upload(ctx, id, 0, name, body, uploadID, "user")
}

func (s *Store) UploadTarget(ctx context.Context, id string) (domain.Task, error) {
	return readTask(s.database.QueryRowContext(ctx, taskQuery+" WHERE t.id=?", id))
}

func (s *Store) upload(ctx context.Context, id string, revision int64, name string, body io.Reader, uploadID, actor string) (domain.Attachment, error) {
	file, err := s.saveFile(name, body)
	if err != nil {
		return file, err
	}
	file.TaskID, file.UploadID = id, uploadID
	action := domain.Action{Action: "upload", Value: file.Name, Revision: revision, Actor: actor}
	_, err = s.mutate(ctx, id, action, func(tx *sql.Tx, t domain.Task) error {
		return insertAttachment(ctx, tx, file)
	})
	if err != nil {
		os.Remove(filepath.Join(s.attachmentDir, file.ID))
	}
	return file, err
}

func insertAttachment(ctx context.Context, tx *sql.Tx, file domain.Attachment) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO attachments(id,task_id,name,size,sha256,created_at,upload_id) VALUES(?,?,?,?,?,?,?)", file.ID, file.TaskID, file.Name, file.Size, file.SHA256, file.CreatedAt, file.UploadID)
	return err
}

func (s *Store) saveFile(name string, body io.Reader) (domain.Attachment, error) {
	var file domain.Attachment
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 255 || strings.ContainsAny(name, "/\\\r\n\x00") || name == "." || name == ".." {
		return file, ErrInput
	}
	if err := os.MkdirAll(s.attachmentDir, 0700); err != nil {
		return file, err
	}
	tmp, err := os.CreateTemp(s.attachmentDir, ".upload-*")
	if err != nil {
		return file, err
	}
	defer os.Remove(tmp.Name())
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(tmp, hash), io.LimitReader(body, MaxUpload+1))
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return file, err
	}
	if closeErr != nil {
		return file, closeErr
	}
	if size > MaxUpload {
		return file, ErrInput
	}
	file = domain.Attachment{ID: newID("attachment"), Name: name, Size: size, SHA256: hex.EncodeToString(hash.Sum(nil)), CreatedAt: nowStamp()}
	path := filepath.Join(s.attachmentDir, file.ID)
	if err = os.Rename(tmp.Name(), path); err != nil {
		return file, err
	}
	return file, nil
}

func (s *Store) Attachment(ctx context.Context, id, key string) (domain.Attachment, string, error) {
	var a domain.Attachment
	err := s.database.QueryRowContext(ctx, "SELECT id,task_id,name,size,sha256,created_at FROM attachments WHERE task_id=? AND id=?", id, key).Scan(&a.ID, &a.TaskID, &a.Name, &a.Size, &a.SHA256, &a.CreatedAt)
	if err != nil {
		return a, "", err
	}
	return a, filepath.Join(s.attachmentDir, a.ID), nil
}

func (s *Store) DeleteAttachment(ctx context.Context, id, key string, revision int64) (domain.Task, error) {
	a, path, err := s.Attachment(ctx, id, key)
	if err != nil {
		return domain.Task{}, err
	}
	task, err := s.mutate(ctx, id, domain.Action{Action: "remove_file", Value: a.Name, Revision: revision}, func(tx *sql.Tx, t domain.Task) error {
		var removed string
		return tx.QueryRowContext(ctx, "DELETE FROM attachments WHERE id=? AND task_id=? RETURNING id", key, id).Scan(&removed)
	})
	if err == nil {
		err = os.Remove(path)
		if os.IsNotExist(err) {
			err = nil
		}
	}
	return task, err
}
