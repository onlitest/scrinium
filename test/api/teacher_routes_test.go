package apitest

// US-20…25 for teachers: which routes a teacher may use, with, without, and
// with an ended or future grant (fetta-3 §4.5).

import (
	"bytes"
	"net/http"
	"testing"
	"time"
)

func TestTeacherRoutes_WithActiveGrant(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	f.createInitiative(withField("name", "Altra iniziativa"))
	students := f.newStudents(3)
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	f.grantAll(ini, k, tc)

	list := tc.C.Get(initiativesPath + "?school_year_id=" + f.Year.ID)
	wantStatus(t, list, http.StatusOK)
	if items := decodeItems[Initiative](t, list); len(items) != 1 || items[0].ID != ini.ID {
		t.Errorf("teacher's initiatives = %+v, want only the granted one", items)
	}
	wantStatus(t, tc.C.Get(iniPath(ini.ID)), http.StatusOK)

	// The generation as the teacher; the index and envelopes are the teacher's.
	var items []map[string]any
	var secrets []*CredSecret
	for _, s := range students {
		m, sec := k.credInput(t, s.ID, true)
		items, secrets = append(items, m), append(secrets, sec)
	}
	wantStatus(t, tc.C.Post(credsPath(ini.ID), credBody(items...)), http.StatusCreated)
	r := tc.C.Get(credsPath(ini.ID))
	wantStatus(t, r, http.StatusOK)
	creds := decodeItems[CredItem](t, r)
	if len(creds) != 3 {
		t.Fatalf("credentials = %d, want 3", len(creds))
	}
	for _, s := range secrets {
		for _, c := range creds {
			if c.StudentID == s.StudentID {
				s.ID = c.ID
			}
		}
	}

	if d := decodeData(t, tc.C.Post(exportPath(ini.ID), map[string]any{"reason": "platform_provisioning"})); len(d.Rows) != 3 {
		t.Errorf("export rows = %d, want 3", len(d.Rows))
	}
	if d := decodeData(t, tc.C.Post(printPath(ini.ID), map[string]any{"credential_ids": []string{secrets[0].ID}})); len(d.Rows) != 1 {
		t.Errorf("print rows = %d, want 1", len(d.Rows))
	}
	wantStatus(t, tc.C.Post(credPath(secrets[0].ID)+"/password", pwdBody(t, k.Key, genPassword(t))), http.StatusNoContent)
	repl, _ := k.credInput(t, students[1].ID, true)
	delete(repl, "student_id")
	wantStatus(t, tc.C.Post(credPath(secrets[1].ID)+"/replace", repl), http.StatusCreated)
	wantStatus(t, tc.C.Post(credPath(secrets[2].ID)+"/revoke", reasonBody("Dati personali inseriti")), http.StatusNoContent)

	rows := f.E.attempts(tc.ID)
	if len(rows) != 3 {
		t.Fatalf("consultation rows of the teacher = %d, want 3 (export, print, read)", len(rows))
	}
	for _, a := range rows {
		if a.Outcome != "allowed" || a.DenialCause != nil || !strIs(a.InitiativeID, ini.ID) {
			t.Errorf("consultation row = %s, want allowed", a)
		}
	}
	audit := f.E.auditRows()
	for _, ev := range [][2]string{{"credentials", "generated"}, {"consultation", "recorded"}, {"credential", "password_reset"}, {"credential", "revoked"}} {
		wantActor(t, wantAudit(t, audit, ev[0], ev[1]), tc.ID, "teacher")
	}

	// The remaining checks come after the grant: validation, state, step-up.
	wantFieldError(t, tc.C.Post(exportPath(ini.ID), map[string]any{"reason": "nope"}), "reason")
	f.suspend(ini.ID)
	wantError(t, tc.C.Post(exportPath(ini.ID), map[string]any{"reason": "audit"}), http.StatusConflict, "initiative_not_active")
	if n := len(f.E.deniedAttempts(tc.ID)); n != 0 {
		t.Errorf("denied attempts = %d, want 0", n)
	}
	f.wantAuditOK()
}

// iniCall is a request on an initiative and one of its credentials.
type iniCall struct {
	name      string
	operation string // operation of the denied attempt, "" if none is recorded
	do        func(c *Client, iniID, credID string) *Response
}

