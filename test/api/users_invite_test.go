package apitest

// US-04 and US-05: listing, inviting and activating users (fetta-3 §4.2).

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestUserList_PrincipalAndInvitedUser(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.E.Advance(time.Second)
	inv := f.invite("  Adalgisa ", " Bianchini  ", "teacher")
	f.E.Advance(time.Second)
	inv2 := f.invite("Bruno", "Abatelli", "principal")

	r := f.C.Get(usersPath)
	wantStatus(t, r, http.StatusOK)
	if _, ok := jsonKeys(t, r.Body)["items"]; !ok {
		t.Fatalf("list is not {items}: %s", r.Body)
	}
	users := decodeItems[User](t, r)
	if len(users) != 3 || users[0].ID != f.UserID || users[1].ID != inv.User.ID || users[2].ID != inv2.User.ID {
		t.Fatalf("users = %+v, want the principal and the two invited users by created_at", users)
	}
	p := users[0]
	if p.Role != "principal" || p.Status != "active" || !strIs(p.Username, defaultUsername) ||
		!strIs(p.PublicKey, b64(f.P.PublicKey)) || p.ActivatedAt == nil || p.LockedUntil != nil ||
		p.InvitationExpiresAt != nil || !p.HasRegistryKey || !equalStrings(p.SchoolYearIDs, []string{f.Year.ID}) {
		t.Errorf("principal = %+v", p)
	}
	u := users[1]
	if u.FirstName != "Adalgisa" || u.LastName != "Bianchini" || u.Role != "teacher" || u.Status != "invited" {
		t.Errorf("invited user = %+v, want trimmed names, teacher, invited", u)
	}
	if u.Username != nil || u.PublicKey != nil || u.KeyAttestation != nil || u.ActivatedAt != nil || u.LockedUntil != nil {
		t.Errorf("invited user has values that make no sense yet: %+v", u)
	}
	if u.InvitationExpiresAt == nil || !u.InvitationExpiresAt.Equal(inv.ExpiresAt) || u.HasRegistryKey || u.SchoolYearIDs == nil || len(u.SchoolYearIDs) != 0 {
		t.Errorf("invited user = %+v", u)
	}
	if users[2].Role != "principal" {
		t.Errorf("second invited user role = %s", users[2].Role)
	}
	// Never secrets.
	for _, item := range decodeItems[map[string]any](t, r) {
		for key := range item {
			for _, bad := range []string{"totp", "hash", "private", "salt", "secret", "code", "argon2"} {
				if strings.Contains(key, bad) {
					t.Errorf("user list has the key %q", key)
				}
			}
		}
	}
	if bytes.Contains(r.Body, []byte(inv.ActivationCode)) {
		t.Error("user list contains an activation code")
	}
}

func TestUserInvite_CodeExpiryAndAudit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	inv := f.invite("Adalgisa", "Bianchini", "teacher")
	if want := f.E.Now().Add(72 * time.Hour); !inv.ExpiresAt.Equal(want) {
		t.Errorf("expires_at = %s, want %s", inv.ExpiresAt, want)
	}
	if inv.User.Status != "invited" || inv.User.FirstName != "Adalgisa" {
		t.Errorf("user = %+v", inv.User)
	}
	f.E.assertNotInDB("activation code", []byte(inv.ActivationCode))

	rows := auditRowsFor(f.E.auditRows(), "user", "invited")
	if len(rows) != 2 { // the first one is the principal, from POST /setup
		t.Fatalf("user/invited rows = %d, want 2", len(rows))
	}
	f.wantActorPrincipal(&rows[1]) // also checks school_year_id
	f.wantRecordHMAC(&rows[1], inv.User.ID)
	f.assertLogsWithout(map[string][]byte{"first name": []byte("Adalgisa"), "last name": []byte("Bianchini")})
	f.wantAuditOK()
}

