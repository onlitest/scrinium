// Package consultations records every operation that shows or exports
// pseudonyms (docs/specs/fetta-2.md §3, §4.5), looks up the student of a
// pseudonym and the other way round, and records the denied attempts, which
// lock the account when repeated (docs/specs/fetta-3.md §4.6, §4.7; US-26,
// US-27, US-28).
//
// A consultation is one row, one consultation_credential row per credential
// and one audit row. The caller writes them in the transaction of the
// operation, which commits before any data is returned.
//
// Credential ids are stored only as HMAC-SHA-256 with the year's audit key,
// and the optional note only as an envelope sealed with the same key.
package consultations

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/envelope"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
	"github.com/onlitest/scrinium/internal/users"
)

// Operations.
const (
	OpExport     = "export"
	OpPrint      = "print"
	OpPassword   = "password"
	OpRead       = "read"
	OpReidentify = "reidentify"
)

// Reasons (spec fetta-2 §3).
const (
	ReasonPlatformProvisioning = "platform_provisioning"
	ReasonCredentialDelivery   = "credential_delivery"
	ReasonTeachingSupport      = "teaching_support"
	ReasonSecurity             = "security"
	ReasonAudit                = "audit"
	ReasonPlatformWithdrawal   = "platform_withdrawal"
)

// Outcomes.
const (
	OutcomeAllowed  = "allowed"
	OutcomeDenied   = "denied"
	OutcomeNotFound = "not_found"
)

// Causes of a denied attempt.
const (
	CauseMissingReason = "missing_reason"
	CauseNotAuthorized = "not_authorized"
	CauseStepUpExpired = "step_up_expired"
)

// yearOpen is the status of the years whose audit key exists.
const yearOpen = "open"

// MaxNote is the length of a note, in characters after trimming.
const MaxNote = 500

// Note trims an optional note and checks its length.
func Note(f httpapi.Fields, v *string) string {
	if v == nil {
		return ""
	}
	n := strings.TrimSpace(*v)
	if utf8.RuneCountInString(n) > MaxNote {
		f.Add("note", fmt.Sprintf("At most %d characters.", MaxNote))
		return ""
	}
	return n
}

// Record describes one consultation. SchoolYearID, InitiativeID and Reason
// may be empty only when no data is returned (Deny, NotFound).
type Record struct {
	Actor         identity.Actor
	SchoolYearID  string
	InitiativeID  string
	Operation     string
	Reason        string
	Note          string // "" = no note
	CredentialIDs []string
}

// Recorder writes consultations.
type Recorder struct {
	audit *audit.Logger
	clock clock.Clock
	users *users.Service
}

// New builds the recorder; users locks the accounts with too many denied
// attempts.
func New(a *audit.Logger, c clock.Clock, u *users.Service) *Recorder {
	return &Recorder{audit: a, clock: c, users: u}
}

// Record writes the consultation of an operation that returns data, in q (a
// transaction), and returns the consultation id.
func (r *Recorder) Record(ctx context.Context, q *sqlcdb.Queries, rec Record) (string, error) {
	return r.write(ctx, q, rec, OutcomeAllowed, "")
}

// NotFound writes the consultation of a lookup without a match. It does not
// count towards the lock. Without any open year it writes nothing.
func (r *Recorder) NotFound(ctx context.Context, q *sqlcdb.Queries, rec Record) error {
	if ok, err := r.fillYear(ctx, q, &rec); err != nil || !ok {
		return err
	}
	_, err := r.write(ctx, q, rec, OutcomeNotFound, "")
	return err
}

