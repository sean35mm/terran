// Command terran-mcp serves the read-only Terran report over MCP stdio.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"sync"
	"unicode/utf8"

	"github.com/sean35mm/terran/internal/terran"
)

var version = "dev"

const (
	maxMessage = 1 << 20
	maxCalls   = 8
)

func main() {
	reporter := terran.NewReporter(version)
	if err := serve(os.Stdin, os.Stdout, reporter.Report); err != nil {
		os.Exit(1)
	}
}

type reportFunc func(context.Context, json.RawMessage) (terran.Report, error)

type session struct {
	report      reportFunc
	initialized bool
	ready       bool
	workers     sync.WaitGroup

	// Dispatch and completion serialize writes and changes to active. Only
	// the report runs concurrently, so a busy server can still cancel calls.
	mu       sync.Mutex
	active   map[any]context.CancelFunc
	out      *json.Encoder
	writeErr error
}

func serve(in io.Reader, out io.Writer, report reportFunc) error {
	s := session{report: report, active: make(map[any]context.CancelFunc), out: json.NewEncoder(out)}
	lines := bufio.NewScanner(in)
	lines.Buffer(nil, maxMessage)
	for lines.Scan() {
		s.mu.Lock()
		if s.writeErr == nil {
			s.handle(lines.Bytes())
		}
		failed := s.writeErr != nil
		s.mu.Unlock()
		if failed {
			break
		}
	}
	s.workers.Wait()
	if lines.Err() != nil {
		return lines.Err()
	}
	return s.writeErr
}

func (s *session) reply(id, result any) {
	s.writeErr = s.out.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

func (s *session) fail(id any, code int, message string) {
	s.writeErr = s.out.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": message}})
}

// Preserve integer precision and distinguish numeric IDs from string IDs.
func requestID(raw json.RawMessage) any {
	var n int64
	var str string
	switch {
	case len(raw) == 0 || string(raw) == "null":
		return nil
	case json.Unmarshal(raw, &n) == nil:
		return n
	case json.Unmarshal(raw, &str) == nil:
		return str
	}
	return nil
}

type metadata struct {
	Meta json.RawMessage `json:"_meta"`
}

func object(raw json.RawMessage) bool { return len(raw) > 0 && raw[0] == '{' }

func metadataOnly(params json.RawMessage) bool {
	var p metadata
	return terran.DecodeObject(params, &p) == nil && (p.Meta == nil || object(p.Meta))
}

func (s *session) handle(line []byte) {
	var req struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params"`
	}
	if !utf8.Valid(line) || !json.Valid(line) {
		s.fail(nil, -32700, "Parse error")
		return
	}
	if terran.DecodeObject(line, &req) != nil || req.JSONRPC != "2.0" || req.Method == "" {
		s.fail(nil, -32600, "Invalid request")
		return
	}
	if req.Params == nil {
		req.Params = json.RawMessage(`{}`)
	}
	if req.ID == nil {
		s.notify(req.Method, req.Params)
		return
	}
	id := requestID(req.ID)
	if id == nil || s.active[id] != nil {
		s.fail(nil, -32600, "Invalid request")
		return
	}
	if !s.ready && req.Method != "initialize" && req.Method != "ping" {
		s.fail(id, -32002, "Not initialized")
		return
	}
	switch req.Method {
	case "initialize":
		var p struct {
			Meta         json.RawMessage `json:"_meta"`
			Protocol     string          `json:"protocolVersion"`
			Capabilities json.RawMessage `json:"capabilities"`
			ClientInfo   json.RawMessage `json:"clientInfo"`
		}
		if s.initialized {
			s.fail(id, -32600, "Already initialized")
			return
		}
		if terran.DecodeObject(req.Params, &p) != nil || p.Protocol == "" ||
			!object(p.ClientInfo) || !object(p.Capabilities) || p.Meta != nil && !object(p.Meta) {
			s.fail(id, -32602, "Invalid params")
			return
		}
		protocol := "2025-11-25"
		if p.Protocol == "2025-06-18" {
			protocol = p.Protocol
		}
		s.initialized = true
		s.reply(id, map[string]any{
			"protocolVersion": protocol,
			"capabilities":    map[string]any{"tools": struct{}{}},
			"serverInfo":      map[string]string{"name": "terran-mcp", "version": version},
		})
	case "ping", "tools/list":
		if !metadataOnly(req.Params) {
			s.fail(id, -32602, "Invalid params")
		} else if req.Method == "ping" {
			s.reply(id, struct{}{})
		} else {
			s.reply(id, map[string]any{"tools": []json.RawMessage{json.RawMessage(fleetTool)}})
		}
	case "tools/call":
		var p struct {
			Meta      json.RawMessage `json:"_meta"`
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if terran.DecodeObject(req.Params, &p) != nil || p.Name != "fleet_status" || p.Meta != nil && !object(p.Meta) {
			s.fail(id, -32602, "Expected fleet_status")
			return
		}
		if p.Arguments == nil {
			p.Arguments = json.RawMessage(`{}`)
		}
		if !object(p.Arguments) {
			s.fail(id, -32602, "Expected arguments object")
			return
		}
		if len(s.active) >= maxCalls {
			s.fail(id, -32000, "Too many active calls")
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		s.active[id] = cancel
		s.workers.Add(1)
		go s.call(ctx, id, p.Arguments)
	default:
		s.fail(id, -32601, "Method not found")
	}
}

func (s *session) notify(method string, params json.RawMessage) {
	switch method {
	case "notifications/initialized":
		if s.initialized && metadataOnly(params) {
			s.ready = true
		}
	case "notifications/cancelled":
		var p struct {
			Meta   json.RawMessage `json:"_meta"`
			ID     json.RawMessage `json:"requestId"`
			Reason string          `json:"reason"`
		}
		if terran.DecodeObject(params, &p) == nil && (p.Meta == nil || object(p.Meta)) {
			if cancel := s.active[requestID(p.ID)]; cancel != nil {
				cancel()
			}
		}
	}
}

func (s *session) call(ctx context.Context, id any, args json.RawMessage) {
	defer s.workers.Done()
	report, err := s.report(ctx, args)
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.active[id]()
	delete(s.active, id)
	if ctx.Err() != nil || s.writeErr != nil {
		return
	}
	result := make(map[string]any)
	var text string
	if err != nil {
		// The reporter returns only stable, public reason codes.
		result["isError"] = true
		text = err.Error()
	} else {
		data, err := json.Marshal(report)
		if err != nil {
			s.fail(id, -32603, "Internal error")
			return
		}
		result["structuredContent"] = json.RawMessage(data)
		text = string(data)
	}
	result["content"] = []map[string]string{{"type": "text", "text": text}}
	s.reply(id, result)
}
