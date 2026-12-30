package apitest

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestSession_ProtectedRoutesNeedSession(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.newClient()
	c.doSetup()
	yearID := newUUID(t)
	for _, path := range []string{
		"/auth/session",
		"/api/v1/me/keys",
		"/api/v1/school-years",
		"/api/v1/school-years/" + yearID + "/classes",
		"/api/v1/students?school_year_id=" + yearID,
	} {
		wantError(t, c.Get(path), http.StatusUnauthorized, "unauthenticated")
	}
	// The session is checked before validation (spec §3.2): invalid bodies
	// still give 401.
	posts := map[string]any{
		"/api/v1/school-years":                                map[string]any{},
		"/api/v1/school-years/" + yearID + "/classes":         map[string]any{"grade": 1, "section": "A"},
		"/api/v1/students":                                    map[string]any{},
		"/api/v1/students/import":                             map[string]any{},
		"/api/v1/audit/verify":                                nil,
		"/api/v1/school-years/" + yearID + "/recovery/verify": map[string]any{"check_code": defaultCheckCode},
		"/auth/logout":                                        nil,
	}
	for path, body := range posts {
		wantError(t, c.Post(path, body), http.StatusUnauthorized, "unauthenticated")
	}
	wantError(t, c.Put("/api/v1/students/"+newUUID(t), map[string]any{}), http.StatusUnauthorized, "unauthenticated")
}

func TestSession_BadBearerRejected(t *testing.T) {
	t.Parallel()
	_, c, _ := bootstrap(t)
	valid := c.Token
	random := b64(randBytes(t, 32))
	cases := map[string]string{
		"forged":              "Bearer forged-session-value",
		"unknown 256-bit":     "Bearer " + random,
		"valid with suffix":   "Bearer " + valid + "x",
		"valid truncated":     "Bearer " + valid[:len(valid)-1],
		"no scheme":           valid,
		"other scheme":        "Basic " + valid,
		"token scheme":        "Token " + valid,
		"empty bearer":        "Bearer ",
		"scheme only":         "Bearer",
		"two tokens":          "Bearer " + random + " " + valid,
		"non-ascii":           "Bearer àèìòù",
		"valid with %0A":      "Bearer " + valid + "%0A",
		"valid in quotes":     `Bearer "` + valid + `"`,
		"valid with comma":    "Bearer " + random + ", Bearer " + valid,
		"valid base64 padded": "Bearer " + valid + "=",
	}
	for name, h := range cases {
		for _, path := range []string{"/auth/session", "/api/v1/me/keys"} {
			r := c.Raw(http.MethodGet, path, nil, map[string]string{"Authorization": h})
			if r.Status != http.StatusUnauthorized || r.Err().Error.Code != "unauthenticated" {
				t.Errorf("%s: GET %s = %d %s, want 401 unauthenticated", name, path, r.Status, r.Body)
			}
		}
	}
	// Missing header.
	r := c.Raw(http.MethodGet, "/auth/session", nil, map[string]string{"Authorization": ""})
	wantError(t, r, http.StatusUnauthorized, "unauthenticated")
	// The real token still works.
	c.session()
}

func TestSession_TokenInURLNotAccepted(t *testing.T) {
	t.Parallel()
	e, c, _ := bootstrap(t)
	c2 := e.newClient()
	for _, q := range []string{"access_token", "token", "session_token", "session"} {
		r := c2.Get("/auth/session?" + q + "=" + url.QueryEscape(c.Token))
		wantError(t, r, http.StatusUnauthorized, "unauthenticated")
	}
}

func TestSession_IdleTimeout30Minutes(t *testing.T) {
	t.Parallel()
	e, c, _ := bootstrap(t)
	e.Advance(29 * time.Minute)
	c.session() // activity extends the session
	e.Advance(29 * time.Minute)
	s := c.session()
	if want := e.Now().Add(30 * time.Minute); absDur(s.ExpiresAt.Sub(want)) > time.Second {
		t.Errorf("expires_at = %s, want %s", s.ExpiresAt, want)
	}
	e.Advance(31 * time.Minute)
	wantError(t, c.Get("/auth/session"), http.StatusUnauthorized, "unauthenticated")
	wantError(t, c.Get("/api/v1/me/keys"), http.StatusUnauthorized, "unauthenticated")
}

