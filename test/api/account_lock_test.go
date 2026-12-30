package apitest

// US-28: temporary account locks after denied attempts or failed logins, and
// their notices (fetta-3 §4.7).

import (
	"net/http"
	"testing"
	"time"
)

const lockDuration = 30 * time.Minute

// wantLockRow checks the user's only account_lock row.
func (f *Fixture) wantLockRow(userID, cause string, at time.Time) {
	f.t.Helper()
	rows := f.E.query("SELECT cause, locked_at, locked_until, acknowledged FROM account_lock WHERE user_id = ?", userID)
	if len(rows) != 1 {
		f.t.Fatalf("account_lock rows = %d, want 1", len(rows))
	}
	r := rows[0]
	if asText(r[0]) != cause || asInt(r[1]) != at.UnixMilli() || asInt(r[2]) != at.Add(lockDuration).UnixMilli() || asInt(r[3]) != 0 {
		f.t.Errorf("account_lock = %v, want %s from %d to %d, not acknowledged", r, cause, at.UnixMilli(), at.Add(lockDuration).UnixMilli())
	}
}

func TestAccountLock_FifthDeniedAttemptLocks(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	second := f.E.newClient()
	second.login(tc.P, "/")
	if n := f.E.userRows("user_session", tc.ID); n != 2 {
		t.Fatalf("user_session rows = %d, want 2", n)
	}

	at := f.E.lockByDenied(tc.C)
	// The fifth attempt is recorded too, and every session is gone.
	if d := f.E.deniedAttempts(tc.ID); len(d) != 5 {
		t.Errorf("denied attempts = %d, want 5", len(d))
	}
	for _, c := range []*Client{tc.C, second} {
		wantError(t, c.Get("/auth/session"), http.StatusUnauthorized, "unauthenticated")
	}
	if n := f.E.userRows("user_session", tc.ID); n != 0 {
		t.Errorf("user_session rows = %d after the lock, want 0", n)
	}
	f.wantLockRow(tc.ID, "denied_attempts", at)
	if u := f.user(tc.ID); u.Status != "locked" || u.LockedUntil == nil || !u.LockedUntil.Equal(at.Add(lockDuration)) || !u.HasRegistryKey {
		t.Errorf("user = %+v, want locked until %s with its keys", u, at.Add(lockDuration))
	}
	wantError(t, f.E.tryLogin(tc.P), http.StatusLocked, "account_locked")
	f.C.session() // other users are unaffected

	rows := f.E.auditRows()
	if l, d := countAudit(rows, "auth", "account_locked"), countAudit(rows, "consultation", "denied"); l != 1 || d != 5 {
		t.Errorf("auth/account_locked = %d, consultation/denied = %d; want 1 and 5", l, d)
	}
	f.assertLogsWithout(map[string][]byte{"first name": []byte("Adalgisa"), "last name": []byte("Bianchini")})
	f.wantAuditOK()
}

// All causes and routes count together, per user.
func TestAccountLock_MixedCausesCountTogether(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	students := f.newStudents(1)
	s := f.generate(ini, k, students...)
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	other := f.readyTeacher("Bruno", "Abatelli")

	wantFieldError(t, tc.C.deniedLookup(), "reason")
	wantError(t, tc.C.lookup(studentLookupBody("audit", ini.ID, students[0].ID)), http.StatusNotFound, "not_found")
	wantError(t, tc.C.Post(exportPath(ini.ID), map[string]any{"reason": "audit"}), http.StatusNotFound, "not_found")
	wantError(t, tc.C.Post(credPath(s[0].ID)+"/password", pwdBody(t, k.Key, genPassword(t))), http.StatusNotFound, "not_found")
	// Another user's attempt does not count.
	wantFieldError(t, other.C.deniedLookup(), "reason")
	tc.C.session()
	// The lock also comes from a route other than the lookup.
	wantError(t, tc.C.Post(printPath(ini.ID), map[string]any{"credential_ids": []string{s[0].ID}}), http.StatusLocked, "account_locked")
	wantError(t, tc.C.Get("/auth/session"), http.StatusUnauthorized, "unauthenticated")
	other.C.session()
}

func TestAccountLock_ExpiredStepUpsCount(t *testing.T) {
	t.Parallel()
	f, ini, _, _, s, tc := lookupFixture(t, 1)
	f.E.Advance(16 * time.Minute)
	body := pseudonymBody("audit", lookupEntry(ini.ID, s[0].Index))
	for i := 0; i < 4; i++ {
		wantError(t, tc.C.lookup(body), http.StatusUnauthorized, "step_up_required")
	}
	wantError(t, tc.C.lookup(body), http.StatusLocked, "account_locked")
	wantError(t, tc.C.Get("/auth/session"), http.StatusUnauthorized, "unauthenticated")
}

