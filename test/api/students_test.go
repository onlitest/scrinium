package apitest

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestUS13_CreateStudent(t *testing.T) {
	t.Parallel()
	e, c, _, y := bootstrapWithYear(t)
	cl := c.createClass(y.ID, 1, "A", "")
	profile := newEnvelope(t)
	h := newLookupHMAC(t)
	r := c.Post("/api/v1/students", studentBody(y.ID, profile, h, cl.ID))
	wantStatus(t, r, http.StatusCreated)
	var s Student
	r.JSON(t, &s)
	if s.ID == "" {
		t.Fatal("empty id")
	}
	if !bytes.Equal(unb64(t, s.EncryptedProfile), profile) {
		t.Error("encrypted_profile differs from the one sent")
	}
	if s.LookupHMAC == nil || !bytes.Equal(unb64(t, *s.LookupHMAC), h) {
		t.Error("lookup_hmac differs from the one sent")
	}
	if s.Status != "active" && s.Status != "not_enrolled" {
		t.Errorf("status = %q", s.Status)
	}
	if len(s.Classes) != 1 || s.Classes[0].ID != cl.ID || s.Classes[0].Name != "1A" {
		t.Errorf("classes = %+v, want [1A]", s.Classes)
	}
	assertNoPseudonymFields(t, r.Body)
	row := wantAudit(t, e.auditRows(), "student", "created")
	if row.SchoolYearID == nil || *row.SchoolYearID != y.ID {
		t.Errorf("student/created school_year_id = %v, want %s", row.SchoolYearID, y.ID)
	}
}

func TestUS13_CreateStudentValidation(t *testing.T) {
	t.Parallel()
	e, c, p, y := bootstrapWithYear(t)
	cl := c.createClass(y.ID, 1, "A", "")
	badVersion := newEnvelope(t)
	badVersion[0] = 0x02
	cases := []struct {
		name  string
		edit  func(b map[string]any)
		field string
	}{
		{"envelope wrong version", func(b map[string]any) { b["encrypted_profile"] = b64(badVersion) }, "encrypted_profile"},
		{"envelope too short", func(b map[string]any) { b["encrypted_profile"] = b64(newEnvelopeN(t, 43)) }, "encrypted_profile"},
		{"envelope too long", func(b map[string]any) { b["encrypted_profile"] = b64(newEnvelopeN(t, 65536)) }, "encrypted_profile"},
		{"envelope not base64url", func(b map[string]any) { b["encrypted_profile"] = "***" }, "encrypted_profile"},
		{"missing envelope", func(b map[string]any) { delete(b, "encrypted_profile") }, "encrypted_profile"},
		{"lookup hmac wrong length", func(b map[string]any) { b["lookup_hmac"] = b64(randBytes(t, 31)) }, "lookup_hmac"},
		{"missing school year", func(b map[string]any) { delete(b, "school_year_id") }, "school_year_id"},
		{"too many classes", func(b map[string]any) {
			b["class_ids"] = []string{cl.ID, newUUID(t), newUUID(t), newUUID(t), newUUID(t), newUUID(t)}
		}, "class_ids"},
	}
	for _, tc := range cases {
		b := studentBody(y.ID, newEnvelope(t), newLookupHMAC(t), cl.ID)
		tc.edit(b)
		wantFieldError(t, c.Post("/api/v1/students", b), tc.field)
	}
	// Class of another year.
	y2 := openSecondYear(t, e, c, p)
	cl2 := c.createClass(y2.ID, 1, "A", "")
	r := c.Post("/api/v1/students", studentBody(y.ID, newEnvelope(t), newLookupHMAC(t), cl2.ID))
	wantError(t, r, http.StatusBadRequest, "invalid_request")
	// Unknown class id.
	r = c.Post("/api/v1/students", studentBody(y.ID, newEnvelope(t), newLookupHMAC(t), newUUID(t)))
	wantError(t, r, http.StatusBadRequest, "invalid_request")

	q := url.Values{"include_unassigned": {"true"}}
	if n := len(c.listStudents(y.ID, q)) + len(c.listStudents(y2.ID, q)); n != 0 {
		t.Fatalf("%d students created by invalid requests", n)
	}
}

