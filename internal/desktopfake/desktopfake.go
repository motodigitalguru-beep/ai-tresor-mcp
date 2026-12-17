// Package desktopfake is a test double of the AI Tresor desktop app: it
// decides requests in the queue the way the approval card would. Only tests
// import it; it is not part of the server binary.
package desktopfake

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/motodigitalguru-beep/ai-tresor-mcp/internal/bridge"
)

// Resolve approves or denies a request with a message (e.g. "grant:<id>").
func Resolve(q bridge.Queue, id, status, message string) error {
	r, err := q.Get(id)
	if err != nil {
		return err
	}
	r.Status = status
	r.Message = message
	r.ResolvedAt = time.Now().UTC()
	return write(q, r)
}

// ResolveSealed approves a request and stores the value sealed for its key.
func ResolveSealed(q bridge.Queue, id string, p bridge.Payload) error {
	r, err := q.Get(id)
	if err != nil {
		return err
	}
	sealed, err := Seal(r.PubKey, r.ID, p)
	if err != nil {
		return err
	}
	r.Status = bridge.StatusApproved
	r.Message = "sealed"
	r.Sealed = sealed
	r.ResolvedAt = time.Now().UTC()
	return write(q, r)
}

// Seal encrypts p for the public key in a request.
func Seal(pubKeyB64, requestID string, p bridge.Payload) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(pubKeyB64)
	if err != nil {
		return "", errors.New("invalid public key")
	}
	peer, err := ecdh.X25519().NewPublicKey(raw)
	if err != nil {
		return "", errors.New("invalid public key")
	}
	eph, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	shared, err := eph.ECDH(peer)
	if err != nil {
		return "", err
	}
	aead, err := bridge.SealAEAD(shared, eph.PublicKey().Bytes(), raw)
	if err != nil {
		return "", err
	}
	plain, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	out := append([]byte{}, eph.PublicKey().Bytes()...)
	out = append(out, nonce...)
	out = aead.Seal(out, nonce, plain, []byte(requestID))
	return base64.StdEncoding.EncodeToString(out), nil
}

func write(q bridge.Queue, r bridge.Request) error {
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(q.Dir(), 0o700); err != nil {
		return err
	}
	return bridge.WriteAtomic(filepath.Join(q.Dir(), r.ID+".json"), append(raw, '\n'))
}
