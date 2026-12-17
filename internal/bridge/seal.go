package bridge

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
)

// Encrypted hand-over from the desktop app to exactly one waiting process.
//
// For every request the waiting process creates a one-time X25519 key pair
// and puts only the public half into the request file. After approval the app
// encrypts the value for that key (ephemeral X25519 + SHA-256 key derivation
// + AES-256-GCM, request ID bound as additional data) and writes the result
// into the request file. Only the process holding the private key can open it;
// other programs reading the folder see ciphertext. The clipboard is not used.
//
// This is transport encryption between two local processes. It has nothing to
// do with how the vault itself is encrypted.

const sealLabel = "ki-tresor seal v1"

// Payload is what the waiting process receives after approval.
type Payload struct {
	Secret   string `json:"secret"`
	Name     string `json:"name,omitempty"`
	Username string `json:"username,omitempty"`
	URL      string `json:"url,omitempty"`
	// Attachments only (KindFile): file instead of secret.
	FileName string `json:"file_name,omitempty"`
	FileMime string `json:"file_mime,omitempty"`
	FileData []byte `json:"file_data,omitempty"`
	// 2FA only (KindTOTP): current code and how long it stays valid.
	Code         string `json:"code,omitempty"`
	CodeValidFor int    `json:"code_valid_for,omitempty"`
}

// NewSealKey creates the one-time key pair of the waiting process.
func NewSealKey() (*ecdh.PrivateKey, string, error) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, "", err
	}
	return key, base64.StdEncoding.EncodeToString(key.PublicKey().Bytes()), nil
}

// Open decrypts the sealed value with the private key.
func Open(key *ecdh.PrivateKey, requestID, sealed string) (Payload, error) {
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return Payload{}, errors.New("invalid sealed value")
	}
	if len(raw) < 32+12+16 {
		return Payload{}, errors.New("invalid sealed value")
	}
	ephPub, err := ecdh.X25519().NewPublicKey(raw[:32])
	if err != nil {
		return Payload{}, errors.New("invalid sealed value")
	}
	shared, err := key.ECDH(ephPub)
	if err != nil {
		return Payload{}, err
	}
	aead, err := SealAEAD(shared, raw[:32], key.PublicKey().Bytes())
	if err != nil {
		return Payload{}, err
	}
	nonce := raw[32 : 32+aead.NonceSize()]
	plain, err := aead.Open(nil, nonce, raw[32+aead.NonceSize():], []byte(requestID))
	if err != nil {
		return Payload{}, errors.New("sealed value could not be opened")
	}
	var payload Payload
	if err := json.Unmarshal(plain, &payload); err != nil {
		return Payload{}, errors.New("sealed value could not be opened")
	}
	return payload, nil
}

// SealAEAD derives the AES-256-GCM key from the shared secret and both public
// keys. Exported so the test double of the desktop app can seal values.
func SealAEAD(shared, ephPub, peerPub []byte) (cipher.AEAD, error) {
	h := sha256.New()
	h.Write([]byte(sealLabel))
	h.Write(shared)
	h.Write(ephPub)
	h.Write(peerPub)
	block, err := aes.NewCipher(h.Sum(nil))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
