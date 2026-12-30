// Package envelope implements the binary formats shared by client and server
// (docs/specs/fetta-1.md §4): AES-256-GCM envelopes, and format checks for
// envelopes, ECIES-wrapped keys and P-256 public keys that the server stores
// without opening.
package envelope

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
)

// Version is the first byte of every envelope and wrapped key.
const Version = 0x01

// Sizes of the binary formats.
const (
	KeyIDSize       = 16
	NonceSize       = 12
	TagSize         = 16
	MinEnvelopeSize = 1 + KeyIDSize + NonceSize + TagSize // 45
	MaxEnvelopeSize = 65536
	WrappedKeySize  = 1 + 65 + 12 + 32 + 16 // 126
	PublicKeySize   = 65
)

// Errors returned by Open.
var (
	ErrMalformed   = errors.New("envelope: malformed")
	ErrKeyMismatch = errors.New("envelope: key id mismatch")
	ErrAuthFailed  = errors.New("envelope: authentication failed")
)

// KeyIDOf returns the key id of a data key: the first 16 bytes of its SHA-256.
func KeyIDOf(key []byte) []byte {
	s := sha256.Sum256(key)
	return s[:KeyIDSize]
}

// Seal encrypts plaintext with key (32 bytes) into
// 0x01 ‖ key_id ‖ nonce ‖ ciphertext ‖ tag, with AAD = 0x01 ‖ key_id.
func Seal(key, keyID, plaintext []byte) ([]byte, error) {
	if len(keyID) != KeyIDSize {
		return nil, fmt.Errorf("envelope: key id must be %d bytes", KeyIDSize)
	}
	aead, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, MinEnvelopeSize+len(plaintext))
	out = append(out, Version)
	out = append(out, keyID...)
	nonce := make([]byte, NonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("envelope: nonce: %w", err)
	}
	out = append(out, nonce...)
	return aead.Seal(out, nonce, plaintext, out[:1+KeyIDSize]), nil
}

// Open decrypts an envelope produced by Seal with the same key and key id.
func Open(key, keyID, env []byte) ([]byte, error) {
	if len(env) < MinEnvelopeSize || env[0] != Version {
		return nil, ErrMalformed
	}
	if !bytes.Equal(env[1:1+KeyIDSize], keyID) {
		return nil, ErrKeyMismatch
	}
	aead, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	nonce := env[1+KeyIDSize : 1+KeyIDSize+NonceSize]
	pt, err := aead.Open(nil, nonce, env[1+KeyIDSize+NonceSize:], env[:1+KeyIDSize])
	if err != nil {
		return nil, ErrAuthFailed
	}
	return pt, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("envelope: key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("envelope: cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("envelope: gcm: %w", err)
	}
	return aead, nil
}

// ValidEnvelope reports whether b looks like an envelope: version byte and
// length between 45 and 65536 bytes. The server never opens client envelopes.
func ValidEnvelope(b []byte) bool {
	return len(b) >= MinEnvelopeSize && len(b) <= MaxEnvelopeSize && b[0] == Version
}

// ValidWrappedKey reports whether b looks like an ECIES-wrapped key.
func ValidWrappedKey(b []byte) bool { return len(b) == WrappedKeySize && b[0] == Version }

// ValidPublicKey reports whether b looks like an uncompressed P-256 point.
func ValidPublicKey(b []byte) bool { return len(b) == PublicKeySize && b[0] == 0x04 }
