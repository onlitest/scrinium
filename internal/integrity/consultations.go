package integrity

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/onlitest/scrinium/internal/consultations"
	"github.com/onlitest/scrinium/internal/envelope"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
	"github.com/onlitest/scrinium/internal/years"
)

// actionDenied is the action of the audit rows of the denied attempts.
const actionDenied = "denied"

// auditedConsultation is the content of the audit row of a consultation. A
// field that the row does not have is nil: a denied attempt has only the
// operation, the cause and the device, and older rows have no device.
type auditedConsultation struct {
	Operation *string `json:"operation"`
	Reason    *string `json:"reason"`
	Outcome   *string `json:"outcome"`
	Cause     *string `json:"cause"`
	Count     *int64  `json:"credential_count"`
	Device    *string `json:"device"`
}

func (a auditedConsultation) matches(c sqlcdb.ListConsultationsToVerifyRow) bool {
	same := func(audited *string, v string) bool { return audited == nil || *audited == v }
	return same(a.Operation, c.Operation) && same(a.Reason, c.Reason.String) && same(a.Outcome, c.Outcome) &&
		same(a.Cause, c.DenialCause.String) && same(a.Device, c.Device.String) &&
		(a.Count == nil || *a.Count == c.CredentialCount)
}

// group is what can still be told apart once the audit key of a year is gone.
type group struct {
	yearID, userID string
	denied         bool
}

// consultations looks for the audit row of every consultation and the other
// way round. In an open year the two are paired through the HMAC of the id
// and compared; in the others only their numbers are.
func (s *Service) consultations(ctx context.Context, q *sqlcdb.Queries, schoolID string) (ConsultationsResult, error) {
	var out ConsultationsResult
	rows, err := q.ListConsultationsToVerify(ctx, schoolID)
	if err != nil {
		return out, fmt.Errorf("integrity: consultations: %w", err)
	}
	audits, err := q.ListConsultationAudits(ctx, sql.NullString{String: schoolID, Valid: true})
	if err != nil {
		return out, fmt.Errorf("integrity: audit rows: %w", err)
	}
	keys, err := s.openYears(ctx, q, schoolID)
	if err != nil {
		return out, err
	}

	paired := map[string]sqlcdb.ListConsultationAuditsRow{} // by record_hmac
	counts := map[group]int64{}                             // audit rows minus consultations
	for _, a := range audits {
		_, open := keys[a.SchoolYearID.String]
		_, twice := paired[string(a.RecordHmac)]
		switch {
		case !open:
			counts[group{a.SchoolYearID.String, a.ActorID.String, a.Action == actionDenied}]++
		case twice:
			out.Mismatches++
		default:
			paired[string(a.RecordHmac)] = a
		}
	}
	for _, c := range rows {
		out.RowsChecked++
		key, open := keys[c.SchoolYearID]
		if !open {
			counts[group{c.SchoolYearID, c.UserID, c.Outcome == consultations.OutcomeDenied}]--
			continue
		}
		mac := hmac.New(sha256.New, key)
		mac.Write([]byte(c.ID))
		id := string(mac.Sum(nil))
		a, found := paired[id]
		delete(paired, id)
		if !found || !agrees(a, c, key) {
			out.Mismatches++
		}
	}
	out.Mismatches += int64(len(paired))
	for _, n := range counts {
		out.Mismatches += max(n, -n)
	}
	return out, nil
}

func agrees(a sqlcdb.ListConsultationAuditsRow, c sqlcdb.ListConsultationsToVerifyRow, key []byte) bool {
	if a.ActorID.String != c.UserID || a.SchoolYearID.String != c.SchoolYearID ||
		(a.Action == actionDenied) != (c.Outcome == consultations.OutcomeDenied) {
		return false
	}
	data, err := envelope.Open(key, envelope.KeyIDOf(key), a.AfterData)
	if err != nil {
		return false
	}
	var audited auditedConsultation
	return json.Unmarshal(data, &audited) == nil && audited.matches(c)
}

// openYears returns the audit keys of the open years.
func (s *Service) openYears(ctx context.Context, q *sqlcdb.Queries, schoolID string) (map[string][]byte, error) {
	list, err := q.ListSchoolYears(ctx, schoolID)
	if err != nil {
		return nil, fmt.Errorf("integrity: years: %w", err)
	}
	keys := map[string][]byte{}
	for _, y := range list {
		if y.Status != years.StatusOpen {
			continue
		}
		key, err := s.d.Audit.AuditKey(y.ID)
		if err != nil {
			return nil, err
		}
		if key != nil {
			keys[y.ID] = key
		}
	}
	return keys, nil
}
