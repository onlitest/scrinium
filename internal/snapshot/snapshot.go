// Package snapshot holds what the operations that encrypt data again have in
// common (docs/specs/fetta-4.md §6, docs/specs/fetta-5.md §3): the browser
// receives a snapshot of ciphertexts with its revision, encrypts them with a
// new key and sends them back; the server accepts the answer only if the
// current state still has that revision. internal/rotation and
// internal/lifecycle use it.
package snapshot

import (
	"crypto/sha256"
	"encoding/binary"
	"net/http"

	"github.com/onlitest/scrinium/internal/httpapi"
)

// MaxBody is the largest answer accepted: every record of the school.
const MaxBody = 64 << 20

// API errors shared by the operations.
var (
	ErrStale   = httpapi.NewError(http.StatusConflict, "stale_snapshot", "The data changed in the meantime: start again.")
	ErrNotHeld = httpapi.NewError(http.StatusConflict, "key_not_held", "You do not hold this key.")
)

// Holder is a user who receives the new key.
type Holder struct {
	UserID         string  `json:"user_id"`
	FirstName      string  `json:"first_name"`
	LastName       string  `json:"last_name"`
	Role           string  `json:"role"`
	PublicKey      string  `json:"public_key"`
	KeyAttestation *string `json:"key_attestation"`
}

// Fingerprint computes the revision of a snapshot.
type Fingerprint struct {
	parts [][]byte
}

// Add appends parts; their order matters.
func (f *Fingerprint) Add(parts ...[]byte) { f.parts = append(f.parts, parts...) }

// Sum returns the revision.
func (f *Fingerprint) Sum() string {
	h := sha256.New()
	var n [4]byte
	for _, p := range f.parts {
		// The length keeps adjacent parts apart; NULL differs from empty.
		size := uint32(len(p))
		if p == nil {
			size = 0xFFFFFFFF
		}
		binary.BigEndian.PutUint32(n[:], size)
		h.Write(n[:])
		h.Write(p)
	}
	return httpapi.B64(h.Sum(nil))
}
