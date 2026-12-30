package apitest

import (
	"encoding/base32"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// newActivation runs setup and activation/start + totp, returning the
// activation id and a principal ready to complete.
func newActivation(t *testing.T) (*Env, *Client, string, string, *Principal) {
	t.Helper()
	e := newEnv(t)
	c := e.newClient()
	code := c.doSetup()
	st := c.startActivation(code)
	sec := c.createTOTP(st.ActivationID, defaultUsername)
	p := &Principal{
		FirstName:     st.User.FirstName,
		LastName:      st.User.LastName,
		Username:      defaultUsername,
		AuthSecret:    newAuthSecret(t),
		TOTPSecret:    sec.Secret,
		PublicKey:     newPublicKey(t),
		EncPrivateKey: newEnvelope(t),
		Argon2:        st.Argon2,
	}
	return e, c, code, st.ActivationID, p
}

func completePath(id string) string { return "/api/v1/activation/" + id + "/complete" }

func TestUS05_ActivationStartReturnsUserAndArgon2Params(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.newClient()
	code := c.doSetup()
	st := c.startActivation(code)
	if st.User.FirstName != principalFirst || st.User.LastName != principalLast || st.User.Role != "principal" {
		t.Errorf("user = %+v", st.User)
	}
	if got := len(unb64(t, st.Argon2.Salt)); got != 16 {
		t.Errorf("salt length = %d, want 16", got)
	}
	if st.Argon2.MemoryKiB != 8192 || st.Argon2.Iterations != 1 || st.Argon2.Parallelism != 1 {
		t.Errorf("argon2 = %+v, want config values 8192/1/1", st.Argon2)
	}
	// Calling start again with the same valid code is allowed.
	st2 := c.startActivation(code)
	if st2.ActivationID == "" {
		t.Fatal("second start returned no activation id")
	}
}

func TestUS05_ActivationTOTPSecretFormat(t *testing.T) {
	t.Parallel()
	_, c, _, id, _ := newActivation(t)
	sec := c.createTOTP(id, defaultUsername)
	if strings.Contains(sec.Secret, "=") {
		t.Errorf("secret has padding: %q", sec.Secret)
	}
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(sec.Secret)
	if err != nil {
		t.Fatalf("secret not base32: %v", err)
	}
	if len(raw)*8 < 160 {
		t.Errorf("secret has %d bits, want >= 160", len(raw)*8)
	}
	u, err := url.Parse(sec.OtpauthURI)
	if err != nil || u.Scheme != "otpauth" || u.Host != "totp" {
		t.Fatalf("otpauth_uri = %q", sec.OtpauthURI)
	}
	if u.Query().Get("secret") != sec.Secret || u.Query().Get("issuer") != "Scrinium" {
		t.Errorf("otpauth_uri query = %v", u.Query())
	}
	if got, want := otpauthLabel(t, sec.OtpauthURI), "Scrinium:"+defaultUsername; got != want {
		t.Errorf("otpauth_uri label = %q, want %q", got, want)
	}
}

func TestUS05_ActivationCompleteMakesUserActive(t *testing.T) {
	t.Parallel()
	e, c, _, id, p := newActivation(t)
	p.Username = "  Q.Vercellotti "
	r := c.Post(completePath(id), completeBody(t, p, e.Now()))
	wantStatus(t, r, http.StatusNoContent)
	p.Username = defaultUsername // trimmed and lowercased
	p.lastStep = e.Now().Unix() / 30
	if s := getSetupStatus(t, c); !s.PrincipalActive {
		t.Fatal("principal_active = false after activation")
	}
	c.login(p, "/")
	if got := c.session().User.Username; got != defaultUsername {
		t.Fatalf("username = %q, want %q", got, defaultUsername)
	}
	rows := e.auditRows()
	wantAudit(t, rows, "user", "activated")
}

func TestUS05_ActivationCodeIsSingleUse(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.newClient()
	code := c.doSetup()
	c.activate(code)
	r := c.Post("/api/v1/activation/start", map[string]any{"activation_code": code})
	wantError(t, r, http.StatusNotFound, "invalid_activation_code")
}

func TestUS05_ActivationCodeExpiresAfter72Hours(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.newClient()
	code := c.doSetup()
	e.Advance(72*time.Hour - time.Minute)
	c.startActivation(code) // still valid
	e.Advance(2 * time.Minute)
	r := c.Post("/api/v1/activation/start", map[string]any{"activation_code": code})
	wantError(t, r, http.StatusNotFound, "invalid_activation_code")
}

func TestUS05_ActivationUnknownCode(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.newClient()
	c.doSetup()
	r := c.Post("/api/v1/activation/start", map[string]any{"activation_code": "AAAAAAAAAAAAAAAAAAAAAAAAAA"})
	wantError(t, r, http.StatusNotFound, "invalid_activation_code")
}

func TestUS05_ActivationStartRequiresCode(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.newClient()
	c.doSetup()
	wantError(t, c.Post("/api/v1/activation/start", map[string]any{}), http.StatusBadRequest, "invalid_request")
}

func TestUS05_ActivationWrongTOTP(t *testing.T) {
	t.Parallel()
	e, c, _, id, p := newActivation(t)
	body := completeBody(t, p, e.Now())
	body["totp_code"] = wrongTOTP(t, p.TOTPSecret, e.Now())
	wantError(t, c.Post(completePath(id), body), http.StatusBadRequest, "invalid_totp")
	if s := getSetupStatus(t, c); s.PrincipalActive {
		t.Fatal("user active after wrong TOTP")
	}
	// The correct code still works afterwards.
	wantStatus(t, c.Post(completePath(id), completeBody(t, p, e.Now())), http.StatusNoContent)
}

func TestUS05_ActivationTOTPUsesLatestSecret(t *testing.T) {
	t.Parallel()
	e, c, _, id, p := newActivation(t)
	old := p.TOTPSecret
	p.TOTPSecret = c.createTOTP(id, p.Username).Secret // replaces the previous secret
	if p.TOTPSecret == old {
		t.Fatal("second /totp call returned the same secret")
	}
	body := completeBody(t, p, e.Now())
	body["totp_code"] = totpAt(t, old, e.Now())
	if body["totp_code"] != totpAt(t, p.TOTPSecret, e.Now()) {
		wantError(t, c.Post(completePath(id), body), http.StatusBadRequest, "invalid_totp")
	}
	wantStatus(t, c.Post(completePath(id), completeBody(t, p, e.Now())), http.StatusNoContent)
}

func TestUS05_ActivationTOTPCodeCannotBeReusedForLogin(t *testing.T) {
	t.Parallel()
	e, c, _, id, p := newActivation(t)
	now := e.Now()
	wantStatus(t, c.Post(completePath(id), completeBody(t, p, now)), http.StatusNoContent)
	authReq := c.startLogin("/")
	r := c.submitLogin(authReq, p.Username, p.AuthSecret, totpAt(t, p.TOTPSecret, now))
	wantError(t, r, http.StatusUnauthorized, "invalid_credentials")
}

func TestUS05_ActivationFieldValidation(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		edit  func(t *testing.T, b map[string]any)
		field string
	}{
		{"username too short", func(t *testing.T, b map[string]any) { b["username"] = "ab" }, "username"},
		{"username bad chars", func(t *testing.T, b map[string]any) { b["username"] = "mario rossi" }, "username"},
		{"username leading dot", func(t *testing.T, b map[string]any) { b["username"] = ".mario" }, "username"},
		{"username too long", func(t *testing.T, b map[string]any) { b["username"] = strings.Repeat("a", 33) }, "username"},
		{"auth_secret 31 bytes", func(t *testing.T, b map[string]any) { b["auth_secret"] = b64(randBytes(t, 31)) }, "auth_secret"},
		{"auth_secret 33 bytes", func(t *testing.T, b map[string]any) { b["auth_secret"] = b64(randBytes(t, 33)) }, "auth_secret"},
		{"auth_secret not base64url", func(t *testing.T, b map[string]any) { b["auth_secret"] = "!!not-base64!!" }, "auth_secret"},
		{"public key 64 bytes", func(t *testing.T, b map[string]any) {
			k := newPublicKey(t)
			b["public_key"] = b64(k[:64])
		}, "public_key"},
		{"public key compressed prefix", func(t *testing.T, b map[string]any) {
			k := newPublicKey(t)
			k[0] = 0x02
			b["public_key"] = b64(k)
		}, "public_key"},
		{"envelope wrong version", func(t *testing.T, b map[string]any) {
			env := newEnvelope(t)
			env[0] = 0x02
			b["encrypted_private_key"] = b64(env)
		}, "encrypted_private_key"},
		{"envelope too short", func(t *testing.T, b map[string]any) {
			b["encrypted_private_key"] = b64(newEnvelopeN(t, 43)) // 44 bytes
		}, "encrypted_private_key"},
		{"missing username", func(t *testing.T, b map[string]any) { delete(b, "username") }, "username"},
		{"missing public key", func(t *testing.T, b map[string]any) { delete(b, "public_key") }, "public_key"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e, c, _, id, p := newActivation(t)
			b := completeBody(t, p, e.Now())
			tc.edit(t, b)
			wantFieldError(t, c.Post(completePath(id), b), tc.field)
			if s := getSetupStatus(t, c); s.PrincipalActive {
				t.Fatal("user active after invalid request")
			}
		})
	}
}

func TestUS05_ActivationAcceptsMinimalEnvelope(t *testing.T) {
	t.Parallel()
	e, c, _, id, p := newActivation(t)
	p.EncPrivateKey = newEnvelopeN(t, 44) // exactly 45 bytes
	wantStatus(t, c.Post(completePath(id), completeBody(t, p, e.Now())), http.StatusNoContent)
}

func TestUS05_ActivationUnknownID(t *testing.T) {
	t.Parallel()
	e, c, _, _, p := newActivation(t)
	r := c.Post(completePath(newUUID(t)), completeBody(t, p, e.Now()))
	wantStatus(t, r, http.StatusNotFound)
	wantStatus(t, c.Post(totpPath(newUUID(t)), map[string]any{"username": defaultUsername}), http.StatusNotFound)
}
