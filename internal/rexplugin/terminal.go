package rexplugin

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	dataHelloTag   = 0x01
	terminalFrame  = 0x01
	terminalResize = 0x02
)

func (plugin *Plugin) serveTerminal(ctx context.Context, terminal terminalOpenMessage) error {
	endpoint := plugin.hello.DataEndpoint
	if endpoint == "" {
		return fmt.Errorf("Rex did not provide a data endpoint")
	}
	endpoint = strings.TrimPrefix(endpoint, "unix://")
	plugin.Logger.Printf("connecting terminal data endpoint %q with stream %d", endpoint, terminal.StreamID)
	token, err := decodeDataSecret(terminal.Token)
	if err != nil {
		return fmt.Errorf("decode terminal token: %w", err)
	}
	connection, err := (&net.Dialer{}).DialContext(ctx, "unix", endpoint)
	if err != nil {
		return fmt.Errorf("connect Rex data endpoint: %w", err)
	}
	defer connection.Close()
	if err := writeDataHello(connection, token); err != nil {
		return err
	}

	columns, rows := terminal.Size.Columns, terminal.Size.Rows
	if columns == 0 {
		columns = 80
	}
	if rows == 0 {
		rows = 24
	}
	plugin.Logger.Printf("terminal data stream connected for %s at %dx%d", terminal.BlockID, columns, rows)

	if err := plugin.writeTerminalFrame(ctx, connection, terminal.BlockID, columns, rows); err != nil {
		return err
	}
	inputDone := make(chan error, 1)
	go func() {
		inputDone <- drainTerminalInput(connection)
	}()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-inputDone:
			if err == nil {
				return nil
			}
			return fmt.Errorf("read terminal input: %w", err)
		case <-ticker.C:
			if err := plugin.writeTerminalFrame(ctx, connection, terminal.BlockID, columns, rows); err != nil {
				return err
			}
		}
	}
}

func (plugin *Plugin) writeTerminalFrame(ctx context.Context, connection net.Conn, blockID string, columns, rows uint32) error {
	options := map[string]any{}
	plugin.blocksMu.RLock()
	if current, ok := plugin.blocks[blockID]; ok && current.Options != nil {
		options = current.Options
	}
	plugin.blocksMu.RUnlock()

	var snapshot any
	var err error
	if plugin.Board == nil {
		err = fmt.Errorf("board source is not configured")
	} else {
		snapshot, err = plugin.Board.Snapshot(ctx, options)
	}
	text := renderBoard(snapshot, err, columns, rows)
	return writeTerminalDataFrame(connection, []byte(text))
}

