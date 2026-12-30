package apitest

// US-11: rotating the registry key and the key of an initiative (fetta-4 §6).

import (
	"bytes"
	"net/http"
	"path/filepath"
	"testing"
	"time"
)

// wantTwoBackups checks the backups around a rotation: the first contains old
// and not fresh, the second the opposite.
func (f *KeyFixture) wantTwoBackups(out rotationResult, old, fresh []byte) {
	f.t.Helper()
	names := backupNames(f.t, f.Dir)
	if len(names) != 2 || out.Backup == nil {
		f.t.Fatalf("backups = %v, response %+v; want one before and one after", names, out.Backup)
	}
	for _, n := range names {
		_, p := readBackup(f.t, filepath.Join(f.Dir, n))
		after := n == out.Backup.FileName
		want, never := old, fresh
		if after {
			want, never = fresh, old
		}
		if !p.signatureOK(f.t) || !bytes.Contains(p.DB, want) || bytes.Contains(p.DB, never) {
			f.t.Errorf("%s (after the rotation: %v) does not have the expected ciphertexts", n, after)
		}
	}
	if s := f.C.backupStatus(); s.LastBackup == nil || s.LastBackup.FileName != out.Backup.FileName {
		f.t.Errorf("last_backup = %+v, want %+v", s.LastBackup, out.Backup)
	}
}

func TestUS11_RegistryRotationEndToEnd(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	students := map[string]*RealStudent{}
	for ext, name := range map[string]string{"A1": "Rossini", "B2": "Verdini", "": "Senza codice"} {
		s := f.addStudent(name, ext)
		students[s.ID] = s
	}
	tc := f.holder("Adalgisa", "Bianchini", "teacher")
	ds := f.holder("Bruno", "Abatelli", "principal")
	f.newTeacher("Carla", "Senzachiavi")
	ini, k := f.createInitiative()

	s := f.C.registrySnapshot()
	if s.Revision == "" || len(s.Students) != 3 || len(s.SchoolYears) != 1 ||
		s.SchoolYears[0].RecoveryPublicKey != b64(f.YearKeys.RecoveryPublicKey) {
		t.Fatalf("snapshot = %+v", s)
	}
	holders := map[string]keyHolder{}
	for _, h := range s.Holders {
		holders[h.UserID] = h
	}
	if h := holders[tc.ID]; len(holders) != 3 || h.Role != "teacher" || h.LastName != "Bianchini" || h.PublicKey != b64(tc.P.PublicKey) ||
		!strIs(h.KeyAttestation, b64(attestPublicKey(t, f.Registry, tc.ID, tc.P.PublicKey))) {
		t.Errorf("holders = %+v, want the three users with the key", s.Holders)
	}
	// Audited before the answer, with the number of records.
	row := f.oneAudit("registry_key", "snapshot")
	wantActor(t, row, f.UserID, "principal")
	f.wantAfterContains(row, "3")

	key := randBytes(t, 32)
	body := f.rotateRegistryBody(s, key)
	out := decodeRotation(t, f.C.Post(registryKeyPath+"/rotate", body))
	if out.Records != 3 {
		t.Errorf("records = %d, want 3", out.Records)
	}
	fresh := entries(body, "students")[0]
	f.wantTwoBackups(out, unb64(t, s.Students[0].EncryptedProfile), unb64(t, fresh["encrypted_profile"].(string)))

	list := f.C.listStudents(f.Year.ID, nil)
	if len(list) != 3 {
		t.Fatalf("students = %d, want 3", len(list))
	}
	for _, st := range list {
		want := students[st.ID]
		if !bytes.Equal(openEnv(t, key, unb64(t, st.EncryptedProfile)), want.Profile) {
			t.Errorf("profile of %s changed", st.ID)
		}
		if h := lookupOf(t, key, want.External); (h == nil) != (st.LookupHMAC == nil) || h != nil && *st.LookupHMAC != b64(h) {
			t.Errorf("lookup_hmac of %s was not recomputed", st.ID)
		}
	}
	wantRegistryKey(t, f.C, f.UserPriv, key)
	// The others keep logging in as always and receive the new key.
	for _, u := range []*Teacher{tc, ds} {
		wantSessionClosed(t, u.P.LastName, u.C)
		u.C.login(u.P, "/")
		wantRegistryKey(t, u.C, u.Priv, key)
		wantYearKeys(t, u.C, u.Priv, f.First)
		if got := f.user(u.ID).KeyAttestation; !strIs(got, b64(attestPublicKey(t, key, u.ID, u.P.PublicKey))) {
			t.Errorf("attestation of %s was not replaced", u.P.LastName)
		}
	}
	wantActor(t, f.oneAudit("registry_key", "rotated"), f.UserID, "principal")
	f.wantAuditOK()

	// The recovery sheet opens the new key.
	f.Registry = key
	c, rec := f.recover("reset", f.UserID, defaultUsername, f.First)
	wantRegistryKey(t, c, rec.Priv, key)
	wantInitiativeKeys(t, c, rec.Priv, map[string][]byte{ini.ID: k.Key})
}

