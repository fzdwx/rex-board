package rexplugin

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"sync"
)

const (
	CreatorName = "com.fzdwx.rex-board"
	FlavorName  = CreatorName + ".board"
	Version     = "rex-board-plugin/0.1.0"
)

type Plugin struct {
	Input  io.Reader
	Output io.Writer
	Logger *log.Logger
	Board  BoardSource

	writeMu   sync.Mutex
	blocksMu  sync.RWMutex
	blocks    map[string]block
	hello     helloMessage
	streamsMu sync.Mutex
	streams   map[string]func()
}

type BoardSource interface {
	Snapshot(context.Context, map[string]any) (any, error)
}

func (plugin *Plugin) Run(ctx context.Context) error {
	if plugin.Input == nil || plugin.Output == nil {
		return fmt.Errorf("plugin input and output are required")
	}
	if plugin.blocks == nil {
		plugin.blocks = make(map[string]block)
	}
	if plugin.streams == nil {
		plugin.streams = make(map[string]func())
	}
	if plugin.Logger == nil {
		plugin.Logger = log.New(io.Discard, "", 0)
	}

	scanner := bufio.NewScanner(plugin.Input)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	welcomed := false
	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		line := scanner.Bytes()
		msg, err := decodeMessage(line)
		if err != nil {
			plugin.Logger.Printf("ignoring malformed control message: %v", err)
			continue
		}
		if !welcomed {
			if msg.Type != "hello" {
				return fmt.Errorf("expected hello, got %q", msg.Type)
			}
			var hello helloMessage
			if err := json.Unmarshal(msg.Body, &hello); err != nil {
				return fmt.Errorf("decode hello: %w", err)
			}
			plugin.hello = hello
			plugin.Logger.Printf("Rex hello data endpoint: %s", hello.DataEndpoint)
			if err := plugin.sendWelcome(hello.APIRevision); err != nil {
				return err
			}
			welcomed = true
			continue
		}
		if msg.Type != "block.event" {
			plugin.Logger.Printf("control message %s: %s", msg.Type, string(line))
		}
		if err := plugin.handleMessage(ctx, msg); err != nil {
			plugin.Logger.Printf("message %s failed: %v", msg.Type, err)
			if msg.ID != 0 {
				if sendErr := plugin.sendError(msg.ID, "internal_error", err.Error()); sendErr != nil {
					return sendErr
				}
			}
		}
		if msg.Type == "shutdown" {
			return nil
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read plugin control pipe: %w", err)
	}
	plugin.stopStreams()
	return nil
}

func (plugin *Plugin) handleMessage(ctx context.Context, msg message) error {
	switch msg.Type {
	case "block.create", "block.restore":
		var request blockCreateMessage
		if err := json.Unmarshal(msg.Body, &request); err != nil {
			return fmt.Errorf("decode %s: %w", msg.Type, err)
		}
		options := map[string]any{}
		if len(request.Options) > 0 && string(request.Options) != "null" {
			if err := json.Unmarshal(request.Options, &options); err != nil {
				return fmt.Errorf("decode block options: %w", err)
			}
		}
		if msg.Type == "block.restore" && len(options) == 0 {
			if restored, err := readBlockSnapshot(request.Dir); err != nil {
				return err
			} else if restored != nil {
				options = restored
			}
		}
		plugin.blocksMu.Lock()
		plugin.blocks[request.BlockID] = block{
			ID: request.BlockID, SessionID: request.SessionID, Flavor: request.Flavor,
			Dir: request.Dir, Options: options,
		}
		plugin.blocksMu.Unlock()
		if err := plugin.sendResult(request.ID, map[string]any{}); err != nil {
			return err
		}
		plugin.Logger.Printf("block %s is ready for terminal UI", request.BlockID)
		return nil
	case "block.call":
		var request blockCallMessage
		if err := json.Unmarshal(msg.Body, &request); err != nil {
			return fmt.Errorf("decode block.call: %w", err)
		}
		plugin.blocksMu.RLock()
		current, ok := plugin.blocks[request.BlockID]
		plugin.blocksMu.RUnlock()
		if !ok {
			return plugin.sendError(request.ID, "not_found", "block not found")
		}
		var args map[string]any
		if len(request.Args) > 0 && string(request.Args) != "null" {
			if err := json.Unmarshal(request.Args, &args); err != nil {
				return fmt.Errorf("decode block.call args: %w", err)
			}
		}
		result, err := plugin.call(ctx, current, request.Method, args)
		if err != nil {
			return plugin.sendError(request.ID, "method_failed", err.Error())
		}
		return plugin.sendResult(request.ID, result)
	case "block.snapshot":
		var request blockSnapshotMessage
		if err := json.Unmarshal(msg.Body, &request); err != nil {
			return fmt.Errorf("decode block.snapshot: %w", err)
		}
		plugin.blocksMu.RLock()
		current, ok := plugin.blocks[request.BlockID]
		plugin.blocksMu.RUnlock()
		if !ok {
			return plugin.sendError(request.ID, "not_found", "block not found")
		}
		if err := writeBlockSnapshot(request.Dir, current); err != nil {
			return err
		}
		return plugin.sendResult(request.ID, map[string]any{})
	case "block.close":
		var request blockCloseMessage
		if err := json.Unmarshal(msg.Body, &request); err != nil {
			return fmt.Errorf("decode block.close: %w", err)
		}
		plugin.stopStream(request.BlockID)
		plugin.blocksMu.Lock()
		delete(plugin.blocks, request.BlockID)
		plugin.blocksMu.Unlock()
		return plugin.sendResult(request.ID, map[string]any{})
	case "block.event", "block.action":
		var event blockEventMessage
		if err := json.Unmarshal(msg.Body, &event); err != nil {
			return fmt.Errorf("decode %s: %w", msg.Type, err)
		}
		return plugin.sendAck(event.BlockID, event.Seq)
	case "terminal.open":
		var terminal terminalOpenMessage
		if err := json.Unmarshal(msg.Body, &terminal); err != nil {
			return fmt.Errorf("decode terminal.open: %w", err)
		}
		plugin.Logger.Printf("terminal.open received: %+v endpoint=%q token=%q", terminal, plugin.hello.DataEndpoint, terminal.Token)
		if err := plugin.openTerminal(ctx, terminal); err != nil {
			return err
		}
		if terminal.ID != 0 {
			return plugin.sendResult(terminal.ID, map[string]any{})
		}
		return nil
	case "terminal.close", "data.cancel", "data.closed":
		var stream dataStreamMessage
		if err := json.Unmarshal(msg.Body, &stream); err == nil && stream.BlockID != "" {
			plugin.stopStream(stream.BlockID)
		}
		if msg.ID != 0 {
			return plugin.sendResult(msg.ID, map[string]any{})
		}
		return nil
	case "ack", "stopping":
		return nil
	case "reply":
		plugin.Logger.Printf("control reply received: %s", string(msg.Body))
		return nil
	case "ping":
		return plugin.sendResult(msg.ID, map[string]any{})
	case "shutdown":
		plugin.stopStreams()
		return plugin.sendBye()
	default:
		if msg.ID == 0 {
			return nil
		}
		return plugin.sendError(msg.ID, "not_supported", "unsupported plugin message "+msg.Type)
	}
}

