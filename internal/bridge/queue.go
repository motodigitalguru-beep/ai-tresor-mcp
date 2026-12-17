// Package bridge is the agent side of the AI Tresor approval queue.
//
// Every request is a small JSON file in <UserConfigDir>/ki-tresor/bridge.
// The AI Tresor desktop app watches that folder, shows an approval card to the
// human and writes the decision back into the same file. This package only
// creates requests and reads decisions. Approving, denying and sealing values
// happen inside the desktop app and are not part of this repository.
package bridge

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	StatusPending  = "pending"
	StatusApproved = "approved"
	StatusDenied   = "denied"

	// KindAction: the agent wants to do something (handlung_ausfuehren). The
	// app inserts the secret itself; it never leaves the app.
	KindAction = "action"
	// KindCommand: the value goes encrypted to exactly one local command.
	KindCommand = "command"
	// KindFile: an attachment goes encrypted to exactly the waiting process.
	KindFile = "file"
	// KindTOTP: the current 2FA code goes encrypted to the waiting process.
	// The 2FA seed stays in the app.
	KindTOTP = "totp"
)

// validID only admits IDs as newID creates them, so an ID can never point to
// another file ("sub/x", "../x").
var validID = regexp.MustCompile(`^[0-9a-f]{1,32}$`)