func TestUS11_InitiativeRotationEndToEnd(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	ini, k := f.createInitiative()
	st := []*RealStudent{f.addStudent("Rossini", "A1"), f.addStudent("Verdini", "B2"), f.addStudent("Gialli", "C3")}
	secrets := f.generate(ini, k, st[0].Student, st[1].Student, st[2].Student)
	f.revoke(secrets[2].ID, "Prova")
	tc := f.holder("Adalgisa", "Bianchini", "teacher")
	f.holder("Bruno", "Abatelli", "principal") // no grant: not a holder
	grant := f.grantAll(ini, k, tc)
	other, ko := f.createInitiative(withField("name", "Altra iniziativa"))

	s := f.C.initiativeSnapshot(ini.ID)
	if s.Revision == "" || s.KeyID != b64(k.KeyID) || len(s.Credentials) != 3 || len(s.Holders) != 2 ||
		s.RecoveryPublicKey != b64(f.YearKeys.RecoveryPublicKey) {
		t.Fatalf("snapshot = %+v, want every credential and the two holders", s)
	}
	row := f.oneAudit("initiative_key", "snapshot")
	f.wantActorPrincipal(row)
	f.wantAfterContains(row, "3")

	key := randBytes(t, 32)
	body := f.rotateInitiativeBody(s, k.Key, key)
	out := decodeRotation(t, f.C.Post(initiativeKeyPath(ini.ID)+"/rotate", body))
	if out.Records != 3 {
		t.Errorf("records = %d, want 3", out.Records)
	}
	f.wantTwoBackups(out, unb64(t, s.Credentials[0].AiIDEnc), unb64(t, entries(body, "credentials")[0]["ai_id_enc"].(string)))
	if got := f.getInitiative(ini.ID); got.KeyID != b64(keyIDOf(key)) {
		t.Errorf("key_id = %s, want the new one", got.KeyID)
	}
	wantInitiativeKeys(t, f.C, f.UserPriv, map[string][]byte{ini.ID: key, other.ID: ko.Key})

	// Same pseudonyms and passwords under the new key.
	d := f.exportOK(ini.ID, map[string]any{"reason": "audit"})
	if len(d.Rows) != 2 {
		t.Fatalf("export rows = %d, want 2", len(d.Rows))
	}
	for _, r := range d.Rows {
		for _, sec := range secrets {
			if sec.ID != r.CredentialID {
				continue
			}
			if !bytes.Equal(openEnv(t, key, unb64(t, r.AiIDEnc)), sec.Raw) || r.InitialPasswordEnc == nil ||
				string(openEnv(t, key, unb64(t, *r.InitialPasswordEnc))) != sec.Password {
				t.Errorf("credential %s changed", sec.ID)
			}
		}
	}

	wantSessionClosed(t, "the teacher", tc.C)
	tc.C.login(tc.P, "/")
	wantInitiativeKeys(t, tc.C, tc.Priv, map[string][]byte{ini.ID: key})
	if g := f.mustGrantOf(ini.ID, tc.ID); g != grant {
		t.Errorf("grant = %+v, want unchanged %+v", g, grant)
	}
	// Lookups work with the new index, also for the revoked credential.
	for _, sec := range secrets {
		got := tc.C.lookupOK(pseudonymBody("audit", lookupEntry(ini.ID, aiIDIndex(t, key, sec.Raw))))
		if got.Credential.ID != sec.ID {
			t.Errorf("lookup = %s, want %s", got.Credential.ID, sec.ID)
		}
	}
	wantError(t, tc.C.lookup(pseudonymBody("audit", lookupEntry(ini.ID, secrets[0].Index))), http.StatusNotFound, "not_found")
	// New credentials need the new key.
	s4 := f.addStudent("Neri", "D4")
	stale, _ := k.credInput(t, s4.ID, true)
	wantError(t, f.C.Post(credsPath(ini.ID), credBody(stale)), http.StatusBadRequest, "invalid_request")
	k.Key, k.KeyID = key, keyIDOf(key)
	f.generate(ini, k, s4.Student)
	f.wantActorPrincipal(f.oneAudit("initiative_key", "rotated"))
	f.wantAuditOK()

	c, rec := f.recover("reset", f.UserID, defaultUsername, f.First)
	wantInitiativeKeys(t, c, rec.Priv, map[string][]byte{ini.ID: key, other.ID: ko.Key})
}