func TestUserInvite_CodeValidFor72Hours(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	inv := f.invite("Adalgisa", "Bianchini", "teacher")
	c := f.E.newClient()
	f.E.Advance(72*time.Hour - time.Minute)
	if st := c.startActivation(inv.ActivationCode); st.User.Role != "teacher" || st.User.LastName != "Bianchini" {
		t.Errorf("activation user = %+v", st.User)
	}
	f.E.Advance(2 * time.Minute)
	wantError(t, c.Post("/api/v1/activation/start", map[string]any{"activation_code": inv.ActivationCode}),
		http.StatusNotFound, "invalid_activation_code")
	// The user is still invited: a new code can be issued.
	f.C.login(f.P, "/")
	if u := f.user(inv.User.ID); u.Status != "invited" {
		t.Errorf("status = %s, want invited", u.Status)
	}
	again := decodeInvitation(t, f.C.Post(invitationPath(inv.User.ID), nil), http.StatusOK)
	c.startActivation(again.ActivationCode)
}

func TestUserInvite_Validation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for _, tc := range []struct {
		field string
		value any
	}{
		{"first_name", nil}, {"first_name", ""}, {"first_name", "   "}, {"first_name", repeatStr("a", 101)},
		{"last_name", nil}, {"last_name", ""}, {"last_name", " \t "}, {"last_name", repeatStr("à", 101)},
		{"role", nil}, {"role", ""}, {"role", "admin"}, {"role", "Teacher"},
	} {
		body := inviteBody("Adalgisa", "Bianchini", "teacher")
		if tc.value == nil {
			delete(body, tc.field)
		} else {
			body[tc.field] = tc.value
		}
		wantFieldError(t, f.C.Post(usersPath, body), tc.field)
	}
	if n := len(f.listUsers()); n != 1 {
		t.Fatalf("users = %d after invalid invitations, want 1", n)
	}
	// 100 characters after trim, counted as Unicode characters.
	f.invite(" "+repeatStr("à", 100)+" ", repeatStr("b", 100), "teacher")
}

func TestUserActivation_TeacherLogsIn(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	s := tc.C.session()
	if s.User.ID != tc.ID || s.User.Role != "teacher" || s.User.Username != tc.P.Username || s.User.LastName != "Bianchini" {
		t.Errorf("teacher session = %+v", s.User)
	}
	u := f.user(tc.ID)
	if u.Status != "active" || !strIs(u.Username, tc.P.Username) || !strIs(u.PublicKey, b64(tc.P.PublicKey)) ||
		u.ActivatedAt == nil || u.InvitationExpiresAt != nil || u.KeyAttestation != nil || u.HasRegistryKey || len(u.SchoolYearIDs) != 0 {
		t.Errorf("activated teacher = %+v", u)
	}
	// Without a delivery the teacher holds no key.
	k := tc.C.myKeys()
	if k.RegistryKey != nil || len(k.SchoolYears) != 0 || k.PublicKey != b64(tc.P.PublicKey) {
		t.Errorf("me/keys before the delivery = %+v", k)
	}
	if m := tc.C.meKeysInitiatives(); len(m) != 0 {
		t.Errorf("me/keys initiatives = %v", m)
	}
}

func TestUserActivation_UsernameTakenByAnotherUser(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	inv := f.invite("Adalgisa", "Bianchini", "teacher")
	c := f.E.newClient()
	id, p, _ := c.prepareActivation(inv.ActivationCode, defaultUsername)
	wantError(t, c.Post(completePath(id), completeBody(t, p, f.E.Now())), http.StatusConflict, "username_taken")
}

