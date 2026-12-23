package domain

type Intake struct {
	StagedFiles []string `json:"staged_files,omitempty"`
	Project     string   `json:"project,omitempty"`
	SessionID   string   `json:"session_id"`
	RequestID   string   `json:"request_id"`
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	Draft       bool     `json:"draft,omitempty"`
}

type Proposal struct {
	Intake
	ID     string `json:"id"`
	State  string `json:"state"`
	TaskID string `json:"task_id,omitempty"`
}

type Update struct {
	State     string `json:"state"`
	Message   string `json:"message,omitempty"`
	SessionID string `json:"session_id,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
}
