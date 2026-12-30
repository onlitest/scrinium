package apitest

// US-26…28: refused and empty lookups, and the order of the checks
// (fetta-3 §4.6, §4.7).

import (
	"bytes"
	"net/http"
	"testing"
	"time"
)

func TestLookup_NotFoundBodiesAreIdentical(t *testing.T) {
	t.Parallel()
	f, ini, _, students, s, tc := lookupFixture(t, 2)
	hidden, k2 := f.createInitiative(withField("name", "Iniziativa non abilitata"))
	s2 := f.generate(hidden, k2, students[0])
	noCred := f.newStudents(1)[0]
	unknownIndex := randBytes(t, 32)
	const note = "Verifica di una segnalazione"

	cases := []struct {
		name, outcome, operation, initiative string
		body                                 map[string]any
	}{
		{"unknown pseudonym", "not_found", "reidentify", ini.ID, pseudonymBody("audit", lookupEntry(ini.ID, unknownIndex))},
		{"pseudonym of a hidden initiative", "denied", "reidentify", hidden.ID, pseudonymBody("audit", lookupEntry(hidden.ID, s2[0].Index))},
		{"unknown pseudonym in a hidden initiative", "denied", "reidentify", hidden.ID, pseudonymBody("audit", lookupEntry(hidden.ID, randBytes(t, 32)))},
		// The match in the granted initiative is not returned either.
		{"granted and hidden together", "denied", "reidentify", "", pseudonymBody("audit", lookupEntry(ini.ID, s[0].Index), lookupEntry(hidden.ID, s2[0].Index))},
		{"unknown initiative", "not_found", "reidentify", "", pseudonymBody("audit", lookupEntry(newUUID(t), randBytes(t, 32)))},
		{"student without credentials", "not_found", "read", ini.ID, studentLookupBody("audit", ini.ID, noCred.ID)},
		{"unknown student", "not_found", "read", ini.ID, studentLookupBody("audit", ini.ID, newUUID(t))},
		{"student in an unknown initiative", "not_found", "read", "", studentLookupBody("audit", newUUID(t), students[0].ID)},
		{"student in a hidden initiative", "denied", "read", hidden.ID, studentLookupBody("audit", hidden.ID, students[0].ID)},
	}
	var first *Response
	for i, c := range cases {
		r := tc.C.lookup(withNote(c.body, note))
		wantError(t, r, http.StatusNotFound, "not_found")
		if first == nil {
			first = r
		}
		if !bytes.Equal(r.Body, first.Body) || r.Header.Get("Content-Type") != first.Header.Get("Content-Type") {
			t.Errorf("%s: response %s differs from %s", c.name, r.Body, first.Body)
		}
		rows := f.E.attempts(tc.ID)
		if len(rows) != i+1 {
			t.Fatalf("%s: consultation rows = %d, want %d", c.name, len(rows), i+1)
		}
		a := rows[i]
		if c.outcome == "denied" {
			wantDenied(t, a, c.operation, "not_authorized", c.initiative)
		} else if a.Outcome != "not_found" || a.DenialCause != nil || a.Operation != c.operation || a.CredentialCount != 0 ||
			(c.initiative == "") != (a.InitiativeID == nil) || (c.initiative != "" && !strIs(a.InitiativeID, c.initiative)) {
			t.Errorf("%s: consultation = %s, want not_found %s, initiative %q", c.name, a, c.operation, c.initiative)
		}
		if !strIs(a.Reason, "audit") || a.SchoolYearID != f.Year.ID {
			t.Errorf("%s: consultation = %s, want reason audit", c.name, a)
		}
		if len(a.NoteEnc) == 0 || string(openEnv(t, f.AuditKey, a.NoteEnc)) != note {
			t.Errorf("%s: the note is not stored encrypted", c.name)
		}
		if n := len(f.E.consultationHMACs(a.ID)); n != 0 {
			t.Errorf("%s: %d consultation_credential rows, want 0", c.name, n)
		}
	}

	denied := auditRowsFor(f.E.auditRows(), "consultation", "denied")
	if len(denied) != 4 {
		t.Fatalf("consultation/denied rows = %d, want 4", len(denied))
	}
	wantActor(t, &denied[0], tc.ID, "teacher")
	f.wantRecordHMAC(&denied[0], f.E.deniedAttempts(tc.ID)[0].ID)
	f.wantAfterContains(&denied[0], "not_authorized", "reidentify")
	f.wantAfterContains(&denied[3], "not_authorized", "read")
	f.E.assertNotInDB("index of an unknown pseudonym", unknownIndex)
	f.assertLogsWithout(map[string][]byte{"note": []byte(note), "index": unknownIndex, "hidden index": s2[0].Index,
		"first name": []byte("Adalgisa"), "last name": []byte("Bianchini")})
	f.wantAuditOK()
}

