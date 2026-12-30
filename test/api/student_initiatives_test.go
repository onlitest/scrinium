package apitest

// US-14 and US-27: the initiatives of a student (fetta-3 §4.9).

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"
)

// StudentInitiative mirrors an element of GET /students/{id}/initiatives.
type StudentInitiative struct {
	InitiativeID     string `json:"initiative_id"`
	Name             string `json:"name"`
	InitiativeStatus string `json:"initiative_status"`
	CredentialStatus string `json:"credential_status"`
}

func studentInitiativesPath(studentID, yearID string) string {
	return "/api/v1/students/" + studentID + "/initiatives?school_year_id=" + yearID
}

func (c *Client) studentInitiatives(studentID, yearID string) []StudentInitiative {
	c.t.Helper()
	r := c.Get(studentInitiativesPath(studentID, yearID))
	wantStatus(c.t, r, http.StatusOK)
	return decodeItems[StudentInitiative](c.t, r)
}

func wantStudentInitiatives(t *testing.T, got []StudentInitiative, want ...StudentInitiative) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("student initiatives = %+v, want %+v", got, want)
	}
}

// wantItemKeys checks that body is {items: [...]} with n objects having
// exactly keys, which must be sorted.
func wantItemKeys(t *testing.T, body []byte, n int, keys ...string) {
	t.Helper()
	top := jsonKeys(t, body)
	var items []map[string]json.RawMessage
	if err := json.Unmarshal(top["items"], &items); err != nil || items == nil || len(top) != 1 {
		t.Fatalf("body = %s, want only an items array", body)
	}
	if len(items) != n {
		t.Fatalf("items = %d, want %d: %s", len(items), n, body)
	}
	for _, it := range items {
		var got []string
		for k := range it {
			got = append(got, k)
		}
		slices.Sort(got)
		if !slices.Equal(got, keys) {
			t.Errorf("item keys = %v, want %v", got, keys)
		}
	}
}

// wantYearErrors checks the errors of the school_year_id parameter; path is
// the route without its query.
func wantYearErrors(t *testing.T, c *Client, path string) {
	t.Helper()
	for _, q := range []string{"", "?school_year_id=", "?school_year_id=not-a-uuid"} {
		wantError(t, c.Get(path+q), http.StatusBadRequest, "invalid_request")
	}
	wantError(t, c.Get(path+"?school_year_id="+newUUID(t)), http.StatusNotFound, "not_found")
}

func TestStudentInitiatives_ShapeAndOrder(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	students := f.newStudents(2)
	var want []StudentInitiative
	var secrets []*CredSecret
	// Not in name order; two share the name and are ordered by id.
	for _, name := range []string{"Musica", "Teatro", "Arte", "Musica"} {
		ini, k := f.createInitiative(withField("name", name))
		secrets = append(secrets, f.generate(ini, k, students...)...)
		want = append(want, StudentInitiative{ini.ID, name, "active", "active"})
	}
	slices.SortFunc(want, func(a, b StudentInitiative) int {
		return slices.Compare([]string{a.Name, a.InitiativeID}, []string{b.Name, b.InitiativeID})
	})
	// Absent: no credentials at all, or only another student's.
	f.createInitiative(withField("name", "Botanica"))
	other, k := f.createInitiative(withField("name", "Cinema"))
	f.generate(other, k, students[1])

	r := f.C.Get(studentInitiativesPath(students[0].ID, f.Year.ID))
	wantStatus(t, r, http.StatusOK)
	wantItemKeys(t, r.Body, len(want), "credential_status", "initiative_id", "initiative_status", "name")
	wantStudentInitiatives(t, decodeItems[StudentInitiative](t, r), want...)
	assertNoCiphertexts(t, r.Body, secrets)
	for _, s := range secrets {
		if bytes.Contains(r.Body, []byte(s.ID)) || bytes.Contains(r.Body, []byte(s.Password)) {
			t.Error("the body contains a credential id or a password")
		}
	}

	// A student without credentials gets an empty array.
	r = f.C.Get(studentInitiativesPath(f.newStudents(1)[0].ID, f.Year.ID))
	wantStatus(t, r, http.StatusOK)
	wantItemKeys(t, r.Body, 0)
}

// One item per initiative, with the status of the credential that the lookup
// of §4.6 would find.
func TestStudentInitiatives_WhichCredential(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative(expiring("2027-01-10"))
	st := f.newStudents(1)[0]
	want := func(initiative, credential string) {
		t.Helper()
		wantStudentInitiatives(t, f.C.studentInitiatives(st.ID, f.Year.ID),
			StudentInitiative{ini.ID, ini.Name, initiative, credential})
	}
	first := f.generate(ini, k, st)[0]
	want("active", "active")
	f.revoke(first.ID, "Credenziale compromessa")
	want("active", "revoked")

	f.E.Advance(time.Minute)
	second := f.generate(ini, k, st)[0]
	want("active", "active")
	f.E.Advance(time.Minute)
	repl, _ := k.credInput(t, st.ID, true)
	delete(repl, "student_id")
	wantStatus(t, f.C.Post(credPath(second.ID)+"/replace", repl), http.StatusCreated)
	want("active", "active")

	// Without an active credential the most recent one counts, not the two
	// revoked before it.
	f.suspend(ini.ID)
	want("suspended", "suspended")
	f.resume(ini.ID)
	want("active", "active")
	f.relogin(time.Date(2027, 1, 12, 9, 0, 0, 0, time.UTC))
	f.getInitiative(ini.ID) // runs the expiry check
	want("expired", "expired")
}

