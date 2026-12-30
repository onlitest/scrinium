// Package auth is Scrinium's OpenID Connect Relying Party in the Backend for
// Frontend pattern (docs/12-autenticazione-oidc.md): it starts the
// authorization code flow with PKCE, state and nonce, verifies the ID token
// (signature, iss, aud, nonce, exp/iat, MFA via amr, auth_time), maps the
// identity to an active account and keeps a server-side session. The SPA
// holds only an opaque bearer token (sent as Authorization: Bearer); the
// OIDC tokens never reach the browser and no cookie is ever set.
//
// It uses github.com/zitadel/oidc/v3/pkg/client/rp. With the embedded
// provider the HTTP client reaches the provider in-process (internal/inproc).
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/zitadel/oidc/v3/pkg/client/rp"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	"golang.org/x/oauth2"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/school"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
	"github.com/onlitest/scrinium/internal/users"
)

// loginTTL bounds the time between POST /auth/login and POST /auth/callback
// (the same lifetime as the provider's authorization request).
const loginTTL = 10 * time.Minute

// stepUpMaxAge is the max_age requested for step-up authentication.
const stepUpMaxAge = "900"

// Deps are the dependencies of the service.
type Deps struct {
	Store   *store.Store
	Audit   *audit.Logger
	Clock   clock.Clock
	Users   *users.Service
	Schools *school.Service
	// Issuer, ClientID, ClientSecret and RedirectURI configure the OIDC client.
	Issuer       string
	ClientID     string
	ClientSecret string
	RedirectURI  string
	// AccountIssuer is the issuer stored with the accounts: Issuer, or a fixed
	// name for the embedded provider, whose URL may change.
	AccountIssuer string
	// HTTPClient reaches the provider (in-process for the embedded one).
	HTTPClient *http.Client
	// MFAAMR lists the amr values accepted as multi-factor.
	MFAAMR []string
	// Device describes the computer behind a request.
	Device func(*http.Request) string
}

// Service implements login, callback, sessions and logout.
type Service struct {
	d Deps

	rpMu sync.Mutex
	rp   rp.RelyingParty

	mu      sync.Mutex
	pending map[string]pendingLogin // state → login
}

// pendingLogin is a login started by POST /auth/login. The state is the
// only binding: it is random, single use and short-lived.
type pendingLogin struct {
	nonce     string
	verifier  string
	returnTo  string
	createdAt time.Time
}

// New builds the service. The provider's discovery document is fetched on
// first use.
func New(d Deps) *Service {
	return &Service{d: d, pending: map[string]pendingLogin{}}
}

type nonceKey struct{}

// relyingParty returns the OIDC client, creating it (discovery) on first use.
func (s *Service) relyingParty(ctx context.Context) (rp.RelyingParty, error) {
	s.rpMu.Lock()
	defer s.rpMu.Unlock()
	if s.rp != nil {
		return s.rp, nil
	}
	party, err := rp.NewRelyingPartyOIDC(ctx, s.d.Issuer, s.d.ClientID, s.d.ClientSecret, s.d.RedirectURI,
		[]string{oidc.ScopeOpenID},
		rp.WithHTTPClient(s.d.HTTPClient),
		rp.WithAuthStyle(oauth2.AuthStyleInHeader),
		rp.WithVerifierOpts(
			rp.WithNonce(func(ctx context.Context) string { v, _ := ctx.Value(nonceKey{}).(string); return v }),
			rp.WithIssuedAtOffset(60*time.Second),
			rp.WithSupportedSigningAlgorithms("ES256", "RS256"),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("auth: relying party: %w", err)
	}
	s.rp = party
	return party, nil
}

func random() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("auth: crypto/rand failed: " + err.Error())
	}
	return httpapi.B64(b)
}

// safeReturnTo accepts only same-origin absolute paths.
func safeReturnTo(v string) string {
	if !strings.HasPrefix(v, "/") || strings.HasPrefix(v, "//") || strings.HasPrefix(v, "/\\") ||
		strings.ContainsAny(v, "\r\n") {
		return "/"
	}
	return v
}

// sameOriginPath returns target as a path relative to the origin of base
// when both share scheme and host (the embedded provider), else target.
// The SPA can then fetch it from any origin it is served on (for example the
// desktop webview).
func sameOriginPath(target, base string) string {
	t, err := url.Parse(target)
	if err != nil {
		return target
	}
	b, err := url.Parse(base)
	if err != nil || t.Scheme != b.Scheme || t.Host != b.Host {
		return target
	}
	return t.RequestURI()
}

