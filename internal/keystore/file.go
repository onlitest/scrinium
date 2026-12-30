package keystore

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// File keeps each secret in its own file (base64url content, mode 0600) in a
// private folder (mode 0700). It is meant for the school server, where the
// folder lives on an encrypted volume outside the database and its backups.
type File struct {
	dir string
	mu  sync.Mutex
}

// NewFile returns a file keystore rooted at dir, creating the folder.
func NewFile(dir string) (*File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("keystore: create folder: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return nil, fmt.Errorf("keystore: folder permissions: %w", err)
	}
	return &File{dir: dir}, nil
}

func (k *File) path(name string) string {
	return filepath.Join(k.dir, url.PathEscape(name)+".key")
}

// Get implements Keystore.
func (k *File) Get(name string) ([]byte, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	b, err := os.ReadFile(k.path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("keystore: read: %w", err)
	}
	v, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(string(b)))
	if err != nil {
		return nil, fmt.Errorf("keystore: corrupt entry: %w", err)
	}
	return v, nil
}

// Put implements Keystore. The file is written atomically.
func (k *File) Put(name string, value []byte) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	tmp, err := os.CreateTemp(k.dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("keystore: temp file: %w", err)
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("keystore: permissions: %w", err)
	}
	if _, err := tmp.WriteString(base64.RawURLEncoding.EncodeToString(value)); err != nil {
		tmp.Close()
		return fmt.Errorf("keystore: write: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("keystore: sync: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("keystore: close: %w", err)
	}
	if err := os.Rename(tmp.Name(), k.path(name)); err != nil {
		return fmt.Errorf("keystore: rename: %w", err)
	}
	return nil
}

// Delete implements Keystore.
func (k *File) Delete(name string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if err := os.Remove(k.path(name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("keystore: delete: %w", err)
	}
	return nil
}
