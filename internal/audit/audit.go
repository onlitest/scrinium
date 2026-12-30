// Package audit implements the append-only audit log (docs/specs/fetta-1.md
// §3.7, docs/05-audit-e-log.md): every row is chained to the previous one by
// SHA-256 and signed with the application's Ed25519 key, kept in the
// keystore. While a school year is open, record ids are HMAC-ed and the
// before/after data are encrypted with the year's audit key, derived from the
// epoch key. Once a year has been closed, nothing goes back to clear text:
// see protection.
//
// Rows are appended inside the caller's transaction, so that a domain write
// and its audit row are committed together.
package audit

import (
	"context"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/envelope"
	"github.com/onlitest/scrinium/internal/keystore"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// TimeFormat is the format of occurred_at: RFC 3339 UTC with milliseconds.
const TimeFormat = "2006-01-02T15:04:05.000Z"

// auditKeyInfo is the HKDF info deriving the year's audit key from the epoch key.
const auditKeyInfo = "scrinium/audit"

// Event is one audited action. Empty strings are stored as NULL.
type Event struct {
	SchoolID     string
	ActorID      string
	ActorRole    string
	Entity       string
	Action       string
	SchoolYearID string
	// RecordID is the id of the affected record; it is stored only as an
	// HMAC with the year's audit key.
	RecordID string
	// Before and After are JSON-encoded; they must never contain personal
	// data. nil means NULL.
	Before any
	After  any
}

// Logger appends and verifies audit rows.
type Logger struct {
	ks    keystore.Keystore
	clock clock.Clock
	key   ed25519.PrivateKey

	mu         sync.Mutex
	auditKeys  map[string][]byte // school year id → audit key
	missingKey map[string]bool
}

// New loads the signing key from the keystore (app.New creates it with a new
// database).
func New(ks keystore.Keystore, c clock.Clock) (*Logger, error) {
	seed, err := keystore.Require(ks, keystore.AuditSigning)
	if err != nil {
		return nil, fmt.Errorf("audit: signing key: %w", err)
	}
	if len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("audit: signing key has wrong size")
	}
	return &Logger{
		ks:         ks,
		clock:      c,
		key:        ed25519.NewKeyFromSeed(seed),
		auditKeys:  map[string][]byte{},
		missingKey: map[string]bool{},
	}, nil
}

// row is the hashed content of an audit row.
type row struct {
	seq          int64
	occurredAt   string
	schoolID     sql.NullString
	actorID      sql.NullString
	actorRole    sql.NullString
	entity       string
	action       string
	schoolYearID sql.NullString
	recordHMAC   []byte
	beforeData   []byte
	afterData    []byte
}

// Append writes ev as the next row of the chain, using q (a transaction).
func (l *Logger) Append(ctx context.Context, q *sqlcdb.Queries, ev Event) error {
	if ev.Entity == "" || ev.Action == "" {
		return errors.New("audit: entity and action are required")
	}
	prevSeq, prevHash := int64(0), make([]byte, sha256.Size)
	last, err := q.LastAuditEntry(ctx)
	switch {
	case err == nil:
		prevSeq, prevHash = last.Seq, last.Hash
	case !store.IsNotFound(err):
		return fmt.Errorf("audit: last entry: %w", err)
	}

	r := row{
		seq:          prevSeq + 1,
		occurredAt:   l.clock.Now().UTC().Format(TimeFormat),
		schoolID:     nullable(ev.SchoolID),
		actorID:      nullable(ev.ActorID),
		actorRole:    nullable(ev.ActorRole),
		entity:       ev.Entity,
		action:       ev.Action,
		schoolYearID: nullable(ev.SchoolYearID),
	}

	key, yearID, omit, err := l.protection(ctx, q, ev)
	if err != nil {
		return err
	}
	if omit {
		ev.RecordID, ev.Before, ev.After = "", nil, nil
	}
	if key != nil {
		// The row names the year whose key protects it (docs/05-audit-e-log.md).
		r.schoolYearID = nullable(yearID)
	}
	if key != nil && ev.RecordID != "" {
		m := hmac.New(sha256.New, key)
		m.Write([]byte(ev.RecordID))
		r.recordHMAC = m.Sum(nil)
	}
	if r.beforeData, err = encodeData(ev.Before, key); err != nil {
		return err
	}
	if r.afterData, err = encodeData(ev.After, key); err != nil {
		return err
	}

	hash := chainHash(prevHash, r)
	err = q.InsertAuditEntry(ctx, sqlcdb.InsertAuditEntryParams{
		Seq:          r.seq,
		SchoolID:     r.schoolID,
		OccurredAt:   r.occurredAt,
		ActorID:      r.actorID,
		ActorRole:    r.actorRole,
		Entity:       r.entity,
		Action:       r.action,
		SchoolYearID: r.schoolYearID,
		RecordHmac:   r.recordHMAC,
		BeforeData:   r.beforeData,
		AfterData:    r.afterData,
		PrevHash:     prevHash,
		Hash:         hash,
		Signature:    ed25519.Sign(l.key, hash),
	})
	if err != nil {
		return fmt.Errorf("audit: insert: %w", err)
	}
	return nil
}

