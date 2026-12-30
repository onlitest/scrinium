package apitest

// US-08: revoking an account (fetta-3 §4.2).

import (
	"bytes"
	"net/http"
	"testing"
	"time"
)

func TestUserRevoke_DeletesKeysGrantsAndSessions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	other := f.readyTeacher("Bruno", "Abatelli")
	f.grantAll(ini, k, tc)
	f.grantAll(ini, k, other)
	for _, table := range userTables {
		if n := f.E.userRows(table, tc.ID); n != 1 {
			t.Fatalf("%s rows before the revocation = %d, want 1", table, n)
		}
	}

	const reason = "Trasferimento ad altro istituto"
	r := f.C.Post(revokeUserPath(tc.ID), reasonBody("  "+reason+" "))
	wantStatus(t, r, http.StatusNoContent)

	for _, table := range userTables {
		if n := f.E.userRows(table, tc.ID); n != 0 {
			t.Errorf("%s rows after the revocation = %d, want 0", table, n)
		}
		if n := f.E.userRows(table, other.ID); n != 1 {
			t.Errorf("%s rows of another user = %d, want 1", table, n)
		}
	}
	u := f.user(tc.ID)
	if u.Status != "revoked" || u.HasRegistryKey || len(u.SchoolYearIDs) != 0 || u.LockedUntil != nil || u.InvitationExpiresAt != nil {
		t.Errorf("revoked user = %+v", u)
	}
	if g := f.grantOf(ini.ID, tc.ID); g != nil {
		t.Errorf("grant still listed: %+v", g)
	}
	// Immediate effect on the open session; the other teacher is unaffected.
	wantError(t, tc.C.Get("/auth/session"), http.StatusUnauthorized, "unauthenticated")
	wantError(t, tc.C.Get("/api/v1/me/keys"), http.StatusUnauthorized, "unauthenticated")
	wantStatus(t, other.C.Get(iniPath(ini.ID)), http.StatusOK)

	row := f.oneAudit("user", "revoked")
	f.wantActorPrincipal(row) // also checks school_year_id
	f.wantRecordHMAC(row, tc.ID)
	f.wantAfterContains(row, reason)
	f.assertLogsWithout(map[string][]byte{"first name": []byte("Adalgisa"), "last name": []byte("Bianchini")})
	f.wantAuditOK()
}

func TestUserRevoke_LoginLooksLikeUnknownUser(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	wantStatus(t, f.C.Post(revokeUserPath(tc.ID), reasonBody("Fine incarico")), http.StatusNoContent)

	c := f.E.newClient()
	unknown := c.submitLogin(c.startLogin("/"), "nessuno.qui", newAuthSecret(t), "000000")
	wantError(t, unknown, http.StatusUnauthorized, "invalid_credentials")
	id := c.startLogin("/")
	wantStatus(t, c.challenge(id, tc.P.Username), http.StatusOK)
	// More than five attempts: never 423, the account does not become locked.
	for i := 0; i < 7; i++ {
		r := f.E.tryLogin(tc.P)
		wantError(t, r, http.StatusUnauthorized, "invalid_credentials")
		if !bytes.Equal(r.Body, unknown.Body) {
			t.Fatalf("login of a revoked user = %s, want the same body as an unknown user %s", r.Body, unknown.Body)
		}
	}
	if u := f.user(tc.ID); u.Status != "revoked" {
		t.Errorf("status = %s, want revoked", u.Status)
	}
	if n := f.lockNotices(); len(n) != 0 {
		t.Errorf("lock notices = %+v, want none", n)
	}
}

func TestUserRevoke_UsernameStaysTakenAndPersonCanBeInvitedAgain(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	wantStatus(t, f.C.Post(revokeUserPath(tc.ID), reasonBody("Fine incarico")), http.StatusNoContent)

	inv := f.invite("Adalgisa", "Bianchini", "teacher")
	if inv.User.ID == tc.ID {
		t.Fatal("the new invitation reuses the revoked account")
	}
	c := f.E.newClient()
	id, p, _ := c.prepareActivation(inv.ActivationCode, tc.P.Username)
	wantError(t, c.Post(completePath(id), completeBody(t, p, f.E.Now())), http.StatusConflict, "username_taken")
	p.Username = "ada.nuova"
	f.E.Advance(30 * time.Second)
	wantStatus(t, c.Post(completePath(id), completeBody(t, p, f.E.Now())), http.StatusNoContent)
}