func TestUS13_LookupHMACUnique(t *testing.T) {
	t.Parallel()
	_, c, _, y := bootstrapWithYear(t)
	h := newLookupHMAC(t)
	c.createStudent(y.ID, h)
	r := c.Post("/api/v1/students", studentBody(y.ID, newEnvelope(t), h))
	wantError(t, r, http.StatusConflict, "student_exists")

	// Update of another student to an existing hmac.
	other := c.createStudent(y.ID, newLookupHMAC(t))
	r = c.Put("/api/v1/students/"+other.ID, studentBody(y.ID, newEnvelope(t), h))
	wantError(t, r, http.StatusConflict, "student_exists")

	// Updating a student keeping its own hmac is fine.
	r = c.Put("/api/v1/students/"+other.ID, studentBody(y.ID, newEnvelope(t), unb64(t, *other.LookupHMAC)))
	wantStatus(t, r, http.StatusOK)
}

func TestUS13_NullLookupHMACAllowedManyTimes(t *testing.T) {
	t.Parallel()
	_, c, _, y := bootstrapWithYear(t)
	a := c.createStudent(y.ID, nil)
	b := c.createStudent(y.ID, nil)
	if a.ID == b.ID {
		t.Fatal("same id for two students")
	}
	if a.LookupHMAC != nil || b.LookupHMAC != nil {
		t.Error("lookup_hmac should be null")
	}
	// A student can also drop its hmac.
	s := c.createStudent(y.ID, newLookupHMAC(t))
	r := c.Put("/api/v1/students/"+s.ID, studentBody(y.ID, newEnvelope(t), nil))
	wantStatus(t, r, http.StatusOK)
	var got Student
	r.JSON(t, &got)
	if got.LookupHMAC != nil {
		t.Error("lookup_hmac not cleared")
	}
}

func TestUS13_UpdateStudent(t *testing.T) {
	t.Parallel()
	e, c, _, y := bootstrapWithYear(t)
	a := c.createClass(y.ID, 1, "A", "")
	b := c.createClass(y.ID, 2, "B", "")
	s := c.createStudent(y.ID, newLookupHMAC(t), a.ID)
	profile := newEnvelope(t)
	h := newLookupHMAC(t)
	r := c.Put("/api/v1/students/"+s.ID, studentBody(y.ID, profile, h, b.ID))
	wantStatus(t, r, http.StatusOK)
	var got Student
	r.JSON(t, &got)
	if got.ID != s.ID || !bytes.Equal(unb64(t, got.EncryptedProfile), profile) ||
		got.LookupHMAC == nil || !bytes.Equal(unb64(t, *got.LookupHMAC), h) {
		t.Errorf("updated student = %+v", got)
	}
	if len(got.Classes) != 1 || got.Classes[0].ID != b.ID {
		t.Errorf("classes = %+v, want [2B]", got.Classes)
	}
	assertNoPseudonymFields(t, r.Body)
	list := c.listStudents(y.ID, nil)
	if len(list) != 1 || len(list[0].Classes) != 1 || list[0].Classes[0].ID != b.ID {
		t.Fatalf("list after update = %+v", list)
	}
	wantAudit(t, e.auditRows(), "student", "updated")

	// Unknown student.
	r = c.Put("/api/v1/students/"+newUUID(t), studentBody(y.ID, newEnvelope(t), nil))
	wantError(t, r, http.StatusNotFound, "not_found")
	// Validation applies to updates too.
	bad := newEnvelope(t)
	bad[0] = 0x00
	wantFieldError(t, c.Put("/api/v1/students/"+s.ID, studentBody(y.ID, bad, nil)), "encrypted_profile")
}

