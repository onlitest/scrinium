package idp

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/url"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
	"github.com/onlitest/scrinium/internal/totp"
	"github.com/onlitest/scrinium/internal/users"
)

// amrValues are the authentication methods of a successful login.
var amrValues = []string{"pwd", "otp"}

// API errors of the login step.
var (
	ErrUnknownAuthRequest = httpapi.NewError(http.StatusNotFound, "unknown_auth_request", "Unknown or expired authorization request.")
	ErrInvalidCredentials = httpapi.NewError(http.StatusUnauthorized, "invalid_credentials", "Invalid credentials.")
)

// argon2JSON is the Argon2Params schema.
type argon2JSON = users.Argon2JSON

// challenge returns the Argon2id parameters for a username. Unknown users get
// a deterministic fake salt, so that usernames cannot be enumerated. It reads
// only the Argon2id parameters (no TOTP secret is decrypted), so known and
// unknown users get the same answer.
func (p *Provider) challenge(w http.ResponseWriter, r *http.Request) {
	if err := p.storage.pendingRequest(chi.URLParam(r, "auth_request_id")); err != nil {
		httpapi.WriteError(w, r, ErrUnknownAuthRequest)
		return
	}
	var in struct {
		Username *string `json:"username"`
	}
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if in.Username == nil {
		httpapi.WriteError(w, r, httpapi.InvalidField("username", "Required."))
		return
	}
	params := p.fakeParams(*in.Username)
	argon, err := p.d.Users.LoginArgon2(r.Context(), *in.Username)
	switch {
	case err == nil:
		params = argon
	case !errors.Is(err, users.ErrNoUser):
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]argon2JSON{"argon2": params.JSON()})
}

// fakeParams derives stable, user-specific fake parameters.
func (p *Provider) fakeParams(username string) users.Argon2Params {
	m := hmac.New(sha256.New, p.fakeSaltKey)
	m.Write([]byte("argon2-salt:" + users.NormalizeUsername(username)))
	out := p.d.Argon2
	out.Salt = m.Sum(nil)[:16]
	return out
}

type loginInput struct {
	Username   *string `json:"username"`
	AuthSecret *string `json:"auth_secret"`
	TOTPCode   *string `json:"totp_code"`
}

// login checks both factors and, on success, completes the authorization
// request and returns the URL that leads back to the Relying Party.
func (p *Provider) login(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := chi.URLParam(r, "auth_request_id")
	if err := p.storage.pendingRequest(id); err != nil {
		httpapi.WriteError(w, r, ErrUnknownAuthRequest)
		return
	}
	var in loginInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	username, code := deref(in.Username), deref(in.TOTPCode)
	secret, _ := httpapi.FromB64(deref(in.AuthSecret))

	creds, err := p.d.Users.LoginCredentials(ctx, username)
	if errors.Is(err, users.ErrNoUser) {
		// Same answer as a wrong secret; the dummy check keeps timing similar.
		(&users.Credentials{}).CheckAuthSecret(secret)
		p.auditFailure(ctx, "", "", "invalid_credentials")
		httpapi.WriteError(w, r, ErrInvalidCredentials)
		return
	}
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	u := creds.User
	if u.Status == users.StatusLocked {
		// A lock that is over ends here, before the credentials are checked.
		err := p.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error { return p.d.Users.Admit(ctx, q, u.ID) })
		if err != nil {
			if errors.Is(err, users.ErrNoUser) {
				err = ErrInvalidCredentials // revoked in the meantime
			}
			if errors.Is(err, users.ErrAccountLocked) {
				p.auditFailure(ctx, u.SchoolID, u.ID, "account_locked")
			}
			httpapi.WriteError(w, r, err)
			return
		}
	}
	now := p.d.Clock.Now()
	secretOK := creds.CheckAuthSecret(secret)
	step, totpOK := totp.Verify(creds.TOTPSecret, code, now, creds.TOTPLastStep)
	if secretOK && totpOK {
		err := p.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
			used, err := p.d.Users.UseTOTPStep(ctx, q, u.ID, step)
			if err != nil {
				return err
			}
			if !used {
				return ErrInvalidCredentials
			}
			return p.d.Users.ClearLoginFailures(ctx, q, u.ID)
		})
		if err == nil {
			if err := p.storage.completeRequest(id, u.ID, now, amrValues); err != nil {
				httpapi.WriteError(w, r, ErrUnknownAuthRequest)
				return
			}
			// Relative, so that the SPA fetches it from whatever origin it is
			// served on (the desktop webview included).
			callback := PathPrefix + "/authorize/callback?id=" + url.QueryEscape(id)
			httpapi.WriteJSON(w, http.StatusOK, map[string]string{"redirect_to": callback})
			return
		}
		if !errors.Is(err, ErrInvalidCredentials) {
			httpapi.WriteError(w, r, err)
			return
		}
	}
	if err := p.recordFailure(ctx, u); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteError(w, r, ErrInvalidCredentials)
}

// recordFailure stores a failed attempt and locks the account when the
// policy is exceeded, with the audit rows, in one transaction.
func (p *Provider) recordFailure(ctx context.Context, u users.User) error {
	return p.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		_, err := p.d.Users.FailCredentials(ctx, q, u)
		return err
	})
}

// auditFailure records a failed attempt that does not count towards the
// lockout (unknown user, locked account).
func (p *Provider) auditFailure(ctx context.Context, schoolID, userID, reason string) {
	ev := audit.Event{SchoolID: schoolID, Entity: "auth", Action: "login_failed", RecordID: userID}
	if schoolID != "" {
		ev.After = map[string]string{"reason": reason}
	}
	err := p.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error { return p.d.Audit.Append(ctx, q, ev) })
	if err != nil {
		// The login answer does not depend on the audit outcome, but the
		// failure must be visible to the operator.
		p.logError(ctx, err)
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
