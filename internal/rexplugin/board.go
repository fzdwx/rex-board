package rexplugin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type HTTPBoardSource struct {
	Client  *http.Client
	BaseURL string
}

func (source HTTPBoardSource) Snapshot(ctx context.Context, options map[string]any) (any, error) {
	baseURL := source.BaseURL
	if value, ok := options["api_url"].(string); ok && strings.TrimSpace(value) != "" {
		baseURL = value
	}
	if strings.TrimSpace(baseURL) == "" {
		baseURL = "http://127.0.0.1:4318"
	}
	client := source.Client
	if client == nil {
		client = http.DefaultClient
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/api/board", nil)
	if err != nil {
		return nil, fmt.Errorf("create board request: %w", err)
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("request board snapshot: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 64*1024))
		return nil, fmt.Errorf("board API returned %s: %s", response.Status, strings.TrimSpace(string(body)))
	}
	var snapshot any
	if err := json.NewDecoder(response.Body).Decode(&snapshot); err != nil {
		return nil, fmt.Errorf("decode board snapshot: %w", err)
	}
	return snapshot, nil
}

func (plugin *Plugin) call(ctx context.Context, current block, method string, args map[string]any) (any, error) {
	switch method {
	case "status":
		return map[string]any{
			"block_id": current.ID, "session_id": current.SessionID, "flavor": current.Flavor,
			"dir": current.Dir, "api_url": plugin.boardURL(current.Options),
		}, nil
	case "snapshot", "board":
		if plugin.Board == nil {
			return nil, fmt.Errorf("board source is not configured")
		}
		return plugin.Board.Snapshot(ctx, current.Options)
	case "ping":
		return map[string]any{"ok": true, "version": Version}, nil
	default:
		return nil, fmt.Errorf("unknown method %q", method)
	}
}

func (plugin *Plugin) boardURL(options map[string]any) string {
	if value, ok := options["api_url"].(string); ok && strings.TrimSpace(value) != "" {
		return value
	}
	if source, ok := plugin.Board.(HTTPBoardSource); ok && source.BaseURL != "" {
		return source.BaseURL
	}
	return "http://127.0.0.1:4318"
}
