package apitest

// The identity of an account of the embedded OpenID Provider does not depend
// on the public URL (fetta-1 §3.3 «Identità indipendente dall'indirizzo»): the
// same data directory and keystore opened from another address keep every
// account working.

import (
	"net/http"
	"testing"
	"time"
)

// otherURLs are further addresses of the same installation.
var otherURLs = []string{"http://127.0.0.1:18099", "https://scrinium-altro.test"}

// reopenAt closes the application and reopens the same data directory and
// keystore with another public URL.
func (e *Env) reopenAt(publicURL string) {
	e.t.Helper()
	e.Stop()
	e.Cfg.PublicURL = publicURL
	e.Start()
}

// wantProviderAt checks that the provider and the login use the public URL u.
func (e *Env) wantProviderAt(u string) {
	e.t.Helper()
	c := e.newClient()
	r := c.Get("/oidc/.well-known/openid-configuration")
	wantStatus(e.t, r, http.StatusOK)
	var d struct {
		Issuer string `json:"issuer"`
	}
	r.JSON(e.t, &d)
	if d.Issuer != u+"/oidc" {
		e.t.Errorf("issuer = %q, want %s/oidc", d.Issuer, u)
	}
	// loginURL also checks the origin of authorize_url.
	if got := c.loginURL("/", false).Query().Get("redirect_uri"); got != u+"/auth/callback" {
		e.t.Errorf("redirect_uri = %q, want %s/auth/callback", got, u)
	}
}

func TestPublicURL_AccountsLogInFromAnyAddress(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.readyTeacher("Adalgisa", "Bianchini")

	// Other addresses, then back to the first one.
	for _, u := range append(append([]string(nil), otherURLs...), publicURL) {
		f.E.reopenAt(u)
		f.E.wantProviderAt(u)
		for _, x := range []struct {
			p  *Principal
			id string
		}{{f.P, f.UserID}, {tc.P, tc.ID}} {
			c := f.E.newClient()
			c.login(x.p, "/")
			if s := c.session(); s.User.ID != x.id || s.User.Username != x.p.Username {
				t.Errorf("%s: session user = %+v, want %s", u, s.User, x.id)
			}
			if k := c.myKeys(); k.PublicKey != b64(x.p.PublicKey) || k.RegistryKey == nil || len(k.SchoolYears) != 1 {
				t.Errorf("%s: me/keys of %s = %+v, want the same keys", u, x.p.Username, k)
			}
		}
	}
	f.C.login(f.P, "/")
	f.wantAuditOK()
}

func TestPublicURL_StepUpFromAnotherAddress(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.E.reopenAt(otherURLs[0])
	f.C.Token = ""
	f.C.login(f.P, "/")
	f.E.Advance(16 * time.Minute)
	f.C.stepUpLogin(f.P)
	if s := f.C.session(); absDur(s.AuthTime.Sub(f.E.Now())) > time.Second {
		t.Errorf("auth_time = %s, want ≈ %s", s.AuthTime, f.E.Now())
	}
}

func TestPublicURL_WrongCredentialsStayInvalid(t *testing.T) {
	t.Parallel()
	e, _, p := activated(t)
	e.reopenAt(otherURLs[0])
	c := e.newClient()
	wantError(t, c.submitLogin(c.startLogin("/"), p.Username, newAuthSecret(t), c.freshTOTP(p)),
		http.StatusUnauthorized, "invalid_credentials")
	wantError(t, c.submitLogin(c.startLogin("/"), p.Username, p.AuthSecret, wrongTOTP(t, p.TOTPSecret, e.Now())),
		http.StatusUnauthorized, "invalid_credentials")
	wantError(t, c.submitLogin(c.startLogin("/"), "nessuno.qui", p.AuthSecret, c.freshTOTP(p)),
		http.StatusUnauthorized, "invalid_credentials")
	wantError(t, c.Get("/auth/session"), http.StatusUnauthorized, "unauthenticated")
}

// Invited on one address, activated on another, logging in on both.
func TestPublicURL_InvitedThenActivatedElsewhere(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	inv := f.invite("Adalgisa", "Bianchini", "teacher")

	f.E.reopenAt(otherURLs[0])
	c := f.E.newClient()
	id, p, _ := c.prepareActivation(inv.ActivationCode, "a.bianchini")
	now := f.E.Now()
	wantStatus(t, c.Post(completePath(id), completeBody(t, p, now)), http.StatusNoContent)
	p.lastStep = now.Unix() / 30
	c.login(p, "/")
	if s := c.session(); s.User.ID != inv.User.ID || s.User.Role != "teacher" {
		t.Errorf("session user = %+v, want the invited teacher", s.User)
	}

	f.E.reopenAt(publicURL)
	c = f.E.newClient()
	c.login(p, "/")
	if s := c.session(); s.User.ID != inv.User.ID {
		t.Errorf("session user = %+v, want the invited teacher", s.User)
	}
}
