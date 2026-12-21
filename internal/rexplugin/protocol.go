package rexplugin

import (
	"encoding/json"
	"fmt"
)

type message struct {
	Type  string          `json:"type"`
	ID    uint64          `json:"id,omitempty"`
	Body  json.RawMessage `json:"-"`
	Block string          `json:"block_id,omitempty"`
}

func decodeMessage(line []byte) (message, error) {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(line, &envelope); err != nil {
		return message{}, fmt.Errorf("decode plugin message: %w", err)
	}
	var result message
	if raw, ok := envelope["type"]; ok {
		if err := json.Unmarshal(raw, &result.Type); err != nil {
			return message{}, fmt.Errorf("decode plugin message type: %w", err)
		}
	}
	if raw, ok := envelope["id"]; ok {
		_ = json.Unmarshal(raw, &result.ID)
	}
	if raw, ok := envelope["block_id"]; ok {
		_ = json.Unmarshal(raw, &result.Block)
	}
	result.Body = append(result.Body, line...)
	return result, nil
}

type helloMessage struct {
	Type         string `json:"type"`
	APIRevision  int    `json:"api_revision"`
	RexVersion   string `json:"rex_version"`
	Name         string `json:"name"`
	StateDir     string `json:"state_dir"`
	ScratchDir   string `json:"scratch_dir"`
	HostID       string `json:"host_id"`
	DataEndpoint string `json:"data_endpoint"`
}

type creator struct {
	Name        string          `json:"name"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Flavors     []blockFlavor   `json:"flavors"`
	API         json.RawMessage `json:"api,omitempty"`
}

type blockFlavor struct {
	Name          string          `json:"name"`
	Flavor        string          `json:"flavor"`
	Title         string          `json:"title"`
	Description   string          `json:"description"`
	UI            []string        `json:"ui,omitempty"`
	OptionsSchema json.RawMessage `json:"options_schema"`
}

type welcomeMessage struct {
	Type        string    `json:"type"`
	APIRevision int       `json:"api_revision"`
	Version     string    `json:"version"`
	Creators    []creator `json:"creators"`
}

type replyMessage struct {
	Type   string          `json:"type"`
	ID     uint64          `json:"id"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *replyError     `json:"error,omitempty"`
}

type replyError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type blockCreateMessage struct {
	ID        uint64          `json:"id"`
	SessionID string          `json:"session_id"`
	BlockID   string          `json:"block_id"`
	Creator   string          `json:"creator"`
	Flavor    string          `json:"flavor"`
	Options   json.RawMessage `json:"options"`
	Dir       string          `json:"dir"`
}

type blockCallMessage struct {
	ID      uint64          `json:"id"`
	BlockID string          `json:"block_id"`
	Method  string          `json:"method"`
	Args    json.RawMessage `json:"args"`
}

type blockSnapshotMessage struct {
	ID      uint64 `json:"id"`
	BlockID string `json:"block_id"`
	Dir     string `json:"dir"`
}

type blockCloseMessage struct {
	ID      uint64 `json:"id"`
	BlockID string `json:"block_id"`
}

type terminalOpenMessage struct {
	Type     string       `json:"type"`
	ID       uint64       `json:"id,omitempty"`
	BlockID  string       `json:"block_id"`
	StreamID uint64       `json:"stream_id"`
	Token    string       `json:"token"`
	Size     terminalSize `json:"size"`
	Env      []string     `json:"env,omitempty"`
}

type terminalSize struct {
	Columns    uint32 `json:"columns"`
	Rows       uint32 `json:"rows"`
	CellWidth  uint32 `json:"cell_width"`
	CellHeight uint32 `json:"cell_height"`
}

type dataStreamMessage struct {
	Type     string `json:"type"`
	BlockID  string `json:"block_id"`
	StreamID uint64 `json:"stream_id"`
}

type blockEventMessage struct {
	BlockID string `json:"block_id"`
	Seq     uint64 `json:"seq"`
}

type block struct {
	ID        string
	SessionID string
	Flavor    string
	Dir       string
	Options   map[string]any
}
