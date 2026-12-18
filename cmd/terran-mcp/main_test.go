package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sean35mm/terran/internal/terran"
)

const handshake = `{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{"roots":{}},"clientInfo":{"name":"test","version":"1"},"_meta":{"extension":true}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
`

func exchange(t *testing.T, input string, report reportFunc) []string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	if report == nil {
		reporter := terran.NewReporter(version)
		report = reporter.Report
	}
	var output strings.Builder
	if err := serve(strings.NewReader(input), &output, report); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output.String(), home) || strings.Contains(output.String(), "private-marker") {
		t.Fatal("response exposed private input")
	}
	lines := strings.Split(strings.TrimSuffix(output.String(), "\n"), "\n")
	for _, line := range lines {
		if !json.Valid([]byte(line)) || !strings.Contains(line, `"jsonrpc":"2.0"`) {
			t.Fatalf("invalid stdio response: %s", line)
		}
	}
	return lines
}

func TestFleetStatus(t *testing.T) {
	lines := exchange(t, handshake+`{"jsonrpc":"2.0","method":"notifications/unknown"}
{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"progressToken":1}}}
{"jsonrpc":"2.0","id":"read","method":"tools/call","params":{"name":"fleet_status","arguments":{"refresh":true},"_meta":{"progressToken":2}}}
`, nil)
	if len(lines) != 3 || !strings.Contains(lines[0], `"protocolVersion":"2025-06-18"`) || !strings.Contains(lines[0], `"capabilities":{"tools":{}}`) {
		t.Fatalf("handshake: %v", lines)
	}
	var list struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &list); err != nil || len(list.Result.Tools) != 1 || list.Result.Tools[0].Name != "fleet_status" {
		t.Fatalf("tools/list: %s", lines[1])
	}
	var call struct {
		ID     string `json:"id"`
		Result struct {
			StructuredContent json.RawMessage `json:"structuredContent"`
			Content           []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[2]), &call); err != nil || call.ID != "read" {
		t.Fatalf("tools/call: %s", lines[2])
	}
	r := call.Result
	if !object(r.StructuredContent) || len(r.Content) != 1 || r.Content[0].Type != "text" || r.Content[0].Text != string(r.StructuredContent) {
		t.Fatalf("report and text differ: %s", lines[2])
	}
}

func TestProtocolErrors(t *testing.T) {
	for _, args := range []string{`{"device_ids":null}`, `{"device_ids":[],"device_ids":["local"]}`} {
		lines := exchange(t, handshake+`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"fleet_status","arguments":`+args+`,"_meta":{"extension":null}}}`+"\n", nil)
		if len(lines) != 2 || !strings.Contains(lines[1], `"id":7`) || !strings.Contains(lines[1], `"text":"invalid_request"`) {
			t.Fatalf("expected a correlated argument error: %v", lines)
		}
	}
	lines := exchange(t, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}
`+handshake+`not-json
{"jsonrpc":"2.0","id":2,"method":"ping","method":"tools/list"}
{"jsonrpc":"2.0","id":3,"method":"private-marker"}
{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"private-marker"}}
{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"fleet_status","extra":"private-marker"}}
{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"fleet_status","arguments":{"command":"private-marker"}}}
`, nil)
	want := []string{`"code":-32002`, `"id":0`, `"code":-32700`, `"code":-32600`, `"code":-32601`, `"code":-32602`, `"code":-32602`, `"isError":true`}
	if len(lines) != len(want) {
		t.Fatalf("responses: %v", lines)
	}
	for i, fragment := range want {
		if !strings.Contains(lines[i], fragment) {
			t.Errorf("want %s in %s", fragment, lines[i])
		}
	}
	if err := serve(strings.NewReader(strings.Repeat("x", maxMessage+1)), io.Discard, nil); err == nil {
		t.Fatal("accepted oversized line")
	}
}

func TestCancelWhileBusy(t *testing.T) {
	var input strings.Builder
	input.WriteString(handshake)
	for i := 1; i <= maxCalls+1; i++ {
		fmt.Fprintf(&input, `{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"fleet_status"}}`+"\n", i)
	}
	input.WriteString(`{"jsonrpc":"2.0","id":"1","method":"ping"}` + "\n")
	for i := 1; i <= maxCalls; i++ {
		fmt.Fprintf(&input, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":%d}}`+"\n", i)
	}
	lines := exchange(t, input.String(), func(ctx context.Context, args json.RawMessage) (terran.Report, error) {
		if string(args) != "{}" {
			t.Errorf("omitted arguments: %s", args)
		}
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
			t.Error("call did not receive cancellation")
		}
		return terran.Report{}, ctx.Err()
	})
	if len(lines) != 3 || !strings.Contains(lines[1], `"code":-32000`) || !strings.Contains(lines[2], `"result":{}`) {
		t.Fatalf("expected initialization, busy and ping only: %v", lines)
	}
}
