package apitest

// US-29: the PDF of the register (fetta-7 §3.4).

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/ledongthuc/pdf"
)

const (
	registerName = "registro-consultazioni-2026-2027.pdf"
	noRowsText   = "Nessuna consultazione con questi filtri."
	notesWarning = "Contiene le note scritte dagli utenti durante le consultazioni: possono contenere dati personali."
)

func exportBody(yearID string, notes bool, filters ...string) map[string]any {
	b := map[string]any{"school_year_id": yearID, "include_notes": notes}
	for i := 0; i < len(filters); i += 2 {
		b[filters[i]] = filters[i+1]
	}
	return b
}

// readRegister reads the landscape PDF of the register, page by page.
func readRegister(t *testing.T, r *Response) (*document, []*document) {
	t.Helper()
	wantStatus(t, r, http.StatusOK)
	if ct := r.Header.Get("Content-Type"); ct != "application/pdf" {
		t.Errorf("Content-Type = %q, want application/pdf", ct)
	}
	if cc := r.Header.Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}
	wantAttachment(t, r, registerName)
	rd, err := pdf.NewReader(bytes.NewReader(r.Body), int64(len(r.Body)))
	if err != nil {
		t.Fatalf("not a readable PDF: %v", err)
	}
	var pages []*document
	var all strings.Builder
	for i := 1; i <= rd.NumPage(); i++ {
		p := rd.Page(i)
		text, err := p.GetPlainText(nil)
		if err != nil {
			t.Fatalf("page %d: %v", i, err)
		}
		all.WriteString(text + "\n")
		pages = append(pages, &document{t: t, Text: normalize(text), Tight: tight(text)})
		box := p.V.Key("MediaBox")
		for v := p.V.Key("Parent"); box.IsNull() && !v.IsNull(); v = v.Key("Parent") {
			box = v.Key("MediaBox")
		}
		w, h := box.Index(2).Float64()-box.Index(0).Float64(), box.Index(3).Float64()-box.Index(1).Float64()
		if p.V.Key("Rotate").Int64()%180 != 0 {
			w, h = h, w
		}
		if w < 841 || w > 843 || h < 594 || h > 597 {
			t.Errorf("page %d is %.0f × %.0f pt, want A4 landscape", i, w, h)
		}
	}
	return &document{t: t, Text: normalize(all.String()), Tight: tight(all.String())}, pages
}

var registerColumns = []string{"Data e ora", "Utente", "Ruolo", "Iniziativa", "Operazione", "Causale", "Esito", "Credenziali coinvolte", "Dispositivo"}

func TestUS29_RegisterPDFWithoutNotes(t *testing.T) {
	t.Parallel()
	s := newRegisterScene(t)
	before := s.E.auditRows()
	d, _ := readRegister(t, s.C.Post(consultationsExportPath, exportBody(s.Year.ID, false)))
	d.has("Registro delle consultazioni", schoolName, "2026/2027", rome(t, s.E.Now()).Format("02/01/2006"))
	d.has(registerColumns...)
	d.has(s.Math.Name, s.Langs.Name, principalFirst, principalLast, "Adalgisa", "Bianchini", clientAddress,
		"Export", "Stampa", "Consentita", "Negata", "Non trovata")
	d.lacks(noteExport, noteLookup, notesWarning, noRowsText)
	if n := strings.Count(d.Tight, tight("Nota presente")); n != 2 {
		t.Errorf("«Nota presente» appears %d times, want 2", n)
	}
	d.wantNoStudents(s.Students, s.Math, s.Langs)

	// Oldest first: the times of the rows, a minute apart, follow each other.
	last := -1
	for _, row := range s.Rows {
		at := strings.LastIndex(d.Tight, rome(t, row.At).Format("15:04"))
		if at <= last {
			t.Errorf("the row of %s is missing or out of order", rome(t, row.At).Format("15:04"))
		}
		last = at
	}

	// The audit row is written before the answer.
	after := s.E.auditRows()
	if len(after) != len(before)+1 {
		t.Fatalf("audit rows = %d, want one more than %d", len(after), len(before))
	}
	row := s.oneAudit("consultations", "exported")
	wantActor(t, row, s.UserID, "principal")
	s.wantAfterFields(row, map[string]any{"rows": len(s.Rows), "include_notes": false})
	// The footer has the hash of the last row, before or after that one.
	if a, b := fmt.Sprintf("%x", before[len(before)-1].Hash), fmt.Sprintf("%x", row.Hash); !strings.Contains(strings.ToLower(d.Tight), a) &&
		!strings.Contains(strings.ToLower(d.Tight), b) {
		t.Error("the footer lacks the hash of the last audit row")
	}
	s.wantAuditOK()
}

