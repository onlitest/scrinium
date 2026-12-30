package apitest

// US-26 and US-27: successful lookups in both directions (fetta-3 §4.6).

import (
	"bytes"
	"net/http"
	"testing"
	"time"
)

// lookupFixture returns an initiative with n credentials, granted to a
// teacher.
func lookupFixture(t *testing.T, n int) (*Fixture, Initiative, *InitKeys, []Student, []*CredSecret, *Teacher) {
	t.Helper()
	f := newFixture(t)
	ini, k := f.createInitiative()
	students := f.newStudents(n)
	secrets := f.generate(ini, k, students...)
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	f.grantAll(ini, k, tc)
	return f, ini, k, students, secrets, tc
}

func TestLookup_PseudonymToStudent(t *testing.T) {
	t.Parallel()
	f, ini, _, students, s, tc := lookupFixture(t, 3)
	const note = "Richiesta del consiglio di classe"
	r := tc.C.lookup(withNote(pseudonymBody("teaching_support", lookupEntry(ini.ID, s[1].Index)), note))
	wantStatus(t, r, http.StatusOK)
	var got LookupResult
	r.JSON(t, &got)

	if got.InitiativeID != ini.ID || got.Credential.ID != s[1].ID || got.Credential.Status != "active" || got.Student.ID != students[1].ID {
		t.Fatalf("result = %+v, want credential %s of student %s", got, s[1].ID, students[1].ID)
	}
	// The teacher's own keys open the result.
	key := unwrapKey(t, unb64(t, tc.C.meKeysInitiatives()[ini.ID]), tc.Priv)
	if !bytes.Equal(openEnv(t, key, unb64(t, got.Credential.AiIDEnc)), s[1].Raw) {
		t.Error("ai_id_enc does not open to the pseudonym")
	}
	if got.Student.EncryptedProfile != students[1].EncryptedProfile {
		t.Error("encrypted_profile differs from the student's")
	}
	if len(got.Student.Classes) != 1 || got.Student.Classes[0] != *f.class {
		t.Errorf("classes = %+v, want %+v", got.Student.Classes, *f.class)
	}
	// Never the password, nor anything about other credentials.
	assertNoPseudonymFields(t, r.Body)
	for i, x := range s {
		if bytes.Contains(r.Body, []byte(b64(x.PwdEnc))) || bytes.Contains(r.Body, []byte(x.Password)) {
			t.Errorf("the result contains the password of credential %d", i)
		}
		if i != 1 && bytes.Contains(r.Body, []byte(x.ID)) {
			t.Errorf("the result mentions credential %d", i)
		}
	}

	rows := f.E.attempts(tc.ID)
	if len(rows) != 1 {
		t.Fatalf("consultation rows = %v, want 1", rows)
	}
	a := rows[0]
	if a.ID != got.ConsultationID || a.Operation != "reidentify" || a.Outcome != "allowed" || a.DenialCause != nil ||
		!strIs(a.Reason, "teaching_support") || !strIs(a.InitiativeID, ini.ID) || a.SchoolYearID != f.Year.ID || a.CredentialCount != 1 {
		t.Errorf("consultation = %s", a)
	}
	if len(a.NoteEnc) == 0 || string(openEnv(t, f.AuditKey, a.NoteEnc)) != note {
		t.Error("the note is not encrypted with the year's audit key")
	}
	f.wantConsultationHMACs(a.ID, []string{s[1].ID})
	row := f.oneAudit("consultation", "recorded")
	wantActor(t, row, tc.ID, "teacher")
	f.wantRecordHMAC(row, a.ID)
	f.assertLogsWithout(map[string][]byte{
		"note": []byte(note), "index": s[1].Index, "pseudonym": s[1].Raw,
		"first name": []byte("Adalgisa"), "last name": []byte("Bianchini"),
	})
	f.wantAuditOK()
}

func TestLookup_StudentToPseudonym(t *testing.T) {
	t.Parallel()
	f, ini, k, students, s, tc := lookupFixture(t, 2)
	got := tc.C.lookupOK(studentLookupBody("security", ini.ID, students[0].ID))
	if got.InitiativeID != ini.ID || got.Credential.ID != s[0].ID || got.Student.ID != students[0].ID {
		t.Fatalf("result = %+v", got)
	}
	if !bytes.Equal(openEnv(t, k.Key, unb64(t, got.Credential.AiIDEnc)), s[0].Raw) {
		t.Error("ai_id_enc does not open to the pseudonym")
	}
	assertNoPseudonymFields(t, tc.C.Log[len(tc.C.Log)-1].Body)
	a := f.E.attempts(tc.ID)
	if len(a) != 1 || a[0].ID != got.ConsultationID || a[0].Operation != "read" || a[0].Outcome != "allowed" ||
		!strIs(a[0].Reason, "security") || a[0].NoteEnc != nil || a[0].CredentialCount != 1 {
		t.Errorf("consultations = %v", a)
	}
	f.wantConsultationHMACs(got.ConsultationID, []string{s[0].ID})
}

