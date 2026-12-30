package keystore

import (
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"
)

// OS keeps secrets in the operating system's credential store (macOS
// Keychain, Windows Credential Manager, Secret Service on Linux). It is the
// default for the desktop app.
type OS struct {
	service string
}

// NewOS returns a keystore using the given service name.
func NewOS(service string) *OS { return &OS{service: service} }

// Get implements Keystore.
func (k *OS) Get(name string) ([]byte, error) {
	s, err := keyring.Get(k.service, name)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("keystore: os get: %w", err)
	}
	v, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("keystore: corrupt entry: %w", err)
	}
	return v, nil
}

// Put implements Keystore.
func (k *OS) Put(name string, value []byte) error {
	if err := keyring.Set(k.service, name, base64.RawURLEncoding.EncodeToString(value)); err != nil {
		return fmt.Errorf("keystore: os set: %w", err)
	}
	return nil
}

// Delete implements Keystore.
func (k *OS) Delete(name string) error {
	if err := keyring.Delete(k.service, name); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return fmt.Errorf("keystore: os delete: %w", err)
	}
	return nil
}
