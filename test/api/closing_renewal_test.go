package apitest

// US-35: closing a year with initiatives that go on in the next one
// (fetta-5 §3), from the overview to the state left behind.

import (
	"bytes"
	"fmt"
	"net/http"
	"path/filepath"
	"testing"
	"time"
)

// closingScene is a school in July 2027 with 2026/2027 to close and 2027/2028
// already open.
type closingScene struct {
	*KeyFixture
	Second   *RealYear
	Students []*RealStudent
	// Beyond the end: extended, replaced, closed.
	Extend, Replace, Stop *IniData
	// Not beyond the end.
	Expired, Plain *IniData
}

func (s *closingScene) all() []*IniData {
	return []*IniData{s.Extend, s.Replace, s.Stop, s.Expired, s.Plain}
}

const (
	reasonExtend  = "Il progetto finisce con gli esami di ottobre"
	reasonReplace = "La piattaforma prosegue nel nuovo anno"
	reasonStop    = "Il fornitore ha cessato il servizio"
)

func (s *closingScene) decisions() []*decision {
	return []*decision{
		decide(s.Extend, "extend", reasonExtend), decide(s.Stop, "close", reasonStop), decide(s.Replace, "replace", reasonReplace),
	}
}

// newClosingScene prepares the first year in December; before runs then,
// before the second year is opened.
func newClosingScene(t *testing.T, before func(s *closingScene)) *closingScene {
	t.Helper()
	s := &closingScene{KeyFixture: newKeyFixture(t)}
	s.Students = s.addStudents("Rossini", "Verdini", "Gialli")
	s.Extend = s.inYear(s.First, "Tutor di matematica", "2027-10-31", s.Students,
		withField("id_suffix", "_mat"))
	s.Replace = s.inYear(s.First, "Laboratorio di lingue", "2028-10-31", s.Students[:2],
		withField("id_format", "hex"), withField("id_prefix", "LL-"), withField("id_suffix", "@lingue.example.org"))
	s.Stop = s.inYear(s.First, "Giornalino", "2027-09-30", s.Students[:1])
	s.Expired = s.inYear(s.First, "Progetto breve", "2027-03-31", s.Students[:1])
	s.Plain = s.inYear(s.First, "Biblioteca", "2027-08-31", s.Students[:1], withoutPassword())
	s.revoke(s.Extend.Secrets[2].ID, "Prova")
	if before != nil {
		before(s)
	}
	s.Second = s.openSecond()
	return s
}

func grantText(g Grant) string {
	reviewed := "never"
	if g.LastReviewedOn != nil {
		reviewed = *g.LastReviewedOn
	}
	return fmt.Sprintf("%s %s %s→%s by %s reviewed %s", g.UserID, g.LastName, g.StartsOn, g.EndsOn, g.AuthorizedBy, reviewed)
}