func TestAccountLock_FourDeniedAttemptsDoNotLock(t *testing.T) {
	t.Parallel()
	f, ini, _, _, s, tc := lookupFixture(t, 1)
	for i := 0; i < 4; i++ {
		wantFieldError(t, tc.C.deniedLookup(), "reason")
	}
	tc.C.lookupOK(pseudonymBody("audit", lookupEntry(ini.ID, s[0].Index)))
	if u := f.user(tc.ID); u.Status != "active" || u.LockedUntil != nil {
		t.Errorf("user = %+v, want active", u)
	}
	if n := f.lockNotices(); len(n) != 0 {
		t.Errorf("lock notices = %+v, want none", n)
	}
}

func TestAccountLock_OnlyTheLastTenMinutesCount(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	for i := 0; i < 4; i++ {
		wantFieldError(t, tc.C.deniedLookup(), "reason")
	}
	f.E.Advance(10*time.Minute + time.Second)
	// The first four are too old: four more do not lock, the fifth does.
	f.E.lockByDenied(tc.C)
	if n := len(f.E.deniedAttempts(tc.ID)); n != 9 {
		t.Errorf("denied attempts = %d, want 9", n)
	}
}

func TestAccountLock_NotFoundNeverLocks(t *testing.T) {
	t.Parallel()
	f, ini, _, _, s, tc := lookupFixture(t, 1)
	for i := 0; i < 8; i++ {
		wantError(t, tc.C.lookup(pseudonymBody("audit", lookupEntry(ini.ID, randBytes(t, 32)))), http.StatusNotFound, "not_found")
	}
	// Nor do they add up with denied attempts.
	for i := 0; i < 4; i++ {
		wantFieldError(t, tc.C.deniedLookup(), "reason")
	}
	tc.C.lookupOK(pseudonymBody("audit", lookupEntry(ini.ID, s[0].Index)))
	if n := countAudit(f.E.auditRows(), "auth", "account_locked"); n != 0 {
		t.Errorf("auth/account_locked rows = %d, want 0", n)
	}
}

// wantTemporaryLock checks the rest of a lock of tc started at the given
// time: logins during it answer 423 without extending it, and from
// locked_until on the login works.
func (f *Fixture) wantTemporaryLock(tc *Teacher, at time.Time) {
	t := f.t
	t.Helper()
	until := at.Add(lockDuration)
	for _, d := range []time.Duration{time.Minute, 15 * time.Minute, lockDuration - time.Second} {
		f.E.SetTime(at.Add(d))
		wantError(t, f.E.tryLogin(tc.P), http.StatusLocked, "account_locked")
		// Wrong credentials too, enough of them to lock again if they counted.
		for i := 0; i < 5; i++ {
			wantError(t, f.E.failLogin(tc.P), http.StatusLocked, "account_locked")
		}
	}
	f.relogin(until)
	if u := f.user(tc.ID); u.Status != "active" || u.LockedUntil != nil {
		t.Errorf("user at locked_until = %+v, want active", u)
	}
	// The failures before the end of the lock are forgotten: four more do not
	// lock.
	for i := 0; i < 4; i++ {
		wantError(t, f.E.failLogin(tc.P), http.StatusUnauthorized, "invalid_credentials")
	}
	tc.C.Token = ""
	tc.C.login(tc.P, "/")
	tc.C.session()
	if u := f.user(tc.ID); u.Status != "active" || u.LockedUntil != nil {
		t.Errorf("user after the login = %+v, want active", u)
	}
	rows := f.E.auditRows()
	if n := countAudit(rows, "auth", "account_locked"); n != 1 {
		t.Errorf("auth/account_locked rows = %d, want 1", n)
	}
	f.wantRecordHMAC(f.oneAudit("auth", "account_unlocked"), tc.ID)
	if n := f.E.userRows("account_lock", tc.ID); n != 1 {
		t.Errorf("account_lock rows = %d, want 1", n)
	}
	f.wantAuditOK()
}

func TestAccountLock_DeniedAttemptsLockEndsAfter30Minutes(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	f.wantTemporaryLock(tc, f.E.lockByDenied(tc.C))
	// The attempts before the lock do not count for the next one.
	for i := 0; i < 4; i++ {
		wantFieldError(t, tc.C.deniedLookup(), "reason")
	}
	tc.C.session()
	wantError(t, tc.C.deniedLookup(), http.StatusLocked, "account_locked")
	if n := f.E.userRows("account_lock", tc.ID); n != 2 {
		t.Errorf("account_lock rows = %d, want 2", n)
	}
}