// yearOpen is the status of the years whose audit key exists
// (internal/years depends on this package).
const yearOpen = "open"

// protection returns the audit key that protects the event and its year: the
// event's own year if it is open, otherwise the school's most recent open one.
//
// Without an open year there is no key. Before the first year the data are
// stored in clear text; after a closing omit is true and they are not stored
// at all, because the key that protected them was destroyed on purpose.
func (l *Logger) protection(ctx context.Context, q *sqlcdb.Queries, ev Event) (key []byte, yearID string, omit bool, err error) {
	if ev.SchoolYearID != "" {
		status, err := q.GetSchoolYearStatus(ctx, ev.SchoolYearID)
		if err != nil && !store.IsNotFound(err) {
			return nil, "", false, fmt.Errorf("audit: year: %w", err)
		}
		if err == nil && status == yearOpen {
			yearID = ev.SchoolYearID
		}
	}
	if yearID == "" {
		if ev.SchoolID == "" {
			return nil, "", false, nil
		}
		yearID, err = q.LatestOpenSchoolYearID(ctx, ev.SchoolID)
		if store.IsNotFound(err) {
			closed, err := q.CountClosedSchoolYears(ctx, ev.SchoolID)
			if err != nil {
				return nil, "", false, fmt.Errorf("audit: closed years: %w", err)
			}
			return nil, "", closed > 0, nil
		}
		if err != nil {
			return nil, "", false, fmt.Errorf("audit: open year: %w", err)
		}
	}
	key, err = l.AuditKey(yearID)
	return key, yearID, false, err
}

// Forget drops the audit key of a year whose epoch key was destroyed.
func (l *Logger) Forget(schoolYearID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	clear(l.auditKeys[schoolYearID])
	delete(l.auditKeys, schoolYearID)
}

// AuditKey returns the audit key of a school year, derived from its epoch key
// in the keystore, or nil when the epoch key is not available.
func (l *Logger) AuditKey(schoolYearID string) ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if k, ok := l.auditKeys[schoolYearID]; ok {
		return k, nil
	}
	epoch, err := l.ks.Get(keystore.EpochKey(schoolYearID))
	if errors.Is(err, keystore.ErrNotFound) {
		if !l.missingKey[schoolYearID] {
			l.missingKey[schoolYearID] = true
			slog.Warn("audit: epoch key not found; audit data stored without year encryption", "school_year_id", schoolYearID)
		}
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("audit: epoch key: %w", err)
	}
	k, err := hkdf.Key(sha256.New, epoch, nil, auditKeyInfo, 32)
	if err != nil {
		return nil, fmt.Errorf("audit: derive key: %w", err)
	}
	l.auditKeys[schoolYearID] = k
	delete(l.missingKey, schoolYearID)
	return k, nil
}

func encodeData(v any, key []byte) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("audit: encode data: %w", err)
	}
	if key == nil {
		return b, nil
	}
	env, err := envelope.Seal(key, envelope.KeyIDOf(key), b)
	if err != nil {
		return nil, fmt.Errorf("audit: encrypt data: %w", err)
	}
	return env, nil
}

