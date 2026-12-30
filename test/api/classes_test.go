package apitest

import (
	"net/http"
	"strings"
	"testing"
)

func classesPath(yearID string) string { return "/api/v1/school-years/" + yearID + "/classes" }

func TestUS12_CreateClassNormalizes(t *testing.T) {
	t.Parallel()
	e, c, _, y := bootstrapWithYear(t)
	r := c.Post(classesPath(y.ID), map[string]any{"grade": 2, "section": " c "})
	wantStatus(t, r, http.StatusCreated)
	var cl Class
	r.JSON(t, &cl)
	if cl.ID == "" || cl.SchoolYearID != y.ID || cl.Grade != 2 || cl.Section != "C" || cl.Track != "" || cl.Name != "2C" {
		t.Fatalf("class = %+v, want 2C with empty track", cl)
	}
	cl2 := c.createClass(y.ID, 3, "ab", "  Liceo scientifico ")
	if cl2.Section != "AB" || cl2.Track != "Liceo scientifico" || cl2.Name != "3AB" {
		t.Fatalf("class = %+v", cl2)
	}
	if n := countAudit(e.auditRows(), "class", "created"); n != 2 {
		t.Errorf("class/created rows = %d, want 2", n)
	}
}

func TestUS12_CreateClassValidation(t *testing.T) {
	t.Parallel()
	_, c, _, y := bootstrapWithYear(t)
	cases := []struct {
		body  map[string]any
		field string
	}{
		{map[string]any{"grade": 0, "section": "A"}, "grade"},
		{map[string]any{"grade": 6, "section": "A"}, "grade"},
		{map[string]any{"section": "A"}, "grade"},
		{map[string]any{"grade": 1, "section": "ABCD"}, "section"},
		{map[string]any{"grade": 1, "section": "A1"}, "section"},
		{map[string]any{"grade": 1, "section": ""}, "section"},
		{map[string]any{"grade": 1}, "section"},
		{map[string]any{"grade": 1, "section": "A", "track": strings.Repeat("x", 61)}, "track"},
	}
	for _, tc := range cases {
		wantFieldError(t, c.Post(classesPath(y.ID), tc.body), tc.field)
	}
	if n := len(c.listClasses(y.ID)); n != 0 {
		t.Fatalf("%d classes created by invalid requests", n)
	}
}

func TestUS12_ClassUniqueness(t *testing.T) {
	t.Parallel()
	_, c, _, y := bootstrapWithYear(t)
	c.createClass(y.ID, 2, "C", "")
	wantError(t, c.Post(classesPath(y.ID), map[string]any{"grade": 2, "section": "c "}), http.StatusConflict, "class_exists")
	wantError(t, c.Post(classesPath(y.ID), map[string]any{"grade": 2, "section": "C", "track": ""}), http.StatusConflict, "class_exists")
	// Same grade and section with another track is a different class.
	c.createClass(y.ID, 2, "C", "Plesso Nord")
	wantError(t, c.Post(classesPath(y.ID), map[string]any{"grade": 2, "section": "C", "track": " Plesso Nord "}), http.StatusConflict, "class_exists")
}

func TestUS12_ClassesPerYear(t *testing.T) {
	t.Parallel()
	e, c, p, y1 := bootstrapWithYear(t)
	c.createClass(y1.ID, 1, "A", "")
	y2 := openSecondYear(t, e, c, p)
	// Same class in another year is allowed.
	c.createClass(y2.ID, 1, "A", "")
	if n := len(c.listClasses(y1.ID)); n != 1 {
		t.Errorf("year 1 classes = %d, want 1", n)
	}
	if n := len(c.listClasses(y2.ID)); n != 1 {
		t.Errorf("year 2 classes = %d, want 1", n)
	}
}

func TestUS12_ListClassesOrdered(t *testing.T) {
	t.Parallel()
	_, c, _, y := bootstrapWithYear(t)
	c.createClass(y.ID, 3, "B", "")
	c.createClass(y.ID, 1, "B", "")
	c.createClass(y.ID, 1, "A", "Liceo")
	c.createClass(y.ID, 2, "C", "")
	c.createClass(y.ID, 1, "A", "")
	got := c.listClasses(y.ID)
	var names []string
	for _, cl := range got {
		names = append(names, cl.Name+"|"+cl.Track)
		if cl.SchoolYearID != y.ID {
			t.Errorf("class %s school_year_id = %s", cl.Name, cl.SchoolYearID)
		}
	}
	want := []string{"1A|", "1A|Liceo", "1B|", "2C|", "3B|"}
	if !equalStrings(names, want) {
		t.Fatalf("order = %v, want %v", names, want)
	}
}

func TestUS12_ClassesUnknownYear(t *testing.T) {
	t.Parallel()
	_, c, _, _ := bootstrapWithYear(t)
	id := newUUID(t)
	wantError(t, c.Get(classesPath(id)), http.StatusNotFound, "not_found")
	wantError(t, c.Post(classesPath(id), map[string]any{"grade": 1, "section": "A"}), http.StatusNotFound, "not_found")
}
