package apitest

// Helpers for the slice 8 tests (docs/specs/fetta-8.md §2): the dossier of an
// initiative and the technical sheet of the school, as documents with sections
// and checklists; who manages Scrinium, which both depend on.
//
// Everything is compared on text without spaces, because cells wrap. The only
// assumption on the layout is that tables are read row by row and, in a row,
// cell by cell in the order of the columns.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ledongthuc/pdf"
)

const (
	technicalSheetPath = "/api/v1/technical-sheet"
	managementPath     = "/api/v1/school/management"
)

func dossierPath(iniID string) string { return iniPath(iniID) + "/dossier" }

const noTeachersText = "Nessun docente autorizzato."

// tableEvidence is the evidence on the transcoding table, in both checklists.
const tableEvidence = "La tabella è in Scrinium, su un'installazione della scuola, in un archivio cifrato (DM 215/2026, art. 6, c. 14). Collocazione da confermare con l'RPD."

// ---------------------------------------------------------------------------
// Who manages Scrinium (§2.8)
// ---------------------------------------------------------------------------

type techPartner struct {
	Name           string `json:"name"`
	TaxCode        string `json:"tax_code"`
	Address        string `json:"address"`
	Representative string `json:"representative"`
	Email          string `json:"email"`
}

func (p techPartner) values() []string {
	return []string{p.Name, p.TaxCode, p.Address, p.Representative, p.Email}
}

// management is both the body of PUT and the answer. Its zero value is the
// state before any choice.
type management struct {
	ManagedBy string       `json:"managed_by"` // "" for null
	Partner   *techPartner `json:"partner"`
}

var (
	bySchool      = management{ManagedBy: "school"}
	samplePartner = techPartner{"Assistenza Fittizia Srl", "IT00000000000", "Via Inventata 1, 00100 Roma", "Ildefonso Perlotti", "pec@assistenza.example"}
)

func byPartner(p techPartner) management { return management{"partner", &p} }

// decodeManagement reads an answer: both keys are always there.
func decodeManagement(t *testing.T, r *Response) management {
	t.Helper()
	wantStatus(t, r, http.StatusOK)
	keys := jsonKeys(t, r.Body)
	for _, k := range []string{"managed_by", "partner"} {
		if _, ok := keys[k]; !ok {
			t.Errorf("management lacks %q: %s", k, r.Body)
		}
	}
	var m management
	r.JSON(t, &m)
	return m
}

// setManagement saves who manages Scrinium.
func (c *Client) setManagement(m management) {
	c.t.Helper()
	if got := decodeManagement(c.t, c.Put(managementPath, m)); !reflect.DeepEqual(got, m) {
		c.t.Fatalf("saved management = %+v, want %+v", got, m)
	}
}

// ---------------------------------------------------------------------------
// Documents
// ---------------------------------------------------------------------------

// cutTight finds the headings in this order in tight text; it returns what
// comes before the first and what follows each one, up to the next.
func cutTight(t *testing.T, text string, headings ...string) (before string, parts []string) {
	t.Helper()
	rest := text
	for i, h := range headings {
		head, tail, ok := strings.Cut(rest, tight(h))
		if !ok {
			t.Fatalf("%q is missing or out of order; text: %s", h, rest)
		}
		if i == 0 {
			before = head
		} else {
			parts = append(parts, head)
		}
		rest = tail
	}
	return before, append(parts, rest)
}

// report is a generated document with what surrounds it in the audit log.
type report struct {
	*document
	Pages    []string          // tight text of each page
	Data     string            // tight text before the first heading
	Sections map[string]string // tight text by heading
	Row      AuditRow          // the audit row of the document
	Checked  int               // audit rows before Row
}

// createReport asks for a document and checks what both have in common:
// headers and name; its audit row, the last one, already there when the answer
// arrives; the hash of the row before it; no list of the routes.
func (e *Env) createReport(c *Client, path string, name *regexp.Regexp, entity, action string) *report {
	e.t.Helper()
	userID := c.session().User.ID
	known := len(e.auditRows())
	r := c.Post(path, nil)
	wantStatus(e.t, r, http.StatusOK)
	if ct := r.Header.Get("Content-Type"); ct != "application/pdf" {
		e.t.Errorf("Content-Type = %q, want application/pdf", ct)
	}
	if cc := r.Header.Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		e.t.Errorf("Cache-Control = %q, want no-store", cc)
	}
	disp := r.Header.Get("Content-Disposition")
	if !strings.HasPrefix(disp, "attachment") || !name.MatchString(attachmentName(e.t, r)) {
		e.t.Errorf("Content-Disposition = %q, want an attachment named %s", disp, name)
	}

	rows := e.auditRows()
	before := len(rows) - 1
	if before < known {
		e.t.Fatal("the document wrote no audit row")
	}
	for _, row := range rows[known:before] {
		// Any request may find that an initiative has expired (fetta-2 §4.4).
		if row.Entity != "initiative" || row.Action != "expired" {
			e.t.Errorf("the request also wrote %s/%s", row.Entity, row.Action)
		}
	}
	d := &report{document: readPDF(e.t, r.Body), Pages: tightPages(e.t, r.Body), Row: rows[before], Checked: before}
	if d.Row.Entity != entity || d.Row.Action != action {
		e.t.Fatalf("last audit row = %s/%s, want %s/%s", d.Row.Entity, d.Row.Action, entity, action)
	}
	wantActor(e.t, &d.Row, userID, "principal")
	d.has(fmt.Sprintf("%x", rows[before-1].Hash))
	d.lacks(fmt.Sprintf("%x", d.Row.Hash))
	d.lacks("/api/v1/", "Rotte fuori dall'elenco approvato") // the check passes
	return d
}