func TestUS29_RegisterPDFWithNotes(t *testing.T) {
	t.Parallel()
	s := newRegisterScene(t)
	d, _ := readRegister(t, s.C.Post(consultationsExportPath, exportBody(s.Year.ID, true)))
	d.has(notesWarning, "Nota: "+noteExport, "Nota: "+noteLookup)
	d.lacks("Nota presente")
	d.wantNoStudents(s.Students, s.Math, s.Langs)
	s.wantAfterFields(s.oneAudit("consultations", "exported"), map[string]any{"rows": len(s.Rows), "include_notes": true})
	s.assertLogsWithout(map[string][]byte{"note": []byte(noteExport)})
}

func TestUS29_RegisterPDFFilters(t *testing.T) {
	t.Parallel()
	s := newRegisterScene(t)
	d, _ := readRegister(t, s.C.Post(consultationsExportPath, exportBody(s.Year.ID, false,
		"user_id", s.UserID, "operation", "export", "outcome", "allowed", "reason", "audit",
		"initiative_id", s.Langs.ID, "from", "2026-12-20", "to", "2026-12-20")))
	d.has(s.Langs.Name, principalLast, "20/12/2026")
	d.lacks(s.Math.Name, "Bianchini", "Stampa", "Nota presente")
	row := s.oneAudit("consultations", "exported")
	s.wantAfterContains(row, `"rows":1`, "export", "allowed", "audit", s.Langs.ID, s.UserID, "2026-12-20")

	s.E.Advance(1e9)
	d, _ = readRegister(t, s.C.Post(consultationsExportPath, exportBody(s.Year.ID, false, "from", "2026-12-21")))
	d.has("Registro delle consultazioni", noRowsText)
	d.lacks(s.Math.Name, s.Langs.Name)
	if n := countAudit(s.E.auditRows(), "consultations", "exported"); n != 2 {
		t.Errorf("consultations/exported rows = %d, want 2: an empty register counts too", n)
	}
}

// The labels are those of the page (fetta-7 §6), also for the password resets
// that the first versions stored with operation read.
func TestUS29_RegisterPDFOperations(t *testing.T) {
	t.Parallel()
	const reset, read, reidentify = "Nuova password", "Recupero dello pseudonimo", "Ricerca da pseudonimo"
	s := newRegisterScene(t)
	s.resetPassword()
	s.E.legacyReset()
	export := func(operation ...string) *document {
		t.Helper()
		var filters []string
		if len(operation) > 0 {
			filters = []string{"operation", operation[0]}
		}
		d, _ := readRegister(t, s.C.Post(consultationsExportPath, exportBody(s.Year.ID, false, filters...)))
		d.lacks("Nuova password o lettura")
		return d
	}
	rows := func(d *document, want int) {
		t.Helper()
		if n := strings.Count(d.Tight, clientAddress); n != want {
			t.Errorf("rows in the PDF = %d, want %d", n, want)
		}
	}

	d := export()
	rows(d, len(s.Rows)+2)
	for label, want := range map[string]int{reset: 2, read: 2, reidentify: 2} {
		if n := strings.Count(d.Tight, tight(label)); n != want {
			t.Errorf("«%s» appears %d times, want %d", label, n, want)
		}
	}

	d = export("password")
	rows(d, 2)
	d.has(reset)
	d.lacks(read, reidentify)

	d = export("read")
	rows(d, 2)
	d.has(read)
	d.lacks(reset, reidentify)
}

