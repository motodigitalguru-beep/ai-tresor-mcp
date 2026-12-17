package server

// Tools whose result is handed over encrypted (bridge.Open): a command that
// receives the secret, the current 2FA code, an attachment. The server holds
// the value only in memory on its way to the command or file; only redacted
// output, the short-lived code or a file path go back to the agent.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/motodigitalguru-beep/ai-tresor-mcp/internal/bridge"
)

const (
	commandRuntime = 10 * time.Minute
	outputMax      = 64 << 10
	fileLifetime   = 15 * time.Minute
	fileDirPattern = "ki-tresor-datei-"
	maxFileName    = 120
)

var errDenied = errors.New("access denied")

func fetchCode(q bridge.Queue, entry, tool, purpose string, wait, poll time.Duration) (bridge.Payload, error) {
	key, pub, err := bridge.NewSealKey()
	if err != nil {
		return bridge.Payload{}, err
	}
	req, err := q.CreateTOTP(entry, tool, purpose, pub)
	if err != nil {
		return bridge.Payload{}, err
	}
	payload, err := waitAndOpen(q, req.ID, wait, poll, func(sealed string) (bridge.Payload, error) {
		return bridge.Open(key, req.ID, sealed)
	}, "2FA codes")
	if err != nil {
		return bridge.Payload{}, err
	}
	if payload.Code == "" {
		return bridge.Payload{}, errors.New("no 2FA code received")
	}
	return payload, nil
}

func fetchAttachment(q bridge.Queue, entry, attachment, tool, purpose string, wait, poll time.Duration) (bridge.Payload, error) {
	key, pub, err := bridge.NewSealKey()
	if err != nil {
		return bridge.Payload{}, err
	}
	req, err := q.CreateFile(entry, attachment, tool, purpose, pub)
	if err != nil {
		return bridge.Payload{}, err
	}
	payload, err := waitAndOpen(q, req.ID, wait, poll, func(sealed string) (bridge.Payload, error) {
		return bridge.Open(key, req.ID, sealed)
	}, "attachments")
	if err != nil {
		return bridge.Payload{}, err
	}
	if len(payload.FileData) == 0 {
		return bridge.Payload{}, errors.New("attachment is empty")
	}
	return payload, nil
}

// waitAndOpen waits for the decision and opens the sealed value. The request
// file is consumed after every decision.
func waitAndOpen(q bridge.Queue, id string, wait, poll time.Duration, open func(string) (bridge.Payload, error), what string) (bridge.Payload, error) {
	done, err := q.Wait(id, wait, poll)
	if err != nil {
		return bridge.Payload{}, err
	}
	defer func() { _ = q.Consume(id) }()
	if done.Status != bridge.StatusApproved {
		return bridge.Payload{}, errDenied
	}
	if done.Sealed == "" {
		return bridge.Payload{}, fmt.Errorf("approved, but this AI Tresor version cannot hand over %s. Update the AI Tresor desktop app", what)
	}
	return open(done.Sealed)
}

func (s *Server) commandWithSecret(a map[string]any) map[string]any {
	entry := sanitize(argStr(a, "zugang_id", ""), 80)
	purpose := sanitize(argStr(a, "zweck", ""), 200)
	var command []string
	if list, ok := a["befehl"].([]any); ok {
		for _, x := range list {
			part, ok := x.(string)
			if !ok {
				command = nil
				break
			}
			command = append(command, part)
		}
	}
	total := 0
	for _, part := range command {
		total += len(part)
	}
	if entry == "" || purpose == "" || len(command) == 0 || strings.TrimSpace(command[0]) == "" {
		return map[string]any{"fehler": "zugang_id, zweck and befehl (list of program and arguments) are required."}
	}
	if total > 8000 {
		return map[string]any{"fehler": "The command is too long for the approval card. Write a script to a file and call that."}
	}
	asEnv := argStr(a, "geheimnis_als", "stdin") == "env"

	key, pub, err := bridge.NewSealKey()
	if err != nil {
		return map[string]any{"fehler": err.Error()}
	}
	req, err := s.queue.CreateCommand(entry, toolArg(a), purpose, displayCommand(command), pub)
	if err != nil {
		return map[string]any{"fehler": "Could not create the request: " + err.Error()}
	}
	payload, err := waitAndOpen(s.queue, req.ID, s.wait, s.poll, func(sealed string) (bridge.Payload, error) {
		return bridge.Open(key, req.ID, sealed)
	}, "values to commands")
	switch {
	case err == errDenied:
		return map[string]any{"anfrage_id": req.ID, "status": "abgelehnt", "hinweis": hintDenied}
	case err != nil && strings.Contains(err.Error(), "timed out"):
		return map[string]any{"anfrage_id": req.ID, "status": "abgelaufen", "hinweis": hintTimeout}
	case err != nil && strings.HasPrefix(err.Error(), "approved, but"):
		return map[string]any{"anfrage_id": req.ID, "status": "nicht_ausgefuehrt", "hinweis": "The command did NOT run. " + err.Error() + "."}
	case err != nil:
		return map[string]any{"fehler": "Hand-over failed: " + err.Error()}
	}

	ctx, cancel := context.WithTimeout(context.Background(), commandRuntime)
	defer cancel()
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	out := &limitedBuffer{max: outputMax}
	errOut := &limitedBuffer{max: outputMax}
	// The server's stdin is the protocol channel; the command never gets it.
	err = runWithSecret(cmd, entry, payload, asEnv, strings.NewReader(""), out, errOut)
	result := map[string]any{
		"anfrage_id":    req.ID,
		"status":        "ausgefuehrt",
		"exit_code":     0,
		"ausgabe":       out.String(),
		"fehlerausgabe": errOut.String(),
		"hinweis":       "The secret is redacted in the output. Request again for the next command.",
	}
	var ec exitCodeError
	switch {
	case err == nil:
	case ctx.Err() != nil:
		result["status"] = "abgebrochen"
		result["hinweis"] = "The command ran longer than ten minutes and was stopped."
	case errors.As(err, &ec):
		result["exit_code"] = ec.code
	default:
		result["status"] = "nicht_gestartet"
		result["fehler"] = err.Error()
	}
	return result
}