func TestLookup_MissingReason(t *testing.T) {
	t.Parallel()
	f, ini, _, students, s, tc := lookupFixture(t, 1)
	hidden, _ := f.createInitiative(withField("name", "Iniziativa non abilitata"))
	wantFieldError(t, tc.C.lookup(pseudonymBody("", lookupEntry(ini.ID, s[0].Index))), "reason")
	wantFieldError(t, tc.C.lookup(studentLookupBody("credential_delivery", ini.ID, students[0].ID)), "reason")
	// The reason comes before the grant.
	wantFieldError(t, tc.C.lookup(studentLookupBody("curiosità", hidden.ID, students[0].ID)), "reason")
	d := f.E.attempts(tc.ID)
	if len(d) != 3 {
		t.Fatalf("consultation rows = %v, want 3", d)
	}
	wantDenied(t, d[0], "reidentify", "missing_reason", ini.ID)
	wantDenied(t, d[1], "read", "missing_reason", ini.ID)
	wantDenied(t, d[2], "read", "missing_reason", hidden.ID)
	for _, a := range d {
		if a.Reason != nil {
			t.Errorf("consultation = %s, want reason NULL", a)
		}
	}
	rows := auditRowsFor(f.E.auditRows(), "consultation", "denied")
	if len(rows) != 3 {
		t.Fatalf("consultation/denied rows = %d, want 3", len(rows))
	}
	f.wantAfterContains(&rows[0], "missing_reason", "reidentify")
}

func TestLookup_StepUpExpiredIsADeniedAttempt(t *testing.T) {
	t.Parallel()
	f, ini, _, students, s, tc := lookupFixture(t, 1)
	authTime := tc.C.session().AuthTime
	f.E.SetTime(authTime.Add(15 * time.Minute))
	tc.C.lookupOK(pseudonymBody("audit", lookupEntry(ini.ID, s[0].Index)))

	f.E.SetTime(authTime.Add(16 * time.Minute))
	wantError(t, tc.C.lookup(pseudonymBody("audit", lookupEntry(ini.ID, s[0].Index))), http.StatusUnauthorized, "step_up_required")
	wantError(t, tc.C.lookup(studentLookupBody("security", ini.ID, students[0].ID)), http.StatusUnauthorized, "step_up_required")
	// Before the shape and the reason.
	wantError(t, tc.C.lookup(map[string]any{}), http.StatusUnauthorized, "step_up_required")
	d := f.E.deniedAttempts(tc.ID)
	if len(d) != 3 {
		t.Fatalf("denied attempts = %v, want 3", d)
	}
	wantDenied(t, d[0], "reidentify", "step_up_expired", ini.ID)
	wantDenied(t, d[1], "read", "step_up_expired", ini.ID)
	if !strIs(d[2].DenialCause, "step_up_expired") {
		t.Errorf("consultation = %s, want step_up_expired", d[2])
	}
	// The session stays valid and a new authentication is enough.
	tc.C.stepUpLogin(tc.P)
	tc.C.lookupOK(pseudonymBody("audit", lookupEntry(ini.ID, s[0].Index)))
	f.wantAuditOK()
}