func TestAccountLock_LoginFailuresLockEndsAfter30Minutes(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	at := f.E.lockByLogin(tc.P)
	f.wantLockRow(tc.ID, "login_failures", at)
	if u := f.user(tc.ID); u.Status != "locked" || u.LockedUntil == nil || !u.LockedUntil.Equal(at.Add(lockDuration)) {
		t.Errorf("user = %+v, want locked until %s", u, at.Add(lockDuration))
	}
	f.wantTemporaryLock(tc, at)
}

// Failed logins are made by someone who has no session: the open ones stay.
func TestAccountLock_LoginFailuresKeepOpenSessions(t *testing.T) {
	t.Parallel()
	f, ini, _, _, s, tc := lookupFixture(t, 1)
	f.E.lockByLogin(tc.P)
	tc.C.session()
	if n := f.E.userRows("user_session", tc.ID); n != 1 {
		t.Errorf("user_session rows = %d, want 1", n)
	}
	tc.C.lookupOK(pseudonymBody("audit", lookupEntry(ini.ID, s[0].Index)))
	wantError(t, f.E.tryLogin(tc.P), http.StatusLocked, "account_locked")
}

// The only principal is locked like everyone else and comes back alone.
func TestAccountLock_OnlyPrincipal(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	at := f.E.lockByDenied(f.C)
	wantError(t, f.C.Get("/auth/session"), http.StatusUnauthorized, "unauthenticated")
	wantError(t, f.E.tryLogin(f.P), http.StatusLocked, "account_locked")
	f.E.Restart() // the lock survives a restart
	wantError(t, f.E.tryLogin(f.P), http.StatusLocked, "account_locked")

	f.C.Token = ""
	f.relogin(at.Add(lockDuration))
	n := f.lockNotices()
	if len(n) != 1 || n[0].UserID != f.UserID || n[0].FirstName != principalFirst || n[0].LastName != principalLast {
		t.Errorf("lock notices = %+v, want the principal's own lock", n)
	}
	f.wantAuditOK()
}

func TestLockNotices_ListAndAck(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.newTeacher("Adalgisa", "Bianchini")
	b := f.newTeacher("Bruno", "Abatelli")
	r := f.C.Get(lockNoticesPath)
	wantStatus(t, r, http.StatusOK)
	if _, ok := jsonKeys(t, r.Body)["items"]; !ok || len(decodeItems[LockNotice](t, r)) != 0 {
		t.Errorf("lock notices = %s, want {items: []}", r.Body)
	}

	atA := f.E.lockByDenied(a.C)
	f.E.Advance(time.Minute)
	atB := f.E.lockByLogin(b.P)
	n := f.lockNotices()
	if len(n) != 2 {
		t.Fatalf("lock notices = %+v, want 2", n)
	}
	for i, want := range []struct {
		tc    *Teacher
		cause string
		at    time.Time
	}{{b, "login_failures", atB}, {a, "denied_attempts", atA}} { // most recent first
		g := n[i]
		if g.ID == "" || g.UserID != want.tc.ID || g.FirstName != want.tc.P.FirstName || g.LastName != want.tc.P.LastName ||
			g.Cause != want.cause || !g.LockedAt.Equal(want.at) || !g.LockedUntil.Equal(want.at.Add(lockDuration)) {
			t.Errorf("notice %d = %+v, want %s of %s at %s", i, g, want.cause, want.tc.P.LastName, want.at)
		}
	}

	// A notice stays after the end of the lock, until it is acknowledged.
	f.relogin(atB.Add(lockDuration + time.Minute))
	if n := f.lockNotices(); len(n) != 2 {
		t.Errorf("lock notices = %d after the locks ended, want 2", len(n))
	}
	wantStatus(t, f.C.Post(lockNoticesPath+"/ack", nil), http.StatusNoContent)
	wantStatus(t, f.C.Post(lockNoticesPath+"/ack", nil), http.StatusNoContent)
	if n := f.lockNotices(); len(n) != 0 {
		t.Errorf("lock notices = %+v after the ack, want none", n)
	}
	for _, row := range f.E.query("SELECT acknowledged FROM account_lock") {
		if asInt(row[0]) != 1 {
			t.Error("account_lock row not acknowledged")
		}
	}
	// A later lock shows up again, alone.
	at := f.E.lockByLogin(b.P)
	if n := f.lockNotices(); len(n) != 1 || n[0].UserID != b.ID || !n[0].LockedAt.Equal(at) {
		t.Errorf("lock notices = %+v, want only the new lock", n)
	}
}

// The ack does not unlock anyone.
func TestLockNotices_AckDoesNotUnlock(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	f.E.lockByDenied(tc.C)
	wantStatus(t, f.C.Post(lockNoticesPath+"/ack", nil), http.StatusNoContent)
	if u := f.user(tc.ID); u.Status != "locked" {
		t.Errorf("status = %s after the ack, want locked", u.Status)
	}
	wantError(t, f.E.tryLogin(tc.P), http.StatusLocked, "account_locked")
}