func teacherCalls(t *testing.T, k *InitKeys, studentID string) []iniCall {
	item, _ := k.credInput(t, studentID, true)
	repl, _ := k.credInput(t, studentID, true)
	delete(repl, "student_id")
	return []iniCall{
		{"get", "", func(c *Client, i, _ string) *Response { return c.Get(iniPath(i)) }},
		{"list credentials", "", func(c *Client, i, _ string) *Response { return c.Get(credsPath(i)) }},
		{"generate", "", func(c *Client, i, _ string) *Response { return c.Post(credsPath(i), credBody(item)) }},
		{"revoke", "", func(c *Client, _, id string) *Response { return c.Post(credPath(id)+"/revoke", reasonBody("Prova")) }},
		{"replace", "", func(c *Client, _, id string) *Response { return c.Post(credPath(id)+"/replace", repl) }},
		{"export", "export", func(c *Client, i, _ string) *Response {
			return c.Post(exportPath(i), map[string]any{"reason": "audit"})
		}},
		{"print", "print", func(c *Client, i, id string) *Response {
			return c.Post(printPath(i), map[string]any{"credential_ids": []string{id}})
		}},
		{"password", "password", func(c *Client, _, id string) *Response {
			return c.Post(credPath(id)+"/password", pwdBody(t, k.Key, genPassword(t)))
		}},
	}
}

func TestTeacherRoutes_WithoutActiveGrant(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	students := f.newStudents(2)
	s := f.generate(ini, k, students[0])
	without := f.readyTeacher("Adalgisa", "Bianchini")
	ended := f.readyTeacher("Bruno", "Abatelli")
	scheduled := f.readyTeacher("Carla", "Cortesi")
	f.grant(ini, k, ended, "2026-12-20", "2026-12-21")
	f.grant(ini, k, scheduled, "2027-02-01", "2027-03-31")
	f.at(time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC), without, ended, scheduled)

	calls := teacherCalls(t, k, students[1].ID)
	for name, tc := range map[string]*Teacher{"without": without, "ended": ended, "scheduled": scheduled} {
		list := tc.C.Get(initiativesPath + "?school_year_id=" + f.Year.ID)
		wantStatus(t, list, http.StatusOK)
		if items := decodeItems[Initiative](t, list); len(items) != 0 {
			t.Errorf("%s: %d initiatives listed, want 0", name, len(items))
		}
		var operations []string
		for _, call := range calls {
			r := call.do(tc.C, ini.ID, s[0].ID)
			unknown := call.do(tc.C, newUUID(t), newUUID(t))
			if r.Status != http.StatusNotFound || r.Err().Error.Code != "not_found" {
				t.Errorf("%s: %s = %d %s, want 404 not_found", name, call.name, r.Status, r.Body)
			}
			if !bytes.Equal(r.Body, unknown.Body) || r.Status != unknown.Status {
				t.Errorf("%s: %s differs from an unknown id: %s vs %s", name, call.name, r.Body, unknown.Body)
			}
			if call.operation != "" {
				operations = append(operations, call.operation)
			}
		}
		// Only export, print and password are denied attempts, and only on the
		// existing initiative.
		rows := f.E.attempts(tc.ID)
		if len(rows) != len(operations) {
			t.Fatalf("%s: consultation rows = %v, want one per %v", name, rows, operations)
		}
		for i, op := range operations {
			wantDenied(t, rows[i], op, "not_authorized", ini.ID)
			if rows[i].SchoolYearID != f.Year.ID {
				t.Errorf("%s: school_year_id = %s", name, rows[i].SchoolYearID)
			}
		}
	}
	// Nothing changed.
	if items := f.listCredentials(ini.ID); len(items) != 1 || items[0].Status != "active" || items[0].Printed {
		t.Errorf("credentials changed by refused calls: %+v", items)
	}
	if n := countAudit(f.E.auditRows(), "consultation", "denied"); n != 9 {
		t.Errorf("consultation/denied rows = %d, want 9", n)
	}
	f.wantAuditOK()
}

func TestTeacherRoutes_OrderOfChecks(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	s := f.generate(ini, k, f.newStudents(1)...)
	tc := f.readyTeacher("Adalgisa", "Bianchini")

	// The grant comes before the validation and the state.
	f.suspend(ini.ID)
	for path, body := range map[string]any{
		credsPath(ini.ID):               map[string]any{},
		credPath(s[0].ID) + "/revoke":   map[string]any{},
		credPath(s[0].ID) + "/replace":  map[string]any{},
		credPath(s[0].ID) + "/password": map[string]any{},
		exportPath(ini.ID):              map[string]any{"reason": "nope"},
		printPath(ini.ID):               map[string]any{},
	} {
		wantError(t, tc.C.Post(path, body), http.StatusNotFound, "not_found")
	}
	if n := len(f.E.deniedAttempts(tc.ID)); n != 3 {
		t.Errorf("denied attempts = %d, want 3 (export, print, password)", n)
	}

	// The step-up comes before the grant, and is not a denied attempt here.
	f.E.Advance(16 * time.Minute)
	for _, path := range []string{exportPath(ini.ID), printPath(ini.ID), credPath(s[0].ID) + "/password",
		credPath(s[0].ID) + "/revoke", credPath(s[0].ID) + "/replace"} {
		wantError(t, tc.C.Post(path, map[string]any{}), http.StatusUnauthorized, "step_up_required")
	}
	if n := len(f.E.attempts(tc.ID)); n != 3 {
		t.Errorf("consultation rows = %d after expired step-ups, want still 3", n)
	}
}

