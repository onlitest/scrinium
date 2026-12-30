// Package backup writes and reads the backup files (docs/specs/fetta-4.md §3;
// US-32): a consistent copy of the database with the application keys sealed
// under the epoch keys of the open school years, signed with the audit key.
// No epoch key is ever in the file, so destroying it also makes the backups
// unreadable.
package backup

import (
	"bytes"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/google/uuid"

	"github.com/onlitest/scrinium/internal/envelope"
	"github.com/onlitest/scrinium/internal/keystore"
)

// Layout: magic ‖ header length (4 bytes, big-endian) ‖ header (JSON) ‖
// database ‖ Ed25519 signature of the SHA-256 of everything before it.
const (
	magic         = "SCRINIUM-BACKUP\n"
	formatVersion = 1
	maxHeader     = 1 << 20
	keysInfo      = "scrinium/backup"
)

// Errors returned when reading a file.
var (
	ErrInvalidFile = errors.New("backup: not a valid backup file")
	ErrTooNew      = errors.New("backup: written by a newer version")
	ErrEpochKey    = errors.New("backup: the epoch key does not open this backup")
)

// Header describes a backup. It holds no personal data.
type Header struct {
	Version          int          `json:"version"`
	CreatedAt        string       `json:"created_at"`
	AppVersion       string       `json:"app_version"`
	SchemaVersion    int64        `json:"schema_version"`
	SchoolID         string       `json:"school_id"`
	SchoolCode       string       `json:"school_code"`
	SchoolName       string       `json:"school_name"`
	DBSize           int64        `json:"db_size"`
	SigningPublicKey string       `json:"signing_public_key"`
	SchoolYears      []HeaderYear `json:"school_years"`
}

// HeaderYear is an open school year with the application keys sealed for its
// epoch key.
type HeaderYear struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	AppKeysEnc string `json:"app_keys_enc"`
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// yearKey derives the key that seals the application keys and its key id.
func yearKey(epoch []byte, yearID string) (key, id []byte, err error) {
	u, err := uuid.Parse(yearID)
	if err != nil {
		return nil, nil, fmt.Errorf("backup: year id: %w", err)
	}
	key, err = hkdf.Key(sha256.New, epoch, nil, keysInfo, 32)
	if err != nil {
		return nil, nil, fmt.Errorf("backup: derive key: %w", err)
	}
	return key, u[:], nil
}

// sealAppKeys seals the application keys for the epoch key of a year.
func sealAppKeys(epoch []byte, yearID string, keys map[string][]byte) (string, error) {
	enc := make(map[string]string, len(keys))
	for n, v := range keys {
		enc[n] = b64(v)
	}
	plain, err := json.Marshal(enc)
	if err != nil {
		return "", fmt.Errorf("backup: encode keys: %w", err)
	}
	key, id, err := yearKey(epoch, yearID)
	if err != nil {
		return "", err
	}
	env, err := envelope.Seal(key, id, plain)
	if err != nil {
		return "", err
	}
	return b64(env), nil
}

// OpenAppKeys returns the application keys of a year, or ErrEpochKey.
func OpenAppKeys(epoch []byte, y HeaderYear) (map[string][]byte, error) {
	env, err := base64.RawURLEncoding.DecodeString(y.AppKeysEnc)
	if err != nil {
		return nil, ErrInvalidFile
	}
	key, id, err := yearKey(epoch, y.ID)
	if err != nil {
		return nil, ErrInvalidFile
	}
	plain, err := envelope.Open(key, id, env)
	if errors.Is(err, envelope.ErrAuthFailed) {
		return nil, ErrEpochKey
	}
	if err != nil {
		return nil, ErrInvalidFile
	}
	var enc map[string]string
	if err := json.Unmarshal(plain, &enc); err != nil {
		return nil, ErrInvalidFile
	}
	out := make(map[string][]byte, len(keystore.AppKeys))
	for _, n := range keystore.AppKeys {
		v, err := base64.RawURLEncoding.DecodeString(enc[n])
		if err != nil || len(v) == 0 {
			return nil, ErrInvalidFile
		}
		out[n] = v
	}
	return out, nil
}

