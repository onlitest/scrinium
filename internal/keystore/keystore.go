// Package keystore keeps application secrets (audit signing key, epoch keys,
// OIDC signing key, …) outside the database: in the operating system's
// credential store, in a private folder or in memory.
package keystore

import (
	"errors"
	"fmt"
	"path/filepath"
)

// ErrNotFound is returned by Get when no secret has the given name.
var ErrNotFound = errors.New("keystore: not found")

// Well-known secret names.
const (
	// AuditSigning is the Ed25519 private key (seed) that signs audit rows.
	AuditSigning = "audit/signing"
	// TOTPEncryption is the AES-256 key that encrypts TOTP secrets at rest.
	TOTPEncryption = "users/totp"
	// OIDCSigning is the ES256 private key (PKCS#8) of the embedded provider.
	OIDCSigning = "oidc/signing"
	// FakeSalt is the HMAC key deriving fake Argon2 salts for unknown users.
	FakeSalt = "oidc/fake-salt"
)

// AppKeys are the keys every database needs besides its epoch keys. A backup
// carries them, sealed (docs/specs/fetta-4.md §3.1).
var AppKeys = []string{TOTPEncryption, AuditSigning, OIDCSigning, FakeSalt}

// EpochKey returns the name of the epoch key of a school year.
func EpochKey(schoolYearID string) string { return "epoch/" + schoolYearID }

// Keystore stores named secrets.
type Keystore interface {
	// Get returns the secret, or ErrNotFound.
	Get(name string) ([]byte, error)
	// Put stores (or replaces) the secret.
	Put(name string, value []byte) error
	// Delete removes the secret; deleting a missing secret is not an error.
	Delete(name string) error
}

// Open returns the keystore of the given kind ("os", "file" or "memory").
// dataDir is used by the file keystore.
func Open(kind, dataDir string) (Keystore, error) {
	switch kind {
	case "os":
		return NewOS("Scrinium"), nil
	case "file":
		return NewFile(filepath.Join(dataDir, "keystore"))
	case "memory":
		return NewMemory(), nil
	default:
		return nil, fmt.Errorf("keystore: unknown kind %q", kind)
	}
}

// Require returns the named secret; a missing secret is an error naming it
// (never its value). Modules use it at construction time: app.New creates the
// keys of a new database and checks those of an existing one beforehand.
func Require(ks Keystore, name string) ([]byte, error) {
	v, err := ks.Get(name)
	if errors.Is(err, ErrNotFound) {
		return nil, fmt.Errorf("keystore: key %q is missing", name)
	}
	if err != nil {
		return nil, fmt.Errorf("keystore: key %q: %w", name, err)
	}
	return v, nil
}