func TestUS11_RotationOfASuspendedInitiativeWithoutPasswords(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	ini, k := f.createInitiative(withoutPassword())
	f.generate(ini, k, f.addStudent("Rossini", "A1").Student)
	f.suspend(ini.ID)
	if out := f.rotateInitiative(ini.ID, k); out.Records != 1 {
		t.Errorf("records = %d, want 1", out.Records)
	}
	if got := f.getInitiative(ini.ID); got.Status != "suspended" || got.KeyID != b64(k.KeyID) {
		t.Errorf("initiative = %+v", got)
	}
	f.resume(ini.ID)
	if d := f.exportOK(ini.ID, map[string]any{"reason": "audit"}); len(d.Rows) != 1 || d.Rows[0].InitialPasswordEnc != nil {
		t.Errorf("export = %+v", d.Rows)
	}
}

func TestUS11_RegistryRotationWithTwoOpenYears(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	f.addStudent("Rossini", "A1")
	second := f.openSecond()
	if s := f.C.registrySnapshot(); len(s.SchoolYears) != 2 {
		t.Fatalf("snapshot years = %d, want 2", len(s.SchoolYears))
	}
	f.rotateRegistry()
	c, rec := f.recover("reset", f.UserID, defaultUsername, second)
	wantRegistryKey(t, c, rec.Priv, f.Registry)
}

// Whatever the snapshot contains, a change after it refuses the rotation
// before any backup is made.
func TestUS11_StaleSnapshotRegistry(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	st := f.addStudent("Rossini", "A1")
	tc := f.newTeacher("Adalgisa", "Bianchini")
	for _, change := range []struct {
		name string
		do   func()
	}{
		{"student added", func() { f.addStudent("Verdini", "B2") }},
		{"student changed", func() {
			body := studentBody(f.Year.ID, sealEnv(t, f.Registry, st.Profile), lookupOf(t, f.Registry, "A1"), f.class.ID)
			wantStatus(t, f.C.Put("/api/v1/students/"+st.ID, body), http.StatusOK)
		}},
		{"holder added", func() { f.handOver(tc) }},
		{"holder revoked", func() {
			wantStatus(t, f.C.Post(revokeUserPath(tc.ID), reasonBody("Prova")), http.StatusNoContent)
		}},
	} {
		body := f.rotateRegistryBody(f.C.registrySnapshot(), randBytes(t, 32))
		change.do()
		dump := f.E.stateDump()
		if r := f.C.Post(registryKeyPath+"/rotate", body); r.Status != http.StatusConflict || r.Err().Error.Code != "stale_snapshot" {
			t.Errorf("%s: %d %s, want 409 stale_snapshot", change.name, r.Status, r.Body)
		}
		f.E.wantUnchanged(change.name, dump)
	}
	f.wantFiles()
	f.rotateRegistry() // starting again works
}

func TestUS11_StaleSnapshotInitiative(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	ini, k := f.createInitiative()
	st := f.addStudent("Rossini", "A1")
	secrets := f.generate(ini, k, st.Student)
	tc := f.holder("Adalgisa", "Bianchini", "teacher")
	for _, change := range []struct {
		name string
		do   func()
	}{
		{"credential added", func() { f.generate(ini, k, f.addStudent("Verdini", "B2").Student) }},
		{"password changed", func() {
			wantStatus(t, f.C.Post(credPath(secrets[0].ID)+"/password", pwdBody(t, k.Key, genPassword(t))), http.StatusNoContent)
		}},
		{"holder added", func() { f.grantAll(ini, k, tc) }},
	} {
		body := f.rotateInitiativeBody(f.C.initiativeSnapshot(ini.ID), k.Key, randBytes(t, 32))
		change.do()
		dump := f.E.stateDump()
		if r := f.C.Post(initiativeKeyPath(ini.ID)+"/rotate", body); r.Status != http.StatusConflict || r.Err().Error.Code != "stale_snapshot" {
			t.Errorf("%s: %d %s, want 409 stale_snapshot", change.name, r.Status, r.Body)
		}
		f.E.wantUnchanged(change.name, dump)
	}
	f.wantFiles()
	f.rotateInitiative(ini.ID, k)
}

