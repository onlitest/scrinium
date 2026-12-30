package integrity

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/docs"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// signaturePurpose starts the signed text of a report.
const signaturePurpose = "scrinium/integrity-report/v1\n"

var errReportAltered = httpapi.NewError(http.StatusConflict, "report_altered", "The report was altered: its signature does not match.")

// reportData is the signed content of a report: all that the PDF says.
type reportData struct {
	ID         string `json:"id"`
	OccurredAt string `json:"occurred_at"`
	SchoolCode string `json:"school_code"`
	SchoolName string `json:"school_name"`
	Actor      string `json:"actor"`
	Result     Result `json:"result"`
}

// Report is a report in the list.
type Report struct {
	ID         string `json:"id"`
	OccurredAt string `json:"occurred_at"`
	ActorName  string `json:"actor_name"`
	Status     string `json:"status"`
}

func (d reportData) summary() Report {
	return Report{ID: d.ID, OccurredAt: d.OccurredAt, ActorName: d.Actor, Status: d.Result.Status}
}

// CreateReport repeats the verification and stores its signed result.
func (s *Service) CreateReport(ctx context.Context, by identity.Actor) (Report, error) {
	result, err := s.Verify(ctx, by)
	if err != nil {
		return Report{}, err
	}
	now := s.d.Clock.Now()
	d := reportData{ID: uuid.NewString(), OccurredAt: httpapi.FormatTime(now.UnixMilli()), Result: result}
	err = s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		school, err := q.GetSchool(ctx, by.SchoolID)
		if err != nil {
			return fmt.Errorf("integrity: school: %w", err)
		}
		actor, err := q.GetUser(ctx, by.UserID)
		if err != nil {
			return fmt.Errorf("integrity: actor: %w", err)
		}
		d.SchoolCode, d.SchoolName, d.Actor = school.Code, school.Name, actor.FirstName+" "+actor.LastName
		raw, err := json.Marshal(d)
		if err != nil {
			return fmt.Errorf("integrity: report: %w", err)
		}
		if err := q.CreateIntegrityReport(ctx, sqlcdb.CreateIntegrityReportParams{
			ID: d.ID, SchoolID: by.SchoolID, OccurredAt: now.UnixMilli(), ActorID: by.UserID,
			Data: string(raw), Signature: s.d.Audit.Sign(signaturePurpose, raw),
		}); err != nil {
			return fmt.Errorf("integrity: create report: %w", err)
		}
		return s.d.Audit.Append(ctx, q, audit.Event{
			SchoolID: by.SchoolID, ActorID: by.UserID, ActorRole: by.Role, Entity: "integrity_report", Action: "created",
			RecordID: d.ID, After: map[string]any{"status": result.Status, "rows_checked": result.RowsChecked},
		})
	})
	return d.summary(), err
}

// Reports returns the reports, newest first. One whose content cannot be read
// any more is still listed: its PDF tells that it was altered.
func (s *Service) Reports(ctx context.Context, by identity.Actor) ([]Report, error) {
	rows, err := s.d.Store.Queries.ListIntegrityReports(ctx, by.SchoolID)
	if err != nil {
		return nil, fmt.Errorf("integrity: reports: %w", err)
	}
	out := make([]Report, 0, len(rows))
	for _, r := range rows {
		var d reportData
		if json.Unmarshal([]byte(r.Data), &d) != nil || d.Result.Status != statusOK {
			d.Result.Status = statusBroken
		}
		d.ID, d.OccurredAt = r.ID, httpapi.FormatTime(r.OccurredAt)
		out = append(out, d.summary())
	}
	return out, nil
}

// ReportPDF checks the signature of a report and renders it.
func (s *Service) ReportPDF(ctx context.Context, by identity.Actor, id string) (name string, pdf []byte, err error) {
	r, err := s.d.Store.Queries.GetIntegrityReport(ctx, sqlcdb.GetIntegrityReportParams{ID: id, SchoolID: by.SchoolID})
	if store.IsNotFound(err) {
		return "", nil, httpapi.ErrNotFound
	}
	if err != nil {
		return "", nil, fmt.Errorf("integrity: report: %w", err)
	}
	raw := []byte(r.Data)
	var d reportData
	if !s.d.Audit.VerifySignature(signaturePurpose, raw, r.Signature) || json.Unmarshal(raw, &d) != nil || d.ID != r.ID {
		return "", nil, errReportAltered
	}
	at, err := time.Parse(time.RFC3339, d.OccurredAt)
	if err != nil {
		return "", nil, errReportAltered
	}
	hash := sha256.Sum256(raw)
	res := d.Result
	doc := docs.Integrity{
		School: docs.School{Code: d.SchoolCode, Name: d.SchoolName}, OccurredAt: at, Actor: d.Actor, OK: res.Status == statusOK,
		RowsChecked: res.RowsChecked, FirstBrokenSeq: res.FirstBrokenSeq,
		ConsultationsChecked: res.Consultations.RowsChecked, Mismatches: res.Consultations.Mismatches,
		Anchors: res.Anchors.Checked, FirstBrokenAnchor: res.Anchors.FirstBrokenSeq,
		Confirmed: res.Anchors.Confirmed, Verified: res.Anchors.Verified,
		DataHash: hash[:], Signature: r.Signature, PublicKey: s.d.Audit.PublicKey(),
	}
	if l := res.Anchors.Latest; l != nil {
		doc.Latest = &docs.IntegrityAnchor{Seq: l.Seq, Block: l.BlockHeight}
		if l.BlockTime != nil {
			doc.Latest.BlockTime = *l.BlockTime
		}
	}
	pdf, err = docs.RenderIntegrity(doc)
	return docs.FileName("report-integrita", clock.RomeDate(at)), pdf, err
}
