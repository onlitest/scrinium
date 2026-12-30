package apitest

// US-37: changing one's own password (fetta-6 §3).

import (
	"bytes"
	"net/http"
	"reflect"
	"testing"
	"time"
)

func TestUS37_ChangeEndToEnd(t *testing.T) {
	t.Parallel()
	s := newReactivationScene(t)
	tc := s.T
	old := *tc.P
	second := s.E.newClient()
	second.login(tc.P, "/")
	old.lastStep = tc.P.lastStep

	kept := func() []any {
		out := []any{s.E.userColumns(tc.ID, "status", "username", "activated_at", "public_key", "key_attestation", "totp_secret_enc")}
		for _, table := range []string{"user_registry_key", "user_year_key", "initiative_grant"} {
			out = append(out, s.E.query("SELECT * FROM "+table+" WHERE user_id = ?", tc.ID))
		}
		return out
	}
	before, keysBefore := kept(), tc.C.myKeys()
	firstFactor := s.E.userColumns(tc.ID, "auth_secret_hash", "auth_secret_salt")

	// The authentication is too old for a 🔐 route: the request itself carries
	// the two factors.
	s.E.Advance(16 * time.Minute)
	authTime := tc.C.session().AuthTime
	wantError(t, tc.C.Post(exportPath(s.Ini.ID), map[string]any{"reason": "audit"}), http.StatusUnauthorized, "step_up_required")
	n := tc.C.preparePassword(tc.Priv)
	if len(unb64(t, n.Argon2.Salt)) != 16 || n.Argon2.Salt == old.Argon2.Salt ||
		n.Argon2.MemoryKiB != 8192 || n.Argon2.Iterations != 1 || n.Argon2.Parallelism != 1 {
		t.Errorf("argon2 = %+v, want the configured values and a new 16-byte salt", n.Argon2)
	}
	tc.C.changePassword(tc.P, n)

	// This session goes on as it was, the user's other one is closed.
	if got := tc.C.session().AuthTime; !got.Equal(authTime) {
		t.Errorf("auth_time = %s, want still %s", got, authTime)
	}
	wantSessionClosed(t, "the same user elsewhere", second)
	s.C.session()

	// The same key pair, sealed for the new password, opens the same keys.
	if !reflect.DeepEqual(kept(), before) {
		t.Error("the change touched the key pair, the attestation, the TOTP secret, a wrapped key or a grant")
	}
	if now := s.E.userColumns(tc.ID, "auth_secret_hash", "auth_secret_salt"); reflect.DeepEqual(now[0], firstFactor[0]) || reflect.DeepEqual(now[1], firstFactor[1]) {
		t.Error("the hash or the salt of the first factor is still the old one")
	}
	k := tc.C.myKeys()
	if k.PublicKey != keysBefore.PublicKey || k.Argon2 != n.Argon2 || k.EncryptedPrivateKey != b64(n.EncPrivateKey) {
		t.Errorf("me/keys = %+v, want the same public key with the new parameters and private key", k)
	}
	if !bytes.Equal(openEnv(t, n.UnlockKey, unb64(t, k.EncryptedPrivateKey)), tc.Priv.Bytes()) {
		t.Error("the private key does not open with the new password")
	}
	wantRegistryKey(t, tc.C, tc.Priv, s.Registry)
	wantYearKeys(t, tc.C, tc.Priv, s.First)

	// The code of the change is used up; the old password is not valid any
	// more, the new one is, with the same second factor.
	c := s.E.newClient()
	replay := c.submitLogin(c.startLogin("/"), tc.P.Username, tc.P.AuthSecret, totpAt(t, tc.P.TOTPSecret, s.E.Now()))
	wantError(t, replay, http.StatusUnauthorized, "invalid_credentials")
	old.lastStep = tc.P.lastStep
	wantError(t, s.E.tryLogin(&old), http.StatusUnauthorized, "invalid_credentials")
	if got := s.E.loginParams(tc.P.Username); got != n.Argon2 {
		t.Errorf("login parameters = %+v, want %+v", got, n.Argon2)
	}
	s.E.Advance(30 * time.Second)
	tc.C.login(tc.P, "/")
	tc.wantReads(s.Ini)

	row := s.oneAudit("user", "password_changed")
	wantActor(t, row, tc.ID, "teacher")
	s.wantRecordHMAC(row, tc.ID)
	s.wantAfterData(row, map[string]any{"user_id": tc.ID})
	secrets := map[string][]byte{"old auth_secret": old.AuthSecret, "new auth_secret": n.AuthSecret}
	for name, b := range secrets {
		s.E.assertNotInDB(name, b)
	}
	secrets["encrypted private key"], secrets["last name"] = n.EncPrivateKey, []byte("Bianchini")
	s.assertLogsWithout(secrets)
	s.C.login(s.P, "/")
	s.wantAuditOK()
}

