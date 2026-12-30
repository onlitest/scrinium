package apitest

// US-38: a new activation code for a teacher who forgot the password, and the
// activation that follows (fetta-6 §4.1, §4.2).

import (
	"bytes"
	"net/http"
	"reflect"
	"testing"
	"time"
)

func TestUS38_DeletesCredentialsAndKeepsTheRest(t *testing.T) {
	t.Parallel()
	s := newReactivationScene(t)
	tc, other := s.T, s.holder("Bruno", "Abatelli", "teacher")
	s.grantAll(s.Ini.Initiative, s.Ini.K, other)
	s.review(s.Ini.ID)
	second := s.E.newClient()
	second.login(tc.P, "/")
	wantError(t, s.E.failLogin(tc.P), http.StatusUnauthorized, "invalid_credentials")
	was, grant := s.user(tc.ID), s.mustGrantOf(s.Ini.ID, tc.ID)
	identity := s.E.userColumns(tc.ID, "oidc_issuer", "oidc_subject")

	inv := s.reactivate(tc.ID)
	if want := s.E.Now().Add(72 * time.Hour); !inv.ExpiresAt.Equal(want) {
		t.Errorf("expires_at = %s, want %s", inv.ExpiresAt, want)
	}
	for name, u := range map[string]User{"response": inv.User, "list": s.user(tc.ID)} {
		if u.ID != tc.ID || u.Status != "invited" || u.FirstName != was.FirstName || u.LastName != was.LastName || u.Role != "teacher" ||
			!strIs(u.Username, tc.P.Username) || u.ActivatedAt == nil || !u.ActivatedAt.Equal(*was.ActivatedAt) {
			t.Errorf("%s: user = %+v, want invited with the name, username and activated_at of %+v", name, u, was)
		}
		if u.PublicKey != nil || u.KeyAttestation != nil || u.LockedUntil != nil || u.HasRegistryKey || len(u.SchoolYearIDs) != 0 ||
			u.InvitationExpiresAt == nil || !u.InvitationExpiresAt.Equal(inv.ExpiresAt) {
			t.Errorf("%s: user = %+v, want no keys and the expiry of the code", name, u)
		}
	}

	// Deleted.
	columns := []string{"auth_secret_hash", "auth_secret_salt", "argon2_salt", "argon2_memory_kib", "argon2_iterations",
		"argon2_parallelism", "totp_secret_enc", "public_key", "encrypted_private_key", "key_attestation", "locked_until"}
	for i, v := range s.E.userColumns(tc.ID, columns...) {
		if v != nil {
			t.Errorf("app_user.%s is not NULL", columns[i])
		}
	}
	for _, table := range []string{"user_registry_key", "user_year_key", "user_session", "login_failure"} {
		if n := s.E.userRows(table, tc.ID); n != 0 {
			t.Errorf("%s rows = %d, want 0", table, n)
		}
	}
	wantSessionClosed(t, "the teacher", tc.C)
	wantSessionClosed(t, "the teacher elsewhere", second)
	// Kept: the grant, without its key, and the identity.
	if b := s.E.storedGrantKey(s.Ini.ID, tc.ID); len(b) != 0 {
		t.Errorf("wrapped key of the grant = %d bytes, want 0", len(b))
	}
	grant.KeyMissing = true
	if got := s.mustGrantOf(s.Ini.ID, tc.ID); !reflect.DeepEqual(got, grant) {
		t.Errorf("grant = %+v, want %+v", got, grant)
	}
	if got := s.E.userColumns(tc.ID, "oidc_issuer", "oidc_subject"); !reflect.DeepEqual(got, identity) {
		t.Errorf("identity = %v, want %v", got, identity)
	}
	other.wantReads(s.Ini) // nobody else is affected

	// A forgotten password is not a compromise: no rotation is suggested.
	if n := asInt(s.E.query("SELECT COUNT(*) FROM rotation_notice")[0][0]); n != 0 {
		t.Errorf("rotation notices = %d, want 0", n)
	}
	row := s.oneAudit("user", "reactivation_started")
	s.wantActorPrincipal(row)
	s.wantRecordHMAC(row, tc.ID)
	s.wantAfterData(row, map[string]any{"user_id": tc.ID})
	s.E.assertNotInDB("activation code", []byte(inv.ActivationCode))
	s.wantAuditOK()
}

