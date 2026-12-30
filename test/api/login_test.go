package apitest

import (
	"bytes"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// activated returns an env with an active principal and no session.
func activated(t *testing.T) (*Env, *Client, *Principal) {
	t.Helper()
	e := newEnv(t)
	c := e.newClient()
	p := c.activate(c.doSetup())
	return e, c, p
}

// loginToStep5 runs steps 1–5 for p and returns code and state.
func (c *Client) loginToStep5(p *Principal, returnTo string) (code, state string) {
	c.t.Helper()
	id := c.startLogin(returnTo)
	r := c.submitLogin(id, p.Username, p.AuthSecret, c.freshTOTP(p))
	p.lastStep = c.env.Now().Unix() / 30
	return c.authCode(redirectTo(c.t, r, id))
}

// callbackCodes are the error codes of POST /auth/callback (spec §3.2).
var callbackCodes = map[string]bool{
	"invalid_state": true, "token_invalid": true, "mfa_required": true,
	"unknown_user": true, "access_denied": true,
}

func TestLogin_StartReturnsAuthorizeURLWithPKCE(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.newClient()
	// The request body is optional.
	r := c.Raw(http.MethodPost, "/auth/login", nil, nil)
	wantStatus(t, r, http.StatusOK)
	if loc := r.Header.Get("Location"); loc != "" {
		t.Errorf("POST /auth/login sets Location %q, want a JSON body only", loc)
	}
	var out struct {
		AuthorizeURL string `json:"authorize_url"`
	}
	r.JSON(t, &out)
	u := resolveURL(t, out.AuthorizeURL)
	if u.Host != "scrinium.test" || u.Path != "/oidc/authorize" {
		t.Fatalf("authorize_url = %q, want /oidc/authorize?…", out.AuthorizeURL)
	}
	q := u.Query()
	if q.Get("code_challenge_method") != "S256" {
		t.Errorf("code_challenge_method = %q, want S256", q.Get("code_challenge_method"))
	}
	for _, k := range []string{"code_challenge", "state", "nonce", "client_id", "redirect_uri"} {
		if q.Get(k) == "" {
			t.Errorf("authorize URL without %s: %s", k, u)
		}
	}
	if q.Get("redirect_uri") != publicURL+"/auth/callback" {
		t.Errorf("redirect_uri = %q, want %s/auth/callback", q.Get("redirect_uri"), publicURL)
	}
	if q.Has("max_age") {
		t.Errorf("max_age without step_up: %s", u)
	}
	// Each start has its own state, nonce and challenge.
	u2 := c.loginURL("/", false)
	for _, k := range []string{"state", "nonce", "code_challenge"} {
		if u2.Query().Get(k) == q.Get(k) {
			t.Errorf("%s repeated across two logins", k)
		}
	}
}

func TestLogin_StepUpAddsMaxAge(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	u := e.newClient().loginURL("/", true)
	if got := u.Query().Get("max_age"); got != "900" {
		t.Fatalf("max_age = %q, want 900 with step_up", got)
	}
}

func TestLogin_HappyPathCreatesSession(t *testing.T) {
	t.Parallel()
	e, c, p := activated(t)
	res := c.login(p, "")
	if res.ReturnTo != "/" {
		t.Errorf("return_to = %q, want /", res.ReturnTo)
	}
	if want := e.Now().Add(30 * time.Minute); absDur(res.ExpiresAt.Sub(want)) > time.Second {
		t.Errorf("callback expires_at = %s, want %s", res.ExpiresAt, want)
	}
	s := c.session()
	if s.User.ID == "" || s.User.Username != defaultUsername || s.User.Role != "principal" {
		t.Errorf("session user = %+v", s.User)
	}
	if s.User.FirstName != principalFirst || s.User.LastName != principalLast {
		t.Errorf("session user names = %+v", s.User)
	}
	if s.School.ID == "" || s.School.Code != schoolCode || s.School.Name != schoolName {
		t.Errorf("session school = %+v", s.School)
	}
	if d := s.AuthTime.Sub(e.Now()); d > time.Second || d < -time.Second {
		t.Errorf("auth_time = %s, want ≈ %s", s.AuthTime, e.Now())
	}
	if want := e.Now().Add(30 * time.Minute); absDur(s.ExpiresAt.Sub(want)) > time.Second {
		t.Errorf("expires_at = %s, want %s (idle timeout)", s.ExpiresAt, want)
	}
	wantAudit(t, e.auditRows(), "auth", "login_succeeded")
}

func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func TestLogin_StepsAnswerJSONWithoutRedirects(t *testing.T) {
	t.Parallel()
	_, c, p := activated(t)
	authz := c.loginURL("/studenti", false)
	id := c.authorize(authz)
	r := c.submitLogin(id, p.Username, p.AuthSecret, c.freshTOTP(p))
	rt := redirectTo(t, r, id)
	code, state := c.authCode(rt)
	if state != authz.Query().Get("state") {
		t.Errorf("state from the provider = %q, want the one in authorize_url %q", state, authz.Query().Get("state"))
	}
	r = c.callback(code, state)
	res := c.acceptSession(r)
	if res.ReturnTo != "/studenti" {
		t.Errorf("return_to = %q, want /studenti", res.ReturnTo)
	}
	for _, x := range c.Log {
		if x.Status >= 300 && x.Status < 400 {
			t.Errorf("%s %s answered %d with Accept: application/json", x.Method, x.URL, x.Status)
		}
		if loc := x.Header.Get("Location"); loc != "" {
			t.Errorf("%s %s sets Location %q", x.Method, x.URL, loc)
		}
	}
}

func TestLogin_SessionTokenFormat(t *testing.T) {
	t.Parallel()
	e, c, p := activated(t)
	res := c.login(p, "/")
	tok := res.SessionToken
	// 256 bits in base64url without padding is at least 43 characters.
	if len(tok) < 43 {
		t.Errorf("session_token length = %d, want >= 43 (256 bits base64url)", len(tok))
	}
	for _, ch := range tok {
		if !(ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '-' || ch == '_') {
			t.Fatalf("session_token %q is not base64url", tok)
		}
	}
	if raw := unb64(t, strings.TrimRight(tok, "=")); len(raw) < 32 {
		t.Errorf("session_token decodes to %d bytes, want >= 32", len(raw))
	}
	// A second login gives a different token.
	c2 := e.newClient()
	if res2 := c2.login(p, "/"); res2.SessionToken == tok {
		t.Error("two logins returned the same session token")
	}
}

func TestLogin_SessionTokenNotStoredInClear(t *testing.T) {
	t.Parallel()
	e, c, p := activated(t)
	res := c.login(p, "/")
	c.session()
	c.Post("/api/v1/audit/verify", nil)
	e.assertNotInDB("session token", []byte(res.SessionToken))
	e.assertNotInDB("session token bytes", unb64(t, strings.TrimRight(res.SessionToken, "=")))
	for _, row := range e.auditRows() {
		for _, b := range [][]byte{row.BeforeData, row.AfterData} {
			if bytes.Contains(b, []byte(res.SessionToken)) {
				t.Errorf("audit row %d contains the session token", row.Seq)
			}
		}
	}
}

func TestLogin_ReturnToHonoredForSameOriginPaths(t *testing.T) {
	t.Parallel()
	_, c, p := activated(t)
	if res := c.login(p, "/studenti"); res.ReturnTo != "/studenti" {
		t.Fatalf("return_to = %q, want /studenti", res.ReturnTo)
	}
}

func TestLogin_ReturnToIgnoredForOtherOrigins(t *testing.T) {
	t.Parallel()
	for _, rt := range []string{"//evil.example", "https://evil.example", "https://evil.example/studenti", "evil"} {
		_, c, p := activated(t)
		if res := c.login(p, rt); res.ReturnTo != "/" {
			t.Errorf("return_to %q: callback return_to = %q, want /", rt, res.ReturnTo)
		}
	}
}

func TestLogin_AuthorizeWithJSONReturnsAuthRequest(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.newClient()
	if id := c.startLogin("/"); id == "" {
		t.Fatal("empty auth request")
	}
}

func TestLogin_AuthorizeWithoutAcceptJSONRedirects(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.newClient()
	authz := c.loginURL("/", false)
	for _, accept := range []string{"", "text/html"} {
		r := c.Raw(http.MethodGet, authz.String(), nil, map[string]string{"Accept": accept})
		wantStatus(t, r, http.StatusFound)
		login := r.Location(t)
		if login.Path != "/login" || login.Query().Get("auth_request") == "" {
			t.Fatalf("Accept %q: authorize redirect = %s, want /login?auth_request=…", accept, login)
		}
		// The auth request is a real one.
		wantStatus(t, c.challenge(login.Query().Get("auth_request"), "nessuno.qui"), http.StatusOK)
	}
}

func TestLogin_InvalidAuthorizeRequestIsNotRedirected(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.newClient()
	authz := c.loginURL("/", false)
	edits := map[string]func(q url.Values){
		"unknown client":     func(q url.Values) { q.Set("client_id", "sconosciuto") },
		"wrong redirect_uri": func(q url.Values) { q.Set("redirect_uri", "https://evil.example/auth/callback") },
		"missing PKCE":       func(q url.Values) { q.Del("code_challenge"); q.Del("code_challenge_method") },
	}
	for name, edit := range edits {
		q := authz.Query()
		edit(q)
		u := *authz
		u.RawQuery = q.Encode()
		for _, accept := range []string{"application/json", ""} {
			r := c.Raw(http.MethodGet, u.String(), nil, map[string]string{"Accept": accept})
			if loc := r.Header.Get("Location"); loc != "" {
				t.Errorf("%s (Accept %q): redirected to %q", name, accept, loc)
			}
			if r.Status != http.StatusBadRequest {
				t.Errorf("%s (Accept %q): status %d, want 400; body %s", name, accept, r.Status, r.Body)
				continue
			}
			if accept != "" {
				if code := r.Err().Error.Code; code != "invalid_request" {
					t.Errorf("%s: error code %q, want invalid_request", name, code)
				}
			}
		}
	}
}

func TestLogin_AuthorizeCallbackWithoutAcceptJSONRedirects(t *testing.T) {
	t.Parallel()
	_, c, p := activated(t)
	id := c.startLogin("/studenti")
	rt := redirectTo(t, c.submitLogin(id, p.Username, p.AuthSecret, c.freshTOTP(p)), id)
	r := c.Raw(http.MethodGet, rt, nil, map[string]string{"Accept": ""})
	wantStatus(t, r, http.StatusFound)
	cb := r.Location(t)
	if !strings.HasPrefix(cb.String(), publicURL+"/auth/callback?") {
		t.Fatalf("authorize callback redirected to %s, want %s/auth/callback?…", cb, publicURL)
	}
	code, state := cb.Query().Get("code"), cb.Query().Get("state")
	if code == "" || state == "" {
		t.Fatalf("callback URL without code/state: %s", cb)
	}
	// The code and state of the redirect are accepted by POST /auth/callback.
	if res := c.acceptSession(c.callback(code, state)); res.ReturnTo != "/studenti" {
		t.Errorf("return_to = %q, want /studenti", res.ReturnTo)
	}
	c.session()
}

func TestLogin_AuthorizeCallbackBeforeLogin(t *testing.T) {
	t.Parallel()
	_, c, p := activated(t)
	id := c.startLogin("/")
	wantError(t, c.Get("/oidc/authorize/callback?id="+url.QueryEscape(id)), http.StatusNotFound, "unknown_auth_request")
	// After a failed attempt too.
	wantStatus(t, c.submitLogin(id, p.Username, newAuthSecret(t), c.freshTOTP(p)), http.StatusUnauthorized)
	wantError(t, c.Get("/oidc/authorize/callback?id="+url.QueryEscape(id)), http.StatusNotFound, "unknown_auth_request")
	wantError(t, c.Get("/oidc/authorize/callback?id=does-not-exist"), http.StatusNotFound, "unknown_auth_request")
	wantError(t, c.Get("/auth/session"), http.StatusUnauthorized, "unauthenticated")
}

func TestLogin_CallbackStateIsSingleUse(t *testing.T) {
	t.Parallel()
	_, c, p := activated(t)
	code, state := c.loginToStep5(p, "/")
	first := c.acceptSession(c.callback(code, state))

	c2 := c.env.newClient()
	r := c2.callback(code, state)
	wantError(t, r, http.StatusBadRequest, "invalid_state")
	if strings.Contains(string(r.Body), "session_token") {
		t.Errorf("replayed callback returned a session: %s", r.Body)
	}
	// The first session still works.
	c.Token = first.SessionToken
	c.session()
}

func TestLogin_CallbackStateExpiresAfterTenMinutes(t *testing.T) {
	t.Parallel()
	e, c, p := activated(t)

	// 9 minutes between step 1 and step 6: accepted.
	authz := c.loginURL("/", false)
	id := c.authorize(authz)
	e.Advance(9 * time.Minute)
	rt := redirectTo(t, c.submitLogin(id, p.Username, p.AuthSecret, c.freshTOTP(p)), id)
	p.lastStep = e.Now().Unix() / 30
	c.finishLogin(rt)

	// 11 minutes: invalid_state.
	c2 := e.newClient()
	code, state := c2.loginToStep5(p, "/")
	e.Advance(11 * time.Minute)
	wantError(t, c2.callback(code, state), http.StatusBadRequest, "invalid_state")
	c2.Token = ""
	wantError(t, c2.Get("/auth/session"), http.StatusUnauthorized, "unauthenticated")
}

func TestLogin_CallbackErrors(t *testing.T) {
	t.Parallel()
	e, c, p := activated(t)

	// Unknown state.
	wantError(t, c.callback("whatever", "unknown-state"), http.StatusBadRequest, "invalid_state")

	// Missing state.
	r := c.Post("/auth/callback", map[string]any{"code": "whatever"})
	wantStatus(t, r, http.StatusBadRequest)

	// Provider error instead of a code.
	state := c.loginURL("/", false).Query().Get("state")
	r = c.Post("/auth/callback", map[string]any{"state": state, "error": "access_denied"})
	wantError(t, r, http.StatusBadRequest, "access_denied")

	// Valid state, forged code.
	state = c.loginURL("/", false).Query().Get("state")
	r = c.callback("forged-code", state)
	wantStatus(t, r, http.StatusBadRequest)
	if code := r.Err().Error.Code; !callbackCodes[code] {
		t.Errorf("forged code: error %q, want one of the /login-error codes", code)
	}

	// Code of one login with the state of another.
	code, _ := c.loginToStep5(p, "/")
	otherState := c.loginURL("/", false).Query().Get("state")
	r = c.callback(code, otherState)
	wantStatus(t, r, http.StatusBadRequest)
	if code := r.Err().Error.Code; !callbackCodes[code] {
		t.Errorf("mismatched code/state: error %q, want one of the /login-error codes", code)
	}

	for _, x := range c.Log {
		if strings.Contains(string(x.Body), "session_token") {
			t.Errorf("%s %s returned a session token on failure: %s", x.Method, x.URL, x.Body)
		}
	}
	if c.Token != "" {
		t.Fatal("client got a token")
	}
	wantError(t, c.Get("/auth/session"), http.StatusUnauthorized, "unauthenticated")
	if n := countAudit(e.auditRows(), "auth", "login_succeeded"); n != 0 {
		t.Errorf("auth/login_succeeded rows = %d, want 0", n)
	}
}

func TestLogin_ChallengeReturnsActivationSalt(t *testing.T) {
	t.Parallel()
	_, c, p := activated(t)
	id := c.startLogin("/")
	r := c.challenge(id, p.Username)
	wantStatus(t, r, http.StatusOK)
	var out struct {
		Argon2 Argon2 `json:"argon2"`
	}
	r.JSON(t, &out)
	if out.Argon2 != p.Argon2 {
		t.Fatalf("challenge argon2 = %+v, want activation params %+v", out.Argon2, p.Argon2)
	}
	// Username lookup is case- and space-insensitive like at activation.
	r = c.challenge(id, " Q.VERCELLOTTI ")
	wantStatus(t, r, http.StatusOK)
	r.JSON(t, &out)
	if out.Argon2.Salt != p.Argon2.Salt {
		t.Errorf("challenge with uppercase username salt = %s, want %s", out.Argon2.Salt, p.Argon2.Salt)
	}
}

func TestLogin_ChallengeUnknownUserIsDeterministicFake(t *testing.T) {
	t.Parallel()
	_, c, p := activated(t)
	id := c.startLogin("/")
	get := func(user string) Argon2 {
		r := c.challenge(id, user)
		wantStatus(t, r, http.StatusOK)
		var out struct {
			Argon2 Argon2 `json:"argon2"`
		}
		r.JSON(t, &out)
		return out.Argon2
	}
	a1 := get("nessuno.qui")
	a2 := get("nessuno.qui")
	other := get("altro.utente")
	if len(unb64(t, a1.Salt)) != 16 {
		t.Errorf("fake salt length = %d, want 16", len(unb64(t, a1.Salt)))
	}
	if a1 != a2 {
		t.Errorf("fake params differ between calls: %+v vs %+v", a1, a2)
	}
	if a1.Salt == p.Argon2.Salt {
		t.Error("fake salt equals a real user's salt")
	}
	if a1.Salt == other.Salt {
		t.Error("fake salt is the same for different unknown usernames")
	}
	if a1.MemoryKiB != p.Argon2.MemoryKiB || a1.Iterations != p.Argon2.Iterations || a1.Parallelism != p.Argon2.Parallelism {
		t.Errorf("fake params %+v differ from real params %+v", a1, p.Argon2)
	}
	// A fresh auth request gives the same fake salt.
	id2 := c.startLogin("/")
	r := c.challenge(id2, "nessuno.qui")
	wantStatus(t, r, http.StatusOK)
	var out struct {
		Argon2 Argon2 `json:"argon2"`
	}
	r.JSON(t, &out)
	if out.Argon2.Salt != a1.Salt {
		t.Error("fake salt changes across auth requests")
	}
}

func TestLogin_UnknownAuthRequest(t *testing.T) {
	t.Parallel()
	_, c, p := activated(t)
	wantError(t, c.challenge("does-not-exist", p.Username), http.StatusNotFound, "unknown_auth_request")
	r := c.submitLogin("does-not-exist", p.Username, p.AuthSecret, c.freshTOTP(p))
	wantError(t, r, http.StatusNotFound, "unknown_auth_request")
}

func TestLogin_AuthRequestExpiresAfterTenMinutes(t *testing.T) {
	t.Parallel()
	e, c, p := activated(t)
	id := c.startLogin("/")
	e.Advance(11 * time.Minute)
	wantError(t, c.challenge(id, p.Username), http.StatusNotFound, "unknown_auth_request")
	wantError(t, c.submitLogin(id, p.Username, p.AuthSecret, c.freshTOTP(p)), http.StatusNotFound, "unknown_auth_request")
}

func TestLogin_FailuresAreIndistinguishable(t *testing.T) {
	t.Parallel()
	e, c, p := activated(t)
	code := c.freshTOTP(p)
	attempts := []struct {
		name, user string
		secret     []byte
		totp       string
	}{
		{"wrong secret", p.Username, newAuthSecret(t), code},
		{"wrong totp", p.Username, p.AuthSecret, wrongTOTP(t, p.TOTPSecret, e.Now())},
		{"unknown user", "nessuno.qui", p.AuthSecret, code},
	}
	var bodies [][]byte
	for _, a := range attempts {
		id := c.startLogin("/")
		r := c.submitLogin(id, a.user, a.secret, a.totp)
		wantError(t, r, http.StatusUnauthorized, "invalid_credentials")
		bodies = append(bodies, r.Body)
	}
	for i := 1; i < len(bodies); i++ {
		if !bytes.Equal(bodies[0], bodies[i]) {
			t.Errorf("response %q differs from %q: %s vs %s", attempts[i].name, attempts[0].name, bodies[i], bodies[0])
		}
	}
	if n := countAudit(e.auditRows(), "auth", "login_failed"); n < 3 {
		t.Errorf("auth/login_failed rows = %d, want >= 3", n)
	}
	// No session was created.
	if c.Token != "" {
		t.Fatal("client got a token")
	}
	wantError(t, c.Get("/auth/session"), http.StatusUnauthorized, "unauthenticated")
}

func TestLogin_TOTPWindowIsPlusMinusOneStep(t *testing.T) {
	t.Parallel()
	e, c, p := activated(t)
	e.Advance(5 * time.Minute)
	// Previous step: accepted.
	id := c.startLogin("/")
	r := c.submitLogin(id, p.Username, p.AuthSecret, totpAt(t, p.TOTPSecret, e.Now().Add(-30*time.Second)))
	wantStatus(t, r, http.StatusOK)

	e.Advance(5 * time.Minute)
	// Two steps ago: rejected.
	id = c.startLogin("/")
	r = c.submitLogin(id, p.Username, p.AuthSecret, totpAt(t, p.TOTPSecret, e.Now().Add(-60*time.Second)))
	wantError(t, r, http.StatusUnauthorized, "invalid_credentials")
}

func TestLogin_TOTPReplayRejected(t *testing.T) {
	t.Parallel()
	e, c, p := activated(t)
	c.login(p, "/")
	used := totpAt(t, p.TOTPSecret, e.Now())

	c2 := e.newClient()
	id := c2.startLogin("/")
	r := c2.submitLogin(id, p.Username, p.AuthSecret, used)
	wantError(t, r, http.StatusUnauthorized, "invalid_credentials")

	e.Advance(30 * time.Second)
	id = c2.startLogin("/")
	r = c2.submitLogin(id, p.Username, p.AuthSecret, totpAt(t, p.TOTPSecret, e.Now()))
	wantStatus(t, r, http.StatusOK)
}

func TestLogin_LockoutAfterFiveFailures(t *testing.T) {
	t.Parallel()
	e, c, p := activated(t)
	for i := 0; i < 5; i++ {
		id := c.startLogin("/")
		r := c.submitLogin(id, p.Username, newAuthSecret(t), c.freshTOTP(p))
		wantError(t, r, http.StatusUnauthorized, "invalid_credentials")
		e.Advance(time.Minute)
	}
	// Correct credentials are refused now.
	id := c.startLogin("/")
	r := c.submitLogin(id, p.Username, p.AuthSecret, c.freshTOTP(p))
	wantError(t, r, http.StatusLocked, "account_locked")
	// Still locked 29 minutes after the fifth failure (the lock lasts 30
	// minutes, fetta-3 §4.7; its end is covered in account_lock_test.go).
	e.Advance(28 * time.Minute)
	id = c.startLogin("/")
	r = c.submitLogin(id, p.Username, p.AuthSecret, c.freshTOTP(p))
	wantError(t, r, http.StatusLocked, "account_locked")

	rows := e.auditRows()
	if n := countAudit(rows, "auth", "login_failed"); n < 5 {
		t.Errorf("auth/login_failed rows = %d, want >= 5", n)
	}
	if n := countAudit(rows, "auth", "account_locked"); n != 1 {
		t.Errorf("auth/account_locked rows = %d, want 1", n)
	}
	if n := countAudit(rows, "auth", "login_succeeded"); n != 0 {
		t.Errorf("auth/login_succeeded rows = %d, want 0", n)
	}
}

func TestLogin_FailuresOutsideTenMinutesDoNotLock(t *testing.T) {
	t.Parallel()
	e, c, p := activated(t)
	for i := 0; i < 4; i++ {
		id := c.startLogin("/")
		wantStatus(t, c.submitLogin(id, p.Username, newAuthSecret(t), c.freshTOTP(p)), http.StatusUnauthorized)
	}
	e.Advance(11 * time.Minute)
	id := c.startLogin("/")
	wantStatus(t, c.submitLogin(id, p.Username, newAuthSecret(t), c.freshTOTP(p)), http.StatusUnauthorized)
	// Only one failure in the last 10 minutes: login works. (Move to a new
	// TOTP step so that the result does not depend on whether a code sent
	// with a wrong secret counts as used.)
	e.Advance(30 * time.Second)
	c.login(p, "/")
	c.session()
}

func TestLogin_LockoutCountsWrongTOTPToo(t *testing.T) {
	t.Parallel()
	e, c, p := activated(t)
	for i := 0; i < 5; i++ {
		e.Advance(time.Minute)
		id := c.startLogin("/")
		r := c.submitLogin(id, p.Username, p.AuthSecret, wrongTOTP(t, p.TOTPSecret, e.Now()))
		wantError(t, r, http.StatusUnauthorized, "invalid_credentials")
	}
	id := c.startLogin("/")
	wantError(t, c.submitLogin(id, p.Username, p.AuthSecret, c.freshTOTP(p)), http.StatusLocked, "account_locked")
}