func (plugin *Plugin) openTerminal(parent context.Context, terminal terminalOpenMessage) error {
	if terminal.BlockID == "" || terminal.Token == "" {
		return fmt.Errorf("terminal.open is missing block_id or token")
	}
	plugin.stopStream(terminal.BlockID)
	ctx, cancel := context.WithCancel(parent)
	plugin.streamsMu.Lock()
	plugin.streams[terminal.BlockID] = cancel
	plugin.streamsMu.Unlock()
	go func() {
		if err := plugin.serveTerminal(ctx, terminal); err != nil && ctx.Err() == nil {
			plugin.Logger.Printf("terminal stream for %s failed: %v", terminal.BlockID, err)
		}
	}()
	return nil
}

func (plugin *Plugin) stopStream(blockID string) {
	plugin.streamsMu.Lock()
	cancel := plugin.streams[blockID]
	delete(plugin.streams, blockID)
	plugin.streamsMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (plugin *Plugin) stopStreams() {
	plugin.streamsMu.Lock()
	cancels := make([]func(), 0, len(plugin.streams))
	for blockID, cancel := range plugin.streams {
		cancels = append(cancels, cancel)
		delete(plugin.streams, blockID)
	}
	plugin.streamsMu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

func (plugin *Plugin) sendWelcome(apiRevision int) error {
	if apiRevision <= 0 {
		apiRevision = 57
	}
	return plugin.write(welcomeMessage{
		Type: "welcome", APIRevision: apiRevision, Version: Version,
		Creators: []creator{{
			Name: CreatorName, Title: "Rex Board", Description: "Rex Board task board",
			API: json.RawMessage(apiDescription),
			Flavors: []blockFlavor{{
				Name: "board", Flavor: FlavorName, Title: "Board", Description: "Rex Board task board",
				UI:            []string{"terminal"},
				OptionsSchema: json.RawMessage(`{"type":"object","properties":{"api_url":{"type":"string"}},"additionalProperties":false}`),
			}},
		}},
	})
}

const apiDescription = `{"methods":{"status":{"description":"Return the block identity and configured board API.","input_schema":{"type":"object","additionalProperties":false},"output_schema":{"type":"object","additionalProperties":true}},"ping":{"description":"Check that the Rex Board block is alive.","input_schema":{"type":"object","additionalProperties":false},"output_schema":{"type":"object","additionalProperties":true}},"snapshot":{"description":"Read the current board snapshot from rex-boardd.","input_schema":{"type":"object","additionalProperties":false},"output_schema":{"type":"object","additionalProperties":true}},"board":{"description":"Read the current board snapshot from rex-boardd.","input_schema":{"type":"object","additionalProperties":false},"output_schema":{"type":"object","additionalProperties":true}}}}`

func (plugin *Plugin) sendResult(id uint64, result any) error {
	payload, err := json.Marshal(result)
	if err != nil {
		return err
	}
	return plugin.write(replyMessage{Type: "reply", ID: id, Result: payload})
}

func (plugin *Plugin) sendError(id uint64, code, message string) error {
	return plugin.write(replyMessage{Type: "reply", ID: id, Error: &replyError{Code: code, Message: message}})
}

func (plugin *Plugin) sendBye() error {
	return plugin.write(map[string]any{"type": "bye"})
}

func (plugin *Plugin) sendAck(blockID string, seq uint64) error {
	return plugin.write(map[string]any{"type": "ack", "block_id": blockID, "seq": seq})
}

func (plugin *Plugin) write(value any) error {
	plugin.writeMu.Lock()
	defer plugin.writeMu.Unlock()
	encoder := json.NewEncoder(plugin.Output)
	return encoder.Encode(value)
}
