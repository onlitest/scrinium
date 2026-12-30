package apitest

// US-30: the signed integrity reports (fetta-7 §5).

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

type integrityReport struct {
	ID         string    `json:"id"`
	OccurredAt time.Time `json:"occurred_at"`
	ActorName  string    `json:"actor_name"`
	Status     string    `json:"status"`
}

func (c *Client) integrityReport() integrityReport {
	c.t.Helper()
	r := c.Post(integrityReportsPath, nil)
	wantStatus(c.t, r, http.StatusCreated)
	var out integrityReport
	r.JSON(c.t, &out)
	return out
}

func (c *Client) integrityReports() []integrityReport {
	c.t.Helper()
	r := c.Get(integrityReportsPath)
	wantStatus(c.t, r, http.StatusOK)
	return decodeItems[integrityReport](c.t, r)
}

func integrityReportName(day string) *regexp.Regexp {
	return regexp.MustCompile("^report-integrita-" + day + `\.pdf$`)
}

const (
	hiInstitution = "Istituzione scolastica"
	hiOutcome     = "Esito"
	hiAudit       = "Registro delle operazioni"
	hiRegister    = "Registro delle consultazioni"
	hiProofs      = "Prove OpenTimestamps"
	hiLimits      = "Limiti"
	hiDigest      = "Impronta dei dati"
	hiSignature   = "Firma dell'applicazione"
	hiPublicKey   = "Chiave pubblica"
)

func (d *document) integritySections() map[string]string {
	d.t.Helper()
	return d.sections(hiOutcome, hiAudit, hiRegister, hiProofs, hiLimits, hiDigest, hiSignature, hiPublicKey)
}

func TestUS30_SignedReport(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	ini := f.inYear(f.First, "Tutor di matematica", "2027-06-30", f.addStudents("Rossini"))
	f.exportOK(ini.ID, map[string]any{"reason": "audit"})
	_, backup := readBackup(t, filepath.Join(f.Dir, f.C.backup().FileName))
	public := unb64(t, backup.Header.SigningPublicKey)
	f.E.SetTime(time.Date(2026, 12, 20, 23, 30, 0, 0, time.UTC)) // already the 21st in Rome
	f.C.login(f.P, "/")

	if r := f.C.Get(integrityReportsPath); r.Status != http.StatusOK || !strings.Contains(string(r.Body), "[]") {
		t.Errorf("reports = %d %s, want an empty list", r.Status, r.Body)
	}
	checked := len(f.E.auditRows())
	rep := f.C.integrityReport()
	if rep.ID == "" || rep.Status != "ok" || absDur(rep.OccurredAt.Sub(f.E.Now())) > time.Second ||
		!strings.Contains(rep.ActorName, principalFirst) || !strings.Contains(rep.ActorName, principalLast) {
		t.Errorf("report = %+v", rep)
	}
	row := f.oneAudit("integrity_report", "created")
	wantActor(t, row, f.UserID, "principal")
	f.wantAfterData(row, map[string]any{"status": "ok", "rows_checked": float64(checked)})

	stored := f.E.query("SELECT data, signature FROM integrity_report WHERE id = ?", rep.ID)[0]
	data, _ := asBytes(stored[0])
	signature, _ := asBytes(stored[1])
	if !json.Valid(data) || !ed25519.Verify(public, append([]byte("scrinium/integrity-report/v1\n"), data...), signature) {
		t.Errorf("the signature does not verify over the stored data %s", data)
	}

	d := f.C.getPDF(integrityReportPath(rep.ID), integrityReportName("2026-12-21"))
	d.has("Report di integrità del registro", hiInstitution, schoolName, "21/12/2026", "00:30", principalFirst, principalLast)
	sec := d.integritySections()
	wantSection(t, sec, hiOutcome, "Nessuna alterazione rilevata")
	wantSection(t, sec, hiAudit, itoa(int64(checked)))
	wantSection(t, sec, hiRegister, "1", "0")
	wantSection(t, sec, hiLimits, "La verifica rileva le alterazioni, non le impedisce.")
	for h, v := range map[string][]byte{hiDigest: sha256Of(data), hiSignature: signature, hiPublicKey: public} {
		if !strings.Contains(strings.ToLower(tight(sec[h])), hex.EncodeToString(v)) {
			t.Errorf("section %q = %q, want %x", h, sec[h], v)
		}
	}
	d.lacks("Primo punto di rottura")

	f.E.Advance(time.Minute)
	second := f.C.integrityReport()
	if l := f.C.integrityReports(); len(l) != 2 || l[0].ID != second.ID || l[1] != rep {
		t.Errorf("reports = %+v, want the newest first", l)
	}
	f.wantVerified(0, 0)
}

