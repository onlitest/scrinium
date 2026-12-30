package apitest

import (
	"net/http"
	"testing"
)

// The session travels only in Authorization: Bearer; the server never sets
// cookies and uses no CSRF token (spec §3.2, openapi info).

// allResponsesCookieFree fails for every logged response with Set-Cookie.
func allResponsesCookieFree(t *testing.T, c *Client) {
	t.Helper()
	if len(c.Log) == 0 {
		t.Fatal("no responses logged")
	}
	for i, r := range c.Log {
		if sc := r.Header.Values("Set-Cookie"); len(sc) > 0 {
			t.Errorf("response %d (%s %s → %d) sets cookies: %q", i, r.Method, r.URL, r.Status, sc)
		}
	}
}

func TestNoCookies_FullFlowSetsNoCookie(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.newClient()
	// Anonymous requests.
	c.Get("/api/v1/health")
	c.Get("/api/v1/setup/status")
	c.Get("/auth/session")
	c.Post("/api/v1/setup", []byte(`{`))
	// Setup, activation, login with both the JSON and the 302 variants of the
	// provider endpoints, authenticated reads and writes, logout.
	p := c.activate(c.doSetup())
	authz := c.loginURL("/", false)
	c.Raw(http.MethodGet, authz.String(), nil, map[string]string{"Accept": ""})
	id := c.authorize(authz)
	wantStatus(t, c.challenge(id, p.Username), http.StatusOK)
	rt := redirectTo(t, c.submitLogin(id, p.Username, p.AuthSecret, c.freshTOTP(p)), id)
	p.lastStep = e.Now().Unix() / 30
	c.finishLogin(rt)
	c.session()
	c.Get("/api/v1/me/keys")
	y, _ := c.openYear("2026/2027", true)
	cl := c.createClass(y.ID, 1, "A", "")
	c.createStudent(y.ID, newLookupHMAC(t), cl.ID)
	c.listStudents(y.ID, nil)
	c.Post("/api/v1/audit/verify", nil)
	wantStatus(t, c.Post("/auth/logout", nil), http.StatusNoContent)
	c.Get("/auth/session")
	// A failed login and a failed callback.
	c2 := e.newClient()
	id = c2.startLogin("/")
	c2.submitLogin(id, p.Username, newAuthSecret(t), c2.freshTOTP(p))
	c2.callback("x", "y")
	// Raw already reports any Set-Cookie; check again explicitly.
	allResponsesCookieFree(t, c)
	allResponsesCookieFree(t, c2)
}

func TestNoCookies_StrayCookiesDoNotAuthenticate(t *testing.T) {
	t.Parallel()
	e, c, _, y := bootstrapWithYear(t)
	tok := c.Token
	anon := e.newClient()
	for _, ck := range []string{
		"scrinium_session=" + tok,
		"scrinium_session=forged",
		"session=" + tok,
		"scrinium_session=" + tok + "; scrinium_csrf=abc",
	} {
		h := map[string]string{"Cookie": ck}
		for _, path := range []string{"/auth/session", "/api/v1/me/keys", "/api/v1/school-years"} {
			r := anon.Raw(http.MethodGet, path, nil, h)
			if r.Status != http.StatusUnauthorized || r.Err().Error.Code != "unauthenticated" {
				t.Errorf("Cookie %q: GET %s = %d %s, want 401 unauthenticated", ck, path, r.Status, r.Body)
			}
		}
		body := mustJSON(t, map[string]any{"grade": 2, "section": "Z"})
		r := anon.Raw(http.MethodPost, "/api/v1/school-years/"+y.ID+"/classes", body,
			map[string]string{"Cookie": ck, "X-CSRF-Token": "abc"})
		wantError(t, r, http.StatusUnauthorized, "unauthenticated")
		wantError(t, anon.Raw(http.MethodPost, "/auth/logout", []byte{}, h), http.StatusUnauthorized, "unauthenticated")
	}
	if n := len(c.listClasses(y.ID)); n != 0 {
		t.Fatalf("classes created with a cookie only: %d", n)
	}
	// The session was not closed by the cookie-only logouts.
	c.session()
	// A stray forged cookie next to a valid bearer does not get in the way.
	r := c.Raw(http.MethodGet, "/auth/session", nil, map[string]string{"Cookie": "scrinium_session=forged"})
	wantStatus(t, r, http.StatusOK)
}

func TestNoCookies_AuthenticatedWritesNeedNoCSRF(t *testing.T) {
	t.Parallel()
	_, c, _, y := bootstrapWithYear(t)
	// No X-CSRF-Token header at all.
	body := mustJSON(t, map[string]any{"grade": 1, "section": "A"})
	r := c.Raw(http.MethodPost, "/api/v1/school-years/"+y.ID+"/classes", body, nil)
	wantStatus(t, r, http.StatusCreated)
	// A leftover header from the old contract is ignored.
	body = mustJSON(t, map[string]any{"grade": 1, "section": "B"})
	r = c.Raw(http.MethodPost, "/api/v1/school-years/"+y.ID+"/classes", body, map[string]string{"X-CSRF-Token": "stale"})
	wantStatus(t, r, http.StatusCreated)
	s := c.createStudent(y.ID, nil)
	r = c.Raw(http.MethodPut, "/api/v1/students/"+s.ID, mustJSON(t, studentBody(y.ID, newEnvelope(t), nil)), nil)
	wantStatus(t, r, http.StatusOK)
	if n := len(c.listClasses(y.ID)); n != 2 {
		t.Fatalf("classes = %d, want 2", n)
	}
	for _, x := range c.Log {
		if x.Status == http.StatusForbidden && x.Err().Error.Code == "csrf_failed" {
			t.Errorf("%s %s answered csrf_failed", x.Method, x.URL)
		}
	}
}

func TestNoCookies_AnonymousWritesNeedNoCSRF(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.newClient()
	// Setup, activation and the login endpoints without any extra header.
	r := c.Raw(http.MethodPost, "/api/v1/setup", mustJSON(t, setupBody()), nil)
	wantStatus(t, r, http.StatusCreated)
	var out struct {
		ActivationCode string `json:"activation_code"`
	}
	r.JSON(t, &out)
	r = c.Raw(http.MethodPost, "/api/v1/activation/start", mustJSON(t, map[string]any{"activation_code": out.ActivationCode}), nil)
	wantStatus(t, r, http.StatusOK)
	r = c.Raw(http.MethodPost, "/auth/login", mustJSON(t, map[string]any{"return_to": "/"}), nil)
	wantStatus(t, r, http.StatusOK)
	id := c.startLogin("/")
	r = c.Raw(http.MethodPost, "/oidc/login/"+id+"/challenge", mustJSON(t, map[string]any{"username": "nessuno.qui"}), nil)
	wantStatus(t, r, http.StatusOK)
}
