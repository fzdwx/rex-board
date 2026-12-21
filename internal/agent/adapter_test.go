package agent

import (
	"context"
	"reflect"
	"testing"

	"github.com/fzdwx/rex-board/internal/domain"
)

func TestCodexAdapterCommands(t *testing.T) {
	adapter := CodexAdapter{}
	start, err := adapter.StartCommand(context.Background(), StartRequest{Prompt: "inspect the board"})
	if err != nil {
		t.Fatal(err)
	}
	if start.Executable != "codex" {
		t.Fatalf("unexpected executable %q", start.Executable)
	}
	if !reflect.DeepEqual(start.Args, []string{"exec", "--json", "inspect the board"}) {
		t.Fatalf("unexpected start args %#v", start.Args)
	}
	resume, err := adapter.ResumeCommand(context.Background(), ResumeRequest{ProviderSessionID: "codex-session", Prompt: "continue"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(resume.Args, []string{"exec", "resume", "codex-session", "--json", "continue"}) {
		t.Fatalf("unexpected resume args %#v", resume.Args)
	}
}

func TestAgyAdapterCommands(t *testing.T) {
	adapter, err := AdapterFor(domain.RuntimeProviderAgy, "custom-agy")
	if err != nil {
		t.Fatal(err)
	}
	start, err := adapter.StartCommand(context.Background(), StartRequest{Prompt: "inspect the board"})
	if err != nil {
		t.Fatal(err)
	}
	if start.Executable != "custom-agy" {
		t.Fatalf("unexpected executable %q", start.Executable)
	}
	if !reflect.DeepEqual(start.Args, []string{"-p", "inspect the board", "--output-format", "json"}) {
		t.Fatalf("unexpected start args %#v", start.Args)
	}
	resume, err := adapter.ResumeCommand(context.Background(), ResumeRequest{ProviderSessionID: "agy-session", Prompt: "continue"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(resume.Args, []string{"--conversation", "agy-session", "-p", "continue", "--output-format", "json"}) {
		t.Fatalf("unexpected resume args %#v", resume.Args)
	}
}
