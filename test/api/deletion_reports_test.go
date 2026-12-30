package apitest

// US-36: the reports of what was deleted (fetta-5 §4).

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"
)

var (
	yearReportName    = regexp.MustCompile(`^verbale-cancellazione-.*\.pdf$`)
	cleanupReportName = regexp.MustCompile(`^verbale-pulizia-studenti-.*\.pdf$`)
)

const (
	hInstitution = "Istituzione scolastica"
	hYear        = "Anno scolastico"
	hWhen        = "Data e ora"
	hBy          = "Eseguita da"
	hObject      = "Oggetto della cancellazione"
	hDestroyed   = "Credenziali distrutte"
	hClosed      = "Iniziative chiuse"
	hBeyond      = "Iniziative oltre il termine dell'anno"
	hOutcome     = "Esito"
	hSheet       = "Foglio di recupero"
	hAudit       = "Impronta del registro"
	hProof       = "Prova OpenTimestamps"
)

func TestUS36_YearReport(t *testing.T) {
	t.Parallel()
	s := newClosingScene(t, nil)
	f := s.KeyFixture
	out := f.closeYear(f.First, s.Second, s.decisions()...)
	at := rome(t, f.E.Now())
	closed := f.oneAudit("school_year", "closed")

	list := f.C.reports()
	if len(list) != 1 {
		t.Fatalf("reports = %+v, want one", list)
	}
	r := list[0]
	if r.ID != out.ReportID || r.Kind != "year_closing" || !strIs(r.SchoolYearLabel, "2026/2027") || r.Records != 8 ||
		absDur(r.OccurredAt.Sub(f.E.Now())) > time.Second || !strings.Contains(r.ActorName, principalFirst) || !strings.Contains(r.ActorName, principalLast) {
		t.Errorf("report = %+v", r)
	}

	d := f.C.getPDF(reportPDFPath(r.ID), yearReportName)
	d.has("Verbale di cancellazione")
	sec := d.sections(hInstitution, hYear, hWhen, hBy, hObject, hDestroyed, hClosed, hBeyond, hOutcome, hSheet, hAudit, hProof)
	wantSection(t, sec, hInstitution, schoolName, schoolCode)
	wantSection(t, sec, hYear, "2026/2027")
	wantSection(t, sec, hWhen, at.Format("02/01/2006"), at.Format("15:04"))
	wantSection(t, sec, hBy, principalFirst, principalLast)
	for _, word := range []string{"credenziali", "iniziative", "anno", "backup", "recupero"} {
		if !strings.Contains(strings.ToLower(sec[hObject]), word) {
			t.Errorf("section %q = %q, want %q", hObject, sec[hObject], word)
		}
	}
	wantSection(t, sec, hDestroyed, "8")
	wantSection(t, sec, hClosed, "5")
	wantSection(t, sec, hBeyond, s.Extend.Name, reasonExtend, s.Replace.Name, reasonReplace, s.Stop.Name, reasonStop,
		"pseudonimi", "in uso")
	wantSection(t, sec, hOutcome, "Completata")
	wantSection(t, sec, hSheet, "Distruzione da confermare")
	wantSection(t, sec, hAudit, itoa(closed.Seq))
	if hash := fmt.Sprintf("%x", closed.Hash); !strings.Contains(strings.ToLower(tight(sec[hAudit])), hash) {
		t.Errorf("section %q = %q, want the hash %s", hAudit, sec[hAudit], hash)
	}
	wantSection(t, sec, hProof, "Non disponibile: l'ancoraggio è disattivato.")
	d.has("firma")
	d.wantNoStudents(s.Students, s.all()...)

	// Nothing about students in the stored data either.
	row := f.E.query("SELECT * FROM deletion_report")[0]
	for _, v := range row {
		b := string(must(asBytes(v)))
		for _, st := range s.Students {
			if strings.Contains(b, st.ID) {
				t.Error("the stored report contains the id of a student")
			}
		}
	}

	// The report follows what happens later to the sheet, not to the names.
	f.E.Advance(3 * 24 * time.Hour)
	f.C.login(f.P, "/")
	wantStatus(t, f.C.Post(sheetDestroyedPath(f.Year.ID), nil), http.StatusOK)
	d = f.C.getPDF(reportPDFPath(r.ID), yearReportName)
	d.has("Distrutto il "+rome(t, f.E.Now()).Format("02/01/2006"), at.Format("02/01/2006"))
	d.lacks("Distruzione da confermare")
}

func must(b []byte, _ bool) []byte { return b }

func TestUS36_ReportWithoutInitiativesBeyondTheEnd(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	f.inYear(f.First, "Biblioteca", "2027-08-31", nil)
	f.openSecond()
	out := f.closeYear(f.First, nil)
	d := f.C.getPDF(reportPDFPath(out.ReportID), yearReportName)
	d.lacks("oltre il termine dell'anno", "restano in uso")
	sec := d.sections(hDestroyed, hClosed, hOutcome)
	wantSection(t, sec, hDestroyed, "0")
	wantSection(t, sec, hClosed, "1")
}

func TestUS36_ReportsCannotBeChanged(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	if r := f.C.Get(reportsPath); r.Status != http.StatusOK || !strings.Contains(string(r.Body), "[]") {
		t.Errorf("reports before any deletion = %d %s, want an empty list", r.Status, r.Body)
	}
	f.closeYear(f.First, nil)
	f.E.Stop()
	db := f.E.openDB()
	for _, q := range []string{"UPDATE deletion_report SET occurred_at = 0", "DELETE FROM deletion_report"} {
		if _, err := db.Exec(q); err == nil {
			t.Errorf("%s succeeded, want a refusal", q)
		}
	}
	db.Close()
	if n := asInt(f.E.query("SELECT COUNT(*) FROM deletion_report WHERE occurred_at > 0")[0][0]); n != 1 {
		t.Errorf("reports = %d, want 1 untouched", n)
	}
}