func TestUserRevoke_InvitedUserCodesAndActivationsDie(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	inv := f.invite("Adalgisa", "Bianchini", "teacher")
	c := f.E.newClient()
	id, p, _ := c.prepareActivation(inv.ActivationCode, "a.bianchini")
	wantStatus(t, f.C.Post(revokeUserPath(inv.User.ID), reasonBody("Invito errato")), http.StatusNoContent)
	wantError(t, c.Post("/api/v1/activation/start", map[string]any{"activation_code": inv.ActivationCode}),
		http.StatusNotFound, "invalid_activation_code")
	wantStatus(t, c.Post(completePath(id), completeBody(t, p, f.E.Now())), http.StatusNotFound)
	if u := f.user(inv.User.ID); u.Status != "revoked" || u.InvitationExpiresAt != nil {
		t.Errorf("user = %+v, want revoked without invitation", u)
	}
}

func TestUserRevoke_LockedUser(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	f.E.lockByLogin(tc.P)
	wantStatus(t, f.C.Post(revokeUserPath(tc.ID), reasonBody("Fine incarico")), http.StatusNoContent)
	wantError(t, f.E.tryLogin(tc.P), http.StatusUnauthorized, "invalid_credentials")
	// The end of the old lock does not bring the account back.
	f.relogin(f.E.Now().Add(31 * time.Minute))
	wantError(t, f.E.tryLogin(tc.P), http.StatusUnauthorized, "invalid_credentials")
	if u := f.user(tc.ID); u.Status != "revoked" || u.LockedUntil != nil {
		t.Errorf("user = %+v, want revoked", u)
	}
}

func TestUserRevoke_Conflicts(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	wantError(t, f.C.Post(revokeUserPath(f.UserID), reasonBody("Prova")), http.StatusConflict, "cannot_revoke_self")
	f.C.session()

	ds := f.newUser("Bruno", "Abatelli", "principal")
	wantStatus(t, f.C.Post(revokeUserPath(ds.ID), reasonBody("Fine incarico")), http.StatusNoContent)
	wantError(t, f.C.Post(revokeUserPath(ds.ID), reasonBody("Di nuovo")), http.StatusConflict, "already_revoked")
	wantError(t, f.C.Post(revokeUserPath(newUUID(t)), reasonBody("Prova")), http.StatusNotFound, "not_found")
	f.oneAudit("user", "revoked")
}

func TestUserRevoke_ReasonAndStepUp(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	for _, body := range []map[string]any{{}, reasonBody(""), reasonBody("   "), reasonBody(repeatStr("x", 501))} {
		wantFieldError(t, f.C.Post(revokeUserPath(tc.ID), body), "reason")
	}
	f.E.Advance(16 * time.Minute)
	// The step-up comes before the validation.
	wantError(t, f.C.Post(revokeUserPath(tc.ID), map[string]any{}), http.StatusUnauthorized, "step_up_required")
	wantError(t, f.C.Post(revokeUserPath(tc.ID), reasonBody("Prova")), http.StatusUnauthorized, "step_up_required")
	if u := f.user(tc.ID); u.Status != "active" {
		t.Fatalf("status = %s after refused revocations, want active", u.Status)
	}
	// An expired step-up elsewhere than the lookup is not a denied attempt.
	if n := len(f.E.attempts(f.UserID)); n != 0 {
		t.Errorf("consultation rows = %d, want 0", n)
	}
	f.C.stepUpLogin(f.P)
	wantStatus(t, f.C.Post(revokeUserPath(tc.ID), reasonBody(repeatStr("è", 500))), http.StatusNoContent)
}