func TestUS29_RegisterPDFRepeatsTheHeader(t *testing.T) {
	t.Parallel()
	s := newRegisterScene(t)
	s.E.copyConsultation(120)
	d, pages := readRegister(t, s.C.Post(consultationsExportPath, exportBody(s.Year.ID, false)))
	if len(pages) < 2 {
		t.Fatalf("pages = %d for 127 rows, want more than one", len(pages))
	}
	hash := ""
	for i, p := range pages {
		if !strings.Contains(p.Tight, clientAddress) {
			continue // a last page without rows
		}
		p.has(registerColumns...)
		for _, r := range s.E.auditRows()[len(s.E.auditRows())-2:] {
			if h := fmt.Sprintf("%x", r.Hash); strings.Contains(strings.ToLower(p.Tight), h) {
				hash = h
			}
		}
		if hash == "" || !strings.Contains(strings.ToLower(p.Tight), hash) {
			t.Errorf("page %d lacks the hash of the last audit row in the footer", i+1)
		}
	}
	if n := strings.Count(d.Tight, clientAddress); n != 127 {
		t.Errorf("rows in the PDF = %d, want 127", n)
	}
}

func TestUS29_RegisterPDFLimit(t *testing.T) {
	t.Parallel()
	s := newRegisterScene(t)
	s.E.copyConsultation(5001 - len(s.Rows))
	wantError(t, s.C.Post(consultationsExportPath, exportBody(s.Year.ID, false)), http.StatusConflict, "too_many_rows")
	if n := countAudit(s.E.auditRows(), "consultations", "exported"); n != 0 {
		t.Errorf("a refused export wrote %d audit rows", n)
	}
	s.E.exec(sqlChange("DELETE FROM consultation WHERE id = (SELECT id FROM consultation ORDER BY occurred_at DESC LIMIT 1)"))
	r := s.C.Post(consultationsExportPath, exportBody(s.Year.ID, false))
	wantStatus(t, r, http.StatusOK)
	wantAttachment(t, r, registerName)
}

func TestUS29_RegisterPDFOfAClosedYear(t *testing.T) {
	t.Parallel()
	s := newRegisterScene(t)
	s.closeYear(s.First, nil)
	wantError(t, s.C.Post(consultationsExportPath, exportBody(s.Year.ID, true)), http.StatusConflict, "year_not_open")
	d, _ := readRegister(t, s.C.Post(consultationsExportPath, exportBody(s.Year.ID, false)))
	d.has(s.Math.Name, s.Langs.Name, "Nota presente", "Negata")
	d.lacks(noteExport, noteLookup)
	if n := countAudit(s.E.auditRows(), "consultations", "exported"); n != 1 {
		t.Errorf("consultations/exported rows = %d, want 1", n)
	}
	s.wantAuditOK()
}

func TestUS29_RegisterPDFValidation(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	for _, c := range []struct{ field, value string }{
		{"school_year_id", "abc"}, {"user_id", "abc"}, {"initiative_id", "abc"}, {"operation", "delete"},
		{"outcome", "forse"}, {"reason", "curiosity"}, {"from", "2026-13-01"}, {"to", "ieri"},
	} {
		t.Run(c.field, func(t *testing.T) {
			wantFieldError(t, f.C.Post(consultationsExportPath, exportBody(f.Year.ID, false, c.field, c.value)), c.field)
		})
	}
	wantFieldAny(t, f.C.Post(consultationsExportPath, exportBody(f.Year.ID, false, "from", "2026-12-21", "to", "2026-12-20")), "from", "to")
	missing := exportBody(f.Year.ID, false)
	delete(missing, "school_year_id")
	wantFieldError(t, f.C.Post(consultationsExportPath, missing), "school_year_id")
	wantError(t, f.C.Post(consultationsExportPath, []byte("{no")), http.StatusBadRequest, "invalid_request")
	wantError(t, f.C.Post(consultationsExportPath, exportBody(newUUID(t), false)), http.StatusNotFound, "not_found")
	if n := countAudit(f.E.auditRows(), "consultations", "exported"); n != 0 {
		t.Errorf("refused exports wrote %d audit rows", n)
	}
}

func TestUS29_RegisterPDFNeedsAPrincipalAndStepUp(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	body := exportBody(f.Year.ID, false)
	f.wantPrincipalOnly(f.newTeacher("Adalgisa", "Bianchini"), apiCall{"POST", consultationsExportPath, body})
	f.wantStepUp(func() *Response { return f.C.Post(consultationsExportPath, body) })
	var after map[string]any
	if err := json.Unmarshal([]byte(f.afterData(f.oneAudit("consultations", "exported"))), &after); err != nil {
		t.Fatal(err)
	}
	if after["rows"] != 0.0 {
		t.Errorf("after_data = %v, want 0 rows", after)
	}
}
