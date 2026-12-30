package apitest

import (
	"bytes"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"testing"
)

type importResult struct {
	Created        int `json:"created"`
	Updated        int `json:"updated"`
	ClassesCreated int `json:"classes_created"`
}

// importRow builds one ImportRequest row. hmacBytes nil → null; class nil →
// null.
func importRow(profile, hmacBytes []byte, class map[string]any) map[string]any {
	var h any
	if hmacBytes != nil {
		h = b64(hmacBytes)
	}
	var cl any
	if class != nil {
		cl = class
	}
	return map[string]any{"encrypted_profile": b64(profile), "lookup_hmac": h, "class": cl}
}

func classIn(grade int, section, track string) map[string]any {
	m := map[string]any{"grade": grade, "section": section}
	if track != "" {
		m["track"] = track
	}
	return m
}

func importBody(yearID string, rows ...map[string]any) map[string]any {
	if rows == nil {
		rows = []map[string]any{}
	}
	return map[string]any{"school_year_id": yearID, "rows": rows}
}

func TestUS12_ImportCreatesAndUpdates(t *testing.T) {
	t.Parallel()
	e, c, _, y := bootstrapWithYear(t)
	c1A := c.createClass(y.ID, 1, "A", "")
	h1 := newLookupHMAC(t)
	existing := c.createStudent(y.ID, h1, c1A.ID)
	auditBefore := e.auditRows()

	newProfile := newEnvelope(t)
	h2, h3 := newLookupHMAC(t), newLookupHMAC(t)
	rows := []map[string]any{
		importRow(newProfile, h1, classIn(2, "b", "")),          // update existing, new class 2B
		importRow(newEnvelope(t), h2, classIn(1, "A", "")),      // create, existing class
		importRow(newEnvelope(t), h3, classIn(2, " B ", "")),    // create, same new class
		importRow(newEnvelope(t), nil, nil),                     // create, no class
		importRow(newEnvelope(t), nil, classIn(3, "c", "Nord")), // create, new class 3C Nord
	}
	r := c.Post("/api/v1/students/import", importBody(y.ID, rows...))
	wantStatus(t, r, http.StatusOK)
	var res importResult
	r.JSON(t, &res)
	if res != (importResult{Created: 4, Updated: 1, ClassesCreated: 2}) {
		t.Fatalf("result = %+v, want created 4, updated 1, classes_created 2", res)
	}

	var classNames []string
	for _, cl := range c.listClasses(y.ID) {
		classNames = append(classNames, cl.Name+"|"+cl.Track)
	}
	if want := []string{"1A|", "2B|", "3C|Nord"}; !equalStrings(classNames, want) {
		t.Fatalf("classes = %v, want %v", classNames, want)
	}

	all := c.listStudents(y.ID, url.Values{"include_unassigned": {"true"}})
	if len(all) != 5 {
		t.Fatalf("students = %d, want 5", len(all))
	}
	byHMAC := map[string]Student{}
	nullCount := 0
	for _, s := range all {
		if s.LookupHMAC == nil {
			nullCount++
			continue
		}
		byHMAC[string(unb64(t, *s.LookupHMAC))] = s
	}
	if nullCount != 2 {
		t.Errorf("students without lookup_hmac = %d, want 2", nullCount)
	}
	upd := byHMAC[string(h1)]
	if upd.ID != existing.ID {
		t.Fatalf("existing student not updated in place (id %s, want %s)", upd.ID, existing.ID)
	}
	if !bytes.Equal(unb64(t, upd.EncryptedProfile), newProfile) {
		t.Error("existing student's profile not replaced")
	}
	if len(upd.Classes) != 1 || upd.Classes[0].Name != "2B" {
		t.Errorf("existing student's classes = %+v, want only 2B (year enrollment replaced)", upd.Classes)
	}
	if s := byHMAC[string(h2)]; len(s.Classes) != 1 || s.Classes[0].ID != c1A.ID {
		t.Errorf("h2 classes = %+v, want 1A", s.Classes)
	}
	if s := byHMAC[string(h3)]; len(s.Classes) != 1 || s.Classes[0].Name != "2B" {
		t.Errorf("h3 classes = %+v, want 2B", s.Classes)
	}
	assertNoPseudonymFields(t, r.Body)

	after := e.auditRows()
	if n := countAudit(after, "students", "imported") - countAudit(auditBefore, "students", "imported"); n != 1 {
		t.Errorf("students/imported rows = %d, want 1", n)
	}
	if n := countAudit(after, "student", "created") - countAudit(auditBefore, "student", "created"); n != 4 {
		t.Errorf("new student/created rows = %d, want 4", n)
	}
	if n := countAudit(after, "student", "updated") - countAudit(auditBefore, "student", "updated"); n != 1 {
		t.Errorf("new student/updated rows = %d, want 1", n)
	}
	if n := countAudit(after, "class", "created") - countAudit(auditBefore, "class", "created"); n != 2 {
		t.Errorf("new class/created rows = %d, want 2", n)
	}
}

