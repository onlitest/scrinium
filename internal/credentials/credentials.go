// Package credentials manages the credentials of an AI initiative, the
// transcoding table between students and pseudonyms (docs/specs/fetta-2.md
// §4.5; US-20 … US-25): generation, listing, export towards the AI platform,
// delivery sheets, new initial passwords, revocation and replacement.
//
// Pseudonyms and passwords reach the server only as envelopes sealed by the
// client with the initiative key, plus an HMAC index of the pseudonym: the
// server never opens them. Every operation that returns those envelopes
// records a consultation in the same transaction, committed before the
// response is written.
package credentials

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/consultations"
	"github.com/onlitest/scrinium/internal/envelope"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/initiatives"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// Limits.
const (
	MaxBatch      = 2000 // credentials per generation, ids per print
	MaxReason     = 500  // characters of a revocation reason
	indexSize     = 32
	reasonReplace = "replaced"
)

// API errors of this module.
var (
	ErrAiIDCollision = httpapi.NewError(http.StatusConflict, "ai_id_collision",
		"A pseudonym index already exists: generate new pseudonyms and retry.")
)

func errCredentialExists(field string) *httpapi.Error {
	e := httpapi.NewError(http.StatusConflict, "credential_exists",
		"The student already has an active or suspended credential in this initiative.")
	e.Fields = map[string]string{field: "The student already has an active or suspended credential."}
	return e
}

// Deps are the dependencies of the service.
type Deps struct {
	Store         *store.Store
	Audit         *audit.Logger
	Clock         clock.Clock
	Consultations *consultations.Recorder
	Grants        initiatives.Grants
}

// Service implements the credential use cases.
type Service struct{ d Deps }

// New builds the service.
func New(d Deps) *Service { return &Service{d: d} }

// Item is an element of the credential list: never ciphertexts or index.
type Item struct {
	ID               string  `json:"id"`
	StudentID        string  `json:"student_id"`
	Status           string  `json:"status"`
	CreatedAt        string  `json:"created_at"`
	RevokedAt        *string `json:"revoked_at"`
	RevocationReason *string `json:"revocation_reason"`
	Printed          bool    `json:"printed"`
}

