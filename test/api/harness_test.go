// Package apitest contains black-box API tests for slice 1 of Scrinium.
//
// The tests are written from docs/specs/fetta-1.md, api/openapi.yaml and
// docs/user-stories.md only. They build the whole application with app.New,
// talk to App.Handler in-process through a regular http.Client and, where the
// specification allows it, read or tamper with the audit_log table of the
// SQLite file.
package apitest

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"database/sql"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/onlitest/scrinium/internal/app"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/config"
)

// publicURL is the public origin configured for every test app.
const publicURL = "http://scrinium.test"

// startTime is the initial time of the fake clock.
var startTime = time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

// Synthetic test data.
const (
	schoolCode      = "RMIC81500X"
	schoolName      = "Istituto Comprensivo Sintetico di Prova"
	principalFirst  = "Quintilla"
	principalLast   = "Vercellottiz"
	defaultUsername = "q.vercellotti"
	// defaultCheckCode is a canonical Crockford code containing 0 and 1 so
	// that the O→0 and I/L→1 aliases can be exercised.
	defaultCheckCode = "7K0M1QXA"
)

// ---------------------------------------------------------------------------
// Environment
// ---------------------------------------------------------------------------

// Env is one isolated application instance with its own data directory,
// SQLite file and fake clock.
type Env struct {
	t       *testing.T
	Clock   *clock.Fake
	DataDir string
	DSN     string
	Cfg     config.Config

	mu  sync.Mutex
	app *app.App
}

// newEnv builds a fresh application. It is closed automatically at the end of
// the test.
func newEnv(t *testing.T) *Env {
	t.Helper()
	dir := t.TempDir()
	e := &Env{
		t:       t,
		Clock:   clock.NewFake(startTime),
		DataDir: dir,
		DSN:     filepath.Join(dir, "scrinium.db"),
	}
	e.Cfg = config.Config{
		Mode:              config.ModeServer,
		Addr:              "127.0.0.1:18080",
		DBDriver:          "sqlite",
		DBDSN:             e.DSN,
		DataDir:           dir,
		PublicURL:         publicURL,
		Keystore:          "file",
		Argon2MemoryKiB:   8192,
		Argon2Iterations:  1,
		Argon2Parallelism: 1,
		Clock:             e.Clock,
	}
	e.Start()
	t.Cleanup(e.Stop)
	return e
}

// Start builds the application with app.New on the environment's config.
func (e *Env) Start() {
	e.t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.app != nil {
		e.t.Fatal("app already running")
	}
	a, err := app.New(context.Background(), e.Cfg)
	if err != nil {
		e.t.Fatalf("app.New: %v", err)
	}
	e.app = a
}

// Stop closes the application (idempotent).
func (e *Env) Stop() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.app != nil {
		e.app.Close()
		e.app = nil
	}
}

// Restart closes and rebuilds the application on the same data directory.
func (e *Env) Restart() {
	e.t.Helper()
	e.Stop()
	e.Start()
}

func (e *Env) handler() http.Handler {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.app == nil {
		e.t.Fatal("app is not running")
	}
	return e.app.Handler
}

// Now returns the fake clock's current time.
func (e *Env) Now() time.Time { return e.Clock.Now() }

// Advance moves the fake clock forward.
func (e *Env) Advance(d time.Duration) { e.Clock.Advance(d) }

// SetTime sets the fake clock.
func (e *Env) SetTime(t time.Time) { e.Clock.Set(t) }

// ---------------------------------------------------------------------------
// In-process HTTP client
// ---------------------------------------------------------------------------

type handlerTransport struct{ env *Env }

func (h handlerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.RequestURI = req.URL.RequestURI()
	r.RemoteAddr = "192.0.2.10:40000"
	if r.Host == "" {
		r.Host = req.URL.Host
	}
	if r.Body == nil {
		r.Body = http.NoBody
	}
	rec := httptest.NewRecorder()
	h.env.handler().ServeHTTP(rec, r)
	resp := rec.Result()
	resp.Request = req
	return resp, nil
}

// Client is an API client as the SPA uses it: no cookies, no automatic
// redirects; once logged in every request carries Authorization: Bearer.
type Client struct {
	t    *testing.T
	env  *Env
	HTTP *http.Client
	// Token is the session token returned by POST /auth/callback ("" when
	// not logged in). Raw sends it as Authorization: Bearer.
	Token string
	// Log keeps every response received by this client, in order.
	Log []*Response
}

