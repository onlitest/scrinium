package apitest

// US-35: who can close a year, the checks before it, what a refusal leaves
// and what happens when something is missing (fetta-5 §3).

import (
	"bytes"
	"net/http"
	"testing"
	"time"
)

func decisionOf(body map[string]any, i int) map[string]any {
	return body["decisions"].([]any)[i].(map[string]any)
}

func renewalOf(body map[string]any, i int) map[string]any {
	return decisionOf(body, i)["renewal"].(map[string]any)
}

// smallScene has one initiative to extend, one to replace and one within the
// year; the teacher holds the key of the first.
type smallScene struct {
	*KeyFixture
	Second                  *RealYear
	Students                []*RealStudent
	Extend, Replace, Within *IniData
	Teacher                 *Teacher
}

func newSmallScene(t *testing.T) *smallScene {
	t.Helper()
	s := &smallScene{KeyFixture: newKeyFixture(t)}
	s.Students = s.addStudents("Rossini", "Verdini")
	s.Extend = s.inYear(s.First, "Tutor di matematica", "2027-10-31", s.Students)
	s.Replace = s.inYear(s.First, "Laboratorio di lingue", "2027-11-30", s.Students)
	s.Within = s.inYear(s.First, "Biblioteca", "2027-08-31", s.Students[:1])
	s.Teacher = s.holder("Adalgisa", "Bianchini", "teacher")
	s.grantAll(s.Extend.Initiative, s.Extend.K, s.Teacher)
	s.Second = s.openSecond()
	s.handOverYear(s.Teacher, s.Second)
	s.Teacher.C.login(s.Teacher.P, "/")
	return s
}

func (s *smallScene) body() map[string]any {
	s.t.Helper()
	return deepCopy(s.t, s.closeBody(s.First, s.Second, decide(s.Extend, "extend", reasonExtend), decide(s.Replace, "replace", reasonReplace)))
}

// wantIntact checks that a refused closing left everything in place.
func (s *smallScene) wantIntact(when, dump string, keys map[string][]byte) {
	s.t.Helper()
	s.E.wantUnchanged(when, dump)
	wantSameDir(s.t, s.E.keystoreDir(), keys)
	s.wantFiles()
	s.Teacher.C.session()
	if n := countAudit(s.E.auditRows(), "school_year", "closed") + countAudit(s.E.auditRows(), "initiative", "renewed"); n != 0 {
		s.t.Errorf("%s: %d audit rows of a closing", when, n)
	}
}

