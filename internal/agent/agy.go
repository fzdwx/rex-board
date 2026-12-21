package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/fzdwx/rex-board/internal/domain"
)

type AgyAdapter struct {
	Executable string
}

func (AgyAdapter) Provider() domain.RuntimeProvider {
	return domain.RuntimeProviderAgy
}

func (adapter AgyAdapter) StartCommand(_ context.Context, request StartRequest) (Command, error) {
	if strings.TrimSpace(request.Prompt) == "" {
		return Command{}, fmt.Errorf("prompt is required")
	}
	return Command{
		Executable: defaultExecutable(adapter.Executable, "agy"),
		Args:       []string{"-p", request.Prompt, "--output-format", "json"},
	}, nil
}

func (adapter AgyAdapter) ResumeCommand(_ context.Context, request ResumeRequest) (Command, error) {
	if strings.TrimSpace(request.ProviderSessionID) == "" {
		return Command{}, fmt.Errorf("provider session id is required")
	}
	if strings.TrimSpace(request.Prompt) == "" {
		return Command{}, fmt.Errorf("prompt is required when resuming an agy session")
	}
	return Command{
		Executable: defaultExecutable(adapter.Executable, "agy"),
		Args:       []string{"--conversation", request.ProviderSessionID, "-p", request.Prompt, "--output-format", "json"},
	}, nil
}

func defaultExecutable(configured, fallback string) string {
	if strings.TrimSpace(configured) != "" {
		return configured
	}
	return fallback
}