func TestUS12_ImportDuplicateLookupHMACRejected(t *testing.T) {
	t.Parallel()
	_, c, _, y := bootstrapWithYear(t)
	h := newLookupHMAC(t)
	r := c.Post("/api/v1/students/import", importBody(y.ID,
		importRow(newEnvelope(t), newLookupHMAC(t), classIn(1, "A", "")),
		importRow(newEnvelope(t), h, nil),
		importRow(newEnvelope(t), h, nil),
	))
	e := wantError(t, r, http.StatusBadRequest, "invalid_request")
	if !hasRowField(e, "") {
		t.Fatalf("fields = %v, want a key starting with rows[", e.Error.Fields)
	}
	assertNothingImported(t, c, y.ID)
}

func TestUS12_ImportIsAllOrNothing(t *testing.T) {
	t.Parallel()
	ae, c, _, y := bootstrapWithYear(t)
	before := len(ae.auditRows())
	bad := newEnvelope(t)
	bad[0] = 0x02
	r := c.Post("/api/v1/students/import", importBody(y.ID,
		importRow(newEnvelope(t), newLookupHMAC(t), classIn(1, "A", "")),
		importRow(newEnvelope(t), newLookupHMAC(t), classIn(2, "B", "")),
		importRow(newEnvelope(t), nil, nil),
		importRow(bad, newLookupHMAC(t), classIn(3, "C", "")),
		importRow(newEnvelope(t), newLookupHMAC(t), nil),
	))
	e := wantError(t, r, http.StatusBadRequest, "invalid_request")
	if !hasRowField(e, "rows[3]") {
		t.Fatalf("fields = %v, want a key starting with rows[3]", e.Error.Fields)
	}
	for k := range e.Error.Fields {
		if strings.HasPrefix(k, "rows[0]") || strings.HasPrefix(k, "rows[1]") {
			t.Errorf("valid row reported as invalid: %s", k)
		}
	}
	assertNothingImported(t, c, y.ID)
	if after := len(ae.auditRows()); after != before {
		t.Errorf("audit rows %d → %d after a rejected import", before, after)
	}
}

func TestUS12_ImportInvalidClassField(t *testing.T) {
	t.Parallel()
	_, c, _, y := bootstrapWithYear(t)
	r := c.Post("/api/v1/students/import", importBody(y.ID,
		importRow(newEnvelope(t), newLookupHMAC(t), classIn(1, "A", "")),
		importRow(newEnvelope(t), newLookupHMAC(t), classIn(1, "A1B2", "")),
		importRow(newEnvelope(t), newLookupHMAC(t), classIn(9, "A", "")),
	))
	e := wantError(t, r, http.StatusBadRequest, "invalid_request")
	if _, ok := e.Error.Fields["rows[1].class.section"]; !ok {
		t.Errorf("fields = %v, want rows[1].class.section", e.Error.Fields)
	}
	if _, ok := e.Error.Fields["rows[2].class.grade"]; !ok {
		t.Errorf("fields = %v, want rows[2].class.grade", e.Error.Fields)
	}
	assertNothingImported(t, c, y.ID)
}

func TestUS12_ImportRequestValidation(t *testing.T) {
	t.Parallel()
	_, c, _, y := bootstrapWithYear(t)
	// Empty rows.
	wantError(t, c.Post("/api/v1/students/import", importBody(y.ID)), http.StatusBadRequest, "invalid_request")
	// Unknown year.
	r := c.Post("/api/v1/students/import", importBody(newUUID(t), importRow(newEnvelope(t), nil, nil)))
	wantError(t, r, http.StatusNotFound, "not_found")
	assertNothingImported(t, c, y.ID)
}

func TestUS12_ImportExistingStudentFromOtherYearKeepsThatYear(t *testing.T) {
	t.Parallel()
	e, c, p, y1 := bootstrapWithYear(t)
	c1 := c.createClass(y1.ID, 1, "A", "")
	h := newLookupHMAC(t)
	s := c.createStudent(y1.ID, h, c1.ID)
	y2 := openSecondYear(t, e, c, p)
	r := c.Post("/api/v1/students/import", importBody(y2.ID, importRow(newEnvelope(t), h, classIn(2, "A", ""))))
	wantStatus(t, r, http.StatusOK)
	var res importResult
	r.JSON(t, &res)
	if res != (importResult{Created: 0, Updated: 1, ClassesCreated: 1}) {
		t.Fatalf("result = %+v", res)
	}
	l1 := c.listStudents(y1.ID, nil)
	if len(l1) != 1 || l1[0].ID != s.ID || len(l1[0].Classes) != 1 || l1[0].Classes[0].ID != c1.ID {
		t.Errorf("year 1 enrollment changed: %+v", l1)
	}
	l2 := c.listStudents(y2.ID, nil)
	if len(l2) != 1 || l2[0].ID != s.ID || l2[0].Classes[0].Name != "2A" {
		t.Errorf("year 2 list = %+v", l2)
	}
}

func hasRowField(e APIError, prefix string) bool {
	keys := make([]string, 0, len(e.Error.Fields))
	for k := range e.Error.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if strings.HasPrefix(k, "rows[") && strings.HasPrefix(k, prefix) {
			return true
		}
	}
	return false
}

func assertNothingImported(t *testing.T, c *Client, yearID string) {
	t.Helper()
	if n := len(c.listStudents(yearID, url.Values{"include_unassigned": {"true"}})); n != 0 {
		t.Errorf("%d students exist after a rejected import", n)
	}
	if n := len(c.listClasses(yearID)); n != 0 {
		t.Errorf("%d classes exist after a rejected import", n)
	}
}
