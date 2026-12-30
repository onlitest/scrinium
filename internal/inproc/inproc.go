// Package inproc provides an http.RoundTripper that serves requests with an
// in-process http.Handler, without opening network connections. The
// Relying Party uses it to reach the embedded OpenID Provider (discovery,
// token, JWKS) both on the desktop, where no port is open, and on the server.
package inproc

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"sync/atomic"
)

// Transport routes requests to Handler. The handler can be set after the
// transport is created (the router that contains the provider is built
// after the client that calls it).
type Transport struct {
	handler atomic.Pointer[http.Handler]
}

// SetHandler sets the handler that serves the requests.
func (t *Transport) SetHandler(h http.Handler) { t.handler.Store(&h) }

// RoundTrip implements http.RoundTripper.
func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	hp := t.handler.Load()
	if hp == nil {
		return nil, errors.New("inproc: no handler")
	}
	// Like a real network hop, the server side gets a fresh context: only
	// cancellation propagates, no values (for example routing state of the
	// request that triggered this call).
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stop := context.AfterFunc(req.Context(), cancel)
	defer stop()
	r := req.Clone(ctx)
	r.RequestURI = req.URL.RequestURI()
	r.RemoteAddr = "127.0.0.1:0"
	if r.Host == "" {
		r.Host = req.URL.Host
	}
	if r.Body == nil {
		r.Body = http.NoBody
	}
	if req.Body != nil {
		defer req.Body.Close()
	}
	rec := &recorder{header: http.Header{}, status: http.StatusOK}
	(*hp).ServeHTTP(rec, r)
	return &http.Response{
		Status:        http.StatusText(rec.status),
		StatusCode:    rec.status,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        rec.header,
		Body:          io.NopCloser(bytes.NewReader(rec.body.Bytes())),
		ContentLength: int64(rec.body.Len()),
		Request:       req,
	}, nil
}

// recorder is a minimal http.ResponseWriter that buffers the response.
type recorder struct {
	header      http.Header
	body        bytes.Buffer
	status      int
	wroteHeader bool
}

func (r *recorder) Header() http.Header { return r.header }

func (r *recorder) WriteHeader(code int) {
	if r.wroteHeader {
		return
	}
	r.wroteHeader = true
	r.status = code
	r.header = r.header.Clone()
}

func (r *recorder) Write(b []byte) (int, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	return r.body.Write(b)
}