func TestUS35_CloseValidation(t *testing.T) {
	t.Parallel()
	s := newSmallScene(t)
	f := s.KeyFixture
	path := closePath(f.Year.ID)
	good := s.body()
	dump, keys := f.E.stateDump(), dirSnapshot(t, f.E.keystoreDir())
	extra := func(id string) map[string]any {
		return map[string]any{"initiative_id": id, "action": "close", "reason": "Prova"}
	}
	both := func(b map[string]any, action string) {
		for i := range 2 {
			d := decisionOf(b, i)
			d["action"] = action
			delete(d, "renewal")
		}
	}
	for _, c := range []struct {
		name, field string // field "" when the specification names none
		do          func(b map[string]any)
	}{
		{"wrong label", "label", func(b map[string]any) { b["label"] = "2027/2028" }},
		{"no label", "label", func(b map[string]any) { delete(b, "label") }},
		{"the label is checked first", "label", func(b map[string]any) {
			b["label"], b["decisions"], b["revision"] = "2026-2027", []any{}, "x"
		}},
		{"no decisions", "decisions", func(b map[string]any) { b["decisions"] = []any{} }},
		{"one missing", "decisions", func(b map[string]any) { b["decisions"] = b["decisions"].([]any)[1:] }},
		{"one repeated", "decisions", func(b map[string]any) { l := b["decisions"].([]any); b["decisions"] = append(l, l[0]) }},
		{"one within the year", "decisions", func(b map[string]any) { b["decisions"] = append(b["decisions"].([]any), extra(s.Within.ID)) }},
		{"one unknown", "decisions", func(b map[string]any) { b["decisions"] = append(b["decisions"].([]any), extra(newUUID(t))) }},
		{"empty reason", "decisions[0].reason", func(b map[string]any) { decisionOf(b, 0)["reason"] = "" }},
		{"blank reason", "decisions[1].reason", func(b map[string]any) { decisionOf(b, 1)["reason"] = " \n\t " }},
		{"no reason", "decisions[1].reason", func(b map[string]any) { delete(decisionOf(b, 1), "reason") }},
		{"long reason", "decisions[0].reason", func(b map[string]any) { decisionOf(b, 0)["reason"] = repeatStr("è", 501) }},
		{"unknown action", "", func(b map[string]any) { decisionOf(b, 0)["action"] = "keep" }},
		{"extend without renewal", "", func(b map[string]any) { delete(decisionOf(b, 0), "renewal") }},
		{"replace without renewal", "", func(b map[string]any) { delete(decisionOf(b, 1), "renewal") }},
		{"close with renewal", "", func(b map[string]any) { decisionOf(b, 0)["action"] = "close" }},
		{"no target year", "", func(b map[string]any) { delete(b, "target_year_id") }},
		{"no revision", "", func(b map[string]any) { delete(b, "revision") }},
		{"useless target year", "", func(b map[string]any) { both(b, "close"); delete(b, "revision") }},
		{"useless revision", "", func(b map[string]any) { both(b, "close"); delete(b, "target_year_id") }},
		{"old key", "", func(b map[string]any) { renewalOf(b, 0)["key_id"] = b64(s.Extend.K.KeyID) }},
		{"other key_id", "", func(b map[string]any) { renewalOf(b, 0)["key_id"] = b64(randBytes(t, 16)) }},
		{"short key_id", "", func(b map[string]any) { renewalOf(b, 0)["key_id"] = b64(randBytes(t, 15)) }},
		{"bad recovery copy", "", func(b map[string]any) { renewalOf(b, 0)["wrapped_key_recovery"] = b64(randBytes(t, 60)) }},
		{"bad holder copy", "", func(b map[string]any) { itemOf(b, 0, "holders")["wrapped_key"] = b64(randBytes(t, 60)) }},
		{"pseudonym with the old key", "", func(b map[string]any) {
			itemOf(b, 0, "credentials")["ai_id_enc"] = b64(s.Extend.Secrets[0].AiIDEnc)
		}},
		{"password with the old key", "", func(b map[string]any) {
			itemOf(b, 0, "credentials")["initial_password_enc"] = b64(s.Extend.Secrets[0].PwdEnc)
		}},
		{"short index", "", func(b map[string]any) { itemOf(b, 0, "credentials")["ai_id_index"] = b64(randBytes(t, 31)) }},
		{"extend loses a password", "", func(b map[string]any) { itemOf(b, 0, "credentials")["initial_password_enc"] = nil }},
		{"replace without a password", "", func(b map[string]any) { itemOf(b, 1, "credentials")["initial_password_enc"] = nil }},
	} {
		b := deepCopy(t, good)
		c.do(b)
		r := f.C.Post(path, b)
		if e := r.Err().Error; r.Status != http.StatusBadRequest || e.Code != "invalid_request" {
			t.Errorf("%s: %d %s, want 400 invalid_request", c.name, r.Status, r.Body)
		} else if _, ok := e.Fields[c.field]; c.field != "" && !ok {
			t.Errorf("%s: fields = %v, want %q", c.name, e.Fields, c.field)
		}
	}
	// The lists must be those of the snapshot.
	for i := range 2 {
		for list, id := range map[string]string{"credentials": "source_id", "holders": "user_id"} {
			for name, alter := range map[string]func(l []any, unknown any) []any{
				"missing":  func(l []any, _ any) []any { return l[1:] },
				"repeated": func(l []any, _ any) []any { return append(l, l[0]) },
				"one more": func(l []any, u any) []any { return append(l, u) },
				"replaced": func(l []any, u any) []any { return append([]any{u}, l[1:]...) },
			} {
				b := deepCopy(t, good)
				unknown := itemOf(deepCopy(t, good), i, list)
				unknown[id] = newUUID(t)
				ren := renewalOf(b, i)
				ren[list] = alter(ren[list].([]any), unknown)
				if r := f.C.Post(path, b); r.Status != http.StatusBadRequest || r.Err().Error.Code != "invalid_request" {
					t.Errorf("decision %d, %s %s: %d %s, want 400 invalid_request", i, list, name, r.Status, r.Body)
				}
			}
		}
	}
	b := deepCopy(t, good)
	b["revision"] = "altra"
	wantError(t, f.C.Post(path, b), http.StatusConflict, "stale_snapshot")
	wantError(t, f.C.Post(closePath(newUUID(t)), good), http.StatusNotFound, "not_found")
	s.wantIntact("refused closings", dump, keys)

	// The longest reason, with accents and spaces around, in a large body.
	decisionOf(good, 0)["reason"] = "  " + repeatStr("è", 500) + "\n"
	raw := mustJSON(t, good)
	padded := append([]byte("{"), bytes.Repeat([]byte(" "), 20<<20)...)
	decodeClosed(t, f.C.Do(http.MethodPost, path, append(padded, raw[1:]...)))
}