// login starts the authorization code flow and returns the authorization
// URL; the verifier and the nonce stay on the server, keyed by state.
func (s *Service) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ReturnTo string `json:"return_to"`
		StepUp   bool   `json:"step_up"`
	}
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	party, err := s.relyingParty(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	state, nonce, verifier := random(), random(), random()
	now := s.d.Clock.Now()
	s.mu.Lock()
	for k, p := range s.pending {
		if now.Sub(p.createdAt) > loginTTL || now.Before(p.createdAt.Add(-time.Hour)) {
			delete(s.pending, k)
		}
	}
	s.pending[state] = pendingLogin{nonce: nonce, verifier: verifier,
		returnTo: safeReturnTo(in.ReturnTo), createdAt: now}
	s.mu.Unlock()

	sum := sha256.Sum256([]byte(verifier))
	opts := []rp.AuthURLOpt{
		rp.WithCodeChallenge(httpapi.B64(sum[:])),
		rp.AuthURLOpt(rp.WithURLParam("nonce", nonce)),
	}
	if in.StepUp {
		opts = append(opts, rp.AuthURLOpt(rp.WithURLParam("max_age", stepUpMaxAge)))
	}
	authURL := sameOriginPath(rp.AuthURL(state, party, opts...), s.d.RedirectURI)
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{"authorize_url": authURL})
}

// errLogin is a failed callback, reported to the SPA by code (the same codes
// shown by /login-error?code=).
type errLogin struct{ code string }

func (e errLogin) Error() string { return "auth: login failed: " + e.code }

// loginErrorMessages are the messages of the callback errors.
var loginErrorMessages = map[string]string{
	"invalid_state": "Unknown, used or expired login state.",
	"token_invalid": "The provider's answer could not be verified.",
	"mfa_required":  "Multi-factor authentication is required.",
	"unknown_user":  "No account matches this identity.",
	"access_denied": "The login was refused.",
}

// callbackInput is the body of POST /auth/callback.
type callbackInput struct {
	Code  string `json:"code"`
	State string `json:"state"`
	Error string `json:"error"`
}

// callback completes the flow: code exchange, token checks, account lookup,
// session creation. The session token is returned in the body only.
func (s *Service) callback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in callbackInput
	if err := httpapi.DecodeJSON(w, r, &in, 0); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	u, returnTo, authTime, err := s.exchange(ctx, in)
	if err != nil {
		s.loginFailed(w, r, u, err)
		return
	}
	// Step-up (spec fetta-2 §4.2): a valid bearer of the same user is
	// replaced by the new session; any other bearer is ignored.
	replaced := s.replaceableSession(r, u.ID)
	var token string
	var expiresAt time.Time
	err = s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		// The account may have been locked or revoked since the provider
		// checked the credentials. A lock that is over ends here too: an
		// external provider does not know about it.
		switch err := s.d.Users.Admit(ctx, q, u.ID); {
		case errors.Is(err, users.ErrAccountLocked), errors.Is(err, users.ErrNoUser):
			return errLogin{"access_denied"}
		case err != nil:
			return err
		}
		if replaced != "" {
			if err := q.DeleteSession(ctx, replaced); err != nil {
				return fmt.Errorf("auth: replace session: %w", err)
			}
		}
		var err error
		if token, expiresAt, err = s.createSession(ctx, q, u, authTime); err != nil {
			return err
		}
		after := map[string]any{"user_id": u.ID}
		if replaced != "" {
			after["session_replaced"] = true
		}
		return s.d.Audit.Append(ctx, q, audit.Event{
			SchoolID: u.SchoolID, ActorID: u.ID, ActorRole: u.Role, Entity: "auth", Action: "login_succeeded",
			RecordID: u.ID, After: after,
		})
	})
	if err != nil {
		s.loginFailed(w, r, u, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]string{
		"session_token": token,
		"expires_at":    expiresAt.UTC().Format(time.RFC3339Nano),
		"return_to":     returnTo,
	})
}

// loginFailed answers a failed callback. Login errors are audited; u may be
// the zero User when the account is not known.
func (s *Service) loginFailed(w http.ResponseWriter, r *http.Request, u users.User, err error) {
	var le errLogin
	if !errors.As(err, &le) {
		httpapi.WriteError(w, r, err)
		return
	}
	ctx := r.Context()
	ev := audit.Event{Entity: "auth", Action: "login_failed"}
	if u.ID != "" {
		ev.SchoolID, ev.RecordID = u.SchoolID, u.ID
		ev.After = map[string]string{"reason": le.code}
	}
	if err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error { return s.d.Audit.Append(ctx, q, ev) }); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteError(w, r, httpapi.NewError(http.StatusBadRequest, le.code, loginErrorMessages[le.code]))
}