func TestSession_AbsoluteTimeout8Hours(t *testing.T) {
	t.Parallel()
	e, c, _ := bootstrap(t)
	authTime := c.session().AuthTime
	// 19 × 25 min = 7 h 55 min of continuous activity.
	for i := 0; i < 19; i++ {
		e.Advance(25 * time.Minute)
		c.session()
	}
	s := c.session()
	if want := authTime.Add(8 * time.Hour); absDur(s.ExpiresAt.Sub(want)) > time.Second {
		t.Errorf("expires_at = %s, want absolute limit %s", s.ExpiresAt, want)
	}
	if !s.AuthTime.Equal(authTime) {
		t.Errorf("auth_time changed: %s → %s", authTime, s.AuthTime)
	}
	e.Advance(25 * time.Minute) // 8 h 20 min
	wantError(t, c.Get("/auth/session"), http.StatusUnauthorized, "unauthenticated")
}

func TestSession_LogoutInvalidatesServerSide(t *testing.T) {
	t.Parallel()
	e, c, _ := bootstrap(t)
	old := c.Token
	if old == "" {
		t.Fatal("no session token")
	}
	// Logout with a wrong bearer does not close the session.
	r := c.Raw(http.MethodPost, "/auth/logout", []byte{}, map[string]string{"Authorization": "Bearer " + b64(randBytes(t, 32))})
	wantError(t, r, http.StatusUnauthorized, "unauthenticated")
	c.session() // still logged in

	// No CSRF header is needed.
	r = c.Post("/auth/logout", nil)
	wantStatus(t, r, http.StatusNoContent)
	wantError(t, c.Get("/auth/session"), http.StatusUnauthorized, "unauthenticated")
	wantError(t, c.Get("/api/v1/me/keys"), http.StatusUnauthorized, "unauthenticated")

	// Re-using the token from another client does not work either.
	c2 := e.newClient()
	c2.Token = old
	wantError(t, c2.Get("/auth/session"), http.StatusUnauthorized, "unauthenticated")
	wantError(t, c2.Get("/api/v1/me/keys"), http.StatusUnauthorized, "unauthenticated")
	// A second logout with the closed token: 401.
	wantError(t, c2.Post("/auth/logout", nil), http.StatusUnauthorized, "unauthenticated")

	rows := e.auditRows()
	wantAudit(t, rows, "auth", "logout")
	if n := countAudit(rows, "auth", "logout"); n != 1 {
		t.Errorf("auth/logout rows = %d, want 1", n)
	}
}

func TestSession_TwoSessionsAreIndependent(t *testing.T) {
	t.Parallel()
	e, c, p := bootstrap(t)
	c2 := e.newClient()
	c2.login(p, "/")
	if c2.Token == c.Token {
		t.Fatal("two logins share the same token")
	}
	wantStatus(t, c.Post("/auth/logout", nil), http.StatusNoContent)
	c2.session()
	wantError(t, c.Get("/auth/session"), http.StatusUnauthorized, "unauthenticated")
	// Idle expiry is per session too.
	e.Advance(20 * time.Minute)
	c2.session()
	e.Advance(20 * time.Minute)
	c2.session()
}

func TestSession_TokenNeverInAuditOrResponses(t *testing.T) {
	t.Parallel()
	e, c, _, y := bootstrapWithYear(t)
	c.createClass(y.ID, 1, "A", "")
	wantStatus(t, c.Post("/auth/logout", nil), http.StatusNoContent)
	tok := c.Token
	for i, x := range c.Log {
		// The token appears only in the body of POST /auth/callback.
		if x.URL.Path == "/auth/callback" {
			continue
		}
		if strings.Contains(string(x.Body), tok) {
			t.Errorf("response %d (%s %s) contains the session token", i, x.Method, x.URL.Path)
		}
		for k, vs := range x.Header {
			for _, v := range vs {
				if strings.Contains(v, tok) {
					t.Errorf("response %d (%s %s) header %s contains the session token", i, x.Method, x.URL.Path, k)
				}
			}
		}
	}
	e.assertNotInDB("session token", []byte(tok))
}
