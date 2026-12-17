// Package server is the MCP server of the AI Tresor bridge.
//
// The server knows NO secrets. It writes approval requests into the queue of
// the AI Tresor desktop app and reads the decision back. Actions run through
// the local endpoint of the desktop app, which inserts the secret itself.
//
// Protocol: MCP over stdio (JSON-RPC 2.0, one message per line). stdout is the
// protocol channel; nothing else may write there.
package server

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"sync"
	"time"

	"github.com/motodigitalguru-beep/ai-tresor-mcp/internal/bridge"
)

const (
	Name = "ai-tresor"

	maxWait      = 300 * time.Second // longer only blocks the agent
	appTimeout   = 40 * time.Second  // a real target service may sit behind the app
	pollInterval = time.Second
)

// Supported protocol versions, newest first. If the client asks for one of
// them, we answer with exactly that one; otherwise with the newest.
var protocolVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

// Instructions are sent to the client on initialize.
const Instructions = "AI Tresor releases credentials only after a human approves each request in the AI Tresor desktop app. " +
	"You never see passwords, API keys or 2FA seeds. Never ask for credentials in the chat."

type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Server is one MCP session on stdio.
type Server struct {
	out     io.Writer
	mu      sync.Mutex
	queue   bridge.Queue
	version string
	// Replaceable for tests.
	endpoint func() (string, string, bool)
	wait     time.Duration
	poll     time.Duration
}

// New creates a server that talks to the real desktop app.
func New(version string) (*Server, error) {
	dir, err := bridge.DefaultDir()
	if err != nil {
		return nil, err
	}
	// Copies whose deletion an earlier server process did not live to see.
	cleanUpOldCopies(fileLifetime)
	return &Server{
		out:      os.Stdout,
		queue:    bridge.NewQueue(dir),
		version:  version,
		endpoint: LocalEndpoint,
		wait:     maxWait,
		poll:     pollInterval,
	}, nil
}

// Serve reads JSON-RPC messages from in until EOF.
func (s *Server) Serve(in io.Reader) error {
	reader := bufio.NewReaderSize(in, 1<<20)
	var wg sync.WaitGroup
	for {
		line, err := reader.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			var msg rpcMessage
			if jerr := json.Unmarshal(line, &msg); jerr != nil {
				s.send(map[string]any{"jsonrpc": "2.0", "id": nil, "error": rpcError{-32700, "Parse error"}})
			} else if msg.Method != "" {
				// Every request on its own: a tool waiting for approval must
				// not block ping and friends.
				wg.Add(1)
				go func(m rpcMessage) {
					defer wg.Done()
					s.handle(m)
				}(msg)
			}
		}
		if err != nil {
			wg.Wait()
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

func (s *Server) send(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = s.out.Write(append(b, '\n'))
}

func (s *Server) reply(id json.RawMessage, result any) {
	s.send(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

func (s *Server) fail(id json.RawMessage, code int, msg string) {
	s.send(map[string]any{"jsonrpc": "2.0", "id": id, "error": rpcError{code, msg}})
}

func (s *Server) handle(m rpcMessage) {
	isNotification := len(m.ID) == 0 || string(m.ID) == "null"
	switch m.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(m.Params, &p)
		version := protocolVersions[0]
		for _, v := range protocolVersions {
			if v == p.ProtocolVersion {
				version = v
			}
		}
		s.reply(m.ID, map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": Name, "title": "AI Tresor", "version": s.version},
			"instructions":    Instructions,
		})
	case "ping":
		s.reply(m.ID, map[string]any{})
	case "tools/list":
		s.reply(m.ID, map[string]any{"tools": Tools()})
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(m.Params, &p); err != nil {
			s.fail(m.ID, -32602, "Invalid params")
			return
		}
		result := s.CallTool(p.Name, p.Arguments)
		text, _ := json.MarshalIndent(result, "", " ")
		s.reply(m.ID, map[string]any{
			"content": []map[string]any{{"type": "text", "text": string(text)}},
			"isError": false,
		})
	default:
		if !isNotification {
			s.fail(m.ID, -32601, "Method not found: "+m.Method)
		}
	}
}