// replaceableSession returns the id of the session of the request's bearer
// token when it is valid and belongs to userID, else "". It runs outside the
// callback transaction (the session lookup uses the shared connection).
func (s *Service) replaceableSession(r *http.Request, userID string) string {
	token, ok := bearerToken(r)
	if !ok {
		return ""
	}
	sess, err := s.lookupSession(r.Context(), token)
	if err != nil || sess.UserID != userID {
		return ""
	}
	return sess.ID
}

// exchange validates the callback and returns the authenticated account.
// On failure the returned user may still be set (for the audit row).
func (s *Service) exchange(ctx context.Context, in callbackInput) (users.User, string, time.Time, error) {
	s.mu.Lock()
	p, ok := s.pending[in.State]
	delete(s.pending, in.State)
	s.mu.Unlock()
	if !ok || in.State == "" || s.d.Clock.Now().Sub(p.createdAt) > loginTTL {
		return users.User{}, "", time.Time{}, errLogin{"invalid_state"}
	}
	if in.Error != "" {
		return users.User{}, "", time.Time{}, errLogin{"access_denied"}
	}
	if in.Code == "" {
		return users.User{}, "", time.Time{}, errLogin{"token_invalid"}
	}
	party, err := s.relyingParty(ctx)
	if err != nil {
		return users.User{}, "", time.Time{}, err
	}
	tokens, err := rp.CodeExchange[*oidc.IDTokenClaims](context.WithValue(ctx, nonceKey{}, p.nonce), in.Code, party,
		rp.WithCodeVerifier(p.verifier))
	if err != nil {
		slog.WarnContext(ctx, "auth: code exchange failed", "err", err)
		return users.User{}, "", time.Time{}, errLogin{"token_invalid"}
	}
	claims := tokens.IDTokenClaims
	if !slices.ContainsFunc(claims.AuthenticationMethodsReferences, func(v string) bool { return slices.Contains(s.d.MFAAMR, v) }) {
		return users.User{}, "", time.Time{}, errLogin{"mfa_required"}
	}
	authTime := claims.GetAuthTime()
	if authTime.IsZero() {
		return users.User{}, "", time.Time{}, errLogin{"token_invalid"}
	}
	// The token's issuer has been verified against s.d.Issuer above.
	u, err := s.d.Users.ByOIDC(ctx, s.d.AccountIssuer, claims.Subject)
	if errors.Is(err, users.ErrNoUser) {
		return users.User{}, "", time.Time{}, errLogin{"unknown_user"}
	}
	if err != nil {
		return users.User{}, "", time.Time{}, err
	}
	// Whether the account may log in is checked with the session creation.
	return u, p.returnTo, authTime, nil
}

// logout ends the session of the bearer token on the server. It runs behind
// RequireSession, so a missing or invalid token gives 401.
func (s *Service) logout(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sess, _ := SessionFrom(ctx)
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		if err := q.DeleteSession(ctx, sess.ID); err != nil {
			return fmt.Errorf("auth: delete session: %w", err)
		}
		return s.d.Audit.Append(ctx, q, audit.Event{
			SchoolID: sess.SchoolID, ActorID: sess.UserID, ActorRole: sess.Role,
			Entity: "auth", Action: "logout", RecordID: sess.UserID,
		})
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// session describes the current session.
func (s *Service) session(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sess, _ := SessionFrom(ctx)
	u, err := s.d.Users.Get(ctx, sess.UserID)
	if err != nil {
		httpapi.WriteError(w, r, httpapi.ErrUnauthenticated)
		return
	}
	sc, err := s.d.Schools.Get(ctx, sess.SchoolID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	type userJSON struct {
		ID        string `json:"id"`
		Username  string `json:"username"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
		Role      string `json:"role"`
	}
	type schoolJSON struct {
		ID   string `json:"id"`
		Code string `json:"code"`
		Name string `json:"name"`
	}
	httpapi.WriteJSON(w, http.StatusOK, struct {
		User      userJSON   `json:"user"`
		School    schoolJSON `json:"school"`
		AuthTime  string     `json:"auth_time"`
		ExpiresAt string     `json:"expires_at"`
	}{
		User:      userJSON{ID: u.ID, Username: u.Username, FirstName: u.FirstName, LastName: u.LastName, Role: u.Role},
		School:    schoolJSON{ID: sc.ID, Code: sc.Code, Name: sc.Name},
		AuthTime:  sess.AuthTime.UTC().Format(time.RFC3339),
		ExpiresAt: sess.ExpiresAt.UTC().Format(time.RFC3339Nano),
	})
}