func TestUS35_ClosingWithRenewalsEndToEnd(t *testing.T) {
	t.Parallel()
	var teacher, skipped, ended, locked *Teacher
	s := newClosingScene(t, func(s *closingScene) {
		teacher = s.holder("Adalgisa", "Bianchini", "teacher")
		skipped = s.holder("Bruno", "Abatelli", "teacher")
		ended = s.holder("Carla", "Contini", "teacher")
		locked = s.holder("Dario", "Doratelli", "teacher")
		gone := s.holder("Elena", "Elmini", "teacher")
		s.grantAll(s.Extend.Initiative, s.Extend.K, teacher)
		s.review(s.Extend.ID)
		s.grantAll(s.Extend.Initiative, s.Extend.K, skipped)
		s.grantAll(s.Extend.Initiative, s.Extend.K, locked)
		s.grant(s.Extend.Initiative, s.Extend.K, ended, s.today(), "2027-01-31")
		s.grantAll(s.Extend.Initiative, s.Extend.K, gone)
		wantStatus(t, s.C.Post(revokeGrantPath(s.Extend.ID, gone.ID), reasonBody("Prova")), http.StatusNoContent)
		for _, i := range []*IniData{s.Extend, s.Replace} {
			s.printOK(i.ID, []string{i.Secrets[0].ID}, "")
		}
	})
	f, second := s.KeyFixture, s.Second
	for _, u := range []*Teacher{teacher, ended, locked} {
		f.handOverYear(u, second)
	}
	teacher.C.login(teacher.P, "/")
	f.E.lockByLogin(locked.P)
	const first = "2026-12-20"

	// The overview.
	info := f.C.closing(f.Year.ID)
	if info.SchoolYear.ID != f.Year.ID || info.SchoolYear.Status != "open" || !info.Early || info.Credentials != 8 || !info.RegistryRecoveryLeft {
		t.Errorf("closing = %+v, want early, 8 credentials, another sheet left", info)
	}
	if n := len(info.TargetYears); n != 1 {
		t.Fatalf("target years = %d, want 1", n)
	}
	if y := info.TargetYears[0]; y.ID != second.Year.ID || y.Label != "2027/2028" || y.EndsOn != "2028-08-31" || !y.KeyHeld ||
		y.RecoveryPublicKey != b64(second.Keys.RecoveryPublicKey) {
		t.Errorf("target year = %+v", y)
	}
	want := map[string]string{
		s.Extend.ID: "Tutor di matematica active 2027-10-31 3 true", s.Replace.ID: "Laboratorio di lingue active 2028-10-31 2 true",
		s.Stop.ID: "Giornalino active 2027-09-30 1 true", s.Expired.ID: "Progetto breve expired 2027-03-31 1 false",
		s.Plain.ID: "Biblioteca active 2027-08-31 1 false",
	}
	if len(info.Initiatives) != len(want) {
		t.Errorf("initiatives = %d, want %d", len(info.Initiatives), len(want))
	}
	for _, i := range info.Initiatives {
		if got := fmt.Sprintf("%s %s %s %d %v", i.Name, i.Status, i.ExpiresOn, i.Credentials, i.BeyondEnd); got != want[i.ID] {
			t.Errorf("initiative = %s, want %s", got, want[i.ID])
		}
	}

	// The snapshot, audited for each initiative before the answer.
	snap := f.C.closingSnapshot(f.Year.ID, second.Year.ID, s.Extend.ID, s.Replace.ID)
	one := snap.of(t, s.Extend.ID)
	if one.KeyID != b64(s.Extend.K.KeyID) || len(one.Credentials) != 2 || len(snap.of(t, s.Replace.ID).Credentials) != 2 {
		t.Errorf("snapshot = %+v, want the live credentials only", snap)
	}
	for _, c := range one.Credentials {
		sec := s.Extend.secret(t, c.ID)
		if c.StudentID != sec.StudentID || c.AiIDEnc != b64(sec.AiIDEnc) || !strIs(c.InitialPasswordEnc, b64(sec.PwdEnc)) {
			t.Errorf("snapshot credential = %+v", c)
		}
	}
	holders := map[string]keyHolder{}
	for _, h := range one.Holders {
		holders[h.UserID] = h
	}
	if h := holders[teacher.ID]; len(holders) != 3 || holders[f.UserID].Role != "principal" || holders[locked.ID].UserID == "" ||
		h.FirstName != "Adalgisa" || h.LastName != "Bianchini" || h.Role != "teacher" || h.PublicKey != b64(teacher.P.PublicKey) ||
		!strIs(h.KeyAttestation, b64(attestPublicKey(t, f.Registry, teacher.ID, teacher.P.PublicKey))) {
		t.Errorf("holders = %+v, want the principal and the two teachers with both keys", one.Holders)
	}
	if h := one.SkippedHolders; len(h) != 1 || h[0].UserID != skipped.ID || h[0].LastName != "Abatelli" || h[0].FirstName != "Bruno" {
		t.Errorf("skipped holders = %+v, want only Abatelli", h)
	}
	rows := auditRowsFor(f.E.auditRows(), "initiative_key", "snapshot")
	if len(rows) != 2 {
		t.Fatalf("initiative_key/snapshot rows = %d, want 2", len(rows))
	}
	for i := range rows {
		wantActor(t, &rows[i], f.UserID, "principal")
	}

	oldGrants := f.listGrants(s.Extend.ID)
	keys := dirSnapshot(t, f.E.keystoreDir())
	if !containsAny(f.E.keystoreBytes(), f.YearKeys.EpochKey) {
		t.Fatal("the epoch key is not readable in the keystore: the test proves nothing")
	}
	if n := asInt(f.E.query("SELECT COUNT(*) FROM rotation_notice WHERE initiative_id = ?", s.Extend.ID)[0][0]); n != 1 {
		t.Fatalf("rotation notices before = %d, want 1: the test proves nothing", n)
	}

	// The closing.
	ds := s.decisions()
	before := f.E.lastSeq()
	out := f.closeYear(f.First, second, ds...)
	y := out.SchoolYear
	if y.ID != f.Year.ID || y.Status != "shredded" || y.ClosedAt == nil || y.ShreddedAt == nil || y.SheetDestroyedAt != nil {
		t.Errorf("year = %+v, want shredded", y)
	} else if absDur(y.ClosedAt.Sub(f.E.Now())) > time.Second || absDur(y.ShreddedAt.Sub(f.E.Now())) > time.Second {
		t.Errorf("closed at %s, shredded at %s, want now", y.ClosedAt, y.ShreddedAt)
	}
	if got := f.C.fullYear(f.Year.ID); got.Status != "shredded" || got.ClosedAt == nil || got.ShreddedAt == nil {
		t.Errorf("listed year = %+v", got)
	}
	newIDs := map[string]string{}
	for _, r := range out.Renewed {
		newIDs[r.FromID] = r.ID
		if name := map[string]string{s.Extend.ID: s.Extend.Name, s.Replace.ID: s.Replace.Name}[r.FromID]; r.Name != name {
			t.Errorf("renewed = %+v, want name %q", r, name)
		}
	}
	extended, replaced := newIDs[s.Extend.ID], newIDs[s.Replace.ID]
	if len(out.Renewed) != 2 || extended == "" || replaced == "" {
		t.Fatalf("renewed = %+v, want two", out.Renewed)
	}

	// The renewed initiatives.
	if n := len(f.listInitiatives(second.Year.ID)); n != 2 {
		t.Errorf("initiatives of the new year = %d, want 2", n)
	}
	for _, c := range []struct {
		d         *decision
		id        string
		activated string
		reason    *string
	}{
		{ds[0], extended, first, nil}, // within the new year
		{ds[2], replaced, july, &ds[2].Reason},
	} {
		old, got := c.d.From, f.getInitiative(c.id)
		if got.Name != old.Name || got.AISystem != old.AISystem || got.AIPartner != old.AIPartner || got.Purpose != old.Purpose ||
			got.Cohorts != old.Cohorts || got.Description != old.Description || got.IDFormat != old.IDFormat ||
			got.IDPrefix != old.IDPrefix || got.IDSuffix != old.IDSuffix || got.RequiresInitialPassword != old.RequiresInitialPassword {
			t.Errorf("renewed initiative = %+v, want the texts of %+v", got, old.Initiative)
		}
		if want := map[string]string{s.Extend.ID: "_mat", s.Replace.ID: "@lingue.example.org"}[old.ID]; got.IDSuffix != want {
			t.Errorf("%s: renewed id_suffix = %q, want %q", old.Name, got.IDSuffix, want)
		}
		if got.SchoolYearID != second.Year.ID || got.Status != "active" || got.ExpiresOn != old.ExpiresOn ||
			got.ActivatedOn != c.activated || got.KeyID != b64(keyIDOf(c.d.Key)) {
			t.Errorf("renewed initiative = %+v, want activated on %s until %s", got, c.activated, old.ExpiresOn)
		}
		if (got.ExpiryOverrideReason == nil) != (c.reason == nil) || c.reason != nil && !strIs(got.ExpiryOverrideReason, *c.reason) {
			t.Errorf("%s: expiry_override_reason = %v, want %v", old.Name, got.ExpiryOverrideReason, c.reason)
		}
		if f.E.renewedID(old.ID) != c.id {
			t.Errorf("%s: renewed_from is wrong", old.Name)
		}
		wantCounts(t, got, 2, 0, 0, 0)
		f.wantRenewedCredentials(c.d, c.id)
		// The recovery copy carries the epoch layer of the new year.
		blob, _ := asBytes(f.E.query("SELECT wrapped_key_recovery FROM initiative WHERE id = ?", c.id)[0][0])
		if !bytes.Equal(unwrapKey(t, openEpochLayer(t, second.Keys.EpochKey, second.Year.ID, blob), second.Priv), c.d.Key) {
			t.Errorf("%s: the recovery copy does not open to the new key", old.Name)
		}
	}
	printed := 0
	for _, c := range f.listCredentials(extended) {
		if c.Printed {
			printed++
			if c.StudentID != s.Students[0].ID {
				t.Error("printed_at moved to another student")
			}
		}
	}
	if printed != 1 {
		t.Errorf("printed credentials of the extended initiative = %d, want 1", printed)
	}
	for _, c := range f.listCredentials(replaced) {
		if c.Printed {
			t.Error("a new credential is already printed")
		}
	}

	// The grants: same periods, without those who end up without the key.
	got := map[string]string{}
	for _, g := range f.listGrants(extended) {
		got[g.UserID] = grantText(g)
	}
	kept := map[string]bool{f.UserID: true, teacher.ID: true, locked.ID: true}
	if len(got) > len(kept) || got[skipped.ID]+got[ended.ID] != "" {
		t.Errorf("grants = %v, want only the holders of the snapshot", got)
	}
	for _, g := range oldGrants {
		if kept[g.UserID] && got[g.UserID] != grantText(g) {
			t.Errorf("grant = %q, want %q", got[g.UserID], grantText(g))
		}
	}

	// What remains and what does not of the closed year.
	count := func(q string, args ...any) int64 { return asInt(f.E.query(q, args...)[0][0]) }
	for q, want := range map[string]int64{
		"SELECT COUNT(*) FROM initiative WHERE school_year_id = ? AND status = 'closed' AND length(wrapped_key_recovery) = 0":                                             5,
		"SELECT COUNT(*) FROM initiative WHERE school_year_id = ?":                                                                                                        5,
		"SELECT COUNT(*) FROM credential c JOIN initiative i ON i.id = c.initiative_id WHERE i.school_year_id = ?":                                                        0,
		"SELECT COUNT(*) FROM user_year_key WHERE school_year_id = ?":                                                                                                     0,
		"SELECT COUNT(*) FROM initiative_grant g JOIN initiative i ON i.id = g.initiative_id WHERE i.school_year_id = ? AND length(g.wrapped_key) > 0":                    0,
		"SELECT COUNT(*) FROM school_year WHERE id = ? AND length(wrapped_year_key_recovery) = 0 AND length(wrapped_registry_key_recovery) = 0 AND closed_at IS NOT NULL": 1,
	} {
		if n := count(q, f.Year.ID); n != want {
			t.Errorf("%s = %d, want %d", q, n, want)
		}
	}
	if n := count("SELECT COUNT(*) FROM initiative_grant WHERE initiative_id = ?", s.Extend.ID); n != int64(len(oldGrants)) {
		t.Errorf("grants kept in the closed initiative = %d, want %d", n, len(oldGrants))
	}
	if n := count("SELECT COUNT(*) FROM rotation_notice WHERE initiative_id = ?", s.Extend.ID); n != 0 {
		t.Errorf("rotation notices = %d, want 0", n)
	}
	if g := f.getInitiative(s.Plain.ID); g.Status != "closed" || g.Purpose != s.Plain.Purpose {
		t.Errorf("closed initiative = %+v", g)
	}
	if n := len(f.C.listStudents(f.Year.ID, nil)); n != 3 {
		t.Errorf("students = %d, want 3: the closing does not delete them", n)
	}
	wantError(t, f.C.Post(exportPath(s.Extend.ID), map[string]any{"reason": "audit"}), http.StatusConflict, "initiative_not_active")
	wantError(t, f.C.Post(initiativeKeyPath(s.Extend.ID)+"/snapshot", nil), http.StatusConflict, "initiative_not_active")
	wantError(t, f.C.Get(closingPath(f.Year.ID)), http.StatusConflict, "year_not_open")
	wantError(t, f.C.Post(closingSnapshotPath(f.Year.ID), snapshotBody(second.Year.ID, s.Extend.ID)), http.StatusConflict, "year_not_open")
	wantError(t, f.C.Post(closePath(f.Year.ID), map[string]any{"label": f.Year.Label, "decisions": []any{}}), http.StatusConflict, "year_not_open")

	// No key of the year opens any more, here or in the backup just made.
	wantNoTrace(t, "database", f.E.dbFileBytes(), f.First, s.all()...)
	after := dirSnapshot(t, f.E.keystoreDir())
	lost := 0
	for name, b := range keys {
		if now, ok := after[name]; !ok {
			lost++
		} else if !bytes.Equal(now, b) {
			t.Errorf("keystore file %s changed", name)
		}
	}
	if lost != 1 || len(after) != len(keys)-1 || containsAny(f.E.keystoreBytes(), f.YearKeys.EpochKey) {
		t.Errorf("keystore files = %v, before %v; want the epoch key removed and nothing else", snapshotNames(after), snapshotNames(keys))
	}
	if out.Backup == nil {
		t.Fatal("no backup after the closing")
	}
	f.wantFiles(out.Backup.FileName)
	data, p := readBackup(t, filepath.Join(f.Dir, out.Backup.FileName))
	if !p.signatureOK(t) || len(p.Header.SchoolYears) != 1 || p.Header.SchoolYears[0].ID != second.Year.ID || out.Backup.Size != int64(len(data)) {
		t.Errorf("backup header = %s, want only the open year", p.RawHeader)
	}
	wantNoTrace(t, "backup", data, f.First, s.all()...)
	if n := asInt(p.query(t, "SELECT COUNT(*) FROM credential")[0][0]); n != 4 {
		t.Errorf("credentials in the backup = %d, want the 4 renewed", n)
	}

	// Sessions and keys of everyone.
	wantSessionClosed(t, "the teacher", teacher.C)
	wantYearKeys(t, f.C, f.UserPriv, second)
	wantRegistryKey(t, f.C, f.UserPriv, f.Registry)
	wantInitiativeKeys(t, f.C, f.UserPriv, map[string][]byte{extended: ds[0].Key, replaced: ds[2].Key})
	teacher.C.login(teacher.P, "/")
	wantYearKeys(t, teacher.C, teacher.Priv, second)
	wantInitiativeKeys(t, teacher.C, teacher.Priv, map[string][]byte{extended: ds[0].Key})
	for _, sec := range ds[0].New {
		if r := teacher.C.lookupOK(pseudonymBody("audit", lookupEntry(extended, sec.Index))); r.Student.ID != sec.StudentID {
			t.Errorf("lookup = student %s, want %s", r.Student.ID, sec.StudentID)
		}
	}
	wantError(t, teacher.C.lookup(pseudonymBody("audit", lookupEntry(extended, s.Extend.Secrets[0].Index))), http.StatusNotFound, "not_found")

	// The audit log.
	renewed := auditRowsFor(f.E.auditRows(), "initiative", "renewed")
	if len(renewed) != 2 {
		t.Fatalf("initiative/renewed rows = %d, want 2", len(renewed))
	}
	closed := f.oneAudit("school_year", "closed")
	for _, r := range append(renewed, *closed) {
		wantActor(t, &r, f.UserID, "principal")
	}
	if !strIs(closed.SchoolYearID, f.Year.ID) || renewed[0].Seq > closed.Seq || renewed[1].Seq > closed.Seq {
		t.Errorf("school_year/closed = seq %d of year %v, want it last and of the closed year", closed.Seq, closed.SchoolYearID)
	}
	f.afterData(closed) // sealed with the key that no longer exists
	row := f.E.query("SELECT kind, school_year_id, actor_id, audit_seq, audit_hash FROM deletion_report WHERE id = ?", out.ReportID)
	if len(row) != 1 {
		t.Fatalf("deletion reports with id %s = %d, want 1", out.ReportID, len(row))
	}
	hash, _ := asBytes(row[0][4])
	if asText(row[0][0]) != "year_closing" || asText(row[0][1]) != f.Year.ID || asText(row[0][2]) != f.UserID || asInt(row[0][3]) != closed.Seq ||
		!bytes.Equal(hash, closed.Hash) && string(hash) != fmt.Sprintf("%x", closed.Hash) {
		t.Errorf("report row = %v, want seq %d and hash %x", row[0], closed.Seq, closed.Hash)
	}
	f.E.wantNoPlainAudit(before, "")
	f.wantAuditOK()

	// The app starts again without the destroyed key.
	f.E.Restart()
	f.C.login(f.P, "/")
	wantYearKeys(t, f.C, f.UserPriv, second)
	wantNoTrace(t, "database after a restart", f.E.dbFileBytes(), f.First, s.all()...)
	body, _ := openYearBody(t, f.Year.Label, false)
	wantError(t, f.C.Post(yearsPath, body), http.StatusConflict, "year_exists")
	f.wantAuditOK()

	// Only the new sheet recovers the access.
	wantError(t, f.E.newClient().Post(recoveriesPath, publicKeysBody(f.YearKeys.RecoveryPublicKey)), http.StatusNotFound, "unknown_recovery_key")
	c, rec := f.recover("reset", f.UserID, defaultUsername, second)
	wantRegistryKey(t, c, rec.Priv, f.Registry)
	wantInitiativeKeys(t, c, rec.Priv, map[string][]byte{extended: ds[0].Key, replaced: ds[2].Key})
}