// newClient returns a client bound to env with no session.
func (e *Env) newClient() *Client {
	return &Client{
		t:   e.t,
		env: e,
		HTTP: &http.Client{
			Transport: handlerTransport{env: e},
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// Response is a fully-read HTTP response.
type Response struct {
	Method string
	Status int
	Header http.Header
	Body   []byte
	URL    *url.URL
}

// JSON decodes the body into v, failing the test on error.
func (r *Response) JSON(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.Body, v); err != nil {
		t.Fatalf("decode JSON (status %d): %v; body: %s", r.Status, err, r.Body)
	}
}

// APIError is the error body shape.
type APIError struct {
	Error struct {
		Code    string            `json:"code"`
		Message string            `json:"message"`
		Fields  map[string]string `json:"fields"`
	} `json:"error"`
}

// Err decodes the error body (zero value if it is not an error body).
func (r *Response) Err() APIError {
	var e APIError
	_ = json.Unmarshal(r.Body, &e)
	return e
}

// Location returns the Location header resolved against the request URL.
func (r *Response) Location(t *testing.T) *url.URL {
	t.Helper()
	loc := r.Header.Get("Location")
	if loc == "" {
		t.Fatalf("no Location header (status %d, body %s)", r.Status, r.Body)
	}
	u, err := url.Parse(loc)
	if err != nil {
		t.Fatalf("bad Location %q: %v", loc, err)
	}
	base := r.URL
	if base == nil {
		base, _ = url.Parse(publicURL + "/")
	}
	return base.ResolveReference(u)
}

// absURL makes path absolute on the environment's current public origin
// (Cfg.PublicURL, which a test may change between Stop and Start).
func (e *Env) absURL(path string) string {
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	return e.Cfg.PublicURL + path
}

// resolveURL resolves a URL returned by the API (relative or absolute)
// against the public origin.
func resolveURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatalf("bad URL %q: %v", s, err)
	}
	base, _ := url.Parse(publicURL + "/")
	return base.ResolveReference(u)
}

