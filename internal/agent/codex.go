package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/fzdwx/rex-board/internal/domain"
)

type CodexAdapter struct {
	Executable string
}

func (CodexAdapter) Provider() domain.RuntimeProvider {
	return domain.RuntimeProviderCodex
}

func (adapter CodexAdapter) StartCommand(_ context.Context, request StartRequest) (Command, error) {
	if strings.TrimSpace(request.Prompt) == "" {
		return Command{}, fmt.Errorf("prompt is required")
	}
	return Command{
		Executable: defaultExecutable(adapter.Executable, "codex"),
		Args:       []string{"exec", "--json", request.Prompt},
	}, nil
}

func (adapter CodexAdapter) ResumeCommand(_ context.Context, request ResumeRequest) (Command, error) {
	if strings.TrimSpace(request.ProviderSessionID) == "" {
		return Command{}, fmt.Errorf("provider session id is required")
	}
	args := []string{"exec", "resume", request.ProviderSessionID, "--json"}
	if strings.TrimSpace(request.Prompt) != "" {
		args = append(args, request.Prompt)
	}
	return Command{Executable: defaultExecutable(adapter.Executable, "codex"), Args: args}, nil
}