// After the end of the year: a suspended initiative keeps its status and one
// that expired in the meantime needs no decision.
func TestUS35_ClosingAfterTheEndOfTheYear(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	students := f.addStudents("Rossini", "Verdini")
	expired := f.inYear(f.First, "Tutor di matematica", "2027-10-31", students)
	suspended := f.inYear(f.First, "Laboratorio di lingue", "2027-12-31", students, withoutPassword())
	f.suspend(suspended.ID)
	second := f.openSecond()
	f.relogin(time.Date(2027, 11, 5, 9, 0, 0, 0, time.UTC))
	f.getInitiative(expired.ID) // the expiry check runs on these routes

	info := f.C.closing(f.Year.ID)
	if info.Early {
		t.Error("early after the end of the year")
	}
	for _, i := range info.Initiatives {
		if i.BeyondEnd != (i.ID == suspended.ID) {
			t.Errorf("initiative %+v: wrong beyond_end", i)
		}
	}
	extend := decide(suspended, "extend", reasonExtend)
	wantFieldError(t, f.C.Post(closePath(f.Year.ID), f.closeBody(f.First, second, extend, decide(expired, "close", reasonStop))), "decisions")
	wantError(t, f.C.Post(closingSnapshotPath(f.Year.ID), snapshotBody(second.Year.ID, expired.ID)), http.StatusBadRequest, "invalid_request")

	out := f.closeYear(f.First, second, extend)
	if len(out.Renewed) != 1 || out.SchoolYear.Status != "shredded" {
		t.Fatalf("result = %+v", out)
	}
	id := out.Renewed[0].ID
	got := f.getInitiative(id)
	if got.Status != "suspended" || got.ExpiresOn != "2027-12-31" || got.ActivatedOn != "2026-12-20" {
		t.Errorf("renewed initiative = %+v, want still suspended", got)
	}
	wantCounts(t, got, 0, 2, 0, 0)
	f.resume(id)
	f.wantRenewedCredentials(extend, id)
	wantNoTrace(t, "database", f.E.dbFileBytes(), f.First, expired, suspended)
}

