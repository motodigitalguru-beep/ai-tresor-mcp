package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
)

// LocalEndpoint reads port and token that the desktop app writes on start to
// <UserConfigDir>/ki-tresor/localapi.json. Read fresh on every call: after a
// restart of the app both have changed. The endpoint only listens on
// 127.0.0.1.
func LocalEndpoint() (string, string, bool) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", "", false
	}
	raw, err := os.ReadFile(filepath.Join(base, "ki-tresor", "localapi.json"))
	if err != nil {
		return "", "", false
	}
	var d struct {
		Port  json.Number `json:"port"`
		Token string      `json:"token"`
	}
	if json.Unmarshal(raw, &d) != nil || d.Token == "" {
		return "", "", false
	}
	port, err := strconv.Atoi(d.Port.String())
	if err != nil || port <= 0 || port > 65535 {
		return "", "", false
	}
	return fmt.Sprintf("http://127.0.0.1:%d", port), d.Token, true
}

func (s *Server) callApp(path, method string, payload any) map[string]any {
	client := &http.Client{Timeout: appTimeout}
	for attempt := 1; attempt <= 2; attempt++ {
		base, token, ok := s.endpoint()
		if !ok {
			return map[string]any{"fehler": "app_nicht_erreichbar", "hinweis": "The AI Tresor desktop app is not running. Ask the human to start and unlock it."}
		}
		var body io.Reader
		if payload != nil {
			b, _ := json.Marshal(payload)
			body = bytes.NewReader(b)
		}
		req, err := http.NewRequest(method, base+path, body)
		if err != nil {
			return map[string]any{"fehler": err.Error()}
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return map[string]any{"fehler": "app_nicht_erreichbar", "hinweis": err.Error()}
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		// The app creates a new token on every start: read it once more.
		if resp.StatusCode == http.StatusUnauthorized && attempt == 1 {
			continue
		}
		var out map[string]any
		if json.Unmarshal(raw, &out) == nil && out != nil {
			return out
		}
		hint := string(raw)
		if len(hint) > 300 {
			hint = hint[:300]
		}
		return map[string]any{"fehler": fmt.Sprintf("http_%d", resp.StatusCode), "hinweis": hint}
	}
	return map[string]any{"fehler": "unauthorized"}
}