// List returns the credentials of an initiative by creation time.
func (s *Service) List(ctx context.Context, a identity.Actor, iniID string) ([]Item, error) {
	var rows []sqlcdb.ListInitiativeCredentialsRow
	err := s.onInitiative(ctx, a, iniID, nil, func(q *sqlcdb.Queries, ini sqlcdb.Initiative) error {
		var err error
		if rows, err = q.ListInitiativeCredentials(ctx, ini.ID); err != nil {
			return fmt.Errorf("credentials: list: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := make([]Item, 0, len(rows))
	for _, r := range rows {
		it := Item{ID: r.ID, StudentID: r.StudentID, Status: r.Status, CreatedAt: httpapi.FormatTime(r.CreatedAt),
			Printed: r.PrintedAt.Valid}
		if r.RevokedAt.Valid {
			v := httpapi.FormatTime(r.RevokedAt.Int64)
			it.RevokedAt = &v
		}
		if r.RevocationReason.Valid {
			v := r.RevocationReason.String
			it.RevocationReason = &v
		}
		out = append(out, it)
	}
	return out, nil
}

// envelopeFor decodes a required envelope sealed with the initiative key.
func envelopeFor(f httpapi.Fields, name string, v *string, keyID []byte) []byte {
	if v == nil {
		f.Add(name, "Required.")
		return nil
	}
	b, ok := httpapi.FromB64(*v)
	if !ok || !envelope.ValidEnvelope(b) {
		f.Add(name, "Must be an envelope in base64url (45 to 65536 bytes).")
		return nil
	}
	if !bytes.Equal(b[1:1+envelope.KeyIDSize], keyID) {
		f.Add(name, "Must be sealed with the initiative key.")
		return nil
	}
	return b
}

func decodeIndex(f httpapi.Fields, name string, v *string) []byte {
	if v == nil {
		f.Add(name, "Required.")
		return nil
	}
	b, ok := httpapi.FromB64(*v)
	if !ok || len(b) != indexSize {
		f.Add(name, "Must be 32 bytes in base64url.")
		return nil
	}
	return b
}

// SecretInput is the encrypted part of a credential; nil is missing.
type SecretInput struct {
	AiIDEnc            *string `json:"ai_id_enc"`
	AiIDIndex          *string `json:"ai_id_index"`
	InitialPasswordEnc *string `json:"initial_password_enc"`
}

type secret struct {
	aiIDEnc, index, password []byte
}

// validate checks the envelopes against the initiative; prefix is the
// field path prefix ("" or "credentials[i].").
func (in SecretInput) validate(f httpapi.Fields, prefix string, ini sqlcdb.Initiative) secret {
	var s secret
	s.aiIDEnc = envelopeFor(f, prefix+"ai_id_enc", in.AiIDEnc, ini.KeyID)
	s.index = decodeIndex(f, prefix+"ai_id_index", in.AiIDIndex)
	switch {
	case ini.RequiresInitialPassword:
		s.password = envelopeFor(f, prefix+"initial_password_enc", in.InitialPasswordEnc, ini.KeyID)
	case in.InitialPasswordEnc != nil:
		f.Add(prefix+"initial_password_enc", "The initiative does not use initial passwords.")
	}
	return s
}

// GenerateItem is an element of a generation request.
type GenerateItem struct {
	StudentID *string `json:"student_id"`
	SecretInput
}

// GenerateInput is the body of POST /initiatives/{id}/credentials.
type GenerateInput struct {
	Credentials *[]GenerateItem `json:"credentials"`
}

// Generate creates one credential per element, all or nothing (US-20).
func (s *Service) Generate(ctx context.Context, a identity.Actor, iniID string, in GenerateInput, bodyErr error) (int, error) {
	n := 0
	err := s.onInitiative(ctx, a, iniID, nil, func(q *sqlcdb.Queries, ini sqlcdb.Initiative) error {
		if bodyErr != nil {
			return bodyErr
		}
		var err error
		n, err = s.generate(ctx, q, a, ini, in)
		return err
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}

func (s *Service) generate(ctx context.Context, q *sqlcdb.Queries, a identity.Actor, ini sqlcdb.Initiative, in GenerateInput) (int, error) {
	if in.Credentials == nil || len(*in.Credentials) == 0 || len(*in.Credentials) > MaxBatch {
		return 0, httpapi.InvalidField("credentials", fmt.Sprintf("Must contain 1 to %d elements.", MaxBatch))
	}
	items := *in.Credentials
	f := httpapi.Fields{}
	students := make([]string, len(items))
	secrets := make([]secret, len(items))
	seenStudent, seenIndex := map[string]bool{}, map[string]bool{}
	for i, it := range items {
		p := fmt.Sprintf("credentials[%d].", i)
		if it.StudentID == nil {
			f.Add(p+"student_id", "Required.")
		} else if sid := strings.ToLower(*it.StudentID); !initiatives.ValidUUID(sid) {
			f.Add(p+"student_id", "Must be a UUID.")
		} else if seenStudent[sid] {
			f.Add(p+"student_id", "Repeated in the request.")
		} else {
			seenStudent[sid] = true
			students[i] = sid
		}
		secrets[i] = it.SecretInput.validate(f, p, ini)
		if idx := secrets[i].index; idx != nil {
			if seenIndex[string(idx)] {
				f.Add(p+"ai_id_index", "Repeated in the request.")
			}
			seenIndex[string(idx)] = true
		}
	}
	if err := f.Err(); err != nil {
		return 0, err
	}
	for i, sid := range students {
		if _, err := q.GetStudent(ctx, sqlcdb.GetStudentParams{ID: sid, SchoolID: a.SchoolID}); store.IsNotFound(err) {
			f.Add(fmt.Sprintf("credentials[%d].student_id", i), "Unknown student.")
		} else if err != nil {
			return 0, fmt.Errorf("credentials: student: %w", err)
		}
	}
	if err := f.Err(); err != nil {
		return 0, err
	}
	if ini.Status != initiatives.StatusActive {
		return 0, initiatives.ErrInitiativeNotActive
	}

	for i, sid := range students {
		n, err := q.CountLiveStudentCredentials(ctx, sqlcdb.CountLiveStudentCredentialsParams{InitiativeID: ini.ID, StudentID: sid})
		if err != nil {
			return 0, fmt.Errorf("credentials: existing: %w", err)
		}
		if n > 0 {
			return 0, errCredentialExists(fmt.Sprintf("credentials[%d].student_id", i))
		}
	}
	for i, sid := range students {
		if _, err := s.insert(ctx, q, a, ini, sid, secrets[i]); err != nil {
			return 0, err
		}
	}
	return len(students), s.auditGenerated(ctx, q, a, ini, len(students), false)
}

// insert creates an active credential, refusing an index already in use.
func (s *Service) insert(ctx context.Context, q *sqlcdb.Queries, a identity.Actor, ini sqlcdb.Initiative, studentID string, sec secret) (string, error) {
	n, err := q.CountCredentialIndex(ctx, sec.index)
	if err != nil {
		return "", fmt.Errorf("credentials: index: %w", err)
	}
	if n > 0 {
		return "", ErrAiIDCollision
	}
	id := uuid.NewString()
	now := s.d.Clock.Now().UnixMilli()
	if err := q.CreateCredential(ctx, sqlcdb.CreateCredentialParams{
		ID: id, SchoolID: a.SchoolID, InitiativeID: ini.ID, StudentID: studentID, AiIDEnc: sec.aiIDEnc,
		AiIDIndex: sec.index, InitialPasswordEnc: sec.password, CreatedBy: a.UserID, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		return "", fmt.Errorf("credentials: create: %w", err)
	}
	return id, nil
}

func (s *Service) auditGenerated(ctx context.Context, q *sqlcdb.Queries, a identity.Actor, ini sqlcdb.Initiative, n int, replacement bool) error {
	return s.d.Audit.Append(ctx, q, audit.Event{
		SchoolID: a.SchoolID, ActorID: a.UserID, ActorRole: a.Role, Entity: "credentials", Action: "generated",
		SchoolYearID: ini.SchoolYearID, RecordID: ini.ID,
		After: map[string]any{"count": n, "replacement": replacement},
	})
}

// PrintInput is the body of POST /initiatives/{id}/print.
type PrintInput struct {
	CredentialIDs *[]string `json:"credential_ids"`
	Note          *string   `json:"note"`
}

// PrintRow is a row of the delivery sheets.
type PrintRow struct {
	CredentialID       string  `json:"credential_id"`
	StudentID          string  `json:"student_id"`
	AiIDEnc            string  `json:"ai_id_enc"`
	InitialPasswordEnc *string `json:"initial_password_enc"`
}

// PrintResult is the body of the print.
type PrintResult struct {
	ConsultationID string     `json:"consultation_id"`
	Rows           []PrintRow `json:"rows"`
}

// Print returns the requested active credentials, in order, for the
// delivery sheets (US-22). A reprint needs a note.
func (s *Service) Print(ctx context.Context, a identity.Actor, iniID string, in PrintInput, bodyErr error) (PrintResult, error) {
	f := httpapi.Fields{}
	var ids []string
	if in.CredentialIDs == nil || len(*in.CredentialIDs) == 0 || len(*in.CredentialIDs) > MaxBatch {
		f.Add("credential_ids", fmt.Sprintf("Must contain 1 to %d ids.", MaxBatch))
	} else {
		seen := map[string]bool{}
		for i, id := range *in.CredentialIDs {
			id = strings.ToLower(id)
			switch {
			case !initiatives.ValidUUID(id):
				f.Add(fmt.Sprintf("credential_ids[%d]", i), "Must be a UUID.")
			case seen[id]:
				f.Add(fmt.Sprintf("credential_ids[%d]", i), "Repeated in the request.")
			}
			seen[id] = true
			ids = append(ids, id)
		}
	}
	n := consultations.Note(f, in.Note)
	attempt := &consultations.Record{Operation: consultations.OpPrint, Note: n}
	var out PrintResult
	err := s.onInitiative(ctx, a, iniID, attempt, func(q *sqlcdb.Queries, ini sqlcdb.Initiative) error {
		if err := firstErr(bodyErr, f.Err()); err != nil {
			return err
		}
		if ini.Status != initiatives.StatusActive {
			return initiatives.ErrInitiativeNotActive
		}
		creds := make([]sqlcdb.Credential, len(ids))
		reprint := false
		for i, id := range ids {
			c, err := q.GetCredential(ctx, sqlcdb.GetCredentialParams{ID: id, SchoolID: a.SchoolID})
			switch {
			case store.IsNotFound(err):
				f.Add(fmt.Sprintf("credential_ids[%d]", i), "Unknown credential.")
			case err != nil:
				return fmt.Errorf("credentials: get: %w", err)
			case c.InitiativeID != ini.ID:
				f.Add(fmt.Sprintf("credential_ids[%d]", i), "The credential belongs to another initiative.")
			case c.Status != initiatives.CredActive:
				f.Add(fmt.Sprintf("credential_ids[%d]", i), "The credential is not active.")
			default:
				creds[i] = c
				reprint = reprint || c.PrintedAt.Valid
			}
		}
		if err := f.Err(); err != nil {
			return err
		}
		if reprint && n == "" {
			return httpapi.InvalidField("note", "A reprint requires a note (1 to 500 characters).")
		}
		now := s.d.Clock.Now().UnixMilli()
		out.Rows = make([]PrintRow, 0, len(creds))
		for _, c := range creds {
			if err := q.MarkCredentialPrinted(ctx, sqlcdb.MarkCredentialPrintedParams{
				PrintedAt: sqlNullInt(now), UpdatedAt: now, ID: c.ID,
			}); err != nil {
				return fmt.Errorf("credentials: printed: %w", err)
			}
			out.Rows = append(out.Rows, PrintRow{CredentialID: c.ID, StudentID: c.StudentID,
				AiIDEnc: httpapi.B64(c.AiIDEnc), InitialPasswordEnc: httpapi.OptB64(c.InitialPasswordEnc)})
		}
		var err error
		out.ConsultationID, err = s.d.Consultations.Record(ctx, q, consultations.Record{
			Actor: a, SchoolYearID: ini.SchoolYearID, InitiativeID: ini.ID, Operation: consultations.OpPrint,
			Reason: consultations.ReasonCredentialDelivery, Note: n, CredentialIDs: ids,
		})
		return err
	})
	if err != nil {
		return PrintResult{}, err
	}
	return out, nil
}

// PasswordInput is the body of POST /credentials/{id}/password.
type PasswordInput struct {
	InitialPasswordEnc *string `json:"initial_password_enc"`
}

// ResetPassword replaces the initial password envelope of an active
// credential (US-23). The client shows the new password, so it is recorded as
// a consultation.
func (s *Service) ResetPassword(ctx context.Context, a identity.Actor, credID string, in PasswordInput, bodyErr error) error {
	attempt := &consultations.Record{Operation: consultations.OpPassword}
	return s.onCredential(ctx, a, credID, attempt, func(q *sqlcdb.Queries, c sqlcdb.Credential, ini sqlcdb.Initiative) error {
		if bodyErr != nil {
			return bodyErr
		}
		f := httpapi.Fields{}
		var pwd []byte
		if !ini.RequiresInitialPassword {
			f.Add("initial_password_enc", "The initiative does not use initial passwords.")
		} else {
			pwd = envelopeFor(f, "initial_password_enc", in.InitialPasswordEnc, ini.KeyID)
		}
		if err := f.Err(); err != nil {
			return err
		}
		if ini.Status != initiatives.StatusActive {
			return initiatives.ErrInitiativeNotActive
		}
		if c.Status != initiatives.CredActive {
			return initiatives.ErrInvalidTransition
		}
		if err := q.SetCredentialPassword(ctx, sqlcdb.SetCredentialPasswordParams{
			InitialPasswordEnc: pwd, UpdatedAt: s.d.Clock.Now().UnixMilli(), ID: c.ID,
		}); err != nil {
			return fmt.Errorf("credentials: password: %w", err)
		}
		if _, err := s.d.Consultations.Record(ctx, q, consultations.Record{
			Actor: a, SchoolYearID: ini.SchoolYearID, InitiativeID: ini.ID, Operation: consultations.OpPassword,
			Reason: consultations.ReasonCredentialDelivery, CredentialIDs: []string{c.ID},
		}); err != nil {
			return err
		}
		return s.d.Audit.Append(ctx, q, audit.Event{
			SchoolID: a.SchoolID, ActorID: a.UserID, ActorRole: a.Role, Entity: "credential", Action: "password_reset",
			SchoolYearID: ini.SchoolYearID, RecordID: c.ID, After: map[string]any{"password_reset": true},
		})
	})
}

// RevokeInput is the body of POST /credentials/{id}/revoke.
type RevokeInput struct {
	Reason *string `json:"reason"`
}

// Revoke revokes an active or suspended credential with a reason (US-24).
func (s *Service) Revoke(ctx context.Context, a identity.Actor, credID string, in RevokeInput, bodyErr error) error {
	return s.onCredential(ctx, a, credID, nil, func(q *sqlcdb.Queries, c sqlcdb.Credential, ini sqlcdb.Initiative) error {
		if bodyErr != nil {
			return bodyErr
		}
		reason := ""
		if in.Reason != nil {
			reason = strings.TrimSpace(*in.Reason)
		}
		if n := utf8.RuneCountInString(reason); n < 1 || n > MaxReason {
			return httpapi.InvalidField("reason", fmt.Sprintf("Required: 1 to %d characters.", MaxReason))
		}
		return s.revoke(ctx, q, a, c, ini, reason)
	})
}

func (s *Service) revoke(ctx context.Context, q *sqlcdb.Queries, a identity.Actor, c sqlcdb.Credential, ini sqlcdb.Initiative, reason string) error {
	if c.Status != initiatives.CredActive && c.Status != initiatives.CredSuspended {
		return initiatives.ErrInvalidTransition
	}
	now := s.d.Clock.Now().UnixMilli()
	if err := q.RevokeCredential(ctx, sqlcdb.RevokeCredentialParams{
		RevocationReason: sqlNullString(reason), RevokedAt: sqlNullInt(now), UpdatedAt: now, ID: c.ID,
	}); err != nil {
		return fmt.Errorf("credentials: revoke: %w", err)
	}
	// after_data is encrypted with the year's audit key.
	return s.d.Audit.Append(ctx, q, audit.Event{
		SchoolID: a.SchoolID, ActorID: a.UserID, ActorRole: a.Role, Entity: "credential", Action: "revoked",
		SchoolYearID: ini.SchoolYearID, RecordID: c.ID,
		After: map[string]any{"previous_status": c.Status, "reason": reason},
	})
}

// Replace revokes an active credential ("replaced") and creates a new one
// for the same student, without any link between the two (US-25).
func (s *Service) Replace(ctx context.Context, a identity.Actor, credID string, in SecretInput, bodyErr error) (string, error) {
	var newID string
	err := s.onCredential(ctx, a, credID, nil, func(q *sqlcdb.Queries, c sqlcdb.Credential, ini sqlcdb.Initiative) error {
		if bodyErr != nil {
			return bodyErr
		}
		f := httpapi.Fields{}
		sec := in.validate(f, "", ini)
		if err := f.Err(); err != nil {
			return err
		}
		if ini.Status != initiatives.StatusActive {
			return initiatives.ErrInitiativeNotActive
		}
		if c.Status != initiatives.CredActive {
			return initiatives.ErrInvalidTransition
		}
		if n, err := q.CountCredentialIndex(ctx, sec.index); err != nil {
			return fmt.Errorf("credentials: index: %w", err)
		} else if n > 0 {
			return ErrAiIDCollision
		}
		if err := s.revoke(ctx, q, a, c, ini, reasonReplace); err != nil {
			return err
		}
		var err error
		if newID, err = s.insert(ctx, q, a, ini, c.StudentID, sec); err != nil {
			return err
		}
		return s.auditGenerated(ctx, q, a, ini, 1, true)
	})
	if err != nil {
		return "", err
	}
	return newID, nil
}

func sqlNullInt(v int64) sql.NullInt64 { return sql.NullInt64{Int64: v, Valid: true} }

func sqlNullString(v string) sql.NullString { return sql.NullString{String: v, Valid: true} }
