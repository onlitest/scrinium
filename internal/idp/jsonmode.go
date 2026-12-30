package idp

import (
	"bytes"
	"net/http"
	"net/url"
	"strings"

	"github.com/onlitest/scrinium/internal/httpapi"
)

// The SPA runs the whole login through fetch (docs/specs/fetta-1.md §3.4):
// the desktop webview follows no redirects. The library's authorize and
// authorize/callback endpoints answer with 302; here they keep doing so for
// ordinary requests and answer JSON instead when the request carries
// Accept: application/json.

// errInvalidAuthorize is the answer to an authorization request the provider
// refuses. It is never turned into a redirect.
var errInvalidAuthorize = httpapi.NewError(http.StatusBadRequest, "invalid_request", "Invalid authorization request.")

// wantsJSON reports whether the client asked for a JSON answer.
func wantsJSON(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "application/json")
}

// bufferedResponse captures the response of the library's handler, so that
// it can be inspected before anything is sent.
type bufferedResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func newBufferedResponse() *bufferedResponse {
	return &bufferedResponse{header: http.Header{}}
}

func (b *bufferedResponse) Header() http.Header { return b.header }

func (b *bufferedResponse) WriteHeader(status int) {
	if b.status == 0 {
		b.status = status
	}
}

func (b *bufferedResponse) Write(p []byte) (int, error) {
	if b.status == 0 {
		b.status = http.StatusOK
	}
	return b.body.Write(p)
}

func (b *bufferedResponse) isRedirect() bool { return b.status >= 300 && b.status < 400 }

// location parses the Location header of a redirect.
func (b *bufferedResponse) location() (*url.URL, bool) {
	loc := b.header.Get("Location")
	if loc == "" {
		return nil, false
	}
	u, err := url.Parse(loc)
	return u, err == nil
}

// flush sends the captured response unchanged.
func (b *bufferedResponse) flush(w http.ResponseWriter) {
	for k, v := range b.header {
		w.Header()[k] = v
	}
	status := b.status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_, _ = w.Write(b.body.Bytes())
}

// authorize serves /oidc/authorize. A valid request redirects to the SPA
// login page, or with Accept: application/json answers
// {auth_request_id, login_url}. Every refused request answers 400: the
// library's error redirects to the redirect URI are suppressed.
func (p *Provider) authorize(w http.ResponseWriter, r *http.Request) {
	buf := newBufferedResponse()
	p.opHandler()(buf, r)
	if buf.isRedirect() {
		u, ok := buf.location()
		id := ""
		if ok && u.Scheme == "" && u.Host == "" && u.Path == loginPath {
			id = u.Query().Get("auth_request")
		}
		if id == "" {
			httpapi.WriteError(w, r, errInvalidAuthorize)
			return
		}
		if wantsJSON(r) {
			httpapi.WriteJSON(w, http.StatusOK, map[string]string{"auth_request_id": id, "login_url": u.String()})
			return
		}
		buf.flush(w)
		return
	}
	if buf.status >= 400 && wantsJSON(r) {
		httpapi.WriteError(w, r, errInvalidAuthorize)
		return
	}
	buf.flush(w)
}

// authorizeCallback serves /oidc/authorize/callback. It answers 404
// unknown_auth_request unless the request exists and the user has logged
// in; then the library issues the code and redirects to the Relying Party,
// or with Accept: application/json the answer is {code, state}.
func (p *Provider) authorizeCallback(w http.ResponseWriter, r *http.Request) {
	if err := p.storage.completedRequest(r.URL.Query().Get("id")); err != nil {
		httpapi.WriteError(w, r, ErrUnknownAuthRequest)
		return
	}
	if !wantsJSON(r) {
		p.opHandler()(w, r)
		return
	}
	buf := newBufferedResponse()
	p.opHandler()(buf, r)
	if buf.isRedirect() {
		if u, ok := buf.location(); ok {
			q := u.Query()
			if code := q.Get("code"); code != "" {
				httpapi.WriteJSON(w, http.StatusOK, map[string]string{"code": code, "state": q.Get("state")})
				return
			}
		}
	}
	httpapi.WriteError(w, r, ErrUnknownAuthRequest)
}
