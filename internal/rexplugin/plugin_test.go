package rexplugin

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

type fakeBoardSource struct{}

func (fakeBoardSource) Snapshot(context.Context, map[string]any) (any, error) {
	return map[string]any{"tasks": []any{"task-1"}}, nil
}

func TestPluginRunsControlProtocol(t *testing.T) {
	input := strings.Join([]string{
		`{"type":"hello","api_revision":57,"rex_version":"1.1.0-preview.1","name":"rex-board","data_endpoint":"/tmp/rex.sock"}`,
		`{"type":"block.create","id":1,"session_id":"session:1","block_id":"block:1","creator":"com.fzdwx.rex-board","flavor":"board","options":{},"dir":"/tmp"}`,
		`{"type":"block.call","id":2,"block_id":"block:1","method":"status","args":{}}`,
		`{"type":"block.call","id":3,"block_id":"block:1","method":"snapshot","args":{}}`,
		`{"type":"block.snapshot","id":4,"block_id":"block:1"}`,
		`{"type":"block.close","id":5,"block_id":"block:1"}`,
		`{"type":"shutdown"}`,
	}, "\n")
	var output bytes.Buffer
	plugin := &Plugin{Input: strings.NewReader(input), Output: &output, Board: fakeBoardSource{}}
	if err := plugin.Run(context.Background()); err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	if len(lines) != 7 {
		t.Fatalf("expected welcome and six replies/messages, got %d\n%s", len(lines), output.String())
	}
	var welcome welcomeMessage
	if err := json.Unmarshal([]byte(lines[0]), &welcome); err != nil {
		t.Fatal(err)
	}
	if welcome.Type != "welcome" || len(welcome.Creators) != 1 || welcome.Creators[0].Flavors[0].Flavor != FlavorName {
		t.Fatalf("unexpected welcome %#v", welcome)
	}

	var replies []replyMessage
	for _, line := range lines[1:6] {
		var reply replyMessage
		if err := json.Unmarshal([]byte(line), &reply); err != nil {
			t.Fatal(err)
		}
		replies = append(replies, reply)
	}
	for index, reply := range replies {
		if reply.Type != "reply" || reply.ID != uint64(index+1) || reply.Error != nil {
			t.Fatalf("unexpected reply %#v", reply)
		}
	}
	var status map[string]any
	if err := json.Unmarshal(replies[1].Result, &status); err != nil {
		t.Fatal(err)
	}
	if status["block_id"] != "block:1" {
		t.Fatalf("unexpected status %#v", status)
	}
	var snapshot map[string]any
	if err := json.Unmarshal(replies[2].Result, &snapshot); err != nil {
		t.Fatal(err)
	}
	if len(snapshot["tasks"].([]any)) != 1 {
		t.Fatalf("unexpected snapshot %#v", snapshot)
	}
	if lines[6] != `{"type":"bye"}` {
		t.Fatalf("unexpected bye %s", lines[6])
	}
}

func TestPluginRejectsUnknownMethod(t *testing.T) {
	input := strings.Join([]string{
		`{"type":"hello","api_revision":57}`,
		`{"type":"block.create","id":1,"session_id":"session:1","block_id":"block:1","flavor":"board","options":{}}`,
		`{"type":"block.call","id":2,"block_id":"block:1","method":"missing","args":{}}`,
	}, "\n")
	var output bytes.Buffer
	plugin := &Plugin{Input: strings.NewReader(input), Output: &output}
	if err := plugin.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	var reply replyMessage
	if err := json.Unmarshal([]byte(lines[2]), &reply); err != nil {
		t.Fatal(err)
	}
	if reply.ID != 2 || reply.Error == nil || reply.Error.Code != "method_failed" {
		t.Fatalf("unexpected error reply %#v", reply)
	}
}