// Request is one approval request as stored in the queue folder.
type Request struct {
	ID      string `json:"id"`
	EntryID string `json:"entry_id"`
	Tool    string `json:"tool"`
	Purpose string `json:"purpose"`
	Kind    string `json:"kind,omitempty"`
	// Command: the command that receives the value (KindCommand only).
	Command string `json:"command,omitempty"`
	// Attachment: name of the attachment (KindFile only).
	Attachment string `json:"attachment,omitempty"`
	// PubKey: one-time public key of the waiting process.
	PubKey string `json:"pubkey,omitempty"`
	// Sealed: after approval, the encrypted value, readable only for PubKey.
	Sealed     string    `json:"sealed,omitempty"`
	Status     string    `json:"status"`
	Message    string    `json:"message,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	ResolvedAt time.Time `json:"resolved_at,omitempty"`
}

// Queue is the request folder shared with the desktop app.
type Queue struct {
	dir string
}

// DefaultDir is the folder the desktop app watches.
func DefaultDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "ki-tresor", "bridge"), nil
}

func NewQueue(dir string) Queue {
	return Queue{dir: dir}
}

// Dir returns the queue folder (used by tests that play the desktop app).
func (q Queue) Dir() string { return q.dir }

func (q Queue) newRequest(entryID, tool, purpose, kind string) (Request, error) {
	entryID = clean(entryID)
	tool = clean(tool)
	purpose = clean(purpose)
	if entryID == "" {
		return Request{}, errors.New("entry id is required")
	}
	if tool == "" {
		return Request{}, errors.New("tool is required")
	}
	if purpose == "" {
		return Request{}, errors.New("purpose is required")
	}
	return Request{
		ID:        newID(),
		EntryID:   entryID,
		Tool:      tool,
		Purpose:   purpose,
		Kind:      kind,
		Status:    StatusPending,
		CreatedAt: time.Now().UTC(),
	}, nil
}

// CreateAction creates an action request (zugang_anfragen). After approval the
// app inserts the secret itself and copies nothing.
func (q Queue) CreateAction(entryID, tool, purpose string) (Request, error) {
	request, err := q.newRequest(entryID, tool, purpose, KindAction)
	if err != nil {
		return Request{}, err
	}
	return request, q.write(request)
}

// CreateCommand creates a request whose value goes encrypted to one command.
// pubKey comes from NewSealKey.
func (q Queue) CreateCommand(entryID, tool, purpose, command, pubKey string) (Request, error) {
	command = clean(command)
	if command == "" {
		return Request{}, errors.New("command is required")
	}
	if pubKey == "" {
		return Request{}, errors.New("public key is required")
	}
	request, err := q.newRequest(entryID, tool, purpose, KindCommand)
	if err != nil {
		return Request{}, err
	}
	request.Command = command
	request.PubKey = pubKey
	return request, q.write(request)
}

// CreateFile creates a request for an attachment of an entry.
func (q Queue) CreateFile(entryID, attachment, tool, purpose, pubKey string) (Request, error) {
	attachment = clean(attachment)
	if attachment == "" {
		return Request{}, errors.New("attachment is required")
	}
	if pubKey == "" {
		return Request{}, errors.New("public key is required")
	}
	request, err := q.newRequest(entryID, tool, purpose, KindFile)
	if err != nil {
		return Request{}, err
	}
	request.Attachment = attachment
	request.PubKey = pubKey
	return request, q.write(request)
}

// CreateTOTP creates a request for the current 2FA code.
func (q Queue) CreateTOTP(entryID, tool, purpose, pubKey string) (Request, error) {
	if pubKey == "" {
		return Request{}, errors.New("public key is required")
	}
	request, err := q.newRequest(entryID, tool, purpose, KindTOTP)
	if err != nil {
		return Request{}, err
	}
	request.PubKey = pubKey
	return request, q.write(request)
}

// Consume removes the request once the waiting process has read the value.
func (q Queue) Consume(id string) error {
	if !validID.MatchString(id) {
		return errors.New("invalid request id")
	}
	return os.Remove(q.path(id))
}

// ListPending returns all requests that are still waiting for a decision.
func (q Queue) ListPending() ([]Request, error) {
	requests, err := q.listAll()
	if err != nil {
		return nil, err
	}
	pending := make([]Request, 0, len(requests))
	for _, request := range requests {
		if request.Status == StatusPending {
			pending = append(pending, request)
		}
	}
	return pending, nil
}

// Get reads one request.
func (q Queue) Get(id string) (Request, error) {
	id = clean(id)
	if id == "" {
		return Request{}, errors.New("request id is required")
	}
	if !validID.MatchString(id) {
		return Request{}, errors.New("invalid request id")
	}
	return readRequest(q.path(id), id)
}

// Wait polls until the request is decided or the timeout has passed.
func (q Queue) Wait(id string, timeout, interval time.Duration) (Request, error) {
	deadline := time.Now().Add(timeout)
	for {
		request, err := q.Get(id)
		if err != nil {
			return Request{}, err
		}
		if request.Status != StatusPending {
			return request, nil
		}
		if time.Now().After(deadline) {
			return Request{}, errors.New("timed out waiting for approval")
		}
		time.Sleep(interval)
	}
}

// readRequest requires the ID inside the file to match the file name.
// Otherwise a card could show something other than what the approval loads.
func readRequest(path, id string) (Request, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return Request{}, err
	}
	if !info.Mode().IsRegular() {
		return Request{}, errors.New("request is not a regular file")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return Request{}, err
	}
	var request Request
	if err := json.Unmarshal(raw, &request); err != nil {
		return Request{}, err
	}
	if request.ID != id {
		return Request{}, errors.New("request id does not match file name")
	}
	return request, nil
}

func (q Queue) listAll() ([]Request, error) {
	if err := os.MkdirAll(q.dir, 0o700); err != nil {
		return nil, err
	}
	files, err := filepath.Glob(filepath.Join(q.dir, "*.json"))
	if err != nil {
		return nil, err
	}
	requests := make([]Request, 0, len(files))
	for _, file := range files {
		id := strings.TrimSuffix(filepath.Base(file), ".json")
		if !validID.MatchString(id) {
			continue
		}
		// Skip broken or foreign files instead of hiding every request.
		request, err := readRequest(file, id)
		if err != nil {
			continue
		}
		requests = append(requests, request)
	}
	sort.Slice(requests, func(i, j int) bool {
		return requests[i].CreatedAt.After(requests[j].CreatedAt)
	})
	return requests, nil
}

func (q Queue) write(request Request) error {
	if !validID.MatchString(request.ID) {
		return errors.New("invalid request id")
	}
	payload, err := json.MarshalIndent(request, "", "  ")
	if err != nil {
		return err
	}
	// Write atomically: the waiting agent polls the file every second and must
	// never read a half-written state.
	return WriteAtomic(q.path(request.ID), append(payload, '\n'))
}

func (q Queue) path(id string) string {
	// Only call with a checked ID (validID).
	return filepath.Join(q.dir, id+".json")
}

func clean(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func newID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

// WriteAtomic writes raw to path via a temporary file in the same folder and
// a rename, with permissions 0600.
func WriteAtomic(path string, raw []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	ok = true
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}
