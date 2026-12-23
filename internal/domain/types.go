package domain

import (
	"strings"
	"time"
	"unicode"
)

type RuntimeProvider string

const (
	RuntimeProviderCodex    RuntimeProvider = "codex"
	RuntimeProviderAgy      RuntimeProvider = "agy"
	RuntimeProviderPi       RuntimeProvider = "pi"
	RuntimeProviderOpenCode RuntimeProvider = "opencode"
)

var SessionEnv = map[RuntimeProvider]string{
	RuntimeProviderCodex:    "CODEX_THREAD_ID",
	RuntimeProviderAgy:      "ANTIGRAVITY_CONVERSATION_ID",
	RuntimeProviderPi:       "PI_SESSION_ID",
	RuntimeProviderOpenCode: "OPENCODE_SESSION_ID",
}

func (p RuntimeProvider) Valid() bool {
	_, ok := SessionEnv[p]
	return ok
}

type RuntimeStatus string

const (
	RuntimeStatusAvailable RuntimeStatus = "available"
	RuntimeStatusOffline   RuntimeStatus = "offline"
)

type SessionStatus string

const (
	SessionStatusRunning SessionStatus = "running"
	SessionStatusIdle    SessionStatus = "idle"
	SessionStatusEnded   SessionStatus = "ended"
	SessionStatusError   SessionStatus = "error"
)

type RunStatus string

const (
	RunStatusQueued   RunStatus = "queued"
	RunStatusRunning  RunStatus = "running"
	RunStatusSuccess  RunStatus = "success"
	RunStatusFailed   RunStatus = "failed"
	RunStatusCanceled RunStatus = "canceled"
)

type AgentRuntime struct {
	ID           string          `json:"id"`
	Provider     RuntimeProvider `json:"provider"`
	Name         string          `json:"name"`
	Executable   string          `json:"executable"`
	Version      string          `json:"version,omitempty"`
	Workspace    string          `json:"workspace,omitempty"`
	Host         string          `json:"host"`
	Capabilities map[string]any  `json:"capabilities,omitempty"`
	Status       RuntimeStatus   `json:"status"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

type RuntimeSession struct {
	BlockID           string         `json:"block_id,omitempty"`
	ID                string         `json:"id"`
	RuntimeID         string         `json:"runtime_id"`
	ProviderSessionID string         `json:"provider_session_id"`
	Title             string         `json:"title,omitempty"`
	Workspace         string         `json:"workspace,omitempty"`
	Status            SessionStatus  `json:"status"`
	Metadata          map[string]any `json:"metadata,omitempty"`
	StartedAt         time.Time      `json:"started_at"`
	LastSeenAt        time.Time      `json:"last_seen_at"`
	EndedAt           *time.Time     `json:"ended_at,omitempty"`
}

// Project names are single-line labels, independent of the runtime workspace.
func ProjectName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, name)
	return strings.Join(strings.Fields(name), " ")
}

type Task struct {
	Fields
	Project     string    `json:"project,omitempty"`
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type TaskRun struct {
	ID         string     `json:"id"`
	TaskID     string     `json:"task_id"`
	RuntimeID  string     `json:"runtime_id"`
	SessionID  string     `json:"session_id"`
	Status     RunStatus  `json:"status"`
	Prompt     string     `json:"prompt"`
	ResultText string     `json:"result_text,omitempty"`
	ErrorText  string     `json:"error_text,omitempty"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type TaskRunEvent struct {
	ID                int64     `json:"id"`
	RunID             string    `json:"run_id"`
	Sequence          int       `json:"sequence"`
	Type              string    `json:"type"`
	RawJSON           string    `json:"raw_json,omitempty"`
	Text              string    `json:"text,omitempty"`
	ProviderSessionID string    `json:"provider_session_id,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
}