// The first moment of the day after ends_on in Rome is no longer early.
func TestUS35_EarlyFollowsTheRomeDate(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	f.relogin(time.Date(2027, 8, 31, 21, 30, 0, 0, time.UTC))
	if !f.C.closing(f.Year.ID).Early {
		t.Error("not early on the last day")
	}
	f.relogin(time.Date(2027, 8, 31, 22, 30, 0, 0, time.UTC))
	if f.C.closing(f.Year.ID).Early {
		t.Error("early on 1 September in Rome")
	}
}

// replace on an initiative without passwords must not invent any.
func TestUS35_ReplaceWithoutPasswords(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	ini := f.inYear(f.First, "Tutor di matematica", "2027-10-31", f.addStudents("Rossini"), withoutPassword())
	f.suspend(ini.ID)
	second := f.openSecond()
	d := decide(ini, "replace", reasonReplace)
	body := f.closeBody(f.First, second, d)
	bad := deepCopy(t, body)
	renewalOf(bad, 0)["credentials"].([]any)[0].(map[string]any)["initial_password_enc"] = b64(sealEnv(t, d.Key, []byte("Abc23456Defg")))
	wantError(t, f.C.Post(closePath(f.Year.ID), bad), http.StatusBadRequest, "invalid_request")

	out := decodeClosed(t, f.C.Post(closePath(f.Year.ID), body))
	got := f.getInitiative(out.Renewed[0].ID)
	if got.Status != "suspended" || got.ActivatedOn != july {
		t.Errorf("renewed initiative = %+v, want suspended, activated on %s", got, july)
	}
	f.resume(got.ID)
	f.wantRenewedCredentials(d, got.ID)
}