func TestTeacherRoutes_PrincipalOnly(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	f.grantAll(ini, k, tc) // even with an active grant
	newIni, _ := f.newInitiativeBody()
	keys, _ := keysBody(t, tc.ID, tc.P.PublicKey, f.Year.ID)

	check := func(when string) {
		t.Helper()
		unknown := newUUID(t)
		for _, r := range []*Response{
			tc.C.Post(initiativesPath, newIni),
			tc.C.Post(initiativesPath, map[string]any{}), // role before validation
			tc.C.Put(iniPath(ini.ID), updateBody(ini)),
			tc.C.Post(iniPath(ini.ID)+"/suspend", nil),
			tc.C.Post(iniPath(ini.ID)+"/resume", nil),
			tc.C.Get(initiativesPath + "/notices"),
			tc.C.Post(initiativesPath+"/notices/ack", nil),
			tc.C.Get(grantsPath(ini.ID)),
			tc.C.Get(grantsPath(unknown)), // role before existence
			tc.C.Put(grantPath(ini.ID, tc.ID), grantBody(t, tc, k, f.today(), ini.ExpiresOn)),
			tc.C.Post(revokeGrantPath(ini.ID, tc.ID), reasonBody("Prova")), // role before step-up
			tc.C.Post(grantsPath(ini.ID)+"/review", nil),
			tc.C.Get(usersPath),
			tc.C.Post(usersPath, inviteBody("Bruno", "Abatelli", "teacher")),
			tc.C.Post(invitationPath(unknown), nil),
			tc.C.Put(accessKeysPath(tc.ID), keys),
			tc.C.Post(revokeUserPath(f.UserID), reasonBody("Prova")),
			tc.C.Post(revokeUserPath(unknown), map[string]any{}),
			tc.C.Get(lockNoticesPath),
			tc.C.Post(lockNoticesPath+"/ack", nil),
		} {
			if r.Status != http.StatusForbidden || r.Err().Error.Code != "forbidden" {
				t.Errorf("%s: %s %s = %d %s, want 403 forbidden", when, r.Method, r.URL.Path, r.Status, r.Body)
			}
		}
	}
	check("fresh session")
	f.E.Advance(16 * time.Minute)
	check("expired step-up")
	if g := f.getInitiative(ini.ID); g.Status != "active" {
		t.Errorf("initiative status = %s", g.Status)
	}
	if n := len(f.listUsers()); n != 2 {
		t.Errorf("users = %d, want 2", n)
	}
	if n := len(f.E.attempts(tc.ID)); n != 0 {
		t.Errorf("consultation rows = %d after 403s, want 0", n)
	}
}

// For principals the slice 2 routes do not look at the grants.
func TestTeacherRoutes_PrincipalWithoutGrant(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	s := f.generate(ini, k, f.newStudents(1)...)
	ds := f.newUser("Bruno", "Abatelli", "principal")
	list := ds.C.Get(initiativesPath + "?school_year_id=" + f.Year.ID)
	wantStatus(t, list, http.StatusOK)
	if items := decodeItems[Initiative](t, list); len(items) != 1 {
		t.Errorf("initiatives = %d, want 1", len(items))
	}
	wantStatus(t, ds.C.Get(iniPath(ini.ID)), http.StatusOK)
	wantStatus(t, ds.C.Get(credsPath(ini.ID)), http.StatusOK)
	wantStatus(t, ds.C.Post(exportPath(ini.ID), map[string]any{"reason": "audit"}), http.StatusOK)
	wantStatus(t, ds.C.Post(credPath(s[0].ID)+"/revoke", reasonBody("Prova")), http.StatusNoContent)
	if n := len(f.E.deniedAttempts(ds.ID)); n != 0 {
		t.Errorf("denied attempts = %d, want 0", n)
	}
}