func TestUS13_UpdateReplacesOnlyThatYearsEnrollments(t *testing.T) {
	t.Parallel()
	e, c, p, y1 := bootstrapWithYear(t)
	c1 := c.createClass(y1.ID, 1, "A", "")
	s := c.createStudent(y1.ID, newLookupHMAC(t), c1.ID)
	h := unb64(t, *s.LookupHMAC)

	y2 := openSecondYear(t, e, c, p)
	c2 := c.createClass(y2.ID, 2, "A", "")
	r := c.Put("/api/v1/students/"+s.ID, studentBody(y2.ID, newEnvelope(t), h, c2.ID))
	wantStatus(t, r, http.StatusOK)
	var got Student
	r.JSON(t, &got)
	if len(got.Classes) != 1 || got.Classes[0].ID != c2.ID {
		t.Errorf("response classes = %+v, want only the year-2 class", got.Classes)
	}

	l1 := c.listStudents(y1.ID, nil)
	if len(l1) != 1 || len(l1[0].Classes) != 1 || l1[0].Classes[0].ID != c1.ID {
		t.Fatalf("year 1 list = %+v, want the student in 1A only", l1)
	}
	l2 := c.listStudents(y2.ID, nil)
	if len(l2) != 1 || len(l2[0].Classes) != 1 || l2[0].Classes[0].ID != c2.ID {
		t.Fatalf("year 2 list = %+v, want the student in 2A only", l2)
	}

	// Removing year-1 enrollments leaves year 2 alone.
	wantStatus(t, c.Put("/api/v1/students/"+s.ID, studentBody(y1.ID, newEnvelope(t), h)), http.StatusOK)
	if n := len(c.listStudents(y1.ID, nil)); n != 0 {
		t.Errorf("year 1 list without unassigned = %d students, want 0", n)
	}
	l1 = c.listStudents(y1.ID, url.Values{"include_unassigned": {"true"}})
	if len(l1) != 1 || len(l1[0].Classes) != 0 {
		t.Errorf("year 1 with unassigned = %+v, want the student without classes", l1)
	}
	if l2 := c.listStudents(y2.ID, nil); len(l2) != 1 || l2[0].Classes[0].ID != c2.ID {
		t.Errorf("year 2 enrollment changed: %+v", l2)
	}
}

// filterFixture creates classes and students for the filter tests and
// returns the year id, class ids by key and student ids by key.
func filterFixture(t *testing.T) (*Client, string, map[string]Class, map[string]string) {
	t.Helper()
	e, c, _, y := bootstrapWithYear(t)
	cls := map[string]Class{
		"1A":  c.createClass(y.ID, 1, "A", ""),
		"1B":  c.createClass(y.ID, 1, "B", ""),
		"2AS": c.createClass(y.ID, 2, "A", "Scienze"),
		"2A":  c.createClass(y.ID, 2, "A", ""),
	}
	st := map[string]string{}
	add := func(key string, classKeys ...string) {
		var ids []string
		for _, k := range classKeys {
			ids = append(ids, cls[k].ID)
		}
		e.Advance(time.Second) // distinct creation times
		st[key] = c.createStudent(y.ID, newLookupHMAC(t), ids...).ID
	}
	add("s1", "1A")
	add("s2", "1B")
	add("s3", "2AS")
	add("s4", "2A")
	add("s5") // not enrolled in the year
	add("s6", "1B", "2AS")
	return c, y.ID, cls, st
}