// Raw sends a request with the given body and headers. It sets
// Accept: application/json and, when the client holds a token,
// Authorization: Bearer <token>. A header in headers overrides those; an
// empty value removes the header. Any Set-Cookie in the response is a test
// error: the server never sets cookies (spec §3.2).
func (c *Client) Raw(method, path string, body []byte, headers map[string]string) *Response {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, c.env.absURL(path), rd)
	if err != nil {
		c.t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	for k, v := range headers {
		if v == "" {
			req.Header.Del(k)
			continue
		}
		req.Header.Set(k, v)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	out := &Response{Method: method, Status: resp.StatusCode, Header: resp.Header, Body: b, URL: req.URL}
	c.Log = append(c.Log, out)
	if sc := resp.Header.Values("Set-Cookie"); len(sc) > 0 {
		c.t.Errorf("%s %s (status %d) sets cookies: %q", method, path, resp.StatusCode, sc)
	}
	return out
}

// Get sends a GET request.
func (c *Client) Get(path string) *Response {
	c.t.Helper()
	return c.Raw(http.MethodGet, path, nil, nil)
}

// Do sends a JSON request. body may be nil, a []byte (sent as is) or any
// value encoded as JSON. No CSRF header exists any more.
func (c *Client) Do(method, path string, body any) *Response {
	c.t.Helper()
	var raw []byte
	switch b := body.(type) {
	case nil:
	case []byte:
		raw = b
	default:
		raw = mustJSON(c.t, b)
	}
	if raw == nil && method != http.MethodGet && method != http.MethodHead {
		raw = []byte{}
	}
	return c.Raw(method, path, raw, nil)
}

// Post sends a JSON POST.
func (c *Client) Post(path string, body any) *Response {
	c.t.Helper()
	return c.Do(http.MethodPost, path, body)
}

// Put sends a JSON PUT.
func (c *Client) Put(path string, body any) *Response {
	c.t.Helper()
	return c.Do(http.MethodPut, path, body)
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// ---------------------------------------------------------------------------
// Assertions
// ---------------------------------------------------------------------------

func wantStatus(t *testing.T, r *Response, status int) {
	t.Helper()
	if r.Status != status {
		t.Fatalf("status = %d, want %d; body: %s", r.Status, status, r.Body)
	}
}

// wantError checks status and error code.
func wantError(t *testing.T, r *Response, status int, code string) APIError {
	t.Helper()
	wantStatus(t, r, status)
	e := r.Err()
	if e.Error.Code != code {
		t.Fatalf("error code = %q, want %q; body: %s", e.Error.Code, code, r.Body)
	}
	if e.Error.Message == "" {
		t.Errorf("error message is empty; body: %s", r.Body)
	}
	return e
}

// wantFieldError checks a 400 invalid_request mentioning field.
func wantFieldError(t *testing.T, r *Response, field string) {
	t.Helper()
	e := wantError(t, r, http.StatusBadRequest, "invalid_request")
	if _, ok := e.Error.Fields[field]; !ok {
		t.Fatalf("fields = %v, want key %q", e.Error.Fields, field)
	}
}

// ---------------------------------------------------------------------------
// Binary helpers
// ---------------------------------------------------------------------------

func randBytes(t *testing.T, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func unb64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		t.Fatalf("not base64url without padding: %q: %v", s, err)
	}
	return b
}

// newAuthSecret returns 32 random bytes.
func newAuthSecret(t *testing.T) []byte { return randBytes(t, 32) }

// newPublicKey returns 65 random bytes starting with 0x04 (the server only
// checks the format).
func newPublicKey(t *testing.T) []byte {
	b := randBytes(t, 65)
	b[0] = 0x04
	return b
}

// newEnvelope returns an opaque envelope: 0x01 followed by n random bytes
// (n >= 44 for a valid envelope).
func newEnvelopeN(t *testing.T, n int) []byte {
	b := append([]byte{0x01}, randBytes(t, n)...)
	return b
}

// newEnvelope returns a valid-looking envelope of 1+16+12+20+16 bytes.
func newEnvelope(t *testing.T) []byte { return newEnvelopeN(t, 16+12+20+16) }

// newWrappedKey returns 126 bytes starting with 0x01.
func newWrappedKey(t *testing.T) []byte {
	b := randBytes(t, 126)
	b[0] = 0x01
	return b
}

// newLookupHMAC returns 32 random bytes.
func newLookupHMAC(t *testing.T) []byte { return randBytes(t, 32) }

// newUUID returns a random version-4 UUID string.
func newUUID(t *testing.T) string {
	b := randBytes(t, 16)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// checkCodeHash returns SHA-256 of the canonical check code.
func checkCodeHash(code string) []byte {
	s := sha256.Sum256([]byte(code))
	return s[:]
}

// ---------------------------------------------------------------------------
// TOTP (RFC 6238, SHA-1, 6 digits, 30 s)
// ---------------------------------------------------------------------------

// totpAt computes the TOTP code of a base32 secret at time tm.
func totpAt(t *testing.T, secret string, tm time.Time) string {
	t.Helper()
	s := strings.ToUpper(strings.ReplaceAll(secret, " ", ""))
	s = strings.TrimRight(s, "=")
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(s)
	if err != nil {
		t.Fatalf("bad base32 TOTP secret %q: %v", secret, err)
	}
	return hotp(key, uint64(tm.Unix()/30))
}

func hotp(key []byte, counter uint64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	m := hmac.New(sha1.New, key)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := (uint32(sum[off])&0x7f)<<24 | uint32(sum[off+1])<<16 | uint32(sum[off+2])<<8 | uint32(sum[off+3])
	return fmt.Sprintf("%06d", v%1000000)
}

// TestTOTPGenerator checks the generator against the RFC 6238 test vector.
func TestTOTPGenerator(t *testing.T) {
	t.Parallel()
	secret := base32.StdEncoding.EncodeToString([]byte("12345678901234567890"))
	// RFC 6238 Appendix B, SHA-1, T = 59 → 94287082 (8 digits) → 287082.
	if got := totpAt(t, secret, time.Unix(59, 0)); got != "287082" {
		t.Fatalf("totp = %s, want 287082", got)
	}
	if got := totpAt(t, secret, time.Unix(1111111109, 0)); got != "081804" {
		t.Fatalf("totp = %s, want 081804", got)
	}
}

// wrongTOTP returns a 6-digit code different from the codes valid in the
// ±1 window around now.
func wrongTOTP(t *testing.T, secret string, now time.Time) string {
	t.Helper()
	valid := map[string]bool{}
	for _, d := range []time.Duration{-30 * time.Second, 0, 30 * time.Second} {
		valid[totpAt(t, secret, now.Add(d))] = true
	}
	for i := 0; i < 1000000; i++ {
		c := fmt.Sprintf("%06d", (123456+i*7919)%1000000)
		if !valid[c] {
			return c
		}
	}
	t.Fatal("no wrong TOTP code found")
	return ""
}

// ---------------------------------------------------------------------------
// Domain flows
// ---------------------------------------------------------------------------

// Argon2 mirrors the Argon2Params schema.
type Argon2 struct {
	Salt        string `json:"salt"`
	MemoryKiB   int    `json:"memory_kib"`
	Iterations  int    `json:"iterations"`
	Parallelism int    `json:"parallelism"`
}

// Principal holds everything the test knows about an activated user.
type Principal struct {
	FirstName, LastName string
	Username            string
	AuthSecret          []byte
	TOTPSecret          string
	PublicKey           []byte
	EncPrivateKey       []byte
	Argon2              Argon2
	// lastStep is the last TOTP time step used successfully.
	lastStep int64
}

// setupBody returns a valid POST /api/v1/setup body.
func setupBody() map[string]any {
	return map[string]any{
		"notice_acknowledged": true,
		"school": map[string]any{
			"code": schoolCode,
			"name": schoolName,
		},
		"principal": map[string]any{
			"first_name": principalFirst,
			"last_name":  principalLast,
		},
	}
}

// doSetup runs POST /setup with a valid body and returns the activation code.
func (c *Client) doSetup() string {
	c.t.Helper()
	r := c.Post("/api/v1/setup", setupBody())
	wantStatus(c.t, r, http.StatusCreated)
	var out struct {
		ActivationCode string `json:"activation_code"`
	}
	r.JSON(c.t, &out)
	if out.ActivationCode == "" {
		c.t.Fatal("empty activation_code")
	}
	return out.ActivationCode
}

// ActivationStart mirrors the response of activation/start.
type ActivationStart struct {
	ActivationID string `json:"activation_id"`
	User         struct {
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
		Role      string `json:"role"`
	} `json:"user"`
	Argon2 Argon2 `json:"argon2"`
}

func (c *Client) startActivation(code string) ActivationStart {
	c.t.Helper()
	r := c.Post("/api/v1/activation/start", map[string]any{"activation_code": code})
	wantStatus(c.t, r, http.StatusOK)
	var out ActivationStart
	r.JSON(c.t, &out)
	if out.ActivationID == "" {
		c.t.Fatalf("empty activation_id: %s", r.Body)
	}
	return out
}

// TOTPSecret mirrors the response of activation/{id}/totp.
type TOTPSecret struct {
	Secret     string `json:"secret"`
	OtpauthURI string `json:"otpauth_uri"`
}

func totpPath(activationID string) string {
	return "/api/v1/activation/" + activationID + "/totp"
}

// createTOTP calls activation/{id}/totp with {username}; the username is the
// otpauth account name (spec §3.3).
func (c *Client) createTOTP(activationID, username string) TOTPSecret {
	c.t.Helper()
	r := c.Post(totpPath(activationID), map[string]any{"username": username})
	wantStatus(c.t, r, http.StatusOK)
	var out TOTPSecret
	r.JSON(c.t, &out)
	if out.Secret == "" {
		c.t.Fatalf("empty TOTP secret: %s", r.Body)
	}
	return out
}

// otpauthLabel parses an otpauth URI with net/url and returns its decoded
// label (the path without the leading slash). It fails the test unless the URI
// is otpauth://totp/<label>?… with issuer=Scrinium.
func otpauthLabel(t *testing.T, uri string) string {
	t.Helper()
	u, err := url.Parse(uri)
	if err != nil {
		t.Fatalf("otpauth_uri %q does not parse: %v", uri, err)
	}
	if u.Scheme != "otpauth" || u.Host != "totp" || u.Opaque != "" {
		t.Fatalf("otpauth_uri = %q, want otpauth://totp/…", uri)
	}
	if got := u.Query().Get("issuer"); got != "Scrinium" {
		t.Errorf("otpauth_uri issuer = %q, want Scrinium", got)
	}
	return strings.TrimPrefix(u.Path, "/")
}

// completeBody builds a valid activation/complete body for p at time now.
func completeBody(t *testing.T, p *Principal, now time.Time) map[string]any {
	return map[string]any{
		"username":              p.Username,
		"auth_secret":           b64(p.AuthSecret),
		"totp_code":             totpAt(t, p.TOTPSecret, now),
		"public_key":            b64(p.PublicKey),
		"encrypted_private_key": b64(p.EncPrivateKey),
	}
}

// activate runs start → totp → complete for code and returns the principal.
func (c *Client) activate(code string) *Principal {
	c.t.Helper()
	st := c.startActivation(code)
	sec := c.createTOTP(st.ActivationID, defaultUsername)
	p := &Principal{
		FirstName:     st.User.FirstName,
		LastName:      st.User.LastName,
		Username:      defaultUsername,
		AuthSecret:    newAuthSecret(c.t),
		TOTPSecret:    sec.Secret,
		PublicKey:     newPublicKey(c.t),
		EncPrivateKey: newEnvelope(c.t),
		Argon2:        st.Argon2,
	}
	now := c.env.Now()
	r := c.Post("/api/v1/activation/"+st.ActivationID+"/complete", completeBody(c.t, p, now))
	wantStatus(c.t, r, http.StatusNoContent)
	p.lastStep = now.Unix() / 30
	return p
}

// freshTOTP returns a TOTP code for p that has not been used yet, advancing
// the fake clock by 30 s when the current step was already used.
func (c *Client) freshTOTP(p *Principal) string {
	c.t.Helper()
	for c.env.Now().Unix()/30 <= p.lastStep {
		c.env.Advance(30 * time.Second)
	}
	return totpAt(c.t, p.TOTPSecret, c.env.Now())
}

// loginURL runs step 1 (POST /auth/login) and returns the authorize URL
// resolved against the public origin.
func (c *Client) loginURL(returnTo string, stepUp bool) *url.URL {
	c.t.Helper()
	body := map[string]any{}
	if returnTo != "" {
		body["return_to"] = returnTo
	}
	if stepUp {
		body["step_up"] = true
	}
	r := c.Post("/auth/login", body)
	wantStatus(c.t, r, http.StatusOK)
	var out struct {
		AuthorizeURL string `json:"authorize_url"`
	}
	r.JSON(c.t, &out)
	u := resolveURL(c.t, c.env.absURL(out.AuthorizeURL))
	if u.Scheme+"://"+u.Host != c.env.Cfg.PublicURL || u.Path != "/oidc/authorize" {
		c.t.Fatalf("authorize_url = %q, want /oidc/authorize?… on %s", out.AuthorizeURL, c.env.Cfg.PublicURL)
	}
	return u
}

// authorize runs step 2 (GET authorize_url with Accept: application/json)
// and returns the auth request id.
func (c *Client) authorize(authz *url.URL) string {
	c.t.Helper()
	r := c.Get(authz.String())
	wantStatus(c.t, r, http.StatusOK)
	var out struct {
		AuthRequestID string `json:"auth_request_id"`
		LoginURL      string `json:"login_url"`
	}
	r.JSON(c.t, &out)
	if out.AuthRequestID == "" {
		c.t.Fatalf("empty auth_request_id: %s", r.Body)
	}
	lu := resolveURL(c.t, out.LoginURL)
	if lu.Path != "/login" || lu.Query().Get("auth_request") != out.AuthRequestID {
		c.t.Fatalf("login_url = %q, want /login?auth_request=%s", out.LoginURL, out.AuthRequestID)
	}
	return out.AuthRequestID
}

// startLogin runs steps 1–2 of the login flow and returns the auth request id.
func (c *Client) startLogin(returnTo string) string {
	c.t.Helper()
	return c.authorize(c.loginURL(returnTo, false))
}

// challenge runs step 3.
func (c *Client) challenge(authReq, username string) *Response {
	c.t.Helper()
	return c.Post("/oidc/login/"+url.PathEscape(authReq)+"/challenge", map[string]any{"username": username})
}

// submitLogin runs step 4.
func (c *Client) submitLogin(authReq, username string, authSecret []byte, totp string) *Response {
	c.t.Helper()
	return c.Post("/oidc/login/"+url.PathEscape(authReq), map[string]any{
		"username":    username,
		"auth_secret": b64(authSecret),
		"totp_code":   totp,
	})
}

// redirectTo decodes the {redirect_to} of a successful step 4 and checks
// that it is /oidc/authorize/callback?id=<authReq>.
func redirectTo(t *testing.T, r *Response, authReq string) string {
	t.Helper()
	wantStatus(t, r, http.StatusOK)
	var out struct {
		RedirectTo string `json:"redirect_to"`
	}
	r.JSON(t, &out)
	u := resolveURL(t, out.RedirectTo)
	if u.Path != "/oidc/authorize/callback" || u.Query().Get("id") != authReq {
		t.Fatalf("redirect_to = %q, want /oidc/authorize/callback?id=%s", out.RedirectTo, authReq)
	}
	return out.RedirectTo
}

// authCode runs step 5 (GET redirect_to with Accept: application/json).
func (c *Client) authCode(redirectTo string) (code, state string) {
	c.t.Helper()
	r := c.Get(redirectTo)
	wantStatus(c.t, r, http.StatusOK)
	var out struct {
		Code  string `json:"code"`
		State string `json:"state"`
	}
	r.JSON(c.t, &out)
	if out.Code == "" || out.State == "" {
		c.t.Fatalf("authorize callback without code/state: %s", r.Body)
	}
	return out.Code, out.State
}

// callback runs step 6 (POST /auth/callback) and returns the raw response.
func (c *Client) callback(code, state string) *Response {
	c.t.Helper()
	return c.Post("/auth/callback", map[string]any{"code": code, "state": state})
}

// LoginResult mirrors the 200 body of POST /auth/callback.
type LoginResult struct {
	SessionToken string    `json:"session_token"`
	ExpiresAt    time.Time `json:"expires_at"`
	ReturnTo     string    `json:"return_to"`
}

// acceptSession decodes a successful callback response and stores the token.
func (c *Client) acceptSession(r *Response) LoginResult {
	c.t.Helper()
	wantStatus(c.t, r, http.StatusOK)
	var out LoginResult
	r.JSON(c.t, &out)
	if out.SessionToken == "" {
		c.t.Fatalf("empty session_token: %s", r.Body)
	}
	c.Token = out.SessionToken
	return out
}

// finishLogin runs steps 5–6 from redirect_to, stores the session token and
// returns the callback result.
func (c *Client) finishLogin(redirectTo string) LoginResult {
	c.t.Helper()
	code, state := c.authCode(redirectTo)
	return c.acceptSession(c.callback(code, state))
}

// login runs the whole flow for p with a fresh TOTP code; the client then
// holds the new session token.
func (c *Client) login(p *Principal, returnTo string) LoginResult {
	c.t.Helper()
	id := c.startLogin(returnTo)
	wantStatus(c.t, c.challenge(id, p.Username), http.StatusOK)
	code := c.freshTOTP(p)
	r := c.submitLogin(id, p.Username, p.AuthSecret, code)
	p.lastStep = c.env.Now().Unix() / 30
	return c.finishLogin(redirectTo(c.t, r, id))
}

// bootstrap runs setup, activation and login; returns env, logged-in client
// and the principal.
func bootstrap(t *testing.T) (*Env, *Client, *Principal) {
	t.Helper()
	e := newEnv(t)
	c := e.newClient()
	code := c.doSetup()
	p := c.activate(code)
	c.login(p, "/")
	return e, c, p
}

// Session mirrors the Session schema.
type Session struct {
	User struct {
		ID        string `json:"id"`
		Username  string `json:"username"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
		Role      string `json:"role"`
	} `json:"user"`
	School struct {
		ID   string `json:"id"`
		Code string `json:"code"`
		Name string `json:"name"`
	} `json:"school"`
	AuthTime  time.Time `json:"auth_time"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (c *Client) session() Session {
	c.t.Helper()
	r := c.Get("/auth/session")
	wantStatus(c.t, r, http.StatusOK)
	var s Session
	r.JSON(c.t, &s)
	return s
}

// MyKeys mirrors the MyKeys schema.
type MyKeys struct {
	PublicKey           string  `json:"public_key"`
	EncryptedPrivateKey string  `json:"encrypted_private_key"`
	Argon2              Argon2  `json:"argon2"`
	RegistryKey         *string `json:"registry_key"`
	SchoolYears         []struct {
		SchoolYearID   string `json:"school_year_id"`
		WrappedYearKey string `json:"wrapped_year_key"`
	} `json:"school_years"`
}

// SchoolYear mirrors the SchoolYear schema.
type SchoolYear struct {
	ID               string `json:"id"`
	Label            string `json:"label"`
	Status           string `json:"status"`
	StartsOn         string `json:"starts_on"`
	EndsOn           string `json:"ends_on"`
	RecoveryVerified bool   `json:"recovery_verified"`
}

// YearKeys records what the test sent when opening a year.
type YearKeys struct {
	Label                  string
	RecoveryPublicKey      []byte
	CheckCode              string
	EpochKey               []byte
	WrappedYearKeyUser     []byte
	WrappedYearKeyRecovery []byte
	WrappedRegistryUser    []byte // nil when not sent
	WrappedRegistryRecov   []byte
}

// openYearBody builds an OpenSchoolYearRequest; withRegistryUser controls
// whether wrapped_registry_key_for_user is sent.
func openYearBody(t *testing.T, label string, withRegistryUser bool) (map[string]any, *YearKeys) {
	k := &YearKeys{
		Label:                  label,
		RecoveryPublicKey:      newPublicKey(t),
		CheckCode:              defaultCheckCode,
		EpochKey:               randBytes(t, 32),
		WrappedYearKeyUser:     newWrappedKey(t),
		WrappedYearKeyRecovery: newWrappedKey(t),
		WrappedRegistryRecov:   newWrappedKey(t),
	}
	body := map[string]any{
		"label":                             label,
		"recovery_public_key":               b64(k.RecoveryPublicKey),
		"recovery_check_hash":               b64(checkCodeHash(k.CheckCode)),
		"epoch_key":                         b64(k.EpochKey),
		"wrapped_year_key_for_user":         b64(k.WrappedYearKeyUser),
		"wrapped_year_key_for_recovery":     b64(k.WrappedYearKeyRecovery),
		"wrapped_registry_key_for_recovery": b64(k.WrappedRegistryRecov),
	}
	if withRegistryUser {
		k.WrappedRegistryUser = newWrappedKey(t)
		body["wrapped_registry_key_for_user"] = b64(k.WrappedRegistryUser)
	}
	return body, k
}

// openYear opens a year and returns it with the keys sent.
func (c *Client) openYear(label string, withRegistryUser bool) (SchoolYear, *YearKeys) {
	c.t.Helper()
	body, k := openYearBody(c.t, label, withRegistryUser)
	r := c.Post("/api/v1/school-years", body)
	wantStatus(c.t, r, http.StatusCreated)
	var y SchoolYear
	r.JSON(c.t, &y)
	if y.ID == "" {
		c.t.Fatalf("empty school year id: %s", r.Body)
	}
	return y, k
}

// bootstrapWithYear runs bootstrap and opens 2026/2027.
func bootstrapWithYear(t *testing.T) (*Env, *Client, *Principal, SchoolYear) {
	t.Helper()
	e, c, p := bootstrap(t)
	y, _ := c.openYear("2026/2027", true)
	return e, c, p, y
}

// openSecondYear moves the clock into the 60-day window before the end of
// 2026/2027, logs in again and opens 2027/2028.
func openSecondYear(t *testing.T, e *Env, c *Client, p *Principal) SchoolYear {
	t.Helper()
	e.SetTime(time.Date(2027, 7, 10, 9, 0, 0, 0, time.UTC))
	c.login(p, "/")
	y, _ := c.openYear("2027/2028", false)
	return y
}

// Class mirrors the Class schema.
type Class struct {
	ID           string `json:"id"`
	SchoolYearID string `json:"school_year_id"`
	Grade        int    `json:"grade"`
	Section      string `json:"section"`
	Track        string `json:"track"`
	Name         string `json:"name"`
}

func (c *Client) createClass(yearID string, grade int, section, track string) Class {
	c.t.Helper()
	body := map[string]any{"grade": grade, "section": section}
	if track != "" {
		body["track"] = track
	}
	r := c.Post("/api/v1/school-years/"+yearID+"/classes", body)
	wantStatus(c.t, r, http.StatusCreated)
	var cl Class
	r.JSON(c.t, &cl)
	return cl
}

func (c *Client) listClasses(yearID string) []Class {
	c.t.Helper()
	r := c.Get("/api/v1/school-years/" + yearID + "/classes")
	wantStatus(c.t, r, http.StatusOK)
	var out struct {
		Items []Class `json:"items"`
	}
	r.JSON(c.t, &out)
	return out.Items
}

// Student mirrors the Student schema.
type Student struct {
	ID               string  `json:"id"`
	EncryptedProfile string  `json:"encrypted_profile"`
	LookupHMAC       *string `json:"lookup_hmac"`
	Status           string  `json:"status"`
	Classes          []Class `json:"classes"`
}

// studentBody builds a StudentInput. hmacBytes nil → JSON null.
func studentBody(yearID string, profile, hmacBytes []byte, classIDs ...string) map[string]any {
	var h any
	if hmacBytes != nil {
		h = b64(hmacBytes)
	}
	if classIDs == nil {
		classIDs = []string{}
	}
	return map[string]any{
		"school_year_id":    yearID,
		"encrypted_profile": b64(profile),
		"lookup_hmac":       h,
		"class_ids":         classIDs,
	}
}

func (c *Client) createStudent(yearID string, hmacBytes []byte, classIDs ...string) Student {
	c.t.Helper()
	r := c.Post("/api/v1/students", studentBody(yearID, newEnvelope(c.t), hmacBytes, classIDs...))
	wantStatus(c.t, r, http.StatusCreated)
	var s Student
	r.JSON(c.t, &s)
	if s.ID == "" {
		c.t.Fatalf("empty student id: %s", r.Body)
	}
	return s
}

// listStudents calls GET /students with yearID and extra query parameters.
func (c *Client) listStudents(yearID string, q url.Values) []Student {
	c.t.Helper()
	r := c.listStudentsRaw(yearID, q)
	wantStatus(c.t, r, http.StatusOK)
	var out struct {
		Items []Student `json:"items"`
	}
	r.JSON(c.t, &out)
	return out.Items
}

func (c *Client) listStudentsRaw(yearID string, q url.Values) *Response {
	c.t.Helper()
	if q == nil {
		q = url.Values{}
	}
	q.Set("school_year_id", yearID)
	return c.Get("/api/v1/students?" + q.Encode())
}

func studentIDs(items []Student) []string {
	out := make([]string, len(items))
	for i, s := range items {
		out[i] = s.ID
	}
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// Direct SQLite access (audit_log only, per spec §7)
// ---------------------------------------------------------------------------

// openDB opens the SQLite file of env directly.
func (e *Env) openDB() *sql.DB {
	e.t.Helper()
	db, err := sql.Open("sqlite", e.DSN)
	if err != nil {
		e.t.Fatalf("open sqlite: %v", err)
	}
	if _, err := db.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		e.t.Fatalf("busy_timeout: %v", err)
	}
	e.t.Cleanup(func() { db.Close() })
	return db
}

// AuditRow is one row of audit_log. Nullable text columns are *string;
// nullable blobs are nil when NULL.
type AuditRow struct {
	Seq          int64
	SchoolID     *string
	OccurredAt   string
	ActorID      *string
	ActorRole    *string
	Entity       string
	Action       string
	SchoolYearID *string
	RecordHMAC   []byte
	BeforeData   []byte
	AfterData    []byte
	PrevHash     []byte
	Hash         []byte
	Signature    []byte
	// Null flags for blobs.
	RecordHMACNull, BeforeNull, AfterNull bool
}

func asBytes(v any) ([]byte, bool) {
	switch x := v.(type) {
	case nil:
		return nil, true
	case []byte:
		return append([]byte(nil), x...), false
	case string:
		return []byte(x), false
	default:
		return []byte(fmt.Sprint(x)), false
	}
}

func asStrPtr(v any) *string {
	b, null := asBytes(v)
	if null {
		return nil
	}
	s := string(b)
	return &s
}

// auditRows reads the whole audit_log ordered by seq.
func (e *Env) auditRows() []AuditRow {
	e.t.Helper()
	db := e.openDB()
	defer db.Close()
	rows, err := db.Query(`SELECT seq, school_id, occurred_at, actor_id, actor_role, entity, action,
		school_year_id, record_hmac, before_data, after_data, prev_hash, hash, signature
		FROM audit_log ORDER BY seq`)
	if err != nil {
		e.t.Fatalf("query audit_log: %v", err)
	}
	defer rows.Close()
	var out []AuditRow
	for rows.Next() {
		var seq int64
		vals := make([]any, 13)
		ptrs := []any{&seq}
		for i := range vals {
			ptrs = append(ptrs, &vals[i])
		}
		if err := rows.Scan(ptrs...); err != nil {
			e.t.Fatalf("scan audit_log: %v", err)
		}
		r := AuditRow{Seq: seq}
		r.SchoolID = asStrPtr(vals[0])
		if b, _ := asBytes(vals[1]); b != nil {
			r.OccurredAt = string(b)
		}
		r.ActorID = asStrPtr(vals[2])
		r.ActorRole = asStrPtr(vals[3])
		if b, _ := asBytes(vals[4]); b != nil {
			r.Entity = string(b)
		}
		if b, _ := asBytes(vals[5]); b != nil {
			r.Action = string(b)
		}
		r.SchoolYearID = asStrPtr(vals[6])
		r.RecordHMAC, r.RecordHMACNull = asBytes(vals[7])
		r.BeforeData, r.BeforeNull = asBytes(vals[8])
		r.AfterData, r.AfterNull = asBytes(vals[9])
		r.PrevHash, _ = asBytes(vals[10])
		r.Hash, _ = asBytes(vals[11])
		r.Signature, _ = asBytes(vals[12])
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

// countAudit counts rows with entity/action.
func countAudit(rows []AuditRow, entity, action string) int {
	n := 0
	for _, r := range rows {
		if r.Entity == entity && r.Action == action {
			n++
		}
	}
	return n
}

// findAudit returns the first row with entity/action, or nil.
func findAudit(rows []AuditRow, entity, action string) *AuditRow {
	for i := range rows {
		if rows[i].Entity == entity && rows[i].Action == action {
			return &rows[i]
		}
	}
	return nil
}

func wantAudit(t *testing.T, rows []AuditRow, entity, action string) *AuditRow {
	t.Helper()
	r := findAudit(rows, entity, action)
	if r == nil {
		var got []string
		for _, x := range rows {
			got = append(got, x.Entity+"/"+x.Action)
		}
		t.Fatalf("no audit row %s/%s; rows: %v", entity, action, got)
	}
	return r
}

// dbFileBytes returns the concatenated bytes of the SQLite file and its
// -wal and -journal companions (whichever exist).
func (e *Env) dbFileBytes() []byte {
	e.t.Helper()
	var all []byte
	for _, suffix := range []string{"", "-wal", "-journal", "-shm"} {
		if suffix == "-shm" && runtime.GOOS == "windows" {
			continue // locked while the database is open; it only indexes the -wal
		}
		b, err := os.ReadFile(e.DSN + suffix)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			e.t.Fatalf("read %s: %v", e.DSN+suffix, err)
		}
		all = append(all, b...)
	}
	if len(all) == 0 {
		e.t.Fatalf("SQLite file %s not found", e.DSN)
	}
	return all
}

// encodings returns the representations of b that a database could store.
func encodings(b []byte) map[string][]byte {
	return map[string][]byte{
		"raw":           b,
		"base64url":     []byte(base64.RawURLEncoding.EncodeToString(b)),
		"base64url-pad": []byte(base64.URLEncoding.EncodeToString(b)),
		"base64std":     []byte(base64.RawStdEncoding.EncodeToString(b)),
		"base64std-pad": []byte(base64.StdEncoding.EncodeToString(b)),
		"hex-lower":     []byte(hex.EncodeToString(b)),
		"hex-upper":     []byte(strings.ToUpper(hex.EncodeToString(b))),
	}
}

// assertNotInDB fails if any encoding of secret appears in the DB files.
func (e *Env) assertNotInDB(what string, secret []byte) {
	e.t.Helper()
	data := e.dbFileBytes()
	for name, enc := range encodings(secret) {
		if bytes.Contains(data, enc) {
			e.t.Errorf("%s found in the database file (%s encoding)", what, name)
		}
	}
}
