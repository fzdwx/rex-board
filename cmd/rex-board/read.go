package main

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/fzdwx/rex-board/internal/domain"
)

func (c client) taskPath(id string) (string, error) {
	if strings.HasPrefix(strings.ToUpper(id), "RB-") {
		number, err := strconv.ParseInt(id[3:], 10, 64)
		if err != nil || number < 1 {
			return "", fmt.Errorf("invalid task number %q", id)
		}
		var tasks []domain.Task
		if err := c.request("/api/tasks?archived=all", nil, &tasks); err != nil {
			return "", err
		}
		for _, task := range tasks {
			if task.Number == number {
				return "/api/tasks/" + url.PathEscape(task.ID), nil
			}
		}
		return "", fmt.Errorf("task %q not found", id)
	}
	if id == "" || id == "." || id == ".." {
		return "", errors.New("invalid task ID")
	}
	return "/api/tasks/" + url.PathEscape(id), nil
}

type comment struct {
	domain.Activity
	Attachments []domain.Attachment `json:"attachments"`
}

type taskDetails struct {
	Activity    []domain.Activity   `json:"activity"`
	Attachments []domain.Attachment `json:"attachments"`
}

func (task taskDetails) comments() []comment {
	comments := []comment{}
	index := make(map[string]int)
	for _, event := range task.Activity {
		if event.Kind == "comment" {
			index[event.ID] = len(comments)
			comments = append(comments, comment{event, []domain.Attachment{}})
		}
	}
	for _, file := range task.Attachments {
		if i, ok := index[file.CommentID]; ok {
			comments[i].Attachments = append(comments[i].Attachments, file)
		}
	}
	return comments
}

func (c client) readTask(args []string) (any, error) {
	op := args[0]
	if op == "download" {
		if len(args) != 4 || args[2] == "" || args[3] == "" {
			return nil, errors.New(usage)
		}
		c.http.Timeout = 30 * time.Second
	} else if len(args) != 2 {
		return nil, errors.New(usage)
	}
	path, err := c.taskPath(args[1])
	if err != nil {
		return nil, err
	}
	if op == "show" {
		var value any
		err := c.request(path, nil, &value)
		return value, err
	}
	task := taskDetails{Attachments: []domain.Attachment{}}
	if err := c.request(path, nil, &task); err != nil {
		return nil, err
	}
	switch op {
	case "comments":
		return task.comments(), nil
	case "attachments":
		return task.Attachments, nil
	default:
		for _, file := range task.Attachments {
			if file.ID == args[2] {
				return c.download(path, file, args[3])
			}
		}
		return nil, fmt.Errorf("attachment %q not found on task %q", args[2], args[1])
	}
}
