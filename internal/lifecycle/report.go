package lifecycle

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/onlitest/scrinium/internal/anchoring"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/docs"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
	"github.com/onlitest/scrinium/internal/years"
)

// Kinds of deletion report.
const (
	kindYearClosing    = "year_closing"
	kindStudentCleanup = "student_cleanup"
)

// reportData is the stored content of a report: everything the PDF needs that
// may change later. Never names, pseudonyms or ids of students.
type reportData struct {
	SchoolCode  string           `json:"school_code"`
	SchoolName  string           `json:"school_name"`
	Actor       string           `json:"actor"`
	Year        string           `json:"year,omitempty"`
	Credentials int64            `json:"credentials"`
	Initiatives int64            `json:"initiatives,omitempty"`
	Students    int64            `json:"students,omitempty"`
	BeyondEnd   []docs.BeyondEnd `json:"beyond_end,omitempty"`
}

// records is what the list of the reports counts.
func (d reportData) records(kind string) int64 {
	if kind == kindStudentCleanup {
		return d.Students
	}
	return d.Credentials
}

// writeReport stores a report in the transaction of its deletion, with the
// last row of the audit log at that moment.
func writeReport(ctx context.Context, q *sqlcdb.Queries, by identity.Actor, kind, yearID string, at time.Time, data reportData) (string, error) {
	school, err := q.GetSchool(ctx, by.SchoolID)
	if err != nil {
		return "", fmt.Errorf("lifecycle: school: %w", err)
	}
	actor, err := q.GetUser(ctx, by.UserID)
	if err != nil {
		return "", fmt.Errorf("lifecycle: actor: %w", err)
	}
	data.SchoolCode, data.SchoolName, data.Actor = school.Code, school.Name, actor.FirstName+" "+actor.LastName
	raw, err := json.Marshal(data)
	if err != nil {
		return "", fmt.Errorf("lifecycle: report: %w", err)
	}
	last, err := q.LastAuditEntry(ctx)
	if err != nil {
		return "", fmt.Errorf("lifecycle: last audit row: %w", err)
	}
	id := uuid.NewString()
	if err := q.CreateDeletionReport(ctx, sqlcdb.CreateDeletionReportParams{
		ID: id, SchoolID: by.SchoolID, Kind: kind, SchoolYearID: sql.NullString{String: yearID, Valid: yearID != ""},
		OccurredAt: at.UnixMilli(), ActorID: by.UserID, Data: string(raw), AuditSeq: last.Seq, AuditHash: last.Hash,
	}); err != nil {
		return "", fmt.Errorf("lifecycle: create report: %w", err)
	}
	return id, nil
}

// WriteCleanupReport stores the report of a removal of students
// (internal/rotation) in its transaction, after its audit rows.
func WriteCleanupReport(ctx context.Context, q *sqlcdb.Queries, by identity.Actor, at time.Time, students, credentials int64) (string, error) {
	return writeReport(ctx, q, by, kindStudentCleanup, "", at, reportData{Students: students, Credentials: credentials})
}

// Report is a deletion report in the list.
type Report struct {
	ID              string  `json:"id"`
	Kind            string  `json:"kind"`
	SchoolYearLabel *string `json:"school_year_label"`
	OccurredAt      string  `json:"occurred_at"`
	ActorName       string  `json:"actor_name"`
	Records         int64   `json:"records"`
}

func decodeReport(r sqlcdb.DeletionReport) (reportData, error) {
	var d reportData
	if err := json.Unmarshal([]byte(r.Data), &d); err != nil {
		return d, fmt.Errorf("lifecycle: report %s: %w", r.ID, err)
	}
	return d, nil
}

// Reports returns the deletion reports, newest first.
func (s *Service) Reports(ctx context.Context, by identity.Actor) ([]Report, error) {
	rows, err := s.d.Store.Queries.ListDeletionReports(ctx, by.SchoolID)
	if err != nil {
		return nil, fmt.Errorf("lifecycle: reports: %w", err)
	}
	out := make([]Report, 0, len(rows))
	for _, r := range rows {
		d, err := decodeReport(r)
		if err != nil {
			return nil, err
		}
		x := Report{ID: r.ID, Kind: r.Kind, OccurredAt: httpapi.FormatTime(r.OccurredAt), ActorName: d.Actor, Records: d.records(r.Kind)}
		if d.Year != "" {
			x.SchoolYearLabel = &d.Year
		}
		out = append(out, x)
	}
	return out, nil
}

// ReportPDF renders a report and names its file. The outcome and the recovery
// sheet are those of the year now.
func (s *Service) ReportPDF(ctx context.Context, by identity.Actor, id string) (name string, pdf []byte, err error) {
	q := s.d.Store.Queries
	r, err := q.GetDeletionReport(ctx, sqlcdb.GetDeletionReportParams{ID: id, SchoolID: by.SchoolID})
	if store.IsNotFound(err) {
		return "", nil, httpapi.ErrNotFound
	}
	if err != nil {
		return "", nil, fmt.Errorf("lifecycle: report: %w", err)
	}
	d, err := decodeReport(r)
	if err != nil {
		return "", nil, err
	}
	school := docs.School{Code: d.SchoolCode, Name: d.SchoolName}
	at := time.UnixMilli(r.OccurredAt)
	last := docs.AuditRow{Seq: r.AuditSeq, Hash: r.AuditHash}
	if r.Kind == kindStudentCleanup {
		pdf, err = docs.RenderStudentCleanup(docs.StudentCleanup{
			School: school, OccurredAt: at, Actor: d.Actor, Students: int(d.Students), Credentials: int(d.Credentials), Audit: last,
		})
		return docs.FileName("verbale-pulizia-studenti", clock.RomeDate(at)), pdf, err
	}
	y, err := loadYear(ctx, q, by.SchoolID, r.SchoolYearID.String)
	if err != nil {
		return "", nil, err
	}
	c := docs.YearClosing{
		School: school, Year: d.Year, OccurredAt: at, Actor: d.Actor, Credentials: int(d.Credentials),
		Initiatives: int(d.Initiatives), BeyondEnd: d.BeyondEnd, Shredded: y.Status == years.StatusShredded, Audit: last,
	}
	if y.SheetDestroyedAt.Valid {
		c.SheetDestroyedAt = time.UnixMilli(y.SheetDestroyedAt.Int64)
	}
	if c.Timestamp, err = s.timestamp(ctx, by.SchoolID, r.AuditSeq); err != nil {
		return "", nil, err
	}
	pdf, err = docs.RenderYearClosing(c)
	return docs.FileName("verbale-cancellazione", d.Year), pdf, err
}

// timestamp is the proof that covers a row of the audit log now.
func (s *Service) timestamp(ctx context.Context, schoolID string, seq int64) (docs.Timestamp, error) {
	a, err := s.d.Anchors.Covering(ctx, schoolID, seq)
	if err != nil {
		return docs.Timestamp{}, err
	}
	if a != nil && a.Status != anchoring.StatusQueued {
		t := docs.Timestamp{State: docs.TimestampSubmitted, Seq: a.Seq, SubmittedAt: time.UnixMilli(a.SubmittedAt.Int64), Block: a.BlockHeight.Int64}
		if a.Status == anchoring.StatusConfirmed {
			t.State = docs.TimestampConfirmed
		}
		return t, nil
	}
	active, err := s.d.Anchors.Active(ctx)
	if err != nil || !active {
		return docs.Timestamp{State: docs.TimestampOff}, err
	}
	return docs.Timestamp{State: docs.TimestampPending}, nil
}