// SignedBy reports whether the file was signed with the given audit signing
// seed (a key opened by OpenAppKeys).
func (h Header) SignedBy(seed []byte) bool {
	if len(seed) != ed25519.SeedSize {
		return false
	}
	pub := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	return b64(pub) == h.SigningPublicKey
}

// write writes header, database and signature to w.
func write(w io.Writer, h Header, db io.Reader, seed []byte) error {
	raw, err := json.Marshal(h)
	if err != nil {
		return fmt.Errorf("backup: header: %w", err)
	}
	sum := sha256.New()
	out := io.MultiWriter(w, sum)
	var n [4]byte
	binary.BigEndian.PutUint32(n[:], uint32(len(raw)))
	for _, b := range [][]byte{[]byte(magic), n[:], raw} {
		if _, err := out.Write(b); err != nil {
			return fmt.Errorf("backup: write: %w", err)
		}
	}
	copied, err := io.Copy(out, db)
	if err != nil {
		return fmt.Errorf("backup: write database: %w", err)
	}
	if copied != h.DBSize {
		return fmt.Errorf("backup: database size changed while writing")
	}
	if _, err := w.Write(ed25519.Sign(ed25519.NewKeyFromSeed(seed), sum.Sum(nil))); err != nil {
		return fmt.Errorf("backup: write signature: %w", err)
	}
	return nil
}

// readHeader reads the header at the start of r and returns the offset of
// the database. It does not check the signature.
func readHeader(r io.Reader) (Header, int64, error) {
	var h Header
	start := make([]byte, len(magic)+4)
	if _, err := io.ReadFull(r, start); err != nil || !bytes.Equal(start[:len(magic)], []byte(magic)) {
		return h, 0, ErrInvalidFile
	}
	n := binary.BigEndian.Uint32(start[len(magic):])
	if n == 0 || n > maxHeader {
		return h, 0, ErrInvalidFile
	}
	raw := make([]byte, n)
	if _, err := io.ReadFull(r, raw); err != nil {
		return h, 0, ErrInvalidFile
	}
	if err := json.Unmarshal(raw, &h); err != nil {
		return h, 0, ErrInvalidFile
	}
	return h, int64(len(start)) + int64(n), nil
}

// Verify checks a whole file: signature first, then version and sizes. It
// returns the header and the offset of the database. The signature only
// proves that the file is intact: who wrote it is known after opening the
// application keys (Header.SignedBy).
func Verify(f *os.File) (Header, int64, error) {
	st, err := f.Stat()
	if err != nil {
		return Header{}, 0, fmt.Errorf("backup: stat: %w", err)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return Header{}, 0, fmt.Errorf("backup: seek: %w", err)
	}
	h, offset, err := readHeader(f)
	if err != nil {
		return h, 0, err
	}
	signed := st.Size() - ed25519.SignatureSize
	pub, err := base64.RawURLEncoding.DecodeString(h.SigningPublicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize || signed < offset {
		return h, 0, ErrInvalidFile
	}
	sum := sha256.New()
	if _, err := io.Copy(sum, io.NewSectionReader(f, 0, signed)); err != nil {
		return h, 0, fmt.Errorf("backup: read: %w", err)
	}
	sig := make([]byte, ed25519.SignatureSize)
	if _, err := f.ReadAt(sig, signed); err != nil && !errors.Is(err, io.EOF) {
		return h, 0, fmt.Errorf("backup: read signature: %w", err)
	}
	if !ed25519.Verify(pub, sum.Sum(nil), sig) {
		return h, 0, ErrInvalidFile
	}
	if h.Version > formatVersion {
		return h, 0, ErrTooNew
	}
	if h.Version != formatVersion || h.DBSize <= 0 || offset+h.DBSize != signed ||
		h.SchoolID == "" || len(h.SchoolYears) == 0 {
		return h, 0, ErrInvalidFile
	}
	return h, offset, nil
}
