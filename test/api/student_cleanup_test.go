package apitest

// US-15: deleting the students without a running initiative (fetta-5 §5).

import (
	"bytes"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

// unassigned creates a student in no class.
func (f *KeyFixture) unassigned(lastName, external string) *RealStudent {
	f.t.Helper()
	s := &RealStudent{External: external, Profile: mustJSON(f.t, map[string]string{
		"first_name": "Sintetico", "last_name": lastName, "external_id": external,
	})}
	r := f.C.Post("/api/v1/students", studentBody(f.Year.ID, sealEnv(f.t, f.Registry, s.Profile), lookupOf(f.t, f.Registry, external)))
	wantStatus(f.t, r, http.StatusCreated)
	r.JSON(f.t, &s.Student)
	return s
}

func (f *KeyFixture) studentRows(table, id string) int64 {
	f.t.Helper()
	col := "student_id"
	if table == "student" {
		col = "id"
	}
	return asInt(f.E.query("SELECT COUNT(*) FROM "+table+" WHERE "+col+" = ?", id)[0][0])
}

func TestUS15_CleanupEndToEnd(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	st := f.addStudents("Rossini", "Verdini", "Gialli", "Azzurrini", "Viola", "Marroni")
	active, revoked, suspended, both, expired, enrolled := st[0], st[1], st[2], st[3], st[4], st[5]
	alone := f.unassigned("Neri", "N1")
	running := f.inYear(f.First, "Tutor di matematica", "2027-06-30", []*RealStudent{active, revoked, both})
	f.revoke(running.Secrets[1].ID, "Prova")
	paused := f.inYear(f.First, "Laboratorio di lingue", "2027-06-30", []*RealStudent{suspended})
	f.suspend(paused.ID)
	short := f.inYear(f.First, "Progetto breve", "2027-01-10", []*RealStudent{both, expired})
	teacher := f.holder("Adalgisa", "Bianchini", "teacher")
	gone := f.holder("Bruno", "Abatelli", "teacher")
	wantStatus(t, f.C.Post(revokeUserPath(gone.ID), reasonBody("Prova")), http.StatusNoContent)
	f.at(time.Date(2027, 2, 1, 9, 0, 0, 0, time.UTC), teacher)
	if s := f.getInitiative(short.ID).Status; s != "expired" {
		t.Fatalf("status = %s, want expired", s)
	}

	// Who goes: only an expired initiative, only a class, nothing at all.
	kept := []*RealStudent{active, revoked, suspended, both}
	want := idsOf(expired, enrolled, alone)
	info := f.C.studentCleanup()
	if !slices.Equal(info.StudentIDs, want) || info.Enrolled != 2 || info.Kept != 4 {
		t.Fatalf("cleanup = %+v, want %v, 2 enrolled and 4 kept", info, want)
	}

	key := randBytes(t, 32)
	body := f.cleanupBody(key, want...)
	fresh := unb64(t, entries(body, "students")[0]["encrypted_profile"].(string))
	oldProfile := unb64(t, enrolled.EncryptedProfile)
	out := decodeCleanup(t, f.C.Post(studentCleanupPath, body))
	if out.Deleted != 3 || out.ReportID == "" || out.Backup == nil {
		t.Fatalf("result = %+v, want 3 deleted, a report and a backup", out)
	}
	f.wantTwoBackups(rotationResult{Backup: out.Backup}, oldProfile, fresh)

	// Everything of theirs is gone, also from the bytes of the files.
	for _, s := range []*RealStudent{expired, enrolled, alone} {
		for _, table := range []string{"student", "enrollment", "credential"} {
			if n := f.studentRows(table, s.ID); n != 0 {
				t.Errorf("%s rows of a deleted student = %d", table, n)
			}
		}
	}
	data := f.E.dbFileBytes()
	if bytes.Contains(data, append([]byte{1}, keyIDOf(f.Registry)...)) {
		t.Error("a profile sealed with the old registry key is still in the database files")
	}
	if bytes.Contains(data, short.Secrets[1].AiIDEnc) || bytes.Contains(data, short.Secrets[1].Index) {
		t.Error("the credential of a deleted student is still in the database files")
	}

	// The others keep profile, class and credentials, under the new key.
	list := f.C.listStudents(f.Year.ID, url.Values{"include_unassigned": {"true"}})
	if got := studentIDs(list); len(got) != len(kept) {
		t.Fatalf("students = %v, want 4", got)
	}
	for _, s := range list {
		i := slices.IndexFunc(kept, func(k *RealStudent) bool { return k.ID == s.ID })
		if i < 0 || !bytes.Equal(openEnv(t, key, unb64(t, s.EncryptedProfile)), kept[i].Profile) ||
			!strIs(s.LookupHMAC, b64(lookupOf(t, key, kept[i].External))) || len(s.Classes) != 1 {
			t.Errorf("student %s was not kept as it was", s.ID)
		}
	}
	for s, n := range map[*RealStudent]int64{active: 1, revoked: 1, suspended: 1, both: 2} {
		if got := f.studentRows("credential", s.ID); got != n {
			t.Errorf("credentials of a kept student = %d, want %d", got, n)
		}
	}

	// It is a rotation in every respect.
	wantRegistryKey(t, f.C, f.UserPriv, key)
	wantSessionClosed(t, "the teacher", teacher.C)
	teacher.C.login(teacher.P, "/")
	wantRegistryKey(t, teacher.C, teacher.Priv, key)
	if got := f.user(teacher.ID).KeyAttestation; !strIs(got, b64(attestPublicKey(t, key, teacher.ID, teacher.P.PublicKey))) {
		t.Error("the attestation of the teacher was not replaced")
	}
	if n := f.C.keyList().Registry.SuggestedBy; len(n) != 0 {
		t.Errorf("rotation notices = %+v, want none", n)
	}
	cleaned := f.oneAudit("students", "cleaned")
	wantActor(t, cleaned, f.UserID, "principal")
	f.wantAfterContains(cleaned, "3")
	if d := f.afterData(cleaned); strings.Contains(d, enrolled.ID) {
		t.Error("students/cleaned contains the id of a student")
	}
	wantActor(t, f.oneAudit("registry_key", "rotated"), f.UserID, "principal")
	f.wantAuditOK()
	f.Registry = key

	// The report.
	reports := f.C.reports()
	if len(reports) != 1 || reports[0].ID != out.ReportID || reports[0].Kind != "student_cleanup" || reports[0].SchoolYearLabel != nil ||
		reports[0].Records != 3 || !strings.Contains(reports[0].ActorName, principalLast) {
		t.Errorf("reports = %+v", reports)
	}
	at := rome(t, f.E.Now())
	d := f.C.getPDF(reportPDFPath(out.ReportID), cleanupReportName)
	d.has("Verbale di pulizia degli studenti", schoolName, schoolCode, at.Format("02/01/2006"), "firma")
	sec := d.sections("Eseguita da", "Studenti cancellati", "Credenziali scadute cancellate con loro", "Impronta del registro")
	wantSection(t, sec, "Eseguita da", principalFirst, principalLast)
	wantSection(t, sec, "Studenti cancellati", "3")
	wantSection(t, sec, "Credenziali scadute cancellate con loro", "1")
	d.has("contengono ancora") // the earlier backups, until they are deleted
	d.wantNoStudents(append(st, alone), running, paused, short)

	// Nothing else to clean now; later reports come first.
	info = f.C.studentCleanup()
	if info.StudentIDs == nil || len(info.StudentIDs) != 0 || info.Enrolled != 0 || info.Kept != 4 {
		t.Errorf("cleanup afterwards = %+v, want an empty list and 4 kept", info)
	}
	wantError(t, f.C.Post(studentCleanupPath, f.cleanupBody(randBytes(t, 32))), http.StatusConflict, "nothing_to_clean")
	f.relogin(f.E.Now().Add(time.Hour))
	last := f.addStudent("Bianco", "Z9")
	second := decodeCleanup(t, f.C.Post(studentCleanupPath, f.cleanupBody(randBytes(t, 32), last.ID)))
	if reports = f.C.reports(); len(reports) != 2 || reports[0].ID != second.ReportID {
		t.Errorf("reports = %+v, want the newest first", reports)
	}
}

// Once its year is closed an initiative no longer protects anyone.
func TestUS15_CleanupAfterAClosing(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	st := f.addStudents("Rossini", "Verdini")
	renewed := f.inYear(f.First, "Tutor di matematica", "2027-10-31", st[:1])
	f.inYear(f.First, "Biblioteca", "2027-08-31", st)
	second := f.openSecond()
	if info := f.C.studentCleanup(); len(info.StudentIDs) != 0 || info.Kept != 2 {
		t.Errorf("cleanup before the closing = %+v, want nobody", info)
	}
	f.closeYear(f.First, second, decide(renewed, "extend", reasonExtend))
	info := f.C.studentCleanup()
	if !slices.Equal(info.StudentIDs, idsOf(st[1])) || info.Kept != 1 {
		t.Fatalf("cleanup = %+v, want only the student without a renewed credential", info)
	}
	// Their class belongs to a year that is no longer open.
	if info.Enrolled != 0 {
		t.Errorf("enrolled = %d, want 0", info.Enrolled)
	}
	if out := decodeCleanup(t, f.C.Post(studentCleanupPath, f.cleanupBody(randBytes(t, 32), st[1].ID))); out.Deleted != 1 {
		t.Errorf("result = %+v", out)
	}
}

func TestUS15_StaleOrWrongLists(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	st := f.addStudents("Rossini", "Verdini", "Gialli")
	ini := f.inYear(f.First, "Tutor di matematica", "2027-06-30", st[:1])
	gone := idsOf(st[1], st[2])
	path := studentCleanupPath
	dump := f.E.stateDump()

	stale := func(name string, body map[string]any) {
		t.Helper()
		if r := f.C.Post(path, body); r.Status != http.StatusConflict || r.Err().Error.Code != "stale_snapshot" {
			t.Errorf("%s: %d %s, want 409 stale_snapshot", name, r.Status, r.Body)
		}
	}
	body := f.cleanupBody(randBytes(t, 32), gone...)
	for name, ids := range map[string][]string{
		"one missing": gone[:1], "one protected": append(slices.Clone(gone), st[0].ID), "one unknown": append(slices.Clone(gone), newUUID(t)),
	} {
		body["delete_student_ids"] = ids
		stale(name, body)
	}
	body["delete_student_ids"] = gone
	f.wantListsRefused(path, body, map[string]string{"students": "id", "holders": "user_id", "school_years": "id"})
	// A student to delete listed also among those who remain.
	all := f.rotateRegistryBody(f.C.registrySnapshot(), randBytes(t, 32))
	all["delete_student_ids"] = gone
	if r := f.C.Post(path, all); r.Status != http.StatusBadRequest {
		t.Errorf("students with a deleted one: %d %s, want 400", r.Status, r.Body)
	}
	f.E.wantUnchanged("refused cleanups", dump)
	f.wantFiles()

	// Changes after the list was shown.
	body = f.cleanupBody(randBytes(t, 32), gone...)
	f.generate(ini.Initiative, ini.K, st[1].Student) // now protected
	dump = f.E.stateDump()
	stale("a student joined an initiative", body)
	f.E.wantUnchanged("a student joined an initiative", dump)
	body = f.cleanupBody(randBytes(t, 32), st[2].ID)
	added := f.addStudent("Azzurrini", "Q1")
	dump = f.E.stateDump()
	stale("a student was added", body)
	f.E.wantUnchanged("a student was added", dump)
	f.wantFiles()

	if out := decodeCleanup(t, f.C.Post(path, f.cleanupBody(randBytes(t, 32), idsOf(st[2], added)...))); out.Deleted != 2 {
		t.Errorf("result = %+v, want 2 deleted", out)
	}
}

// Without a verified backup nothing is deleted.
func TestUS15_NoCleanupWithoutABackup(t *testing.T) {
	t.Parallel()
	check := func(t *testing.T, f *KeyFixture, status int, code string) {
		t.Helper()
		s := f.addStudent("Rossini", "A1")
		body := f.cleanupBody(randBytes(t, 32), s.ID)
		if status == http.StatusServiceUnavailable {
			f.blockBackups(1)
		}
		dump := f.E.stateDump()
		wantError(t, f.C.Post(studentCleanupPath, body), status, code)
		f.E.wantUnchanged(code, dump)
		wantRegistryKey(t, f.C, f.UserPriv, f.Registry)
		if n := countAudit(f.E.auditRows(), "students", "cleaned"); n != 0 || len(f.C.reports()) != 0 {
			t.Error("a refused cleanup was recorded as done")
		}
	}
	t.Run("no folder", func(t *testing.T) {
		t.Parallel()
		check(t, newKeyFixture(t, noBackupDir), http.StatusConflict, "backup_folder_missing")
	})
	t.Run("folder unavailable", func(t *testing.T) {
		t.Parallel()
		f := newKeyFixture(t)
		removeDir(t, f.Dir)
		check(t, f, http.StatusConflict, "backup_folder_unavailable")
	})
	t.Run("backup failed", func(t *testing.T) {
		t.Parallel()
		check(t, newKeyFixture(t), http.StatusServiceUnavailable, "backup_failed")
	})
}

func TestUS15_SecondBackupFails(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	s := f.addStudent("Rossini", "A1")
	key := randBytes(t, 32)
	body := f.cleanupBody(key, s.ID) // nobody remains
	f.blockBackups(2)
	if out := decodeCleanup(t, f.C.Post(studentCleanupPath, body)); out.Backup != nil || out.Deleted != 1 {
		t.Errorf("result = %+v, want 1 deleted and backup null", out)
	}
	wantRegistryKey(t, f.C, f.UserPriv, key)
	if n := len(backupNames(t, f.Dir)); n != 1 {
		t.Errorf("backups = %d, want the first one", n)
	}
}

func TestUS15_PrincipalsOnlyWithTheKeyAndStepUp(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	s := f.addStudent("Rossini", "A1")
	teacher := f.holder("Adalgisa", "Bianchini", "teacher")
	keyless := f.newUser("Bruno", "Abatelli", "principal")
	anon := f.E.newClient()
	body := f.cleanupBody(randBytes(t, 32), s.ID)
	wantError(t, teacher.C.Get(studentCleanupPath), http.StatusForbidden, "forbidden")
	wantError(t, teacher.C.Post(studentCleanupPath, body), http.StatusForbidden, "forbidden")
	wantError(t, anon.Get(studentCleanupPath), http.StatusUnauthorized, "unauthenticated")
	wantError(t, anon.Post(studentCleanupPath, body), http.StatusUnauthorized, "unauthenticated")
	wantError(t, keyless.C.Post(studentCleanupPath, body), http.StatusConflict, "key_not_held")
	f.E.Advance(16 * time.Minute)
	f.C.studentCleanup() // reading needs no step-up
	wantError(t, f.C.Post(studentCleanupPath, body), http.StatusUnauthorized, "step_up_required")
	if f.studentRows("student", s.ID) != 1 {
		t.Error("a refused cleanup deleted a student")
	}
}
