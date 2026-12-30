package apitest

import (
	"net/http"
	"strings"
	"testing"
)

// Spec §3.3: activation/{id}/totp receives {username} (same normalization and
// pattern as complete) and uses it as the otpauth account name:
// otpauth://totp/Scrinium:<username>?…&issuer=Scrinium. The secret is bound to
// the activation, not to the username.

func TestUS05_ActivationTOTPLabelIsChosenUsername(t *testing.T) {
	t.Parallel()
	_, c, _, id, _ := newActivation(t)
	for _, username := range []string{"e.ferraro", "mario_rossi-2", "abc"} {
		sec := c.createTOTP(id, username)
		if got, want := otpauthLabel(t, sec.OtpauthURI), "Scrinium:"+username; got != want {
			t.Errorf("username %q: otpauth label = %q, want %q (uri %s)", username, got, want, sec.OtpauthURI)
		}
		if strings.Contains(sec.OtpauthURI, "nuovo-utente") {
			t.Errorf("username %q: otpauth_uri still uses the placeholder: %s", username, sec.OtpauthURI)
		}
	}
}

func TestUS05_ActivationTOTPLabelUsesNormalizedUsername(t *testing.T) {
	t.Parallel()
	_, c, _, id, _ := newActivation(t)
	sec := c.createTOTP(id, "  Mario.Rossi \t")
	if got, want := otpauthLabel(t, sec.OtpauthURI), "Scrinium:mario.rossi"; got != want {
		t.Errorf("otpauth label = %q, want %q (uri %s)", got, want, sec.OtpauthURI)
	}
}

func TestUS05_ActivationTOTPUsernameValidation(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		body map[string]any
	}{
		{"missing username", map[string]any{}},
		{"empty username", map[string]any{"username": ""}},
		{"blank username", map[string]any{"username": "   "}},
		{"username too short", map[string]any{"username": "ab"}},
		{"username bad chars", map[string]any{"username": "mario rossi"}},
		{"username leading dot", map[string]any{"username": ".mario"}},
		{"username too long", map[string]any{"username": strings.Repeat("a", 33)}},
		{"username not a string", map[string]any{"username": 42}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, c, _, id, _ := newActivation(t)
			wantFieldError(t, c.Post(totpPath(id), tc.body), "username")
		})
	}
	t.Run("no body", func(t *testing.T) {
		t.Parallel()
		_, c, _, id, _ := newActivation(t)
		wantError(t, c.Post(totpPath(id), nil), http.StatusBadRequest, "invalid_request")
	})
}

func TestUS05_ActivationTOTPAgainReplacesSecretAndLabel(t *testing.T) {
	t.Parallel()
	e, c, _, id, p := newActivation(t)
	first := c.createTOTP(id, "primo.nome")
	second := c.createTOTP(id, "secondo.nome")
	if second.Secret == first.Secret {
		t.Fatal("second /totp call returned the same secret")
	}
	if got, want := otpauthLabel(t, second.OtpauthURI), "Scrinium:secondo.nome"; got != want {
		t.Errorf("otpauth label = %q, want %q", got, want)
	}
	if otpauthLabel(t, second.OtpauthURI) == otpauthLabel(t, first.OtpauthURI) {
		t.Errorf("label not replaced: %s", second.OtpauthURI)
	}
	// Only the latest secret is accepted by complete.
	p.Username = "secondo.nome"
	p.TOTPSecret = second.Secret
	body := completeBody(t, p, e.Now())
	if old := totpAt(t, first.Secret, e.Now()); old != body["totp_code"] {
		body["totp_code"] = old
		wantError(t, c.Post(completePath(id), body), http.StatusBadRequest, "invalid_totp")
	}
	wantStatus(t, c.Post(completePath(id), completeBody(t, p, e.Now())), http.StatusNoContent)
}

func TestUS05_ActivationCompleteWithDifferentUsernameThanTOTPLabel(t *testing.T) {
	t.Parallel()
	e, c, _, id, p := newActivation(t)
	sec := c.createTOTP(id, "nome.provvisorio")
	if got, want := otpauthLabel(t, sec.OtpauthURI), "Scrinium:nome.provvisorio"; got != want {
		t.Errorf("otpauth label = %q, want %q", got, want)
	}
	p.TOTPSecret = sec.Secret
	p.Username = defaultUsername // differs from the label
	now := e.Now()
	wantStatus(t, c.Post(completePath(id), completeBody(t, p, now)), http.StatusNoContent)
	p.lastStep = now.Unix() / 30
	c.login(p, "/")
	if got := c.session().User.Username; got != defaultUsername {
		t.Fatalf("username = %q, want %q", got, defaultUsername)
	}
}