func TestLookup_InvalidShapeIsNotAnAttempt(t *testing.T) {
	t.Parallel()
	f, ini, _, students, s, tc := lookupFixture(t, 1)
	hidden, _ := f.createInitiative(withField("name", "Iniziativa non abilitata"))
	ok := lookupEntry(ini.ID, s[0].Index)
	many := make([]map[string]any, 201)
	for i := range many {
		many[i] = lookupEntry(newUUID(t), randBytes(t, 32))
	}
	with := func(b map[string]any, key string, v any) map[string]any {
		if v == nil {
			delete(b, key)
		} else {
			b[key] = v
		}
		return b
	}
	for name, body := range map[string]map[string]any{
		"empty":                   {},
		"no kind":                 with(pseudonymBody("audit", ok), "kind", nil),
		"unknown kind":            with(pseudonymBody("audit", ok), "kind", "class"),
		"no lookups":              with(pseudonymBody("audit", ok), "lookups", nil),
		"empty lookups":           with(pseudonymBody("audit", ok), "lookups", []any{}),
		"201 lookups":             pseudonymBody("audit", many...),
		"bad initiative id":       pseudonymBody("audit", lookupEntry("not-a-uuid", s[0].Index)),
		"short index":             pseudonymBody("audit", lookupEntry(ini.ID, s[0].Index[:31])),
		"index not base64":        pseudonymBody("audit", map[string]any{"initiative_id": ini.ID, "ai_id_index": "!!"}),
		"no index":                pseudonymBody("audit", map[string]any{"initiative_id": ini.ID}),
		"student: no initiative":  with(studentLookupBody("audit", ini.ID, students[0].ID), "initiative_id", nil),
		"student: bad initiative": studentLookupBody("audit", "not-a-uuid", students[0].ID),
		"student: no student":     with(studentLookupBody("audit", ini.ID, students[0].ID), "student_id", nil),
		"student: bad student":    studentLookupBody("audit", ini.ID, "not-a-uuid"),
		"note too long":           withNote(pseudonymBody("audit", ok), repeatStr("è", 501)),
		// The shape comes before the reason and before the grant.
		"bad index, no reason":      pseudonymBody("", lookupEntry(ini.ID, s[0].Index[:31])),
		"bad index, hidden":         pseudonymBody("audit", lookupEntry(hidden.ID, s[0].Index[:31])),
		"note too long, no reason":  withNote(studentLookupBody("", ini.ID, students[0].ID), repeatStr("x", 501)),
		"one bad lookup in several": pseudonymBody("audit", ok, lookupEntry(ini.ID, nil)),
	} {
		r := tc.C.lookup(body)
		if r.Status != http.StatusBadRequest || r.Err().Error.Code != "invalid_request" {
			t.Errorf("%s = %d %s, want 400 invalid_request", name, r.Status, r.Body)
		}
	}
	wantError(t, tc.C.Post(consultationsPath, []byte("{not json")), http.StatusBadRequest, "invalid_request")
	if a := f.E.attempts(tc.ID); len(a) != 0 {
		t.Errorf("consultation rows = %v after invalid requests, want none", a)
	}
	tc.C.session() // more than five invalid requests do not lock

	// Limits that are still valid.
	tc.C.lookupOK(withNote(pseudonymBody("audit", ok), repeatStr("è", 500)))
	tc.C.lookupOK(withNote(pseudonymBody("audit", ok), ""))
	tc.C.lookupOK(pseudonymBody("audit", append(many[:199:199], ok)...))
}

func TestLookup_GrantComesBeforeTheInitiativeState(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	students := f.newStudents(1)
	s := f.generate(ini, k, students...)
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	f.grant(ini, k, tc, "2027-01-10", "2027-03-31") // scheduled
	f.suspend(ini.ID)
	wantError(t, tc.C.lookup(studentLookupBody("audit", ini.ID, students[0].ID)), http.StatusNotFound, "not_found")
	wantError(t, tc.C.lookup(pseudonymBody("audit", lookupEntry(ini.ID, s[0].Index))), http.StatusNotFound, "not_found")
	d := f.E.deniedAttempts(tc.ID)
	if len(d) != 2 {
		t.Fatalf("denied attempts = %v, want 2", d)
	}
	wantDenied(t, d[0], "read", "not_authorized", ini.ID)
	wantDenied(t, d[1], "reidentify", "not_authorized", ini.ID)
}

// The access ends with the grant: ended or revoked grants are denied.
func TestLookup_EndedAndRevokedGrants(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	s := f.generate(ini, k, f.newStudents(1)...)
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	f.grant(ini, k, tc, "2026-12-20", "2026-12-21")
	body := pseudonymBody("audit", lookupEntry(ini.ID, s[0].Index))
	tc.C.lookupOK(body)
	f.at(time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC), tc)
	wantError(t, tc.C.lookup(body), http.StatusNotFound, "not_found")
	f.grant(ini, k, tc, "2026-12-20", "2026-12-31")
	tc.C.lookupOK(body)
	wantStatus(t, f.C.Post(revokeGrantPath(ini.ID, tc.ID), reasonBody("Fine incarico")), http.StatusNoContent)
	wantError(t, tc.C.lookup(body), http.StatusNotFound, "not_found")
	if n := len(f.E.deniedAttempts(tc.ID)); n != 2 {
		t.Errorf("denied attempts = %d, want 2", n)
	}
}