func itemOf(body map[string]any, i int, list string) map[string]any {
	return renewalOf(body, i)[list].([]any)[0].(map[string]any)
}

func TestUS35_SnapshotValidation(t *testing.T) {
	t.Parallel()
	s := newSmallScene(t)
	path := closingSnapshotPath(s.Year.ID)
	many := []string{}
	for range 101 {
		many = append(many, newUUID(t))
	}
	for name, ids := range map[string][]string{
		"none": {}, "101": many, "within the year": {s.Extend.ID, s.Within.ID}, "unknown": {newUUID(t)},
	} {
		if r := s.C.Post(path, snapshotBody(s.Second.Year.ID, ids...)); r.Status != http.StatusBadRequest || r.Err().Error.Code != "invalid_request" {
			t.Errorf("%s: %d %s, want 400 invalid_request", name, r.Status, r.Body)
		}
	}
	// The specification does not give the code of a wrong target year.
	for name, id := range map[string]string{"unknown": newUUID(t), "the year to close": s.Year.ID} {
		if r := s.C.Post(path, snapshotBody(id, s.Extend.ID)); r.Status != http.StatusBadRequest && r.Status != http.StatusNotFound && r.Status != http.StatusConflict {
			t.Errorf("target year %s: %d %s, want a refusal", name, r.Status, r.Body)
		}
	}
	wantError(t, s.C.Post(closingSnapshotPath(newUUID(t)), snapshotBody(s.Second.Year.ID, s.Extend.ID)), http.StatusNotFound, "not_found")
	if n := countAudit(s.E.auditRows(), "initiative_key", "snapshot"); n != 0 {
		t.Errorf("initiative_key/snapshot rows = %d after refused requests, want 0", n)
	}
}

// Whatever the snapshot contains, a change after it refuses the closing.
func TestUS35_StaleSnapshot(t *testing.T) {
	t.Parallel()
	s := newSmallScene(t)
	f := s.KeyFixture
	third := f.addStudent("Gialli", "G1")
	other := f.holder("Bruno", "Abatelli", "teacher") // without the key of the new year
	for _, change := range []struct {
		name string
		do   func()
	}{
		{"credential added", func() { f.generate(s.Extend.Initiative, s.Extend.K, third.Student) }},
		{"credential revoked", func() { f.revoke(s.Replace.Secrets[1].ID, "Prova") }},
		{"password changed", func() {
			wantStatus(t, f.C.Post(credPath(s.Extend.Secrets[0].ID)+"/password", pwdBody(t, s.Extend.K.Key, genPassword(t))), http.StatusNoContent)
		}},
		{"skipped holder added", func() { f.grantAll(s.Extend.Initiative, s.Extend.K, other) }},
		{"skipped holder gets the key", func() { f.handOverYear(other, s.Second) }},
		{"holder revoked", func() {
			wantStatus(t, f.C.Post(revokeUserPath(other.ID), reasonBody("Prova")), http.StatusNoContent)
		}},
		{"key rotated", func() { f.rotateInitiative(s.Replace.ID, s.Replace.K) }},
	} {
		body := s.body()
		change.do()
		dump := f.E.stateDump()
		if r := f.C.Post(closePath(f.Year.ID), body); r.Status != http.StatusConflict || r.Err().Error.Code != "stale_snapshot" {
			t.Errorf("%s: %d %s, want 409 stale_snapshot", change.name, r.Status, r.Body)
		}
		f.E.wantUnchanged(change.name, dump)
	}
	decodeClosed(t, f.C.Post(closePath(f.Year.ID), s.body())) // starting again works
}

