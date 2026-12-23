package agent

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fzdwx/rex-board/internal/domain"
)

func TestSessionAdapters(t *testing.T) {
	for _, tc := range []struct {
		provider domain.RuntimeProvider
		start    []string
		stream   string
	}{
		{"pi", []string{"--mode", "json", "-p"}, `{"type":"session","id":"session-1"}
{"type":"message_end","message":{"role":"assistant","stopReason":"error","errorMessage":"retry"}}
{"type":"message_end","message":{"role":"assistant","stopReason":"stop","content":[{"type":"thinking","text":"skip"},{"type":"text","text":"done"}]}}
{"type":"message_end","message":{"role":"toolResult","content":[{"type":"text","text":"other"}]}}`},
		{"opencode", []string{"run", "--standalone", "--format", "json"}, `{"type":"step_start","sessionID":"session-1"}
{"type":"text","sessionID":"session-1","part":{"type":"text","text":"done"}}
{"type":"step_finish","sessionID":"session-1","part":{"reason":"stop"}}`},
	} {
		t.Run(string(tc.provider), func(t *testing.T) {
			adapter, err := AdapterFor(tc.provider, "")
			if err != nil {
				t.Fatal(err)
			}
			start, err := adapter.StartCommand(t.Context(), StartRequest{Prompt: "--example"})
			if err != nil || start.Executable != string(tc.provider) || !slices.Equal(start.Args, append(tc.start, "--", "--example")) {
				t.Fatalf("start: %v %v", start, err)
			}
			resume, err := adapter.ResumeCommand(t.Context(), ResumeRequest{ProviderSessionID: "session-1", Prompt: "next"})
			if err != nil || !slices.Equal(resume.Args, append(tc.start, "--session", "session-1", "--", "next")) {
				t.Fatalf("resume: %v %v", resume, err)
			}
			var result ExecutionResult
			for line := range strings.SplitSeq(tc.stream, "\n") {
				result, _ = mergeEvent(result, tc.provider, line)
			}
			if result.ProviderSessionID != "session-1" || result.ResultText != "done" || result.streamError != "" {
				t.Fatal(result)
			}
		})
	}
}

func TestSessionErrorWithZeroExit(t *testing.T) {
	for provider, line := range map[domain.RuntimeProvider]string{
		"pi":       `{"type":"message_end","message":{"role":"assistant","stopReason":"error","errorMessage":"request failed"}}`,
		"opencode": `{"type":"error","error":{"data":{"message":"request failed"}}}`,
	} {
		script := filepath.Join(t.TempDir(), "agent")
		if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' '"+line+"'\n"), 0755); err != nil {
			t.Fatal(err)
		}
		_, err := (Runner{}).Execute(t.Context(), ExecutionRequest{Runtime: domain.AgentRuntime{Provider: provider, Executable: script}, Prompt: "test"})
		if err == nil || !strings.Contains(err.Error(), "request failed") {
			t.Fatalf("%s: %v", provider, err)
		}
	}
}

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