func TestStudentInitiatives_OnlyTheRequestedYear(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative(expiring("2027-08-31"))
	st := f.newStudents(1)[0]
	f.generate(ini, k, st)
	f.relogin(time.Date(2027, 7, 10, 9, 0, 0, 0, time.UTC))
	y2, k2, _ := f.openYearReal("2027/2028", false)
	wantStudentInitiatives(t, f.C.studentInitiatives(st.ID, y2.ID))

	c2 := f.C.createClass(y2.ID, 4, "A", "")
	wantStatus(t, f.C.Put("/api/v1/students/"+st.ID, studentBody(y2.ID, newEnvelope(t), nil, c2.ID)), http.StatusOK)
	ik := f.newInitKeys(k2.RecoveryPublicKey)
	r := f.C.Post(initiativesPath, initiativeBodyUntil(y2.ID, ik, "2028-06-30"))
	wantStatus(t, r, http.StatusCreated)
	next := decodeInitiative(t, r)
	f.generate(next, ik, st)
	wantStudentInitiatives(t, f.C.studentInitiatives(st.ID, f.Year.ID), StudentInitiative{ini.ID, ini.Name, "active", "active"})
	wantStudentInitiatives(t, f.C.studentInitiatives(st.ID, y2.ID), StudentInitiative{next.ID, next.Name, "active", "active"})
}

func initiativeBodyUntil(yearID string, k *InitKeys, expiresOn string) map[string]any {
	b := initiativeBody(yearID, k)
	b["expires_on"] = expiresOn
	return b
}

func TestStudentInitiatives_TeacherSeesOnlyActiveGrants(t *testing.T) {
	t.Parallel()
	f := newFixture(t) // today 2026-12-20
	st := f.newStudents(1)[0]
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	without := f.readyTeacher("Bruno", "Abatelli")
	ds := f.newUser("Carla", "Cortesi", "principal") // no grants
	var all []StudentInitiative
	for _, g := range []struct{ name, starts, ends string }{ // in name order
		{"A attiva", "2026-12-20", "2027-01-31"},
		{"B futura", "2027-02-01", "2027-03-31"},
		{"C finita", "2026-12-20", "2026-12-21"},
		{"D revocata", "2026-12-20", "2027-01-31"},
		{"E mai abilitata", "", ""},
	} {
		ini, k := f.createInitiative(withField("name", g.name))
		f.generate(ini, k, st)
		if g.starts != "" {
			f.grant(ini, k, tc, g.starts, g.ends)
		}
		if g.name == "D revocata" {
			wantStatus(t, f.C.Post(revokeGrantPath(ini.ID, tc.ID), reasonBody("Prova")), http.StatusNoContent)
		}
		all = append(all, StudentInitiative{ini.ID, g.name, "active", "active"})
	}
	f.at(time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC), tc, without, ds)

	wantStudentInitiatives(t, tc.C.studentInitiatives(st.ID, f.Year.ID), all[0])
	wantStudentInitiatives(t, without.C.studentInitiatives(st.ID, f.Year.ID))
	wantStudentInitiatives(t, f.C.studentInitiatives(st.ID, f.Year.ID), all...)
	wantStudentInitiatives(t, ds.C.studentInitiatives(st.ID, f.Year.ID), all...)

	// A suspended initiative stays visible with its grant.
	f.suspend(all[0].InitiativeID)
	all[0].InitiativeStatus, all[0].CredentialStatus = "suspended", "suspended"
	wantStudentInitiatives(t, tc.C.studentInitiatives(st.ID, f.Year.ID), all[0])
}

// Not a consultation: no step-up, no consultation row, no audit row.
func TestStudentInitiatives_NoStepUpAndNoRecords(t *testing.T) {
	t.Parallel()
	f, ini, _, students, _, tc := lookupFixture(t, 1)
	without := f.readyTeacher("Bruno", "Abatelli")
	f.E.Advance(16 * time.Minute)
	wantError(t, tc.C.lookup(studentLookupBody("audit", ini.ID, students[0].ID)), http.StatusUnauthorized, "step_up_required")
	consultations, audit := len(f.E.query("SELECT id FROM consultation")), len(f.E.auditRows())

	item := StudentInitiative{ini.ID, ini.Name, "active", "active"}
	wantStudentInitiatives(t, f.C.studentInitiatives(students[0].ID, f.Year.ID), item)
	wantStudentInitiatives(t, tc.C.studentInitiatives(students[0].ID, f.Year.ID), item)
	for range 6 { // more than the denied attempts that lock an account
		wantStudentInitiatives(t, without.C.studentInitiatives(students[0].ID, f.Year.ID))
	}
	if n := len(f.E.query("SELECT id FROM consultation")); n != consultations {
		t.Errorf("consultation rows = %d, want still %d", n, consultations)
	}
	if n := len(f.E.auditRows()); n != audit {
		t.Errorf("audit rows = %d, want still %d", n, audit)
	}
}

func TestStudentInitiatives_Errors(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	st := f.newStudents(1)[0]
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	for _, c := range []*Client{f.C, tc.C} {
		wantYearErrors(t, c, "/api/v1/students/"+st.ID+"/initiatives")
		wantError(t, c.Get(studentInitiativesPath(newUUID(t), f.Year.ID)), http.StatusNotFound, "not_found")
	}
	// The session comes before the validation.
	anon := f.E.newClient()
	wantError(t, anon.Get(studentInitiativesPath(st.ID, f.Year.ID)), http.StatusUnauthorized, "unauthenticated")
	wantError(t, anon.Get(studentInitiativesPath(st.ID, "not-a-uuid")), http.StatusUnauthorized, "unauthenticated")
}