// A failure found while writing leaves the year whole and usable.
func TestUS35_CollisionChangesNothing(t *testing.T) {
	t.Parallel()
	s := newSmallScene(t)
	f := s.KeyFixture
	next := f.inYear(s.Second, "Già nel nuovo anno", "2028-06-30", s.Students[:1])
	body := s.body()
	dump, keys := f.E.stateDump(), dirSnapshot(t, f.E.keystoreDir())
	bad := deepCopy(t, body)
	list := renewalOf(bad, 1)["credentials"].([]any)
	list[len(list)-1].(map[string]any)["ai_id_index"] = b64(next.Secrets[0].Index)
	wantError(t, f.C.Post(closePath(f.Year.ID), bad), http.StatusConflict, "ai_id_collision")
	s.wantIntact("collision", dump, keys)
	wantYearKeys(t, f.C, f.UserPriv, f.First, s.Second)
	if d := f.exportOK(s.Extend.ID, map[string]any{"reason": "audit"}); len(d.Rows) != 2 {
		t.Errorf("export rows = %d, want 2", len(d.Rows))
	}
	if n := len(f.C.reports()); n != 0 {
		t.Errorf("reports = %d, want 0", n)
	}
	decodeClosed(t, f.C.Post(closePath(f.Year.ID), body))
}

func TestUS35_PrincipalsOnlyWithStepUp(t *testing.T) {
	t.Parallel()
	s := newSmallScene(t)
	f := s.KeyFixture
	snap, cls, sheet := closingSnapshotPath(f.Year.ID), closePath(f.Year.ID), sheetDestroyedPath(f.Year.ID)
	anon := f.E.newClient()
	for _, c := range []struct{ method, path string }{
		{"GET", closingPath(f.Year.ID)}, {"POST", snap}, {"POST", cls}, {"POST", sheet},
		{"GET", reportsPath}, {"GET", reportPDFPath(newUUID(t))},
	} {
		var body any
		if c.method == "POST" {
			body = map[string]any{}
		}
		wantError(t, s.Teacher.C.Do(c.method, c.path, body), http.StatusForbidden, "forbidden")
		wantError(t, anon.Do(c.method, c.path, body), http.StatusUnauthorized, "unauthenticated")
	}
	wantError(t, f.C.Get(closingPath(newUUID(t))), http.StatusNotFound, "not_found")
	wantError(t, f.C.Get(reportPDFPath(newUUID(t))), http.StatusNotFound, "not_found")
	body := s.body()
	f.E.Advance(16 * time.Minute)
	f.C.closing(f.Year.ID) // reading needs no step-up
	wantError(t, f.C.Post(snap, snapshotBody(s.Second.Year.ID, s.Extend.ID)), http.StatusUnauthorized, "step_up_required")
	wantError(t, f.C.Post(cls, body), http.StatusUnauthorized, "step_up_required")
	f.C.stepUpLogin(f.P)
	decodeClosed(t, f.C.Post(cls, body))
}

// Who closes needs the key of the new year and of every renewed initiative.
func TestUS35_KeyNotHeld(t *testing.T) {
	t.Parallel()
	s := newSmallScene(t)
	f := s.KeyFixture
	ds := f.holder("Bruno", "Abatelli", "principal")
	f.grantAll(s.Extend.Initiative, s.Extend.K, ds)
	refused := func(when string, ids ...string) {
		t.Helper()
		if r := ds.C.Post(closingSnapshotPath(f.Year.ID), snapshotBody(s.Second.Year.ID, ids...)); r.Status != http.StatusConflict || r.Err().Error.Code != "key_not_held" {
			t.Errorf("%s: %d %s, want 409 key_not_held", when, r.Status, r.Body)
		}
	}
	if y := ds.C.closing(f.Year.ID).TargetYears; len(y) != 1 || y[0].KeyHeld {
		t.Errorf("target years = %+v, want key_held false", y)
	}
	refused("without the new year", s.Extend.ID)
	f.handOverYear(ds, s.Second)
	if y := ds.C.closing(f.Year.ID).TargetYears; len(y) != 1 || !y[0].KeyHeld {
		t.Errorf("target years = %+v, want key_held true", y)
	}
	refused("without one initiative", s.Extend.ID, s.Replace.ID)
	if n := countAudit(f.E.auditRows(), "initiative_key", "snapshot"); n != 0 {
		t.Errorf("initiative_key/snapshot rows = %d, want 0", n)
	}
	ds.C.closingSnapshot(f.Year.ID, s.Second.Year.ID, s.Extend.ID)
	// Closing everything needs no key at all.
	r := ds.C.Post(closePath(f.Year.ID), f.closeBody(f.First, nil, decide(s.Extend, "close", reasonStop), decide(s.Replace, "close", reasonStop)))
	if out := decodeClosed(t, r); len(out.Renewed) != 0 || out.SchoolYear.Status != "shredded" {
		t.Errorf("result = %+v", out)
	}
}

