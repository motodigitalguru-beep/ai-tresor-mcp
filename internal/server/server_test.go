package server

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/motodigitalguru-beep/ai-tresor-mcp/internal/bridge"
	"github.com/motodigitalguru-beep/ai-tresor-mcp/internal/desktopfake"
)

type syncBuf struct {
	mu sync.Mutex
	b  strings.Builder
}

func (w *syncBuf) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}

func (w *syncBuf) lines(t *testing.T) map[string]map[string]any {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := map[string]map[string]any{}
	sc := bufio.NewScanner(strings.NewReader(w.b.String()))
	for sc.Scan() {
		var m map[string]any
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			t.Fatalf("non-JSON line on stdout: %q", sc.Text())
		}
		id, _ := json.Marshal(m["id"])
		out[string(id)] = m
	}
	return out
}

func newTestServer(t *testing.T, endpoint func() (string, string, bool)) (*Server, *syncBuf, bridge.Queue) {
	q := bridge.NewQueue(t.TempDir())
	buf := &syncBuf{}
	if endpoint == nil {
		endpoint = func() (string, string, bool) { return "", "", false }
	}
	return &Server{out: buf, queue: q, version: "test", endpoint: endpoint, wait: 3 * time.Second, poll: 20 * time.Millisecond}, buf, q
}

