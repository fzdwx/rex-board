package agent

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/fzdwx/rex-board/internal/domain"
)

func TestRunnerCapturesCodexThread(t *testing.T) {
	script := filepath.Join(t.TempDir(), "fake-codex")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' '{\"type\":\"thread.started\",\"thread_id\":\"thread-123\"}'\nprintf '%s\\n' '{\"type\":\"item.completed\",\"item\":{\"type\":\"agent_message\",\"text\":\"done\"}}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	result, err := (Runner{}).Execute(context.Background(), ExecutionRequest{
		Runtime: domain.AgentRuntime{Provider: domain.RuntimeProviderCodex, Executable: script},
		Prompt:  "run",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.ProviderSessionID != "thread-123" || result.ResultText != "done" {
		t.Fatalf("unexpected result %#v", result)
	}
}

func TestRunnerEmitsEventsWhileReadingJSONL(t *testing.T) {
	script := filepath.Join(t.TempDir(), "fake-codex-events")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' '{\"type\":\"thread.started\",\"thread_id\":\"thread-456\"}'\nprintf '%s\\n' '{\"type\":\"item.completed\",\"item\":{\"type\":\"agent_message\",\"text\":\"finished\"}}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var events []Event
	result, err := (Runner{}).ExecuteWithEvents(context.Background(), ExecutionRequest{
		Runtime: domain.AgentRuntime{Provider: domain.RuntimeProviderCodex, Executable: script},
		Prompt:  "run",
	}, func(event Event) {
		events = append(events, event)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].Type != "thread.started" || events[1].Text != "finished" {
		t.Fatalf("unexpected events %#v", events)
	}
	if result.ProviderSessionID != "thread-456" || result.ResultText != "finished" {
		t.Fatalf("unexpected result %#v", result)
	}
}