func TestUserInvitation_RenewalInvalidatesCodesAndActivations(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	inv := f.invite("Adalgisa", "Bianchini", "teacher")
	c := f.E.newClient()
	id, p, _ := c.prepareActivation(inv.ActivationCode, "a.bianchini")

	f.E.Advance(time.Minute)
	again := decodeInvitation(t, f.C.Post(invitationPath(inv.User.ID), nil), http.StatusOK)
	if again.ActivationCode == inv.ActivationCode {
		t.Fatal("renewal returned the same code")
	}
	if want := f.E.Now().Add(72 * time.Hour); !again.ExpiresAt.Equal(want) {
		t.Errorf("expires_at = %s, want %s", again.ExpiresAt, want)
	}
	if again.User.ID != inv.User.ID || again.User.Status != "invited" ||
		again.User.InvitationExpiresAt == nil || !again.User.InvitationExpiresAt.Equal(again.ExpiresAt) {
		t.Errorf("user = %+v", again.User)
	}

	// The old code and the activation started with it are dead.
	wantError(t, c.Post("/api/v1/activation/start", map[string]any{"activation_code": inv.ActivationCode}),
		http.StatusNotFound, "invalid_activation_code")
	wantStatus(t, c.Post(totpPath(id), map[string]any{"username": "a.bianchini"}), http.StatusNotFound)
	wantStatus(t, c.Post(completePath(id), completeBody(t, p, f.E.Now())), http.StatusNotFound)
	if u := f.user(inv.User.ID); u.Status != "invited" {
		t.Fatalf("status = %s after a dead activation, want invited", u.Status)
	}

	row := f.oneAudit("user", "invitation_renewed")
	f.wantActorPrincipal(row) // also checks school_year_id
	f.wantRecordHMAC(row, inv.User.ID)
	f.E.assertNotInDB("renewed activation code", []byte(again.ActivationCode))

	// A second renewal kills the second code too; the last one works.
	last := decodeInvitation(t, f.C.Post(invitationPath(inv.User.ID), nil), http.StatusOK)
	wantError(t, c.Post("/api/v1/activation/start", map[string]any{"activation_code": again.ActivationCode}),
		http.StatusNotFound, "invalid_activation_code")
	id, p, _ = c.prepareActivation(last.ActivationCode, "a.bianchini")
	wantStatus(t, c.Post(completePath(id), completeBody(t, p, f.E.Now())), http.StatusNoContent)
	if u := f.user(inv.User.ID); u.Status != "active" {
		t.Errorf("status = %s, want active", u.Status)
	}
}

func TestUserInvitation_OnlyForInvitedUsers(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	wantError(t, f.C.Post(invitationPath(tc.ID), nil), http.StatusConflict, "user_not_invited")
	wantError(t, f.C.Post(invitationPath(f.UserID), nil), http.StatusConflict, "user_not_invited")
	inv := f.invite("Bruno", "Abatelli", "teacher")
	wantStatus(t, f.C.Post(revokeUserPath(inv.User.ID), reasonBody("Invito errato")), http.StatusNoContent)
	wantError(t, f.C.Post(invitationPath(inv.User.ID), nil), http.StatusConflict, "user_not_invited")
	wantError(t, f.C.Post(invitationPath(newUUID(t)), nil), http.StatusNotFound, "not_found")
	if n := countAudit(f.E.auditRows(), "user", "invitation_renewed"); n != 0 {
		t.Errorf("user/invitation_renewed rows = %d, want 0", n)
	}
}

func TestUserInvite_SecondPrincipalManagesUsers(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ds := f.newUser("Bruno", "Abatelli", "principal")
	if s := ds.C.session(); s.User.Role != "principal" {
		t.Fatalf("role = %s", s.User.Role)
	}
	decodeInvitation(t, ds.C.Post(usersPath, inviteBody("Adalgisa", "Bianchini", "teacher")), http.StatusCreated)
	rows := auditRowsFor(f.E.auditRows(), "user", "invited")
	wantActor(t, &rows[len(rows)-1], ds.ID, "principal")
}

func TestUserRoutes_RequireSession(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, _ := f.createInitiative()
	anon := f.E.newClient()
	id := f.UserID
	for _, r := range []*Response{
		anon.Get(usersPath),
		anon.Post(usersPath, inviteBody("Adalgisa", "Bianchini", "teacher")),
		anon.Post(invitationPath(id), nil),
		anon.Post(revokeUserPath(id), reasonBody("Prova")),
		anon.Put(accessKeysPath(id), map[string]any{}),
		anon.Get(lockNoticesPath),
		anon.Post(lockNoticesPath+"/ack", nil),
		anon.Get(grantsPath(ini.ID)),
		anon.Put(grantPath(ini.ID, id), map[string]any{}),
		anon.Post(revokeGrantPath(ini.ID, id), reasonBody("Prova")),
		anon.Post(grantsPath(ini.ID)+"/review", nil),
		anon.lookup(studentLookupBody("audit", ini.ID, newUUID(t))),
	} {
		if r.Status != http.StatusUnauthorized || r.Err().Error.Code != "unauthenticated" {
			t.Errorf("%s %s = %d %s, want 401 unauthenticated", r.Method, r.URL.Path, r.Status, r.Body)
		}
	}
	if n := len(f.E.consultations()); n != 0 {
		t.Errorf("consultation rows = %d after anonymous calls, want 0", n)
	}
}