// In the middle of the year, with nothing open after it.
func TestUS35_ClosingTheOnlyYear(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	ini := f.inYear(f.First, "Tutor di matematica", "2027-10-31", f.addStudents("Rossini"))
	info := f.C.closing(f.Year.ID)
	if !info.Early || info.RegistryRecoveryLeft || info.TargetYears == nil || len(info.TargetYears) != 0 {
		t.Errorf("closing = %+v, want early, no target year and no other sheet", info)
	}
	seq := f.E.lastSeq()
	out := f.closeYear(f.First, nil, decide(ini, "close", reasonStop))
	if out.Backup != nil || out.Renewed == nil || len(out.Renewed) != 0 || out.SchoolYear.Status != "shredded" {
		t.Errorf("result = %+v, want shredded, no backup and an empty list", out)
	}
	f.wantFiles()
	f.C.session()
	if k := f.C.myKeys(); len(k.SchoolYears) != 0 || k.RegistryKey == nil {
		t.Errorf("me/keys = %+v, want only the registry key", k)
	}
	wantError(t, f.C.Post(backupsPath, nil), http.StatusConflict, "no_open_year")

	// Events about the closed year never fall back to clear text.
	wantStatus(t, f.C.Post(sheetDestroyedPath(f.Year.ID), nil), http.StatusOK)
	wantStatus(t, f.C.Put(authorizationPath(ini.ID), authorizationBody("Note", "", nil)), http.StatusOK)
	f.E.Restart()
	f.C.login(f.P, "/")
	f.getInitiative(ini.ID)
	f.E.wantNoPlainAudit(seq, f.Year.ID)
	f.wantAuditOK()

	// US-09: the next year can be opened at once, but not the same one again.
	status := setupYears(t, f.C)
	if status.SchoolYearOpen || !status.SchoolYearExists {
		t.Errorf("setup status = %+v, want no open year but one opened before", status)
	}
	body, _ := openYearBody(t, "2026/2027", false)
	wantError(t, f.C.Post(yearsPath, body), http.StatusConflict, "year_exists")
	next := f.openReal("2027/2028", false)
	wantYearKeys(t, f.C, f.UserPriv, next)
	f.C.backup()
}

type setupYearStatus struct {
	SchoolYearOpen   bool `json:"school_year_open"`
	SchoolYearExists bool `json:"school_year_exists"`
}

func setupYears(t *testing.T, c *Client) setupYearStatus {
	t.Helper()
	r := c.Get("/api/v1/setup/status")
	wantStatus(t, r, http.StatusOK)
	if _, ok := jsonKeys(t, r.Body)["school_year_exists"]; !ok {
		t.Errorf("setup status lacks school_year_exists: %s", r.Body)
	}
	var s setupYearStatus
	r.JSON(t, &s)
	return s
}

func TestUS09_SetupStatusSaysWhetherAYearWasEverOpened(t *testing.T) {
	t.Parallel()
	_, c, _ := bootstrap(t)
	if s := setupYears(t, c); s.SchoolYearOpen || s.SchoolYearExists {
		t.Errorf("before the first year = %+v", s)
	}
	y, _ := c.openYear("2026/2027", true)
	if s := setupYears(t, c); !s.SchoolYearOpen || !s.SchoolYearExists {
		t.Errorf("with a year = %+v", s)
	}
	r := c.Get(yearsPath)
	wantStatus(t, r, http.StatusOK)
	item := decodeItems[map[string]any](t, r)[0]
	for _, k := range []string{"closed_at", "shredded_at", "sheet_destroyed_at"} {
		if v, ok := item[k]; !ok || v != nil {
			t.Errorf("open year %s: %s = %v (present: %v), want null", y.Label, k, v, ok)
		}
	}
}

