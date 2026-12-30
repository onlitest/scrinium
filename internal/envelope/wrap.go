package envelope

import (
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
)

// wrapInfo is the HKDF info of the key that encrypts a wrapped key.
const wrapInfo = "scrinium/wrap"

// ErrBadPublicKey is returned by Wrap when the recipient's key is not a point
// of P-256.
var ErrBadPublicKey = errors.New("envelope: not a P-256 public key")

// Wrap encrypts a 32-byte value for a P-256 public key (ECIES, the WrappedKey
// format of docs/specs/fetta-1.md §4), like the client does. The server uses
// it only to challenge the holder of a private key: it never wraps data keys,
// which it does not know.
func Wrap(value, recipient []byte) ([]byte, error) {
	if len(value) != 32 {
		return nil, fmt.Errorf("envelope: wrapped value must be 32 bytes")
	}
	pub, err := ecdh.P256().NewPublicKey(recipient)
	if err != nil {
		return nil, ErrBadPublicKey
	}
	eph, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("envelope: ephemeral key: %w", err)
	}
	shared, err := eph.ECDH(pub)
	if err != nil {
		return nil, ErrBadPublicKey
	}
	ephPub := eph.PublicKey().Bytes()
	salt := append(append([]byte{}, ephPub...), recipient...)
	kek, err := hkdf.Key(sha256.New, shared, salt, wrapInfo, 32)
	if err != nil {
		return nil, fmt.Errorf("envelope: derive key: %w", err)
	}
	aead, err := newGCM(kek)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, NonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("envelope: nonce: %w", err)
	}
	out := append(make([]byte, 0, WrappedKeySize), Version)
	out = append(out, ephPub...)
	aad := out[:1+PublicKeySize]
	out = append(out, nonce...)
	return aead.Seal(out, nonce, value, aad), nil
}

// KeyID returns the key id of an envelope, or nil if it is not one.
func KeyID(env []byte) []byte {
	if !ValidEnvelope(env) {
		return nil
	}
	return env[1 : 1+KeyIDSize]
}