func drainTerminalInput(reader io.Reader) error {
	buffer := make([]byte, 32*1024)
	for {
		if _, err := reader.Read(buffer); err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

func writeDataHello(writer io.Writer, token []byte) error {
	if len(token) != 16 {
		return fmt.Errorf("Rex data token has %d bytes, want 16", len(token))
	}
	frame := make([]byte, 17)
	frame[0] = dataHelloTag
	copy(frame[1:], token)
	if err := writeAll(writer, frame); err != nil {
		return fmt.Errorf("write Rex data HELLO: %w", err)
	}
	return nil
}

func writeTerminalDataFrame(writer io.Writer, payload []byte) error {
	if len(payload) > 4*1024*1024 {
		return fmt.Errorf("terminal frame is too large: %d bytes", len(payload))
	}
	frame := make([]byte, 5+len(payload))
	frame[0] = terminalFrame
	binary.BigEndian.PutUint32(frame[1:5], uint32(len(payload)))
	copy(frame[5:], payload)
	if err := writeAll(writer, frame); err != nil {
		return fmt.Errorf("write terminal frame: %w", err)
	}
	return nil
}

func writeTerminalResizeFrame(writer io.Writer, columns, rows, cellWidth, cellHeight uint32) error {
	frame := make([]byte, 17)
	frame[0] = terminalResize
	binary.BigEndian.PutUint32(frame[1:5], columns)
	binary.BigEndian.PutUint32(frame[5:9], rows)
	binary.BigEndian.PutUint32(frame[9:13], cellWidth)
	binary.BigEndian.PutUint32(frame[13:17], cellHeight)
	return writeAll(writer, frame)
}

func writeAll(writer io.Writer, payload []byte) error {
	for len(payload) > 0 {
		written, err := writer.Write(payload)
		if err != nil {
			return err
		}
		if written == 0 {
			return io.ErrShortWrite
		}
		payload = payload[written:]
	}
	return nil
}

func decodeDataSecret(value string) ([]byte, error) {
	value = strings.TrimSpace(value)
	decoders := []func(string) ([]byte, error){
		func(value string) ([]byte, error) {
			return base64.RawURLEncoding.DecodeString(strings.TrimRight(value, "="))
		},
		func(value string) ([]byte, error) {
			return base64.RawStdEncoding.DecodeString(strings.TrimRight(value, "="))
		},
		hex.DecodeString,
	}
	for _, decode := range decoders {
		decoded, err := decode(value)
		if err == nil && len(decoded) == 16 {
			return decoded, nil
		}
	}
	return nil, fmt.Errorf("expected a 16-byte base64url or hexadecimal secret")
}

func renderBoard(snapshot any, snapshotErr error, columns, rows uint32) string {
	width := int(columns)
	lineLimit := int(rows)
	if width < 20 {
		width = 20
	}
	if lineLimit < 1 {
		lineLimit = 1
	}
	lines := []string{"\x1b[2J\x1b[H", "Rex Board", "=========", ""}
	if snapshotErr != nil {
		lines = append(lines, "Board API error: "+snapshotErr.Error())
		return fitTerminalLines(lines, width, lineLimit)
	}
	root, ok := snapshot.(map[string]any)
	if !ok {
		lines = append(lines, "Waiting for board data...")
		return fitTerminalLines(lines, width, lineLimit)
	}
	runtimes := asSlice(root["runtimes"])
	sessions := asSlice(root["sessions"])
	tasks := asSlice(root["tasks"])
	lines = append(lines, fmt.Sprintf("Runtimes: %d   Sessions: %d", len(runtimes), len(sessions)), "", "Tasks", "-----")
	if len(tasks) == 0 {
		lines = append(lines, "No tasks yet.")
	} else {
		for _, rawTask := range tasks {
			task, _ := rawTask.(map[string]any)
			status, runtimeName, sessionID := latestRunDetails(task, runtimes, sessions)
			title := stringValue(task["title"], "Untitled task")
			lines = append(lines, fmt.Sprintf("[%s] %s", status, title))
			lines = append(lines, "  runtime: "+runtimeName)
			if sessionID != "" {
				lines = append(lines, "  session: "+sessionID)
			}
		}
	}
	return fitTerminalLines(lines, width, lineLimit)
}

func latestRunDetails(task map[string]any, runtimes, sessions []any) (string, string, string) {
	runs := asSlice(task["runs"])
	if len(runs) == 0 {
		return "pending", "unassigned", ""
	}
	run, _ := runs[0].(map[string]any)
	status := stringValue(run["status"], "queued")
	runtimeID := stringValue(run["runtime_id"], "")
	runtimeName := runtimeID
	for _, rawRuntime := range runtimes {
		current, _ := rawRuntime.(map[string]any)
		if stringValue(current["id"], "") == runtimeID {
			runtimeName = firstValue(current["name"], current["id"], "unassigned")
			break
		}
	}
	sessionID := stringValue(run["session_id"], "")
	for _, rawSession := range sessions {
		current, _ := rawSession.(map[string]any)
		if stringValue(current["id"], "") == sessionID {
			sessionID = firstValue(current["provider_session_id"], current["id"], sessionID)
			break
		}
	}
	return status, runtimeName, sessionID
}

func fitTerminalLines(lines []string, width, height int) string {
	if len(lines) > height {
		lines = lines[:height]
	}
	for index, line := range lines {
		line = strings.ReplaceAll(line, "\r", "")
		if !utf8.ValidString(line) {
			line = strings.ToValidUTF8(line, "?")
		}
		lines[index] = truncateANSIText(line, width)
	}
	return strings.Join(lines, "\r\n") + "\x1b[0m"
}

func truncateANSIText(value string, width int) string {
	if len([]rune(value)) <= width {
		return value
	}
	return string([]rune(value)[:maxInt(width-1, 1)]) + "…"
}

func asSlice(value any) []any {
	slice, _ := value.([]any)
	return slice
}

func stringValue(value any, fallback string) string {
	if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
		return text
	}
	return fallback
}

func firstValue(values ...any) string {
	for _, value := range values {
		if text := stringValue(value, ""); text != "" {
			return text
		}
	}
	return ""
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