func TestUS30_ReportOfAnAlteration(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	f.C.createClass(f.Year.ID, 1, "B", "")
	target := f.oneAudit("class", "created").Seq
	f.E.tampered([]string{"audit_log"}, sqlChange("UPDATE audit_log SET action = 'deleted' WHERE seq = ?", target), func() {
		rep := f.C.integrityReport()
		if rep.Status != "broken" {
			t.Errorf("report = %+v, want broken", rep)
		}
		if after := f.afterData(f.oneAudit("integrity_report", "created")); !strings.Contains(after, "broken") {
			t.Errorf("after_data = %s, want the status broken", after)
		}
		d := f.C.getPDF(integrityReportPath(rep.ID), integrityReportName("2026-12-20"))
		sec := d.integritySections()
		wantSection(t, sec, hiOutcome, "Alterazione rilevata")
		wantSection(t, sec, hiAudit, "Primo punto di rottura: riga n. "+itoa(target))
		d.lacks("Nessuna alterazione rilevata")
	})
}

func TestUS30_ReportWithProofsAndDifferences(t *testing.T) {
	t.Parallel()
	f := newAnchorFixture(t)
	ini := f.inYear(f.First, "Tutor di matematica", "2027-06-30", f.addStudents("Rossini"))
	f.exportOK(ini.ID, map[string]any{"reason": "audit"})
	f.confirmed(900001, blockTime)
	d := f.C.getPDF(integrityReportPath(f.C.integrityReport().ID), integrityReportName("2026-12-20"))
	wantSection(t, d.integritySections(), hiProofs, "900001")
	d.has("Nessuna alterazione rilevata")

	f.E.tampered([]string{"consultation"}, sqlChange("UPDATE consultation SET credential_count = 9"), func() {
		f.E.Advance(time.Minute)
		rep := f.C.integrityReport()
		d := f.C.getPDF(integrityReportPath(rep.ID), integrityReportName("2026-12-20"))
		if rep.Status != "broken" {
			t.Errorf("report = %+v, want broken", rep)
		}
		wantSection(t, d.integritySections(), hiOutcome, "Alterazione rilevata")
		d.lacks("Primo punto di rottura") // the chain holds
	})
}

// Whoever changes a stored report cannot sign it again.
func TestUS30_AlteredReportIsRefused(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	good := f.C.integrityReport()
	f.E.Advance(time.Minute)
	bad := f.C.integrityReport()
	for name, change := range map[string]string{
		"data":            "UPDATE integrity_report SET data = replace(data, 'ok', 'broken') WHERE id = ?",
		"signature":       "UPDATE integrity_report SET signature = zeroblob(64) WHERE id = ?",
		"another's":       "UPDATE integrity_report SET signature = (SELECT signature FROM integrity_report o WHERE o.id <> integrity_report.id) WHERE id = ?",
		"spaces in data":  "UPDATE integrity_report SET data = data || ' ' WHERE id = ?",
		"short signature": "UPDATE integrity_report SET signature = X'00' WHERE id = ?",
	} {
		f.E.tampered([]string{"integrity_report"}, sqlChange(change, bad.ID), func() {
			if r := f.C.Get(integrityReportPath(bad.ID)); r.Status != http.StatusConflict || r.Err().Error.Code != "report_altered" {
				t.Errorf("%s: %d %.200s, want 409 report_altered", name, r.Status, r.Body)
			}
			wantStatus(t, f.C.Get(integrityReportPath(good.ID)), http.StatusOK)
		})
	}
	wantStatus(t, f.C.Get(integrityReportPath(bad.ID)), http.StatusOK)

	// The application itself cannot change or delete a report.
	f.E.Stop()
	db := f.E.openDB()
	defer db.Close()
	for _, q := range []string{"UPDATE integrity_report SET occurred_at = 0", "DELETE FROM integrity_report"} {
		if _, err := db.Exec(q); err == nil {
			t.Errorf("%s succeeded, want a refusal", q)
		}
	}
}

func TestUS30_ReportAfterTheClosing(t *testing.T) {
	t.Parallel()
	s := newRegisterScene(t)
	before := s.C.integrityReport()
	s.closeYear(s.First, nil)
	s.E.Advance(time.Minute)
	rep := s.C.integrityReport()
	if rep.Status != "ok" {
		t.Errorf("report = %+v, want ok", rep)
	}
	for _, r := range []integrityReport{before, rep} {
		s.C.getPDF(integrityReportPath(r.ID), integrityReportName("2026-12-20")).has("Nessuna alterazione rilevata")
	}
	s.wantVerified(0, 0)
}

func TestUS30_ReportsOnlyForPrincipals(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	path := integrityReportPath(f.C.integrityReport().ID)
	f.wantPrincipalOnly(f.newTeacher("Adalgisa", "Bianchini"),
		apiCall{"POST", integrityReportsPath, nil}, apiCall{"GET", integrityReportsPath, nil}, apiCall{"GET", path, nil})
	wantError(t, f.C.Get(integrityReportPath(newUUID(t))), http.StatusNotFound, "not_found")
	if n := len(f.C.integrityReports()); n != 1 {
		t.Errorf("reports = %d after refused requests, want 1", n)
	}
	// No step-up.
	f.E.SetTime(f.C.session().AuthTime.Add(16 * time.Minute))
	f.C.integrityReport()
	wantStatus(t, f.C.Get(path), http.StatusOK)
}