// A teacher who waits for the keys, and a principal.
func TestUS37_EveryUserEvenWithoutKeys(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	// Each change has its own parameters: starting one does not cancel the
	// other user's.
	a, b := tc.C.preparePassword(tc.Priv), f.C.preparePassword(f.UserPriv)
	tc.C.changePassword(tc.P, a)
	f.C.changePassword(f.P, b)
	tc.C.login(tc.P, "/")
	f.C.login(f.P, "/")
	if k := tc.C.myKeys(); k.RegistryKey != nil || k.PublicKey != b64(tc.P.PublicKey) || k.Argon2 != a.Argon2 {
		t.Errorf("me/keys of the teacher = %+v", k)
	}
	if k := f.C.myKeys(); k.RegistryKey == nil || k.Argon2 != b.Argon2 {
		t.Errorf("me/keys of the principal = %+v", k)
	}
}

func TestUS37_RequiresSession(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anon := f.E.newClient()
	wantError(t, anon.Post(passwordStartPath, nil), http.StatusUnauthorized, "unauthenticated")
	wantError(t, anon.Post(passwordPath, map[string]any{}), http.StatusUnauthorized, "unauthenticated")
}

// Format, then started change, then credentials: the first two never count as
// a failed login.
func TestUS37_ValidationAndOrderOfChecks(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	n := tc.C.preparePassword(tc.Priv)
	f.E.Restart() // a started change lives in memory only
	f.E.Advance(30 * time.Second)
	code := totpAt(t, tc.P.TOTPSecret, f.E.Now())
	dump := f.E.stateDump()

	version2 := append([]byte{0x02}, n.EncPrivateKey[1:]...)
	for _, c := range []struct {
		field string
		value any
	}{
		{"current_auth_secret", nil}, {"current_auth_secret", b64(randBytes(t, 31))}, {"current_auth_secret", "!!"},
		{"totp_code", nil}, {"totp_code", "12345"}, {"totp_code", "1234567"}, {"totp_code", "12a456"},
		{"auth_secret", nil}, {"auth_secret", b64(randBytes(t, 33))},
		{"encrypted_private_key", nil}, {"encrypted_private_key", b64(version2)}, {"encrypted_private_key", b64(newEnvelopeN(t, 43))},
	} {
		body := n.body(newAuthSecret(t), code) // wrong credentials too
		if c.value == nil {
			delete(body, c.field)
		} else {
			body[c.field] = c.value
		}
		wantFieldError(t, tc.C.Post(passwordPath, body), c.field)
	}
	wantError(t, tc.C.Post(passwordPath, n.body(newAuthSecret(t), code)), http.StatusConflict, "password_change_not_started")
	wantError(t, tc.C.Post(passwordPath, n.body(tc.P.AuthSecret, code)), http.StatusConflict, "password_change_not_started")

	f.E.wantUnchanged("refused changes", dump)
	if n := countAudit(f.E.auditRows(), "auth", "login_failed"); n != 0 {
		t.Errorf("auth/login_failed rows = %d, want 0", n)
	}
	// The code was not used up either: the old password still logs in with it.
	c := f.E.newClient()
	wantStatus(t, c.submitLogin(c.startLogin("/"), tc.P.Username, tc.P.AuthSecret, code), http.StatusOK)
}

func TestUS37_StartLasts30MinutesAndIsReplaced(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	// wait keeps the session alive, which also ends after 30 idle minutes.
	wait := func(d time.Duration) {
		f.E.Advance(15 * time.Minute)
		tc.C.session()
		f.E.Advance(d - 15*time.Minute)
	}
	n := tc.C.preparePassword(tc.Priv)
	wait(30*time.Minute + time.Second)
	wantError(t, tc.C.Post(passwordPath, n.body(tc.P.AuthSecret, tc.C.freshTOTP(tc.P))), http.StatusConflict, "password_change_not_started")

	first := tc.C.startPasswordChange()
	n = tc.C.preparePassword(tc.Priv)
	if first.Salt == n.Argon2.Salt {
		t.Error("two starts gave the same salt")
	}
	wait(30*time.Minute - time.Second)
	tc.C.changePassword(tc.P, n)
	if got := f.E.loginParams(tc.P.Username); got != n.Argon2 {
		t.Errorf("stored parameters = %+v, want those of the last start %+v", got, n.Argon2)
	}
	// Consumed: another change needs another start.
	wantError(t, tc.C.Post(passwordPath, n.body(tc.P.AuthSecret, tc.C.freshTOTP(tc.P))), http.StatusConflict, "password_change_not_started")
}