func TestUS38_LoginLooksLikeUnknownUser(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	f.reactivate(tc.ID)
	c := f.E.newClient()
	unknown := c.submitLogin(c.startLogin("/"), "nessuno.qui", newAuthSecret(t), "000000")
	wantError(t, unknown, http.StatusUnauthorized, "invalid_credentials")
	f.E.loginParams(tc.P.Username) // the challenge answers as for anyone
	// Never 423, whatever the number of attempts.
	for i := 0; i < 6; i++ {
		if r := f.E.tryLogin(tc.P); r.Status != http.StatusUnauthorized || !bytes.Equal(r.Body, unknown.Body) {
			t.Fatalf("login = %d %s, want the same answer as an unknown user %s", r.Status, r.Body, unknown.Body)
		}
	}
	if u := f.user(tc.ID); u.Status != "invited" {
		t.Errorf("status = %s, want invited", u.Status)
	}
}

func TestUS38_OrderOfChecks(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	ds := f.readyPrincipal("Bruno", "Abatelli")
	invited := f.invite("Carla", "Cortesi", "teacher").User.ID
	invitedDS := f.invite("Dario", "Doratelli", "principal").User.ID
	revoked := f.newTeacher("Elena", "Elmini").ID
	wantStatus(t, f.C.Post(revokeUserPath(revoked), reasonBody("Fine incarico")), http.StatusNoContent)
	pending := f.newTeacher("Fabio", "Fontanelli").ID
	f.reactivate(pending)

	// Session, role, step-up, then the user.
	f.E.Advance(16 * time.Minute)
	for _, id := range []string{tc.ID, newUUID(t)} {
		wantError(t, f.E.newClient().Post(reactivationPath(id), nil), http.StatusUnauthorized, "unauthenticated")
		wantError(t, tc.C.Post(reactivationPath(id), nil), http.StatusForbidden, "forbidden")
		wantError(t, f.C.Post(reactivationPath(id), nil), http.StatusUnauthorized, "step_up_required")
	}
	f.C.stepUpLogin(f.P)
	dump := f.E.stateDump()
	for _, c := range []struct {
		name, id string
		status   int
		code     string
	}{
		{"unknown user", newUUID(t), http.StatusNotFound, "not_found"},
		{"oneself", f.UserID, http.StatusConflict, "not_a_teacher"},
		{"another principal", ds.ID, http.StatusConflict, "not_a_teacher"},
		{"an invited principal", invitedDS, http.StatusConflict, "not_a_teacher"},
		{"an invited teacher", invited, http.StatusConflict, "user_not_active"},
		{"a revoked teacher", revoked, http.StatusConflict, "user_not_active"},
		{"a teacher in reactivation", pending, http.StatusConflict, "user_not_active"},
	} {
		if r := f.C.Post(reactivationPath(c.id), nil); r.Status != c.status || r.Err().Error.Code != c.code {
			t.Errorf("%s = %d %s, want %d %s", c.name, r.Status, r.Body, c.status, c.code)
		}
	}
	f.E.wantUnchanged("refused reactivations", dump)
	f.oneAudit("user", "reactivation_started")
	tc.C.session()
}

func TestUS38_LockedTeacher(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	f.E.lockByLogin(tc.P)
	inv := f.reactivate(tc.ID)
	if inv.User.Status != "invited" || inv.User.LockedUntil != nil {
		t.Errorf("user = %+v, want invited and not locked", inv.User)
	}
	// Neither the lock nor the old failures outlive the reactivation.
	tc.comeBack(inv.ActivationCode)
	for i := 0; i < 4; i++ {
		wantError(t, f.E.failLogin(tc.P), http.StatusUnauthorized, "invalid_credentials")
	}
	wantStatus(t, f.E.tryLogin(tc.P), http.StatusOK)
}

// After a recovery with the sheet of one year only, a teacher may be the last
// one to hold the key of the other.
func TestUS38_LastKeyHolder(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	second := f.openSecond()
	tc := f.holder("Adalgisa", "Bianchini", "teacher")
	f.handOverYear(tc, second)
	c, _ := f.recover("reset", f.UserID, defaultUsername, f.First)
	tc.C.login(tc.P, "/")

	dump := f.E.stateDump()
	wantError(t, c.Post(reactivationPath(tc.ID), nil), http.StatusConflict, "last_key_holder")
	f.E.wantUnchanged("refused reactivation", dump)
	if n := countAudit(f.E.auditRows(), "user", "reactivation_started"); n != 0 {
		t.Errorf("user/reactivation_started rows = %d, want 0", n)
	}
	wantYearKeys(t, tc.C, tc.Priv, f.First, second)

	// With both sheets the principal holds everything again.
	c, _ = f.recover("reset", f.UserID, defaultUsername, f.First, second)
	wantStatus(t, c.Post(reactivationPath(tc.ID), nil), http.StatusOK)
}

