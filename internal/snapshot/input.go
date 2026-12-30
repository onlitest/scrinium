package snapshot

import (
	"bytes"
	"strconv"

	"github.com/onlitest/scrinium/internal/envelope"
	"github.com/onlitest/scrinium/internal/httpapi"
)

// Is32 accepts 32-byte values.
func Is32(b []byte) bool { return len(b) == 32 }

// IsKeyID accepts key ids.
func IsKeyID(b []byte) bool { return len(b) == envelope.KeyIDSize }

// Field decodes a required binary field.
func Field(f httpapi.Fields, name string, v *string, ok func([]byte) bool) []byte {
	if v == nil {
		f.Add(name, "Required.")
		return nil
	}
	b, valid := httpapi.FromB64(*v)
	if !valid || !ok(b) {
		f.Add(name, "Invalid format.")
		return nil
	}
	return b
}

// Item is the path of a field in an element of a list.
func Item(list string, i int, name string) string {
	return list + "[" + strconv.Itoa(i) + "]." + name
}

// SameIDs records an error unless got holds exactly the ids of want, once
// each.
func SameIDs(f httpapi.Fields, name string, want, got []string) {
	left := make(map[string]bool, len(want))
	for _, id := range want {
		left[id] = true
	}
	for _, id := range got {
		if !left[id] {
			f.Add(name, "Must match the snapshot.")
			return
		}
		delete(left, id)
	}
	if len(left) > 0 {
		f.Add(name, "Must match the snapshot.")
	}
}

// Unique finds the blind indexes that appear twice.
type Unique map[string]bool

// Check records an error when v was already seen.
func (u Unique) Check(f httpapi.Fields, name string, v []byte) {
	if v == nil {
		return
	}
	if u[string(v)] {
		f.Add(name, "Repeated.")
	}
	u[string(v)] = true
}

// SealedWith checks that an envelope carries the given key id.
func SealedWith(keyID []byte) func([]byte) bool {
	return func(b []byte) bool { return bytes.Equal(envelope.KeyID(b), keyID) && keyID != nil }
}
