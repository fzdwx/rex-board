package rexplugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type blockSnapshot struct {
	Version int            `json:"version"`
	Options map[string]any `json:"options"`
}

func writeBlockSnapshot(dir string, current block) error {
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create block snapshot directory: %w", err)
	}
	payload, err := json.Marshal(blockSnapshot{Version: 1, Options: current.Options})
	if err != nil {
		return fmt.Errorf("encode block snapshot: %w", err)
	}
	temporary := filepath.Join(dir, "state.json.tmp")
	final := filepath.Join(dir, "state.json")
	if err := os.WriteFile(temporary, payload, 0o600); err != nil {
		return fmt.Errorf("write block snapshot: %w", err)
	}
	if err := os.Rename(temporary, final); err != nil {
		return fmt.Errorf("commit block snapshot: %w", err)
	}
	return nil
}

func readBlockSnapshot(dir string) (map[string]any, error) {
	if dir == "" {
		return nil, nil
	}
	payload, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read block snapshot: %w", err)
	}
	var snapshot blockSnapshot
	if err := json.Unmarshal(payload, &snapshot); err != nil {
		return nil, fmt.Errorf("decode block snapshot: %w", err)
	}
	return snapshot.Options, nil
}