func TestLookup_PrincipalUsesOwnGrant(t *testing.T) {
	t.Parallel()
	f, ini, _, students, s, _ := lookupFixture(t, 1)
	for _, reason := range []string{"teaching_support", "security", "audit"} {
		f.C.lookupOK(pseudonymBody(reason, lookupEntry(ini.ID, s[0].Index)))
	}
	f.C.lookupOK(studentLookupBody("audit", ini.ID, students[0].ID))
	if n := len(f.E.attempts(f.UserID)); n != 4 {
		t.Errorf("consultation rows = %d, want 4 (one per lookup)", n)
	}
}

// For a principal the grant must exist, but its dates do not count.
func TestLookup_PrincipalGrantDatesDoNotCount(t *testing.T) {
	t.Parallel()
	f, ini, k, _, s, _ := lookupFixture(t, 1)
	ds := f.readyPrincipal("Bruno", "Abatelli")
	body := pseudonymBody("audit", lookupEntry(ini.ID, s[0].Index))
	wantError(t, ds.C.lookup(body), http.StatusNotFound, "not_found")
	d := f.E.deniedAttempts(ds.ID)
	if len(d) != 1 {
		t.Fatalf("denied attempts = %v, want 1", d)
	}
	wantDenied(t, d[0], "reidentify", "not_authorized", ini.ID)

	if g := f.grant(ini, k, ds, "2027-01-10", "2027-01-12"); g.State != "scheduled" || g.Role != "principal" {
		t.Errorf("grant = %+v", g)
	}
	ds.C.lookupOK(body)
	if m := ds.C.meKeysInitiatives(); m[ini.ID] == "" {
		t.Error("me/keys lacks the initiative before starts_on")
	}
	f.at(time.Date(2027, 1, 20, 9, 0, 0, 0, time.UTC), ds)
	ds.C.lookupOK(body)
	if m := ds.C.meKeysInitiatives(); m[ini.ID] == "" {
		t.Error("me/keys lacks the initiative after ends_on")
	}
}

func TestLookup_SeveralInitiatives(t *testing.T) {
	t.Parallel()
	f, ini, k, _, s, tc := lookupFixture(t, 1)
	other, k2 := f.createInitiative(withField("name", "Seconda iniziativa"))
	f.grantAll(other, k2, tc)
	// One index per initiative, as the client sends them; an unknown
	// initiative is skipped.
	got := tc.C.lookupOK(pseudonymBody("audit",
		lookupEntry(other.ID, aiIDIndex(t, k2.Key, s[0].Raw)),
		lookupEntry(newUUID(t), randBytes(t, 32)),
		lookupEntry(ini.ID, aiIDIndex(t, k.Key, s[0].Raw))))
	if got.InitiativeID != ini.ID || got.Credential.ID != s[0].ID {
		t.Errorf("result = %+v, want the credential of the first initiative", got)
	}
	if a := f.E.attempts(tc.ID); len(a) != 1 || !strIs(a[0].InitiativeID, ini.ID) || a[0].CredentialCount != 1 {
		t.Errorf("consultations = %v, want one with the initiative found", a)
	}
	// An index belongs to its initiative: elsewhere it is not found.
	wantError(t, tc.C.lookup(pseudonymBody("audit", lookupEntry(other.ID, s[0].Index))), http.StatusNotFound, "not_found")
}

func TestLookup_InitiativeNotActive(t *testing.T) {
	t.Parallel()
	f, ini, _, students, s, tc := lookupFixture(t, 1)
	other, k2 := f.createInitiative(withField("name", "Seconda iniziativa"))
	s2 := f.generate(other, k2, students[0])
	f.grantAll(other, k2, tc)
	f.suspend(ini.ID)

	wantError(t, tc.C.lookup(studentLookupBody("audit", ini.ID, students[0].ID)), http.StatusConflict, "initiative_not_active")
	// By pseudonym a suspended initiative is skipped.
	wantError(t, tc.C.lookup(pseudonymBody("audit", lookupEntry(ini.ID, s[0].Index))), http.StatusNotFound, "not_found")
	got := tc.C.lookupOK(pseudonymBody("audit", lookupEntry(ini.ID, s[0].Index), lookupEntry(other.ID, s2[0].Index)))
	if got.Credential.ID != s2[0].ID {
		t.Errorf("credential = %s, want the one of the active initiative", got.Credential.ID)
	}
	if n := len(f.E.deniedAttempts(tc.ID)); n != 0 {
		t.Errorf("denied attempts = %d, want 0", n)
	}
	f.resume(ini.ID)
	tc.C.lookupOK(studentLookupBody("audit", ini.ID, students[0].ID))
}