func attachmentName(t *testing.T, r *Response) string {
	t.Helper()
	_, params, err := mime.ParseMediaType(r.Header.Get("Content-Disposition"))
	if err != nil {
		t.Fatalf("Content-Disposition: %v", err)
	}
	return params["filename"]
}

// tightPages is the text of each page.
func tightPages(t *testing.T, data []byte) []string {
	t.Helper()
	rd, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for i := 1; i <= rd.NumPage(); i++ {
		s, err := rd.Page(i).GetPlainText(nil)
		if err != nil {
			t.Fatalf("page %d: %v", i, err)
		}
		out = append(out, tight(s))
	}
	return out
}

// split fills Data and Sections.
func (d *report) split(headings ...string) {
	d.t.Helper()
	data, parts := cutTight(d.t, d.Tight, headings...)
	d.Data, d.Sections = data, map[string]string{}
	for i, h := range headings {
		d.Sections[h] = parts[i]
	}
}

// wantIn checks that a section contains every value.
func (d *report) wantIn(heading string, values ...string) {
	d.t.Helper()
	wantSection(d.t, d.Sections, heading, values...)
}

// wantData checks the labels of the data block, in order, and their values.
func (d *report) wantData(rows ...[2]string) {
	d.t.Helper()
	labels := make([]string, len(rows))
	for i, r := range rows {
		labels[i] = r[0]
	}
	_, values := cutTight(d.t, d.Data, labels...)
	for i, r := range rows {
		if !strings.Contains(values[i], tight(r[1])) {
			d.t.Errorf("%s = %q, want %q", r[0], values[i], r[1])
		}
	}
}

// wantOutcomes checks that after_data has exactly the two outcomes.
func (f *Fixture) wantOutcomes(d *report, routesOK, logOK bool) {
	f.t.Helper()
	var got map[string]any
	if err := json.Unmarshal([]byte(f.afterData(&d.Row)), &got); err != nil {
		f.t.Fatal(err)
	}
	if want := map[string]any{"routes_ok": routesOK, "log_ok": logOK}; !reflect.DeepEqual(got, want) {
		f.t.Errorf("after_data = %v, want %v", got, want)
	}
}

// wantSignature checks that a text has room for date and signature.
func wantSignature(t *testing.T, where, text string) {
	t.Helper()
	low := strings.ToLower(text)
	if !strings.Contains(low, "data") || !strings.Contains(low, "firma") {
		t.Errorf("%s = %q, want room for date and signature", where, text)
	}
}

// itDate writes a YYYY-MM-DD date as the documents do.
func itDate(t *testing.T, iso string) string {
	t.Helper()
	d, err := time.Parse("2006-01-02", iso)
	if err != nil {
		t.Fatal(err)
	}
	return d.Format("02/01/2006")
}

// ---------------------------------------------------------------------------
// Checklists
// ---------------------------------------------------------------------------

// The answers of the checklists; toFill is answered by hand.
const (
	yes    = "Sì"
	no     = "No"
	toFill = "Sì / No"
)

// entry is a row of a checklist: Evidence is the text that must be there.
type entry struct{ Text, Answer, Evidence string }

// answerOf reads the answer cell at the start of tight text and returns it
// with the rest. «Sì / No» goes first: it starts with «Sì».
func answerOf(s string) (answer, rest string) {
	for _, a := range []string{toFill, yes, no} {
		if after, ok := strings.CutPrefix(s, tight(a)); ok {
			return a, after
		}
	}
	return "", s
}

// wantChecklist checks that a table has the header and the entries in order,
// each with its answer and evidence.
func (d *report) wantChecklist(heading, columns string, entries []entry) {
	d.t.Helper()
	texts := make([]string, len(entries))
	for i, e := range entries {
		texts[i] = e.Text
	}
	header, rows := cutTight(d.t, d.Sections[heading], texts...)
	if !strings.Contains(header, tight(columns)) {
		d.t.Errorf("%s: header = %q, want the columns %q", heading, header, columns)
	}
	for i, e := range entries {
		answer, evidence := answerOf(rows[i])
		if answer != e.Answer {
			d.t.Errorf("%s: %q answers %q, want %q; row: %s", heading, e.Text, answer, e.Answer, rows[i])
		}
		if !strings.Contains(evidence, tight(e.Evidence)) {
			d.t.Errorf("%s: evidence of %q = %q, want %q", heading, e.Text, evidence, e.Evidence)
		}
		// A table header repeated on a new page may contain «Sì / No».
		if e.Answer == toFill && strings.Contains(strings.ReplaceAll(evidence, tight(toFill), ""), yes) {
			d.t.Errorf("%s: %q is to fill in but says «Sì»: %s", heading, e.Text, rows[i])
		}
	}
}

// approvedRoutes counts the routes of api/allowed_routes.txt. With the
// embedded provider the application exposes them all.
func approvedRoutes(t *testing.T) int {
	t.Helper()
	file, err := os.Open("../../api/allowed_routes.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	n := 0
	lines := bufio.NewScanner(file)
	for lines.Scan() {
		if line := strings.TrimSpace(lines.Text()); line != "" && !strings.HasPrefix(line, "#") {
			n++
		}
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	return n
}