func TestHandshakeAndToolList(t *testing.T) {
	s, buf, _ := newTestServer(t, nil)
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"does_not_exist"}`,
		`not json`,
	}, "\n") + "\n"
	if err := s.Serve(strings.NewReader(in)); err != nil {
		t.Fatal(err)
	}
	got := buf.lines(t)
	if len(got) != 4 {
		t.Fatalf("expected 4 answers (no answer to the notification), got %d: %v", len(got), got)
	}
	init := got["1"]["result"].(map[string]any)
	if init["protocolVersion"] != "2025-03-26" {
		t.Fatalf("client protocol version not taken over: %v", init["protocolVersion"])
	}
	tools := got["2"]["result"].(map[string]any)["tools"].([]any)
	names := []string{}
	for _, tl := range tools {
		m := tl.(map[string]any)
		names = append(names, m["name"].(string))
		if m["description"] == "" || m["inputSchema"] == nil || m["annotations"] == nil {
			t.Fatalf("incomplete tool definition: %v", m)
		}
	}
	want := "zugang_anfragen,anfrage_status,zugaenge_auflisten,handlung_ausfuehren,zwei_faktor_code,anhang_anfragen,befehl_mit_zugang,offene_anfragen"
	if strings.Join(names, ",") != want {
		t.Fatalf("tools: %v", names)
	}
	if got["3"]["error"] == nil || got["null"]["error"] == nil {
		t.Fatal("unknown method and parse error must return errors")
	}
}

func TestRequestLandsAsActionInQueue(t *testing.T) {
	s, _, q := newTestServer(t, nil)
	res := s.CallTool("zugang_anfragen", map[string]any{
		"zugang_id": "client-wordpress", "zweck": "Create post\nwith line break", "werkzeug": "Claude", "warten": false,
	})
	id, _ := res["anfrage_id"].(string)
	req, err := q.Get(id)
	if err != nil {
		t.Fatalf("request not in queue: %v (%v)", err, res)
	}
	if req.Kind != bridge.KindAction || req.EntryID != "client-wordpress" || req.Tool != "Claude" {
		t.Fatalf("wrong request: %+v", req)
	}
	if strings.ContainsAny(req.Purpose, "\n\r") {
		t.Fatalf("control characters in purpose: %q", req.Purpose)
	}
	if st := s.CallTool("anfrage_status", map[string]any{"anfrage_id": id}); st["status"] != "offen" {
		t.Fatalf("status: %v", st)
	}
	if open := s.CallTool("offene_anfragen", nil); open["anzahl"] != 1 {
		t.Fatalf("open requests: %v", open)
	}
	if res := s.CallTool("anfrage_status", map[string]any{"anfrage_id": "../etc/passwd"}); res["fehler"] == nil {
		t.Fatal("path-like request IDs must be rejected")
	}
}

func waitPending(t *testing.T, q bridge.Queue, kind string) bridge.Request {
	t.Helper()
	for i := 0; i < 200; i++ {
		pending, _ := q.ListPending()
		for _, r := range pending {
			if r.Kind == kind {
				return r
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no pending %s request", kind)
	return bridge.Request{}
}

func TestWaitsForApprovalAndReturnsOnlyGrantID(t *testing.T) {
	s, _, q := newTestServer(t, nil)
	done := make(chan map[string]any)
	go func() { done <- s.CallTool("zugang_anfragen", map[string]any{"zugang_id": "x", "zweck": "Test"}) }()
	r := waitPending(t, q, bridge.KindAction)
	if err := desktopfake.Resolve(q, r.ID, bridge.StatusApproved, "grant:abc123"); err != nil {
		t.Fatal(err)
	}
	res := <-done
	if res["status"] != "erlaubt" || res["grant_id"] != "abc123" {
		t.Fatalf("answer: %v", res)
	}
}

func TestActionGoesThroughAppAndMarksThirdPartyData(t *testing.T) {
	var gotAuth, gotPath string
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotPath = r.Header.Get("Authorization"), r.URL.Path
		_, _ = w.Write([]byte(`{"type":"target_response_data","status":200,"body":"ok"}`))
	}))
	defer app.Close()
	s, _, _ := newTestServer(t, func() (string, string, bool) { return app.URL, "tok", true })
	res := s.CallTool("handlung_ausfuehren", map[string]any{"grant_id": "g", "zugang_id": "z", "pfad": "/x"})
	if gotAuth != "Bearer tok" || gotPath != "/v1/actions" {
		t.Fatalf("call to app wrong: %q %q", gotAuth, gotPath)
	}
	if res["hinweis"] == nil {
		t.Fatalf("third-party data hint missing: %v", res)
	}
}

func TestWithoutAppHonestError(t *testing.T) {
	s, _, _ := newTestServer(t, nil)
	if res := s.CallTool("zugaenge_auflisten", nil); res["fehler"] != "app_nicht_erreichbar" {
		t.Fatalf("expected app_nicht_erreichbar, got %v", res)
	}
}

func TestCommandGetsSecretOutputIsRedacted(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses /bin/sh")
	}
	s, _, q := newTestServer(t, nil)
	card := make(chan bridge.Request, 1)
	go func() {
		r := waitPending(t, q, bridge.KindCommand)
		card <- r
		_ = desktopfake.ResolveSealed(q, r.ID, bridge.Payload{Secret: "very-secret-123", Name: "Hoster", Username: "w0123", URL: "https://example.com"})
	}()
	res := s.CallTool("befehl_mit_zugang", map[string]any{
		"zugang_id": "hoster", "zweck": "Check PHP version", "werkzeug": "Codex",
		"befehl": []any{"/bin/sh", "-c", `read s; echo "len=${#s} user=$KI_TRESOR_USERNAME"; echo "$s"; echo "$s" >&2; exit 3`},
	})
	r := <-card
	if !strings.Contains(r.Command, "/bin/sh") || r.Tool != "Codex" || r.Purpose != "Check PHP version" || r.PubKey == "" {
		t.Fatalf("card does not show the command: %+v", r)
	}
	out, _ := res["ausgabe"].(string)
	errOut, _ := res["fehlerausgabe"].(string)
	if res["status"] != "ausgefuehrt" || res["exit_code"] != 3 {
		t.Fatalf("expected executed with exit 3: %+v", res)
	}
	if !strings.Contains(out, "len=15 user=w0123") {
		t.Fatalf("command did not get the secret: %q", out)
	}
	if strings.Contains(out+errOut, "very-secret-123") {
		t.Fatalf("secret in output: %q / %q", out, errOut)
	}
	if _, err := q.Get(r.ID); err == nil {
		t.Fatal("request must be consumed after hand-over")
	}
}

func TestCommandDeniedDoesNotRun(t *testing.T) {
	s, _, q := newTestServer(t, nil)
	go func() {
		r := waitPending(t, q, bridge.KindCommand)
		_ = desktopfake.Resolve(q, r.ID, bridge.StatusDenied, "no")
	}()
	res := s.CallTool("befehl_mit_zugang", map[string]any{
		"zugang_id": "x", "zweck": "Test", "befehl": []any{"/bin/sh", "-c", "echo ran"},
	})
	if res["status"] != "abgelehnt" || res["ausgabe"] != nil {
		t.Fatalf("denied must not run anything: %+v", res)
	}
}

func TestCommandValidatesInput(t *testing.T) {
	s, _, q := newTestServer(t, nil)
	for _, a := range []map[string]any{
		{"zugang_id": "x", "zweck": "Test"},
		{"zugang_id": "x", "zweck": "Test", "befehl": []any{}},
		{"zugang_id": "x", "zweck": "Test", "befehl": "echo hello"},
		{"zugang_id": "x", "befehl": []any{"echo"}},
		{"zugang_id": "x", "zweck": "Test", "befehl": []any{"echo", 3}},
	} {
		if res := s.CallTool("befehl_mit_zugang", a); res["fehler"] == nil {
			t.Fatalf("expected error for %v, got %+v", a, res)
		}
	}
	if open, _ := q.ListPending(); len(open) != 0 {
		t.Fatalf("invalid input must not create a card: %+v", open)
	}
}

func TestTwoFactorCodeOnlyReturnsCode(t *testing.T) {
	s, _, q := newTestServer(t, nil)
	go func() {
		r := waitPending(t, q, bridge.KindTOTP)
		_ = desktopfake.ResolveSealed(q, r.ID, bridge.Payload{Code: "123456", CodeValidFor: 20})
	}()
	res := s.CallTool("zwei_faktor_code", map[string]any{"zugang_id": "plesk", "zweck": "Login"})
	if res["status"] != "erlaubt" || res["code"] != "123456" {
		t.Fatalf("2FA: %+v", res)
	}
}

func TestAttachmentPrivateCopy(t *testing.T) {
	s, _, q := newTestServer(t, nil)
	go func() {
		r := waitPending(t, q, bridge.KindFile)
		_ = desktopfake.ResolveSealed(q, r.ID, bridge.Payload{FileName: "../contract.pdf", FileMime: "application/pdf", FileData: []byte("%PDF")})
	}()
	res := s.CallTool("anhang_anfragen", map[string]any{"zugang_id": "c", "anhang": "contract.pdf", "zweck": "Check term"})
	path, _ := res["pfad"].(string)
	if res["status"] != "erlaubt" || !strings.HasSuffix(path, "contract.pdf") || strings.Contains(path, "..") {
		t.Fatalf("attachment: %+v", res)
	}
}

func TestMaskWriterAcrossWrites(t *testing.T) {
	var b strings.Builder
	m := newMaskWriter(&b, "secret")
	_, _ = m.Write([]byte("a sec"))
	_, _ = m.Write([]byte("ret b secre"))
	m.Flush()
	if strings.Contains(b.String(), "secret") || !strings.HasSuffix(b.String(), "secre") {
		t.Fatalf("mask: %q", b.String())
	}
}
