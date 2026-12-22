package domain

type TrackingMode string

const (
	Automatic TrackingMode = "auto"
	Confirm   TrackingMode = "confirm"
	Manual    TrackingMode = "manual"
)

type Policy struct {
	Scope string       `json:"scope"`
	ID    string       `json:"id"`
	Mode  TrackingMode `json:"mode"`
}

type Intake struct {
	SessionID   string `json:"session_id"`
	RequestID   string `json:"request_id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Explicit    bool   `json:"explicit,omitempty"`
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