// A lookup runs the expiry check itself, also as the first request after the
// initiative's last day (fetta-3 §4.2). The principal's grant has no end.
func TestLookup_FirstRequestAfterTheExpiry(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative(expiring("2027-01-10"))
	students := f.newStudents(1)
	f.generate(ini, k, students...)
	f.relogin(time.Date(2027, 1, 12, 9, 0, 0, 0, time.UTC))
	if n := countAudit(f.E.auditRows(), "initiative", "expired"); n != 0 {
		t.Fatalf("initiative/expired rows = %d before any request, want 0", n)
	}
	wantError(t, f.C.lookup(studentLookupBody("audit", ini.ID, students[0].ID)), http.StatusConflict, "initiative_not_active")
	f.wantRecordHMAC(f.oneAudit("initiative", "expired"), ini.ID)
	if n := len(f.E.deniedAttempts(f.UserID)); n != 0 {
		t.Errorf("denied attempts = %d, want 0", n)
	}
}

func TestLookup_WhichCredential(t *testing.T) {
	t.Parallel()
	f, ini, k, students, s, tc := lookupFixture(t, 1)
	first := s[0]
	f.revoke(first.ID, "Credenziale compromessa")
	f.E.Advance(time.Minute)
	second := f.generate(ini, k, students[0])[0]

	byStudent := func(want *CredSecret, status string) {
		t.Helper()
		got := tc.C.lookupOK(studentLookupBody("audit", ini.ID, students[0].ID))
		if got.Credential.ID != want.ID || got.Credential.Status != status {
			t.Errorf("credential = %+v, want %s %s", got.Credential, want.ID, status)
		}
	}
	byStudent(second, "active")
	// By pseudonym also a revoked credential is found.
	got := tc.C.lookupOK(pseudonymBody("security", lookupEntry(ini.ID, first.Index)))
	if got.Credential.ID != first.ID || got.Credential.Status != "revoked" || got.Student.ID != students[0].ID {
		t.Errorf("result = %+v, want the revoked credential", got)
	}
	// Without an active credential: the most recent one.
	f.revoke(second.ID, "Uscita dal progetto")
	byStudent(second, "revoked")
}

// classes are those of the initiative's year, as in GET /students.
func TestLookup_ClassesOfTheInitiativeYear(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative(expiring("2027-08-31"))
	students := f.newStudents(1)
	s := f.generate(ini, k, students...)
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	f.grantAll(ini, k, tc)
	f.at(time.Date(2027, 7, 10, 9, 0, 0, 0, time.UTC), tc)
	y2, _, _ := f.openYearReal("2027/2028", false)
	c2 := f.C.createClass(y2.ID, 4, "A", "")
	wantStatus(t, f.C.Put("/api/v1/students/"+students[0].ID, studentBody(y2.ID, newEnvelope(t), nil, c2.ID)), http.StatusOK)

	got := tc.C.lookupOK(pseudonymBody("audit", lookupEntry(ini.ID, s[0].Index)))
	if len(got.Student.Classes) != 1 || got.Student.Classes[0].ID != f.class.ID {
		t.Errorf("classes = %+v, want only the class of the initiative's year", got.Student.Classes)
	}

	// School year of the records: the initiative's when it is known, else the
	// most recent open one.
	wantFieldError(t, tc.C.lookup(studentLookupBody("", ini.ID, students[0].ID)), "reason")
	wantFieldError(t, tc.C.deniedLookup(), "reason")
	a := f.E.attempts(tc.ID)
	if len(a) != 3 || a[0].SchoolYearID != f.Year.ID || a[1].SchoolYearID != f.Year.ID || a[2].SchoolYearID != y2.ID {
		t.Errorf("consultations = %v, want years %s, %s, %s", a, f.Year.ID, f.Year.ID, y2.ID)
	}
	f.wantAuditOK()
}

func TestLookup_StudentWithoutClass(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	st := f.C.createStudent(f.Year.ID, nil)
	f.generate(ini, k, st)
	r := f.C.lookup(studentLookupBody("audit", ini.ID, st.ID))
	wantStatus(t, r, http.StatusOK)
	var got LookupResult
	r.JSON(t, &got)
	if got.Student.Classes == nil || len(got.Student.Classes) != 0 {
		t.Errorf("classes = %+v, want an empty array; body: %s", got.Student.Classes, r.Body)
	}
}