// chainHash computes SHA-256(prev_hash ‖ seq ‖ fields…) as defined in spec §3.7.
func chainHash(prevHash []byte, r row) []byte {
	h := sha256.New()
	h.Write(prevHash)
	var seq [8]byte
	binary.BigEndian.PutUint64(seq[:], uint64(r.seq))
	h.Write(seq[:])
	field := func(b []byte, null bool) {
		var l [4]byte
		if null {
			binary.BigEndian.PutUint32(l[:], 0xFFFFFFFF)
			h.Write(l[:])
			return
		}
		binary.BigEndian.PutUint32(l[:], uint32(len(b)))
		h.Write(l[:])
		h.Write(b)
	}
	str := func(s sql.NullString) { field([]byte(s.String), !s.Valid) }
	field([]byte(r.occurredAt), false)
	str(r.schoolID)
	str(r.actorID)
	str(r.actorRole)
	field([]byte(r.entity), false)
	field([]byte(r.action), false)
	str(r.schoolYearID)
	field(r.recordHMAC, r.recordHMAC == nil)
	field(r.beforeData, r.beforeData == nil)
	field(r.afterData, r.afterData == nil)
	return h.Sum(nil)
}

func nullable(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

// Report is the result of a verification.
type Report struct {
	OK             bool
	RowsChecked    int64
	FirstBrokenSeq int64 // meaningful only when !OK
}

// verifyPage is the number of rows read per query during verification.
const verifyPage = 1000

// Verify recomputes the whole chain, checks every signature and the
// continuity of seq. It stops at the first broken row: FirstBrokenSeq is that
// row's seq, or the missing seq when a row was removed.
func (l *Logger) Verify(ctx context.Context, q *sqlcdb.Queries) (Report, error) {
	pub := l.PublicKey()
	prevHash := make([]byte, sha256.Size)
	expected := int64(1)
	var checked int64
	for {
		page, err := q.ListAuditEntries(ctx, sqlcdb.ListAuditEntriesParams{Seq: expected - 1, Limit: verifyPage})
		if err != nil {
			return Report{}, fmt.Errorf("audit: list: %w", err)
		}
		for _, e := range page {
			if e.Seq != expected {
				return Report{RowsChecked: checked, FirstBrokenSeq: expected}, nil
			}
			checked++
			r := row{
				seq: e.Seq, occurredAt: e.OccurredAt, schoolID: e.SchoolID, actorID: e.ActorID,
				actorRole: e.ActorRole, entity: e.Entity, action: e.Action, schoolYearID: e.SchoolYearID,
				recordHMAC: e.RecordHmac, beforeData: e.BeforeData, afterData: e.AfterData,
			}
			want := chainHash(prevHash, r)
			if !hmac.Equal(e.PrevHash, prevHash) || !hmac.Equal(e.Hash, want) ||
				len(e.Signature) != ed25519.SignatureSize || !ed25519.Verify(pub, e.Hash, e.Signature) {
				return Report{RowsChecked: checked, FirstBrokenSeq: e.Seq}, nil
			}
			prevHash = e.Hash
			expected++
		}
		if len(page) < verifyPage {
			return Report{OK: true, RowsChecked: checked}, nil
		}
	}
}

// Sign signs data for another use of the application's key; purpose keeps it
// apart from the signatures of the rows, which are made on bare hashes.
func (l *Logger) Sign(purpose string, data []byte) []byte {
	return ed25519.Sign(l.key, append([]byte(purpose), data...))
}

// VerifySignature checks a signature made by Sign.
func (l *Logger) VerifySignature(purpose string, data, signature []byte) bool {
	return len(signature) == ed25519.SignatureSize && ed25519.Verify(l.PublicKey(), append([]byte(purpose), data...), signature)
}

// PublicKey is the key that verifies the signatures of the application.
func (l *Logger) PublicKey() ed25519.PublicKey { return l.key.Public().(ed25519.PublicKey) }

// Now returns the logger's current time (used by callers that need the same
// clock for related data).
func (l *Logger) Now() time.Time { return l.clock.Now() }
