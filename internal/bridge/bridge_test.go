package bridge_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/motodigitalguru-beep/ai-tresor-mcp/internal/bridge"
	"github.com/motodigitalguru-beep/ai-tresor-mcp/internal/desktopfake"
)

func TestQueueRejectsBlankFields(t *testing.T) {
	q := bridge.NewQueue(t.TempDir())
	if _, err := q.CreateAction("", "Codex", "Login"); err == nil {
		t.Fatal("blank entry id must fail")
	}
	if _, err := q.CreateAction("entry", "", "Login"); err == nil {
		t.Fatal("blank tool must fail")
	}
	if _, err := q.CreateAction("entry", "Codex", " "); err == nil {
		t.Fatal("blank purpose must fail")
	}
	if _, err := q.CreateCommand("entry", "Codex", "x", "ls", ""); err == nil {
		t.Fatal("command without public key must fail")
	}
}

func TestQueueWaitAndPermissions(t *testing.T) {
	dir := t.TempDir()
	q := bridge.NewQueue(dir)
	r, err := q.CreateAction("api", "Codex", "API test")
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(dir, r.ID+".json")); err != nil || (info.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/') {
		t.Fatalf("request file must be private: %v %v", info.Mode(), err)
	}
	if _, err := q.Wait(r.ID, 50*time.Millisecond, 10*time.Millisecond); err == nil {
		t.Fatal("wait must time out while pending")
	}
	go func() {
		time.Sleep(30 * time.Millisecond)
		_ = desktopfake.Resolve(q, r.ID, bridge.StatusApproved, "grant:x")
	}()
	done, err := q.Wait(r.ID, 2*time.Second, 10*time.Millisecond)
	if err != nil || done.Status != bridge.StatusApproved {
		t.Fatalf("wait: %+v %v", done, err)
	}
}

func TestQueueIgnoresForeignFiles(t *testing.T) {
	dir := t.TempDir()
	q := bridge.NewQueue(dir)
	_ = os.WriteFile(filepath.Join(dir, "abc.json"), []byte(`{"id":"def","status":"pending"}`), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "0a.json"), []byte(`broken`), 0o600)
	pending, err := q.ListPending()
	if err != nil || len(pending) != 0 {
		t.Fatalf("foreign files must be skipped: %+v %v", pending, err)
	}
}

func TestSealOnlyOpensWithMatchingKeyAndID(t *testing.T) {
	key, pub, err := bridge.NewSealKey()
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := desktopfake.Seal(pub, "abc123", bridge.Payload{Secret: "secret-123", Username: "bot"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sealed, "secret") {
		t.Fatal("sealed value contains plaintext")
	}
	got, err := bridge.Open(key, "abc123", sealed)
	if err != nil || got.Secret != "secret-123" || got.Username != "bot" {
		t.Fatalf("open: %+v %v", got, err)
	}
	other, _, _ := bridge.NewSealKey()
	if _, err := bridge.Open(other, "abc123", sealed); err == nil {
		t.Fatal("a foreign key must not open the value")
	}
	if _, err := bridge.Open(key, "other", sealed); err == nil {
		t.Fatal("the value must not be movable to another request")
	}
}
