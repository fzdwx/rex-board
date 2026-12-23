package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"

	"github.com/fzdwx/rex-board/internal/domain"
)

type ExecutionRequest struct {
	RunID           string
	TaskID          string
	Runtime         domain.AgentRuntime
	ExistingSession *domain.RuntimeSession
	Prompt          string
}

type ExecutionResult struct {
	ProviderSessionID string
	ResultText        string
	streamError       string
}

type Event struct {
	Sequence          int
	Type              string
	RawJSON           string
	Text              string
	ProviderSessionID string
}

type Runner struct{}

func (Runner) Execute(ctx context.Context, request ExecutionRequest) (ExecutionResult, error) {
	return (Runner{}).ExecuteWithEvents(ctx, request, nil)
}

func (Runner) ExecuteWithEvents(ctx context.Context, request ExecutionRequest, onEvent func(Event)) (ExecutionResult, error) {
	adapter, err := AdapterFor(request.Runtime.Provider, request.Runtime.Executable)
	if err != nil {
		return ExecutionResult{}, err
	}
	var command Command
	if request.ExistingSession != nil {
		command, err = adapter.ResumeCommand(ctx, ResumeRequest{
			ProviderSessionID: request.ExistingSession.ProviderSessionID,
			Prompt:            request.Prompt,
		})
	} else {
		command, err = adapter.StartCommand(ctx, StartRequest{Prompt: request.Prompt})
	}
	if err != nil {
		return ExecutionResult{}, err
	}

	process := exec.CommandContext(ctx, command.Executable, command.Args...)
	if request.Runtime.Workspace != "" {
		process.Dir = request.Runtime.Workspace
	}
	if request.TaskID != "" {
		process.Env = append(process.Environ(),
			"REX_BOARD_TASK_ID="+request.TaskID, "REX_BOARD_RUN_ID="+request.RunID,
			"REX_BOARD_RUNTIME_ID="+request.Runtime.ID, "REX_BOARD_PROVIDER="+string(request.Runtime.Provider))
	}
	stdout, err := process.StdoutPipe()
	if err != nil {
		return ExecutionResult{}, fmt.Errorf("create agent stdout pipe: %w", err)
	}
	var stderr bytes.Buffer
	process.Stderr = &stderr
	if err := process.Start(); err != nil {
		return ExecutionResult{}, fmt.Errorf("start %s: %w", command.Executable, err)
	}

	result := ExecutionResult{}
	sequence := 0
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		sequence++
		var event Event
		result, event = mergeEvent(result, request.Runtime.Provider, line)
		event.Sequence = sequence
		if onEvent != nil {
			onEvent(event)
		}
	}
	if err := scanner.Err(); err != nil {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		return ExecutionResult{}, fmt.Errorf("read agent output: %w", err)
	}
	if err := process.Wait(); err != nil {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = err.Error()
		}
		return result, fmt.Errorf("agent execution failed: %s", message)
	}
	if result.streamError != "" {
		return result, fmt.Errorf("agent execution failed: %s", result.streamError)
	}
	if result.ResultText == "" {
		result.ResultText = strings.TrimSpace(stderr.String())
	}
	return result, nil
}

func mergeEvent(result ExecutionResult, provider domain.RuntimeProvider, line string) (ExecutionResult, Event) {
	eventResult := Event{RawJSON: line}
	var event map[string]any
	if json.Unmarshal([]byte(line), &event) != nil {
		if result.ResultText == "" {
			result.ResultText = line
		}
		eventResult.Type = "text"
		eventResult.Text = line
		return result, eventResult
	}
	eventResult.Type, _ = event["type"].(string)
	if eventResult.Type == "" {
		eventResult.Type = "json"
	}

	switch provider {
	case domain.RuntimeProviderPi:
		piEvent(&result, &eventResult, event)
	case domain.RuntimeProviderOpenCode:
		openCodeEvent(&result, &eventResult, event)
	default:
		mergeCodexAgyEvent(&result, &eventResult, provider, event)
	}
	if eventResult.ProviderSessionID != "" {
		result.ProviderSessionID = eventResult.ProviderSessionID
	}
	return result, eventResult
}

func mergeCodexAgyEvent(result *ExecutionResult, eventResult *Event, provider domain.RuntimeProvider, event map[string]any) {
	for _, key := range []string{"thread_id", "conversation_id", "session_id"} {
		if value, ok := event[key].(string); ok && value != "" {
			eventResult.ProviderSessionID = value
			break
		}
	}
	if provider == domain.RuntimeProviderCodex {
		if item, ok := event["item"].(map[string]any); ok {
			if itemType, _ := item["type"].(string); itemType == "agent_message" {
				if text, _ := item["text"].(string); text != "" {
					result.ResultText = text
					eventResult.Text = text
				}
			}
		}
	}
	if response, ok := event["response"].(string); ok && response != "" {
		result.ResultText = response
		eventResult.Text = response
	}
	if eventResult.Text == "" {
		if text, ok := event["text"].(string); ok {
			eventResult.Text = text
		}
	}
}