// wantListsRefused sends the body with each list altered in turn (one entry
// missing, repeated, unknown) and wants 400 every time.
func (f *KeyFixture) wantListsRefused(path string, body map[string]any, idField map[string]string) {
	f.t.Helper()
	send := func(name string) {
		f.t.Helper()
		if r := f.C.Post(path, body); r.Status != http.StatusBadRequest || r.Err().Error.Code != "invalid_request" {
			f.t.Errorf("%s: %d %s, want 400 invalid_request", name, r.Status, r.Body)
		}
	}
	for list, id := range idField {
		good := entries(body, list)
		unknown := map[string]any{}
		for k, v := range good[0] {
			unknown[k] = v
		}
		unknown[id] = newUUID(f.t)
		body[list] = good[1:]
		send(list + ": one missing")
		body[list] = append(good[:len(good):len(good)], good[0])
		send(list + ": one repeated")
		body[list] = append(good[:len(good):len(good)], unknown)
		send(list + ": one more")
		body[list] = append([]map[string]any{unknown}, good[1:]...)
		send(list + ": one replaced")
		body[list] = good
	}
}

func TestUS11_ListsMustMatchTheRegistrySnapshot(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	f.addStudent("Rossini", "A1")
	f.addStudent("Verdini", "B2")
	f.holder("Adalgisa", "Bianchini", "teacher")
	body := f.rotateRegistryBody(f.C.registrySnapshot(), randBytes(t, 32))
	dump := f.E.stateDump()
	path := registryKeyPath + "/rotate"
	f.wantListsRefused(path, body, map[string]string{"students": "id", "holders": "user_id", "school_years": "id"})
	f.E.wantUnchanged("mismatched lists", dump)
	f.wantFiles()
	decodeRotation(t, f.C.Post(path, body)) // the unaltered body is fine
}

func TestUS11_ListsMustMatchTheInitiativeSnapshot(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	ini, k := f.createInitiative()
	f.generate(ini, k, f.addStudent("Rossini", "A1").Student, f.addStudent("Verdini", "B2").Student)
	f.grantAll(ini, k, f.holder("Adalgisa", "Bianchini", "teacher"))
	s := f.C.initiativeSnapshot(ini.ID)
	body := f.rotateInitiativeBody(s, k.Key, randBytes(t, 32))
	dump := f.E.stateDump()
	path := initiativeKeyPath(ini.ID) + "/rotate"
	f.wantListsRefused(path, body, map[string]string{"credentials": "id", "holders": "user_id"})

	// The key must change and every envelope must carry the new key_id.
	wantError(t, f.C.Post(path, f.rotateInitiativeBody(s, k.Key, k.Key)), http.StatusBadRequest, "invalid_request")
	for field, bad := range map[string]any{
		"ai_id_enc":            s.Credentials[0].AiIDEnc,
		"initial_password_enc": *s.Credentials[0].InitialPasswordEnc,
		"ai_id_index":          b64(randBytes(t, 31)),
	} {
		cred := entries(body, "credentials")[0]
		good := cred[field]
		cred[field] = bad
		if r := f.C.Post(path, body); r.Status != http.StatusBadRequest {
			t.Errorf("%s: %d %s, want 400", field, r.Status, r.Body)
		}
		cred[field] = good
	}
	// A password cannot get lost on the way.
	cred := entries(body, "credentials")[0]
	pwd := cred["initial_password_enc"]
	cred["initial_password_enc"] = nil
	wantError(t, f.C.Post(path, body), http.StatusBadRequest, "invalid_request")
	cred["initial_password_enc"] = pwd

	f.E.wantUnchanged("refused rotations", dump)
	f.wantFiles()
	decodeRotation(t, f.C.Post(path, body))
}

func TestUS11_OnlyWhoHoldsTheKey(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	ini, k := f.createInitiative()
	ds := f.newUser("Bruno", "Abatelli", "principal")
	regBody := f.rotateRegistryBody(f.C.registrySnapshot(), randBytes(t, 32))
	iniBody := f.rotateInitiativeBody(f.C.initiativeSnapshot(ini.ID), k.Key, randBytes(t, 32))
	snapshots := len(auditRowsFor(f.E.auditRows(), "registry_key", "snapshot"))
	for path, body := range map[string]any{
		registryKeyPath + "/snapshot": nil, registryKeyPath + "/rotate": regBody,
		initiativeKeyPath(ini.ID) + "/snapshot": nil, initiativeKeyPath(ini.ID) + "/rotate": iniBody,
	} {
		if r := ds.C.Post(path, body); r.Status != http.StatusConflict || r.Err().Error.Code != "key_not_held" {
			t.Errorf("%s: %d %s, want 409 key_not_held", path, r.Status, r.Body)
		}
	}
	if n := len(auditRowsFor(f.E.auditRows(), "registry_key", "snapshot")); n != snapshots {
		t.Errorf("registry_key/snapshot rows = %d, want %d", n, snapshots)
	}
	f.wantFiles()
	if l := ds.C.keyList(); len(l.Initiatives) != 1 || l.Initiatives[0].Held {
		t.Errorf("keys = %+v, want held false", l)
	}
	if l := f.C.keyList(); len(l.Initiatives) != 1 || !l.Initiatives[0].Held || l.Initiatives[0].Name != ini.Name {
		t.Errorf("keys = %+v, want held true", l)
	}
}