// The closing stands even when the backup after it cannot be made.
func TestUS35_NoBackupAfterTheClosing(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		fixture func(t *testing.T) *KeyFixture
		prepare func(f *KeyFixture)
	}{
		"no folder":   {func(t *testing.T) *KeyFixture { return newKeyFixture(t, noBackupDir) }, func(*KeyFixture) {}},
		"unavailable": {func(t *testing.T) *KeyFixture { return newKeyFixture(t) }, func(f *KeyFixture) { removeDir(f.t, f.Dir) }},
		"failed":      {func(t *testing.T) *KeyFixture { return newKeyFixture(t) }, func(f *KeyFixture) { f.blockBackups(1) }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := c.fixture(t)
			f.openSecond()
			c.prepare(f)
			if out := f.closeYear(f.First, nil); out.Backup != nil || out.SchoolYear.Status != "shredded" {
				t.Errorf("result = %+v, want shredded without a backup", out)
			}
		})
	}
}

// If the keystore does not answer the year stays closed, already without
// data, and the next start completes the destruction.
func TestUS35_KeystoreUnavailable(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	ini := f.inYear(f.First, "Tutor di matematica", "2027-08-31", f.addStudents("Rossini"))
	second := f.openSecond()
	seq := f.E.lastSeq()
	unlock := f.E.lockKeystore()
	out := f.closeYear(f.First, nil)
	wantClosed := func(when string, y FullYear) {
		t.Helper()
		if y.Status != "closed" || y.ClosedAt == nil || y.ShreddedAt != nil {
			t.Errorf("%s: year = %+v, want closed, not shredded", when, y)
		}
	}
	wantClosed("answer", out.SchoolYear)
	wantClosed("list", f.C.fullYear(f.Year.ID))
	wantNoTrace(t, "database", f.E.dbFileBytes(), f.First, ini)
	wantYearKeys(t, f.C, f.UserPriv, second)
	f.C.getPDF(reportPDFPath(out.ReportID), yearReportName).has("Dati cancellati; distruzione della chiave dei backup in corso")

	wantError(t, f.C.Get(closingPath(f.Year.ID)), http.StatusConflict, "year_not_open")

	f.E.Stop()
	unlock()
	f.E.Start()
	f.C.login(f.P, "/")
	if y := f.C.fullYear(f.Year.ID); y.Status != "shredded" || y.ShreddedAt == nil {
		t.Errorf("year = %+v, want shredded at the start", y)
	}
	if containsAny(f.E.keystoreBytes(), f.YearKeys.EpochKey) {
		t.Error("the epoch key is still in the keystore")
	}
	d := f.C.getPDF(reportPDFPath(out.ReportID), yearReportName)
	wantSection(t, d.sections("Esito", "Foglio di recupero"), "Esito", "Completata")
	f.E.wantNoPlainAudit(seq, "")
	f.wantAuditOK()
}

func TestUS35_SheetDestroyed(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	path := sheetDestroyedPath(f.Year.ID)
	wantError(t, f.C.Post(path, nil), http.StatusConflict, "year_open")
	wantError(t, f.C.Post(sheetDestroyedPath(newUUID(t)), nil), http.StatusNotFound, "not_found")
	f.openSecond()
	seq := f.E.lastSeq()
	f.closeYear(f.First, nil)
	f.E.Advance(16 * time.Minute) // no step-up needed
	var first FullYear
	r := f.C.Post(path, nil)
	wantStatus(t, r, http.StatusOK)
	r.JSON(t, &first)
	if first.ID != f.Year.ID || first.SheetDestroyedAt == nil || absDur(first.SheetDestroyedAt.Sub(f.E.Now())) > time.Second {
		t.Fatalf("year = %+v, want sheet_destroyed_at now", first)
	}
	f.E.Advance(time.Minute)
	r = f.C.Post(path, nil)
	wantStatus(t, r, http.StatusOK)
	var again FullYear
	r.JSON(t, &again)
	if again.SheetDestroyedAt == nil || !again.SheetDestroyedAt.Equal(*first.SheetDestroyedAt) {
		t.Errorf("sheet_destroyed_at = %v, want still %s", again.SheetDestroyedAt, first.SheetDestroyedAt)
	}
	wantActor(t, f.oneAudit("school_year", "sheet_destroyed"), f.UserID, "principal")
	f.E.wantNoPlainAudit(seq, "")
	f.wantAuditOK()
}
