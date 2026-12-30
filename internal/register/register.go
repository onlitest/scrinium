// Package register lets the principal read the register of the consultations
// and the audit log (docs/specs/fetta-7.md §3; US-29).
//
// The values of the audit log and the notes stay sealed in the answers: the
// browser opens them with the audit key of the year, which it asks for after
// a step-up. Only the PDF with the notes, asked for explicitly, opens them
// here.
package register

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/docs"
	"github.com/onlitest/scrinium/internal/envelope"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/initiatives"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
	"github.com/onlitest/scrinium/internal/years"
)

// maxExport is the largest number of rows of a PDF.
const maxExport = 5000

var errTooManyRows = httpapi.NewError(http.StatusConflict, "too_many_rows", "Too many rows for a PDF: narrow the filters.")

// Service reads the registers.
type Service struct {
	store *store.Store
	audit *audit.Logger
	clock clock.Clock
}

// New builds the service.
func New(st *store.Store, a *audit.Logger, c clock.Clock) *Service {
	return &Service{store: st, audit: a, clock: c}
}

// Person is a user as shown in the registers.
type Person struct {
	ID        string `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

// PersonWithRole is the user of a consultation.
type PersonWithRole struct {
	Person
	Role string `json:"role"`
}

// Named is an initiative.
type Named struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Consultation is a row of the register of the consultations.
type Consultation struct {
	ID              string         `json:"id"`
	OccurredAt      string         `json:"occurred_at"`
	User            PersonWithRole `json:"user"`
	Initiative      *Named         `json:"initiative"`
	Operation       string         `json:"operation"`
	Reason          *string        `json:"reason"`
	Outcome         string         `json:"outcome"`
	DenialCause     *string        `json:"denial_cause"`
	CredentialCount int64          `json:"credential_count"`
	Device          *string        `json:"device"`
	HasNote         bool           `json:"has_note"`
	NoteEnc         *string        `json:"note_enc"`
}

func loadYear(ctx context.Context, q *sqlcdb.Queries, by identity.Actor, id string) (sqlcdb.SchoolYear, error) {
	y, err := q.GetSchoolYear(ctx, sqlcdb.GetSchoolYearParams{ID: id, SchoolID: by.SchoolID})
	if store.IsNotFound(err) {
		return y, httpapi.ErrNotFound
	}
	if err != nil {
		return y, fmt.Errorf("register: year: %w", err)
	}
	return y, nil
}

func (c ConsultationFilter) list(by identity.Actor, limit, offset int64) sqlcdb.ListConsultationsParams {
	p := sqlcdb.ListConsultationsParams{
		SchoolID: by.SchoolID, SchoolYearID: c.SchoolYearID, UserID: optional(c.UserID), InitiativeID: optional(c.InitiativeID),
		Operation: optional(c.Operation), Outcome: optional(c.Outcome), Reason: optional(c.Reason), Limit: limit, Offset: offset,
	}
	if c.since != nil {
		p.Since = c.since.UnixMilli()
	}
	if c.before != nil {
		p.Before = c.before.UnixMilli()
	}
	return p
}

// Consultations returns a page of the register of a year, newest first.
func (s *Service) Consultations(ctx context.Context, by identity.Actor, f ConsultationFilter, page httpapi.Page) (httpapi.List[Consultation], error) {
	out := httpapi.List[Consultation]{Items: []Consultation{}}
	q := s.store.Queries
	y, err := loadYear(ctx, q, by, f.SchoolYearID)
	if err != nil {
		return out, err
	}
	p := f.list(by, page.Limit(), page.Offset())
	if out.Total, err = q.CountConsultations(ctx, sqlcdb.CountConsultationsParams{
		SchoolID: p.SchoolID, SchoolYearID: p.SchoolYearID, UserID: p.UserID, InitiativeID: p.InitiativeID,
		Operation: p.Operation, Outcome: p.Outcome, Reason: p.Reason, Since: p.Since, Before: p.Before,
	}); err != nil {
		return out, fmt.Errorf("register: count consultations: %w", err)
	}
	rows, err := q.ListConsultations(ctx, p)
	if err != nil {
		return out, fmt.Errorf("register: consultations: %w", err)
	}
	for _, r := range rows {
		c := Consultation{
			ID: r.ID, OccurredAt: httpapi.FormatTime(r.OccurredAt),
			User:      PersonWithRole{Person{ID: r.UserID, FirstName: r.FirstName, LastName: r.LastName}, r.Role},
			Operation: r.Operation, Reason: text(r.Reason), Outcome: r.Outcome, DenialCause: text(r.DenialCause),
			CredentialCount: r.CredentialCount, Device: text(r.Device), HasNote: r.NoteEnc != nil,
		}
		if r.InitiativeID.Valid {
			c.Initiative = &Named{ID: r.InitiativeID.String, Name: r.InitiativeName.String}
		}
		if y.Status == years.StatusOpen {
			c.NoteEnc = httpapi.OptB64(r.NoteEnc)
		}
		out.Items = append(out.Items, c)
	}
	return out, nil
}

// How the values of an audit row can be read.
const (
	contentNone      = "none"
	contentClear     = "clear"     // written before the first year
	contentSealed    = "sealed"    // with the audit key of the year
	contentDestroyed = "destroyed" // the key is gone with its year
)

// Entry is a row of the audit log.
type Entry struct {
	Seq          int64   `json:"seq"`
	OccurredAt   string  `json:"occurred_at"`
	Actor        *Person `json:"actor"`
	ActorRole    *string `json:"actor_role"`
	Entity       string  `json:"entity"`
	Action       string  `json:"action"`
	SchoolYearID *string `json:"school_year_id"`
	Content      string  `json:"content"`
	BeforeData   *string `json:"before_data"`
	AfterData    *string `json:"after_data"`
}

func content(r sqlcdb.ListAuditRegisterRow) string {
	data := r.AfterData
	if data == nil {
		data = r.BeforeData
	}
	switch {
	case data == nil:
		return contentNone
	case !envelope.ValidEnvelope(data):
		return contentClear
	case r.YearStatus.String != years.StatusOpen:
		return contentDestroyed
	}
	return contentSealed
}

// Audit returns a page of the audit log, newest first.
func (s *Service) Audit(ctx context.Context, by identity.Actor, f AuditFilter, page httpapi.Page) (httpapi.List[Entry], error) {
	out := httpapi.List[Entry]{Items: []Entry{}}
	p := sqlcdb.ListAuditRegisterParams{
		SchoolID: nullable(by.SchoolID), SchoolYearID: optional(f.SchoolYearID), UserID: optional(f.UserID), Entity: optional(f.Entity),
		Limit: page.Limit(), Offset: page.Offset(),
	}
	if f.since != nil {
		p.Since = f.since.UTC().Format(audit.TimeFormat)
	}
	if f.before != nil {
		p.Before = f.before.UTC().Format(audit.TimeFormat)
	}
	var err error
	if out.Total, err = s.store.Queries.CountAuditRegister(ctx, sqlcdb.CountAuditRegisterParams{
		SchoolID: p.SchoolID, SchoolYearID: p.SchoolYearID, UserID: p.UserID, Entity: p.Entity, Since: p.Since, Before: p.Before,
	}); err != nil {
		return out, fmt.Errorf("register: count audit rows: %w", err)
	}
	rows, err := s.store.Queries.ListAuditRegister(ctx, p)
	if err != nil {
		return out, fmt.Errorf("register: audit rows: %w", err)
	}
	for _, r := range rows {
		e := Entry{
			Seq: r.Seq, OccurredAt: r.OccurredAt, ActorRole: text(r.ActorRole), Entity: r.Entity, Action: r.Action,
			SchoolYearID: text(r.SchoolYearID), Content: content(r),
		}
		if r.ActorID.Valid && r.FirstName.Valid {
			e.Actor = &Person{ID: r.ActorID.String, FirstName: r.FirstName.String, LastName: r.LastName.String}
		}
		if e.Content != contentDestroyed {
			e.BeforeData, e.AfterData = httpapi.OptB64(r.BeforeData), httpapi.OptB64(r.AfterData)
		}
		out.Items = append(out.Items, e)
	}
	return out, nil
}

// AuditKey returns the audit key of an open year.
func (s *Service) AuditKey(ctx context.Context, by identity.Actor, yearID string) ([]byte, error) {
	y, err := loadYear(ctx, s.store.Queries, by, yearID)
	if err != nil {
		return nil, err
	}
	return s.openYearKey(y)
}

func (s *Service) openYearKey(y sqlcdb.SchoolYear) ([]byte, error) {
	if y.Status != years.StatusOpen {
		return nil, initiatives.ErrYearNotOpen
	}
	key, err := s.audit.AuditKey(y.ID)
	if err != nil {
		return nil, err
	}
	if key == nil {
		return nil, fmt.Errorf("register: the audit key of the year is not available")
	}
	return key, nil
}

// ExportInput asks for the PDF of the consultations.
type ExportInput struct {
	ConsultationFilter
	IncludeNotes bool `json:"include_notes"`
}

// exported is what the audit log keeps of an export.
type exported struct {
	ExportInput
	Rows int `json:"rows"`
}

// Export renders the register as a PDF, after recording the export.
func (s *Service) Export(ctx context.Context, by identity.Actor, in ExportInput) (name string, pdf []byte, err error) {
	fields := httpapi.Fields{}
	in.validate(fields)
	if err := fields.Err(); err != nil {
		return "", nil, err
	}
	var doc docs.Consultations
	err = s.store.Tx(ctx, func(q *sqlcdb.Queries) error {
		y, err := loadYear(ctx, q, by, in.SchoolYearID)
		if err != nil {
			return err
		}
		var key []byte
		if in.IncludeNotes {
			if key, err = s.openYearKey(y); err != nil {
				return err
			}
		}
		rows, err := q.ListConsultations(ctx, in.list(by, maxExport+1, 0))
		if err != nil {
			return fmt.Errorf("register: consultations: %w", err)
		}
		if len(rows) > maxExport {
			return errTooManyRows
		}
		if doc, err = s.document(ctx, q, by, in, y); err != nil {
			return err
		}
		slices.Reverse(rows)
		for _, r := range rows {
			row, err := exportRow(r, key)
			if err != nil {
				return err
			}
			doc.Rows = append(doc.Rows, row)
		}
		if err := s.audit.Append(ctx, q, audit.Event{
			SchoolID: by.SchoolID, ActorID: by.UserID, ActorRole: by.Role, Entity: "consultations", Action: "exported",
			SchoolYearID: y.ID, After: exported{in, len(rows)},
		}); err != nil {
			return err
		}
		last, err := q.LastAuditEntry(ctx)
		if err != nil {
			return fmt.Errorf("register: last audit row: %w", err)
		}
		doc.Audit = docs.AuditRow{Seq: last.Seq, Hash: last.Hash}
		return nil
	})
	if err != nil {
		return "", nil, err
	}
	pdf, err = docs.RenderConsultations(doc)
	return docs.FileName("registro-consultazioni", doc.Year), pdf, err
}

// document fills the heading of the PDF.
func (s *Service) document(ctx context.Context, q *sqlcdb.Queries, by identity.Actor, in ExportInput, y sqlcdb.SchoolYear) (docs.Consultations, error) {
	school, err := q.GetSchool(ctx, by.SchoolID)
	if err != nil {
		return docs.Consultations{}, fmt.Errorf("register: school: %w", err)
	}
	actor, err := q.GetUser(ctx, by.UserID)
	if err != nil {
		return docs.Consultations{}, fmt.Errorf("register: actor: %w", err)
	}
	doc := docs.Consultations{
		School: docs.School{Code: school.Code, Name: school.Name}, Year: y.Label, From: value(in.From), To: value(in.To),
		Operation: value(in.Operation), Outcome: value(in.Outcome), Reason: value(in.Reason),
		CreatedAt: s.clock.Now(), CreatedBy: fullName(actor.FirstName, actor.LastName), IncludeNotes: in.IncludeNotes,
	}
	if in.UserID != nil {
		u, err := q.GetUser(ctx, *in.UserID)
		switch {
		case err == nil && u.SchoolID == by.SchoolID:
			doc.User = fullName(u.FirstName, u.LastName)
		case err == nil || store.IsNotFound(err):
			doc.User = *in.UserID
		default:
			return doc, fmt.Errorf("register: user: %w", err)
		}
	}
	if in.InitiativeID != nil {
		i, err := q.GetInitiative(ctx, sqlcdb.GetInitiativeParams{ID: *in.InitiativeID, SchoolID: by.SchoolID})
		switch {
		case err == nil:
			doc.Initiative = i.Name
		case store.IsNotFound(err):
			doc.Initiative = *in.InitiativeID
		default:
			return doc, fmt.Errorf("register: initiative: %w", err)
		}
	}
	return doc, nil
}

// exportRow prepares a row of the PDF; key opens the notes, nil leaves them
// out.
func exportRow(r sqlcdb.ListConsultationsRow, key []byte) (docs.ConsultationRow, error) {
	out := docs.ConsultationRow{
		OccurredAt: time.UnixMilli(r.OccurredAt), User: fullName(r.FirstName, r.LastName), Role: r.Role,
		Initiative: r.InitiativeName.String, Operation: r.Operation, Reason: r.Reason.String, Outcome: r.Outcome,
		DenialCause: r.DenialCause.String, Credentials: int(r.CredentialCount), Device: r.Device.String, HasNote: r.NoteEnc != nil,
	}
	if key != nil && r.NoteEnc != nil {
		note, err := envelope.Open(key, envelope.KeyIDOf(key), r.NoteEnc)
		if err != nil {
			return out, fmt.Errorf("register: note: %w", err)
		}
		out.Note = string(note)
	}
	return out, nil
}

func fullName(first, last string) string { return first + " " + last }

func value(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func text(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	return &v.String
}

func nullable(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }
