package apitest

// Step-up for sensitive operations (fetta-2 §4.2, §7).

import (
	"net/http"
	"testing"
	"time"
)

// sensitiveCalls returns the 🔐 requests with valid bodies for a fixture with
// an initiative and three credentials (one call per credential, so that a
// successful call does not hide another).
func sensitiveCalls(t *testing.T, f *Fixture, ini Initiative, k *InitKeys, s []*CredSecret) map[string]func() *Response {
	repl, _ := k.credInput(t, s[2].StudentID, true)
	delete(repl, "student_id")
	return map[string]func() *Response{
		"export": func() *Response {
			return f.C.Post(exportPath(ini.ID), map[string]any{"reason": "platform_provisioning"})
		},
		"print": func() *Response {
			return f.C.Post(printPath(ini.ID), map[string]any{"credential_ids": []string{s[0].ID}})
		},
		"password": func() *Response {
			return f.C.Post(credPath(s[0].ID)+"/password", pwdBody(t, k.Key, genPassword(t)))
		},
		"revoke": func() *Response {
			return f.C.Post(credPath(s[1].ID)+"/revoke", map[string]any{"reason": "Prova"})
		},
		"replace": func() *Response {
			return f.C.Post(credPath(s[2].ID)+"/replace", repl)
		},
	}
}

func TestStepUp_RequiredAfter15MinutesSessionStillValid(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	students := f.newStudents(4)
	s := f.generate(ini, k, students[0], students[1], students[2])
	authTime := f.C.session().AuthTime

	// Exactly 15 minutes after auth_time: still allowed.
	f.E.SetTime(authTime.Add(15 * time.Minute))
	f.exportOK(ini.ID, map[string]any{"reason": "audit"})

	f.E.SetTime(authTime.Add(16 * time.Minute))
	for name, call := range sensitiveCalls(t, f, ini, k, s) {
		r := call()
		if r.Status != http.StatusUnauthorized || r.Err().Error.Code != "step_up_required" {
			t.Errorf("%s after 16 min = %d %s, want 401 step_up_required", name, r.Status, r.Body)
		}
	}
	// Nothing happened.
	for _, it := range f.listCredentials(ini.ID) {
		if it.Status != "active" || it.Printed {
			t.Errorf("credential %+v changed by refused calls", it)
		}
	}
	if n := len(f.E.consultations()); n != 1 {
		t.Errorf("consultation rows = %d, want 1 (only the export at 15 min)", n)
	}
	// The session is still valid for everything else.
	sess := f.C.session()
	if !sess.AuthTime.Equal(authTime) {
		t.Errorf("auth_time changed: %s → %s", authTime, sess.AuthTime)
	}
	f.getInitiative(ini.ID)
	f.listInitiatives(f.Year.ID)
	f.listCredentials(ini.ID)
	f.notices()
	f.C.meKeysInitiatives()
	f.generate(ini, k, students[3])
	wantStatus(t, f.C.Put(iniPath(ini.ID), updateBody(ini)), http.StatusOK)
	f.suspend(ini.ID)
	f.resume(ini.ID)
	other, _ := f.createInitiative(withField("name", "Creata dopo 16 minuti"))
	if other.ID == "" {
		t.Error("creation failed")
	}
}

func TestStepUp_CheckedBeforeValidation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	s := f.generate(ini, k, f.newStudents(1)...)
	f.E.Advance(16 * time.Minute)
	for path, body := range map[string]any{
		exportPath(ini.ID):              map[string]any{"reason": "nope"},
		printPath(ini.ID):               map[string]any{},
		credPath(s[0].ID) + "/password": map[string]any{},
		credPath(s[0].ID) + "/revoke":   map[string]any{"reason": ""},
		credPath(s[0].ID) + "/replace":  map[string]any{},
	} {
		wantError(t, f.C.Post(path, body), http.StatusUnauthorized, "step_up_required")
	}
	// The session (role) check still comes first.
	anon := f.E.newClient()
	wantError(t, anon.Post(exportPath(ini.ID), map[string]any{"reason": "nope"}), http.StatusUnauthorized, "unauthenticated")
}

func TestStepUp_ReloginWithBearerReplacesSession(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	f.generate(ini, k, f.newStudents(1)...)
	f.E.Advance(16 * time.Minute)
	wantError(t, f.C.Post(exportPath(ini.ID), map[string]any{"reason": "audit"}), http.StatusUnauthorized, "step_up_required")

	old := f.C.Token
	f.C.stepUpLogin(f.P)
	if f.C.Token == old {
		t.Fatal("step-up returned the same token")
	}
	sess := f.C.session()
	if absDur(sess.AuthTime.Sub(f.E.Now())) > time.Second {
		t.Errorf("auth_time after step-up = %s, want ≈ %s", sess.AuthTime, f.E.Now())
	}
	d := f.exportOK(ini.ID, map[string]any{"reason": "audit"})
	if len(d.Rows) != 1 {
		t.Errorf("rows = %d", len(d.Rows))
	}
	// The old session was closed and replaced.
	oldC := f.E.newClient()
	oldC.Token = old
	wantError(t, oldC.Get("/auth/session"), http.StatusUnauthorized, "unauthenticated")
	wantError(t, oldC.Get(iniPath(ini.ID)), http.StatusUnauthorized, "unauthenticated")
}

func TestStepUp_LoginWithoutBearerKeepsOtherSession(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, _ := f.createInitiative()
	f.E.Advance(16 * time.Minute)
	c2 := f.E.newClient()
	c2.stepUpLogin(f.P)
	// The first session is untouched (still valid, still too old for 🔐).
	f.getInitiative(ini.ID)
	wantError(t, f.C.Post(exportPath(ini.ID), map[string]any{"reason": "audit"}), http.StatusUnauthorized, "step_up_required")
	wantStatus(t, c2.Post(exportPath(ini.ID), map[string]any{"reason": "audit"}), http.StatusOK)
}

func TestStepUp_InvalidBearerOnCallbackIsIgnored(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, _ := f.createInitiative()
	f.E.Advance(16 * time.Minute)
	c2 := f.E.newClient()
	id := c2.authorize(c2.loginURL("/", true))
	wantStatus(t, c2.challenge(id, f.P.Username), http.StatusOK)
	r := c2.submitLogin(id, f.P.Username, f.P.AuthSecret, c2.freshTOTP(f.P))
	f.P.lastStep = f.E.Now().Unix() / 30
	code, state := c2.authCode(redirectTo(t, r, id))
	cb := c2.Raw(http.MethodPost, "/auth/callback", mustJSON(t, map[string]any{"code": code, "state": state}),
		map[string]string{"Authorization": "Bearer " + b64(randBytes(t, 32))})
	c2.acceptSession(cb)
	// The fixture's session is unaffected.
	f.getInitiative(ini.ID)
	wantStatus(t, c2.Post(exportPath(ini.ID), map[string]any{"reason": "audit"}), http.StatusOK)
}
