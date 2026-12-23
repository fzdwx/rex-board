package agent

import (
	"context"
	"errors"
	"strings"

	"github.com/fzdwx/rex-board/internal/domain"
)

// Pi and OpenCode use the same prompt and --session syntax.
type sessionAdapter struct {
	provider   domain.RuntimeProvider
	executable string
}

func (a sessionAdapter) Provider() domain.RuntimeProvider {
	return a.provider
}

func (a sessionAdapter) StartCommand(_ context.Context, request StartRequest) (Command, error) {
	return a.command("", request.Prompt)
}

func (a sessionAdapter) ResumeCommand(_ context.Context, request ResumeRequest) (Command, error) {
	if strings.TrimSpace(request.ProviderSessionID) == "" {
		return Command{}, errors.New("provider session id is required")
	}
	return a.command(request.ProviderSessionID, request.Prompt)
}

func (a sessionAdapter) command(id, prompt string) (Command, error) {
	if strings.TrimSpace(prompt) == "" {
		return Command{}, errors.New("prompt is required")
	}
	args := []string{"--mode", "json", "-p"}
	if a.provider == domain.RuntimeProviderOpenCode {
		// A shared server can inherit another run's REX_BOARD_* environment.
		args = []string{"run", "--standalone", "--format", "json"}
	}
	if id != "" {
		args = append(args, "--session", id)
	}
	return Command{Executable: a.executable, Args: append(args, "--", prompt)}, nil
}

func piEvent(result *ExecutionResult, event *Event, data map[string]any) {
	switch event.Type {
	case "session":
		event.ProviderSessionID, _ = data["id"].(string)
	case "message_end":
		message, _ := data["message"].(map[string]any)
		if message["role"] != "assistant" {
			return
		}
		// A failed attempt can be followed by a successful automatic retry.
		result.streamError = ""
		reason, _ := message["stopReason"].(string)
		if reason == "error" || reason == "aborted" {
			result.streamError, _ = message["errorMessage"].(string)
			if result.streamError == "" {
				result.streamError = "Pi response " + reason
			}
			return
		}
		content, _ := message["content"].([]any)
		var texts []string
		for _, item := range content {
			part, _ := item.(map[string]any)
			if text, ok := part["text"].(string); ok && part["type"] == "text" {
				texts = append(texts, text)
			}
		}
		event.Text = strings.Join(texts, "\n")
		if event.Text != "" {
			result.ResultText = event.Text
		}
	}
}

func openCodeEvent(result *ExecutionResult, event *Event, data map[string]any) {
	event.ProviderSessionID, _ = data["sessionID"].(string)
	switch event.Type {
	case "text":
		part, _ := data["part"].(map[string]any)
		event.Text, _ = part["text"].(string)
		if event.Text != "" {
			result.ResultText = event.Text
		}
	case "error":
		failure, _ := data["error"].(map[string]any)
		detail, _ := failure["data"].(map[string]any)
		result.streamError, _ = detail["message"].(string)
		if result.streamError == "" {
			result.streamError = "OpenCode reported an error"
		}
	}
}
