package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"

	"github.com/fzdwx/rex-board/internal/domain"
)

func (c client) download(path string, file domain.Attachment, dest string) (any, error) {
	if file.Size < 0 || file.Size > domain.MaxAttachmentSize {
		return nil, fmt.Errorf("invalid attachment size %d", file.Size)
	}
	resp, err := c.http.Get(c.base + path + "/attachments/" + url.PathEscape(file.ID))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if err := responseError(resp); err != nil {
		return nil, err
	}

	tmp, err := os.CreateTemp(filepath.Dir(dest), ".rex-board-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(tmp, hash), io.LimitReader(resp.Body, file.Size+1))
	closeErr := tmp.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if size != file.Size || fmt.Sprintf("%x", hash.Sum(nil)) != file.SHA256 {
		return nil, fmt.Errorf("size or SHA-256 mismatch for attachment %q", file.ID)
	}
	// Publish only the verified file, without replacing a concurrent download.
	if err := os.Link(tmp.Name(), dest); err != nil {
		return nil, err
	}
	return map[string]any{"path": dest, "attachment": file}, nil
}

func (c client) attach(path, file string) (domain.Attachment, error) {
	var result domain.Attachment
	var task domain.Task
	if err := c.request(path, nil, &task); err != nil {
		return result, err
	}
	return c.upload(fmt.Sprintf("%s/attachments?revision=%d&", path, task.Revision), file)
}

func (c client) upload(endpoint, file string) (domain.Attachment, error) {
	var result domain.Attachment
	stream, name := os.Stdin, "clipboard.png"
	if file != "-" {
		f, err := os.Open(file)
		if err != nil {
			return result, err
		}
		defer f.Close()
		stream, name = f, filepath.Base(file)
	}
	endpoint = c.base + endpoint + "name=" + url.QueryEscape(name)
	response, err := c.http.Post(endpoint, "application/octet-stream", stream)
	if err != nil {
		return result, err
	}
	defer response.Body.Close()
	if response.StatusCode/100 != 2 {
		return result, fmt.Errorf("upload: %s", response.Status)
	}
	err = json.NewDecoder(response.Body).Decode(&result)
	return result, err
}
