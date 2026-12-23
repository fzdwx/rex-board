package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	"github.com/fzdwx/rex-board/internal/domain"
)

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
