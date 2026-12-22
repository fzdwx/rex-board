package domain

type Column struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Board struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Revision int64    `json:"revision"`
	Columns  []Column `json:"columns"`
}

type Fields struct {
	Number   int64  `json:"number"`
	Revision int64  `json:"revision"`
	BoardID  string `json:"board_id"`
	ColumnID string `json:"column_id"`
	Position int64  `json:"position"`
	Archived bool   `json:"archived"`
	Priority string `json:"priority"`
	Labels   string `json:"labels"`
	Assignee string `json:"assignee"`
	Due      string `json:"due"`
}

type Action struct {
	Action      string  `json:"action"`
	Revision    int64   `json:"revision"`
	ID          string  `json:"id"`
	Value       string  `json:"value"`
	Kind        string  `json:"kind"`
	Before      string  `json:"before"`
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Project     *string `json:"project"`
	Priority    *string `json:"priority"`
	Labels      *string `json:"labels"`
	Assignee    *string `json:"assignee"`
	Due         *string `json:"due"`
}

type Link struct {
	SessionID string `json:"session_id"`
	Role      string `json:"role"`
}

type Relation struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Kind   string `json:"kind"`
}

type Activity struct {
	ID        string `json:"id"`
	TaskID    string `json:"task_id"`
	Kind      string `json:"kind"`
	Text      string `json:"text"`
	CreatedAt string `json:"created_at"`
}

type Attachment struct {
	ID        string `json:"id"`
	TaskID    string `json:"task_id"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	CreatedAt string `json:"created_at"`
}