func TestUS37_WrongCredentials(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	n := tc.C.preparePassword(tc.Priv)
	firstFactor := f.E.userColumns(tc.ID, "auth_secret_hash", "auth_secret_salt", "argon2_salt", "encrypted_private_key")

	// The code of the login first, while it would still be valid.
	usedCode := tc.C.Post(passwordPath, n.body(tc.P.AuthSecret, totpAt(t, tc.P.TOTPSecret, f.E.Now())))
	wrongSecret := tc.C.wrongPassword(tc.P, n)
	wrongCode := tc.C.Post(passwordPath, n.body(tc.P.AuthSecret, wrongTOTP(t, tc.P.TOTPSecret, f.E.Now())))
	for name, r := range map[string]*Response{"used code": usedCode, "wrong password": wrongSecret, "wrong code": wrongCode} {
		if r.Status != http.StatusForbidden || r.Err().Error.Code != "invalid_credentials" {
			t.Errorf("%s = %d %s, want 403 invalid_credentials", name, r.Status, r.Body)
		}
		if !bytes.Equal(r.Body, usedCode.Body) {
			t.Errorf("%s = %s, want the same body as a used code %s", name, r.Body, usedCode.Body)
		}
	}
	if n := countAudit(f.E.auditRows(), "auth", "login_failed"); n != 3 {
		t.Errorf("auth/login_failed rows = %d, want 3", n)
	}
	if now := f.E.userColumns(tc.ID, "auth_secret_hash", "auth_secret_salt", "argon2_salt", "encrypted_private_key"); !reflect.DeepEqual(now, firstFactor) {
		t.Error("a refused change replaced something")
	}

	// The same start is still good, and the success clears the failures: four
	// more do not lock.
	f.E.Advance(30 * time.Second)
	tc.C.changePassword(tc.P, n)
	if n := f.E.userRows("login_failure", tc.ID); n != 0 {
		t.Errorf("login_failure rows = %d after the change, want 0", n)
	}
	for i := 0; i < 4; i++ {
		wantError(t, f.E.failLogin(tc.P), http.StatusUnauthorized, "invalid_credentials")
	}
	tc.C.session()
	wantStatus(t, f.E.tryLogin(tc.P), http.StatusOK)
	f.oneAudit("user", "password_changed")
}

func TestUS37_FailuresCountWithTheLogins(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	second := f.E.newClient()
	second.login(tc.P, "/")
	n := tc.C.preparePassword(tc.Priv)
	for i := 0; i < 2; i++ {
		wantError(t, f.E.failLogin(tc.P), http.StatusUnauthorized, "invalid_credentials")
		wantError(t, tc.C.wrongPassword(tc.P, n), http.StatusForbidden, "invalid_credentials")
	}
	tc.C.session()
	wantError(t, tc.C.wrongPassword(tc.P, n), http.StatusLocked, "account_locked")
	at := f.E.Now()

	wantSessionClosed(t, "the user", tc.C)
	wantSessionClosed(t, "the user elsewhere", second)
	f.wantLockRow(tc.ID, "login_failures", at)
	// After the lock the old password logs in: nothing changed.
	f.wantTemporaryLock(tc, at)
	if n := countAudit(f.E.auditRows(), "user", "password_changed"); n != 0 {
		t.Errorf("user/password_changed rows = %d, want 0", n)
	}
}

// Failed logins made elsewhere lock the account and leave the sessions open.
func TestUS37_LockedAccount(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for _, right := range []bool{true, false} {
		tc := f.newTeacher("Adalgisa", "Bianchini")
		n := tc.C.preparePassword(tc.Priv)
		at := f.E.lockByLogin(tc.P)
		failed := countAudit(f.E.auditRows(), "auth", "login_failed")
		secret := tc.P.AuthSecret
		if !right {
			secret = newAuthSecret(t)
		}
		wantError(t, tc.C.Post(passwordPath, n.body(secret, tc.C.freshTOTP(tc.P))), http.StatusLocked, "account_locked")
		// The credentials were not looked at and the lock is not extended.
		if n := countAudit(f.E.auditRows(), "auth", "login_failed"); n != failed {
			t.Errorf("auth/login_failed rows = %d, want still %d", n, failed)
		}
		f.wantLockRow(tc.ID, "login_failures", at)
		f.relogin(at.Add(lockDuration))
		wantStatus(t, f.E.tryLogin(tc.P), http.StatusOK)
	}
}