func TestUS11_PrincipalsOnlyWithStepUp(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	ini, k := f.createInitiative()
	tc := f.holder("Adalgisa", "Bianchini", "teacher")
	f.grantAll(ini, k, tc)
	paths := []string{
		registryKeyPath + "/snapshot", registryKeyPath + "/rotate",
		initiativeKeyPath(ini.ID) + "/snapshot", initiativeKeyPath(ini.ID) + "/rotate",
	}
	wantError(t, tc.C.Get(keysPath), http.StatusForbidden, "forbidden")
	for _, p := range paths {
		wantError(t, tc.C.Post(p, map[string]any{}), http.StatusForbidden, "forbidden")
	}
	f.E.Advance(16 * time.Minute)
	f.C.keyList() // reading the list needs no step-up
	for _, p := range paths {
		wantError(t, f.C.Post(p, map[string]any{}), http.StatusUnauthorized, "step_up_required")
	}
	f.C.stepUpLogin(f.P)
	wantError(t, f.C.Post(initiativeKeyPath(newUUID(t))+"/snapshot", nil), http.StatusNotFound, "not_found")
	f.rotateRegistry()
}

// Without a verified backup the rotation does not start.
func TestUS11_NoRotationWithoutABackup(t *testing.T) {
	t.Parallel()
	check := func(t *testing.T, f *KeyFixture, status int, code string) {
		t.Helper()
		ini, k := f.createInitiative()
		f.addStudent("Rossini", "A1")
		tc := f.newTeacher("Adalgisa", "Bianchini")
		reg := f.rotateRegistryBody(f.C.registrySnapshot(), randBytes(t, 32))
		one := f.rotateInitiativeBody(f.C.initiativeSnapshot(ini.ID), k.Key, randBytes(t, 32))
		dump := f.E.stateDump()
		if status == http.StatusServiceUnavailable {
			f.blockBackups(1)
		}
		wantError(t, f.C.Post(registryKeyPath+"/rotate", reg), status, code)
		wantError(t, f.C.Post(initiativeKeyPath(ini.ID)+"/rotate", one), status, code)
		f.E.wantUnchanged(code, dump)
		tc.C.session() // nobody is logged out for nothing
		rows := f.E.auditRows()
		if countAudit(rows, "registry_key", "rotated")+countAudit(rows, "initiative_key", "rotated") != 0 {
			t.Error("a refused rotation was recorded as done")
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

// If only the second backup fails the rotation stands and says so.
func TestUS11_SecondBackupFails(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	st := f.addStudent("Rossini", "A1")
	f.blockBackups(2)
	if out := f.rotateRegistry(); out.Backup != nil || out.Records != 1 {
		t.Errorf("result = %+v, want records 1 and backup null", out)
	}
	wantRegistryKey(t, f.C, f.UserPriv, f.Registry)
	names := backupNames(t, f.Dir)
	if len(names) != 1 {
		t.Fatalf("backups = %v, want the first one", names)
	}
	_, p := readBackup(t, filepath.Join(f.Dir, names[0]))
	if !p.signatureOK(t) || !bytes.Contains(p.DB, unb64(t, st.EncryptedProfile)) {
		t.Error("the first backup is not a usable copy with the old key")
	}
	if s := f.C.backupStatus(); s.LastError == nil || s.LastError.Code != "backup_failed" {
		t.Errorf("last_error = %+v, want backup_failed", s.LastError)
	}
}

// Bodies well over the usual limits are accepted (up to 64 MiB).
func TestUS11_LargeBodies(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	f.addStudent("Rossini", "A1")
	body := mustJSON(t, f.rotateRegistryBody(f.C.registrySnapshot(), randBytes(t, 32)))
	padded := append([]byte("{"), bytes.Repeat([]byte(" "), 20<<20)...)
	decodeRotation(t, f.C.Do(http.MethodPost, registryKeyPath+"/rotate", append(padded, body[1:]...)))
}