// Deny writes a denied attempt in q and returns the error to answer with:
// answer itself, or users.ErrAccountLocked when this attempt locked the
// account. The caller must commit the transaction and then send that error.
// Without any open year the attempt cannot be recorded.
func (r *Recorder) Deny(ctx context.Context, q *sqlcdb.Queries, rec Record, cause string, answer error) (refusal, err error) {
	ok, err := r.fillYear(ctx, q, &rec)
	if err != nil {
		return nil, err
	}
	if !ok {
		return answer, nil
	}
	if _, err := r.write(ctx, q, rec, OutcomeDenied, cause); err != nil {
		return nil, err
	}
	since, _, err := r.users.DeniedAttemptsSince(ctx, q, rec.Actor.UserID)
	if err != nil {
		return nil, err
	}
	n, err := q.CountDeniedSince(ctx, sqlcdb.CountDeniedSinceParams{UserID: rec.Actor.UserID, OccurredAt: since})
	if err != nil {
		return nil, fmt.Errorf("consultations: denied attempts: %w", err)
	}
	if n < users.MaxAttempts {
		return answer, nil
	}
	if err := r.users.Lock(ctx, q, rec.Actor.UserID, users.LockDeniedAttempts); err != nil {
		return nil, err
	}
	return users.ErrAccountLocked, nil
}

// fillYear sets the most recent open year when the record has none or names a
// closed one, whose audit key no longer exists; ok is false when there is no
// open year.
func (r *Recorder) fillYear(ctx context.Context, q *sqlcdb.Queries, rec *Record) (ok bool, err error) {
	if rec.SchoolYearID != "" {
		status, err := q.GetSchoolYearStatus(ctx, rec.SchoolYearID)
		if err != nil {
			return false, fmt.Errorf("consultations: year: %w", err)
		}
		if status == yearOpen {
			return true, nil
		}
	}
	id, err := q.LatestOpenSchoolYearID(ctx, rec.Actor.SchoolID)
	if store.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("consultations: open year: %w", err)
	}
	rec.SchoolYearID = id
	return true, nil
}

func (r *Recorder) write(ctx context.Context, q *sqlcdb.Queries, rec Record, outcome, cause string) (string, error) {
	key, err := r.audit.AuditKey(rec.SchoolYearID)
	if err != nil {
		return "", err
	}
	if key == nil {
		// Without the year's audit key credential ids could not be
		// pseudonymized: refuse rather than store them in clear.
		return "", errors.New("consultations: the year's audit key is not available")
	}
	var note []byte
	if rec.Note != "" {
		if note, err = envelope.Seal(key, envelope.KeyIDOf(key), []byte(rec.Note)); err != nil {
			return "", fmt.Errorf("consultations: seal note: %w", err)
		}
	}
	id := uuid.NewString()
	if err := q.CreateConsultation(ctx, sqlcdb.CreateConsultationParams{
		ID: id, SchoolID: rec.Actor.SchoolID, SchoolYearID: rec.SchoolYearID, InitiativeID: nullable(rec.InitiativeID),
		UserID: rec.Actor.UserID, Operation: rec.Operation, Reason: nullable(rec.Reason), NoteEnc: note,
		Outcome: outcome, CredentialCount: int64(len(rec.CredentialIDs)), OccurredAt: r.clock.Now().UnixMilli(),
		DenialCause: nullable(cause), Device: nullable(rec.Actor.Device),
	}); err != nil {
		return "", fmt.Errorf("consultations: create: %w", err)
	}
	for _, cid := range rec.CredentialIDs {
		if err := q.CreateConsultationCredential(ctx, sqlcdb.CreateConsultationCredentialParams{
			ConsultationID: id, CredentialHmac: hmacID(key, cid),
		}); err != nil {
			return "", fmt.Errorf("consultations: credential: %w", err)
		}
	}
	action, after := "recorded", map[string]any{
		"operation": rec.Operation, "reason": rec.Reason, "outcome": outcome,
		"credential_count": len(rec.CredentialIDs), "note": rec.Note != "", "device": rec.Actor.Device,
	}
	if outcome == OutcomeDenied {
		action, after = "denied", map[string]any{"operation": rec.Operation, "cause": cause, "device": rec.Actor.Device}
	}
	err = r.audit.Append(ctx, q, audit.Event{
		SchoolID: rec.Actor.SchoolID, ActorID: rec.Actor.UserID, ActorRole: rec.Actor.Role,
		Entity: "consultation", Action: action, SchoolYearID: rec.SchoolYearID, RecordID: id, After: after,
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

func nullable(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

// hmacID is HMAC-SHA-256(key, id as text), the same input as record_hmac.
func hmacID(key []byte, id string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(id))
	return m.Sum(nil)
}
