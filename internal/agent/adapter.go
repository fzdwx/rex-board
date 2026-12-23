package agent

import (
	"context"
	"fmt"

	"github.com/fzdwx/rex-board/internal/domain"
)

type Command struct {
	Executable string
	Args       []string
}

type StartRequest struct {
	Prompt string
}

type ResumeRequest struct {
	ProviderSessionID string
	Prompt            string
}

type Adapter interface {
	Provider() domain.RuntimeProvider
	StartCommand(context.Context, StartRequest) (Command, error)
	ResumeCommand(context.Context, ResumeRequest) (Command, error)
}

func AdapterFor(provider domain.RuntimeProvider, executable string) (Adapter, error) {
	switch provider {
	case domain.RuntimeProviderCodex:
		return CodexAdapter{Executable: executable}, nil
	case domain.RuntimeProviderAgy:
		return AgyAdapter{Executable: executable}, nil
	case domain.RuntimeProviderPi, domain.RuntimeProviderOpenCode:
		return sessionAdapter{provider: provider, executable: defaultExecutable(executable, string(provider))}, nil
	default:
		return nil, fmt.Errorf("unsupported runtime provider %q", provider)
	}
}