type exitCodeError struct{ code int }

func (e exitCodeError) Error() string { return fmt.Sprintf("command exited with code %d", e.code) }

// runWithSecret starts cmd with the secret on stdin (default) or in
// KI_TRESOR_SECRET and redacts the secret in both output streams.
func runWithSecret(cmd *exec.Cmd, entryID string, p bridge.Payload, asEnv bool, stdin io.Reader, out, errOut io.Writer) error {
	stdout := newMaskWriter(out, p.Secret)
	stderr := newMaskWriter(errOut, p.Secret)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	env := append(os.Environ(),
		"KI_TRESOR_ENTRY_ID="+entryID,
		"KI_TRESOR_ENTRY_NAME="+p.Name,
		"KI_TRESOR_USERNAME="+p.Username,
		"KI_TRESOR_URL="+p.URL,
	)
	if asEnv {
		cmd.Stdin = stdin
		env = append(env, "KI_TRESOR_SECRET="+p.Secret)
	} else {
		cmd.Stdin = strings.NewReader(p.Secret + "\n")
		env = append(env, "KI_TRESOR_SECRET_SOURCE=stdin")
	}
	cmd.Env = env
	err := cmd.Run()
	stdout.Flush()
	stderr.Flush()
	if exitErr, ok := err.(*exec.ExitError); ok {
		return exitCodeError{code: exitErr.ExitCode()}
	}
	return err
}

// displayCommand renders the command for the approval card.
func displayCommand(args []string) string {
	parts := make([]string, 0, len(args))
	for _, arg := range args {
		if arg == "" || strings.ContainsAny(arg, " \t\r\n") {
			parts = append(parts, fmt.Sprintf("%q", arg))
			continue
		}
		parts = append(parts, arg)
	}
	return strings.Join(parts, " ")
}

// maskWriter replaces the secret in the output with dots, even when it arrives
// split over two writes. Only a tail that could be the start of the secret is
// held back.
type maskWriter struct {
	w      io.Writer
	secret []byte
	buf    []byte
}

var maskText = []byte("••••••••")

func newMaskWriter(w io.Writer, secret string) *maskWriter {
	return &maskWriter{w: w, secret: []byte(secret)}
}

func (m *maskWriter) Write(p []byte) (int, error) {
	if len(m.secret) == 0 {
		return m.w.Write(p)
	}
	m.buf = append(m.buf, p...)
	m.buf = bytes.ReplaceAll(m.buf, m.secret, maskText)
	keep := 0
	for k := len(m.secret) - 1; k > 0; k-- {
		if bytes.HasSuffix(m.buf, m.secret[:k]) {
			keep = k
			break
		}
	}
	if out := m.buf[:len(m.buf)-keep]; len(out) > 0 {
		if _, err := m.w.Write(out); err != nil {
			return 0, err
		}
	}
	m.buf = append([]byte{}, m.buf[len(m.buf)-keep:]...)
	return len(p), nil
}

func (m *maskWriter) Flush() {
	if len(m.buf) > 0 {
		_, _ = m.w.Write(m.buf)
		m.buf = nil
	}
}

// limitedBuffer collects output up to max bytes and drops the rest.
type limitedBuffer struct {
	buf       bytes.Buffer
	max       int
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if rest := b.max - b.buf.Len(); rest > 0 {
		if len(p) > rest {
			b.buf.Write(p[:rest])
			b.truncated = true
		} else {
			b.buf.Write(p)
		}
	} else if len(p) > 0 {
		b.truncated = true
	}
	return len(p), nil
}

func (b *limitedBuffer) String() string {
	if b.truncated {
		return b.buf.String() + "\n… (truncated)"
	}
	return b.buf.String()
}

// writePrivate stores the file in its own folder readable only by this user.
// cleanup removes folder and file.
func writePrivate(name string, data []byte) (string, func(), error) {
	dir, err := os.MkdirTemp("", fileDirPattern)
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	name = cleanFileName(name)
	if name == "" {
		name = "datei"
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		cleanup()
		return "", nil, err
	}
	return path, cleanup, nil
}

// cleanUpOldCopies removes leftover copies, e.g. when an earlier server was
// stopped before its deletion timer fired.
func cleanUpOldCopies(maxAge time.Duration) {
	matches, _ := filepath.Glob(filepath.Join(os.TempDir(), fileDirPattern+"*"))
	for _, m := range matches {
		if info, err := os.Stat(m); err == nil && info.IsDir() && time.Since(info.ModTime()) > maxAge {
			_ = os.RemoveAll(m)
		}
	}
}

// cleanFileName keeps only the base name and removes characters that are
// unsafe in file names on any platform.
func cleanFileName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(strings.TrimSpace(name))
	if name == "." || name == "/" || name == ".." {
		return ""
	}
	name = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r):
			return -1
		case r == '/' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|':
			return '_'
		}
		return r
	}, name)
	name = strings.TrimLeft(strings.TrimSpace(name), ".")
	runes := []rune(name)
	if len(runes) > maxFileName {
		ext := []rune(filepath.Ext(name))
		if len(ext) > 16 {
			ext = nil
		}
		runes = append(runes[:maxFileName-len(ext)], ext...)
	}
	return strings.TrimSpace(string(runes))
}
