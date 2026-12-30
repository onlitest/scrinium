package keystore

import "sync"

// Memory is a volatile keystore, for tests and throw-away instances.
type Memory struct {
	mu sync.Mutex
	m  map[string][]byte
}

// NewMemory returns an empty in-memory keystore.
func NewMemory() *Memory { return &Memory{m: map[string][]byte{}} }

// Get implements Keystore.
func (k *Memory) Get(name string) ([]byte, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	v, ok := k.m[name]
	if !ok {
		return nil, ErrNotFound
	}
	return append([]byte(nil), v...), nil
}

// Put implements Keystore.
func (k *Memory) Put(name string, value []byte) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.m[name] = append([]byte(nil), value...)
	return nil
}

// Delete implements Keystore.
func (k *Memory) Delete(name string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.m, name)
	return nil
}
