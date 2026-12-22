package rexplugin

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"strings"
	"testing"
)

type terminalBoardSource struct{}

func (terminalBoardSource) Snapshot(context.Context, map[string]any) (any, error) {
	return map[string]any{
		"runtimes": []any{map[string]any{"id": "runtime:1", "name": "codex"}},
		"sessions": []any{map[string]any{"id": "session:1", "provider_session_id": "provider-session-1"}},
		"tasks": []any{map[string]any{
			"title": "Ship Rex Board",
			"runs": []any{map[string]any{
				"status":     "running",
				"runtime_id": "runtime:1",
				"session_id": "session:1",
			}},
		}},
	}, nil
}

func TestWriteDataHello(t *testing.T) {
	var output bytes.Buffer
	token := []byte("0123456789abcdef")
	if err := writeDataHello(&output, token); err != nil {
		t.Fatal(err)
	}
	expected := append([]byte{dataHelloTag}, token...)
	if !bytes.Equal(output.Bytes(), expected) {
		t.Fatalf("unexpected data hello %x, want %x", output.Bytes(), expected)
	}
}

func TestWriteTerminalDataFrame(t *testing.T) {
	var output bytes.Buffer
	payload := []byte("Rex Board")
	if err := writeTerminalDataFrame(&output, payload); err != nil {
		t.Fatal(err)
	}
	if output.Len() != 5+len(payload) {
		t.Fatalf("unexpected frame length %d", output.Len())
	}
	if output.Bytes()[0] != terminalFrame {
		t.Fatalf("unexpected frame tag %x", output.Bytes()[0])
	}
	if got := binary.BigEndian.Uint32(output.Bytes()[1:5]); got != uint32(len(payload)) {
		t.Fatalf("unexpected payload length %d", got)
	}
	if !bytes.Equal(output.Bytes()[5:], payload) {
		t.Fatalf("unexpected payload %q", output.Bytes()[5:])
	}
}

func TestWriteTerminalFrameRendersBoard(t *testing.T) {
	plugin := &Plugin{
		Board:  terminalBoardSource{},
		blocks: map[string]block{"block:1": {ID: "block:1"}},
	}
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	result := make(chan error, 1)
	go func() {
		result <- plugin.writeTerminalFrame(context.Background(), left, "block:1", 80, 24)
	}()
	frame := make([]byte, 5)
	if _, err := io.ReadFull(right, frame); err != nil {
		t.Fatal(err)
	}
	payloadLength := binary.BigEndian.Uint32(frame[1:])
	payload := make([]byte, payloadLength)
	if _, err := io.ReadFull(right, payload); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(payload), "Rex Board") || !strings.Contains(string(payload), "Ship Rex Board") {
		t.Fatalf("board frame does not contain rendered board:\n%s", payload)
	}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}

func TestTruncateANSITextUsesVisibleWidth(t *testing.T) {
	value := ansiCyan + "abcdef" + ansiReset
	got := truncateANSIText(value, 4)
	if visibleANSIWidth(got) != 4 {
		t.Fatalf("unexpected visible width %d for %q", visibleANSIWidth(got), got)
	}
	if !strings.Contains(got, ansiReset) {
		t.Fatalf("truncated ANSI text does not reset styling: %q", got)
	}
}