func TestUS14_ListStudentsFilters(t *testing.T) {
	t.Parallel()
	c, yearID, cls, st := filterFixture(t)
	ids := func(keys ...string) []string {
		var out []string
		for _, k := range keys {
			out = append(out, st[k])
		}
		return out
	}
	cases := []struct {
		name string
		q    url.Values
		want []string
	}{
		{"no filters", nil, ids("s1", "s2", "s3", "s4", "s6")},
		{"include unassigned", url.Values{"include_unassigned": {"true"}}, ids("s1", "s2", "s3", "s4", "s5", "s6")},
		{"grade 1", url.Values{"grade": {"1"}}, ids("s1", "s2", "s6")},
		{"section A", url.Values{"section": {"A"}}, ids("s1", "s3", "s4", "s6")},
		{"grade 2 section A", url.Values{"grade": {"2"}, "section": {"A"}}, ids("s3", "s4", "s6")},
		{"track", url.Values{"track": {"Scienze"}}, ids("s3", "s6")},
		{"grade 2 section A track", url.Values{"grade": {"2"}, "section": {"A"}, "track": {"Scienze"}}, ids("s3", "s6")},
		{"class", url.Values{"class_id": {cls["1A"].ID}}, ids("s1")},
		{"class 1B", url.Values{"class_id": {cls["1B"].ID}}, ids("s2", "s6")},
		{"class and grade disjoint", url.Values{"class_id": {cls["1A"].ID}, "grade": {"2"}}, nil},
		{"grade 3", url.Values{"grade": {"3"}}, nil},
	}
	for _, tc := range cases {
		got := studentIDs(c.listStudents(yearID, tc.q))
		if !equalStrings(got, tc.want) && !(len(got) == 0 && len(tc.want) == 0) {
			t.Errorf("%s: got %v, want %v (creation order)", tc.name, got, tc.want)
		}
	}
}

func TestUS14_ListStudentsReportsOnlyYearClasses(t *testing.T) {
	t.Parallel()
	c, yearID, cls, st := filterFixture(t)
	for _, s := range c.listStudents(yearID, nil) {
		if s.ID != st["s6"] {
			continue
		}
		var got []string
		for _, cl := range s.Classes {
			got = append(got, cl.ID)
			if cl.SchoolYearID != yearID {
				t.Errorf("class of another year in the list: %+v", cl)
			}
		}
		want := []string{cls["1B"].ID, cls["2AS"].ID}
		sort.Strings(got)
		sort.Strings(want)
		if !equalStrings(got, want) {
			t.Errorf("s6 classes = %v, want %v", got, want)
		}
		return
	}
	t.Fatal("s6 not listed")
}

func TestUS14_ListStudentsValidation(t *testing.T) {
	t.Parallel()
	_, c, _, y := bootstrapWithYear(t)
	wantError(t, c.Get("/api/v1/students"), http.StatusBadRequest, "invalid_request")
	wantError(t, c.listStudentsRaw(y.ID, url.Values{"grade": {"7"}}), http.StatusBadRequest, "invalid_request")
	wantError(t, c.listStudentsRaw("not-a-uuid", nil), http.StatusBadRequest, "invalid_request")
}

func TestUS14_ListNeverContainsPseudonyms(t *testing.T) {
	t.Parallel()
	_, c, _, y := bootstrapWithYear(t)
	cl := c.createClass(y.ID, 1, "A", "")
	c.createStudent(y.ID, newLookupHMAC(t), cl.ID)
	c.createStudent(y.ID, nil)
	r := c.listStudentsRaw(y.ID, url.Values{"include_unassigned": {"true"}})
	wantStatus(t, r, http.StatusOK)
	assertNoPseudonymFields(t, r.Body)
}

// assertNoPseudonymFields fails if any JSON key looks like a pseudonym or a
// password (US-14: never id_ia or password).
func assertNoPseudonymFields(t *testing.T, body []byte) {
	t.Helper()
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	var walk func(any)
	walk = func(x any) {
		switch y := x.(type) {
		case map[string]any:
			for k, val := range y {
				lk := strings.ToLower(k)
				for _, bad := range []string{"pseudonym", "id_ia", "idia", "password", "passwd"} {
					if strings.Contains(lk, bad) {
						t.Errorf("response contains forbidden key %q", k)
					}
				}
				walk(val)
			}
		case []any:
			for _, val := range y {
				walk(val)
			}
		}
	}
	walk(v)
}