func TestUS38_ActivationKeepsTheAccount(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	was, old := f.user(tc.ID), *tc.P
	activations := countAudit(f.E.auditRows(), "user", "activated")
	f.E.Advance(time.Minute)
	inv := f.reactivate(tc.ID)

	c := f.E.newClient()
	if u := c.activationUsername(inv.ActivationCode); !strIs(u, tc.P.Username) {
		t.Errorf("user.username = %v, want %s", u, tc.P.Username)
	}
	id, p, _ := c.prepareActivation(inv.ActivationCode, tc.P.Username)
	// Free, or taken by someone else: only the same username will do.
	for _, name := range []string{"un.altro", defaultUsername} {
		body := completeBody(t, p, f.E.Now())
		body["username"] = name
		wantFieldError(t, c.Post(completePath(id), body), "username")
	}
	if u := f.user(tc.ID); u.Status != "invited" || !strIs(u.Username, tc.P.Username) {
		t.Fatalf("user after refused activations = %+v", u)
	}

	tc.comeBack(inv.ActivationCode)
	u := f.user(tc.ID)
	if u.Status != "active" || !strIs(u.Username, old.Username) || !strIs(u.PublicKey, b64(tc.P.PublicKey)) || u.KeyAttestation != nil ||
		u.InvitationExpiresAt != nil || u.ActivatedAt == nil || !u.ActivatedAt.Equal(*was.ActivatedAt) {
		t.Errorf("user = %+v, want active with the first activated_at %s", u, was.ActivatedAt)
	}
	if s := tc.C.session(); s.User.ID != tc.ID || s.User.Username != old.Username {
		t.Errorf("session = %+v, want the same account", s.User)
	}
	if k := tc.C.myKeys(); k.RegistryKey != nil || len(k.SchoolYears) != 0 || k.PublicKey != b64(tc.P.PublicKey) {
		t.Errorf("me/keys = %+v, want only the new key pair", k)
	}
	old.lastStep = tc.P.lastStep
	wantError(t, f.E.tryLogin(&old), http.StatusUnauthorized, "invalid_credentials")
	wantError(t, c.Post(activationStartPath, map[string]any{"activation_code": inv.ActivationCode}), http.StatusNotFound, "invalid_activation_code")

	f.wantRecordHMAC(f.oneAudit("user", "reactivated"), tc.ID)
	if n := countAudit(f.E.auditRows(), "user", "activated"); n != activations {
		t.Errorf("user/activated rows = %d, want still %d", n, activations)
	}
	f.wantAuditOK()
}

func TestUS38_NewAccountsActivateAsBefore(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	inv := f.invite("Adalgisa", "Bianchini", "teacher")
	c := f.E.newClient()
	if u := c.activationUsername(inv.ActivationCode); u != nil {
		t.Errorf("user.username = %q, want null", *u)
	}
	// The username is chosen at the end, whatever was sent to /totp.
	id, p, _ := c.prepareActivation(inv.ActivationCode, "a.bianchini")
	p.Username = "adalgisa.b"
	wantStatus(t, c.Post(completePath(id), completeBody(t, p, f.E.Now())), http.StatusNoContent)
	if u := f.user(inv.User.ID); u.Status != "active" || !strIs(u.Username, "adalgisa.b") {
		t.Errorf("user = %+v", u)
	}
	rows := f.E.auditRows()
	if a, r := countAudit(rows, "user", "activated"), countAudit(rows, "user", "reactivated"); a != 2 || r != 0 {
		t.Errorf("user/activated = %d, user/reactivated = %d; want 2 (with the principal) and 0", a, r)
	}
}

// Another code comes from the route of the invited users.
func TestUS38_RenewedCode(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	first := f.reactivate(tc.ID)
	c := f.E.newClient()
	id, p, _ := c.prepareActivation(first.ActivationCode, tc.P.Username)

	f.E.Advance(time.Minute)
	again := decodeInvitation(t, f.C.Post(invitationPath(tc.ID), nil), http.StatusOK)
	if again.User.Status != "invited" || !strIs(again.User.Username, tc.P.Username) || again.ActivationCode == first.ActivationCode {
		t.Errorf("renewed invitation = %+v", again)
	}
	wantError(t, c.Post(activationStartPath, map[string]any{"activation_code": first.ActivationCode}), http.StatusNotFound, "invalid_activation_code")
	wantStatus(t, c.Post(completePath(id), completeBody(t, p, f.E.Now())), http.StatusNotFound)

	f.E.Advance(72*time.Hour + time.Second)
	wantError(t, c.Post(activationStartPath, map[string]any{"activation_code": again.ActivationCode}), http.StatusNotFound, "invalid_activation_code")
	f.C.login(f.P, "/")
	last := decodeInvitation(t, f.C.Post(invitationPath(tc.ID), nil), http.StatusOK)
	tc.comeBack(last.ActivationCode)
	f.oneAudit("user", "reactivation_started")
	f.oneAudit("user", "reactivated")
}
