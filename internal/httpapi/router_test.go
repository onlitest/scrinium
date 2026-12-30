package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/go-chi/chi/v5"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

func TestHealth(t *testing.T) {
	for _, tc := range []struct {
		name string
		db   fakeDB
		code int
	}{
		{"ok", fakeDB{}, http.StatusOK},
		{"db down", fakeDB{errors.New("x")}, http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewRouter(Deps{DB: tc.db, Version: "test"})
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
			if rec.Code != tc.code {
				t.Fatalf("code = %d, want %d", rec.Code, tc.code)
			}
			if rec.Header().Get("Content-Security-Policy") == "" {
				t.Fatal("CSP missing")
			}
			if !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
				t.Fatal("no-store missing")
			}
		})
	}
}

func TestSPAFallbackToIndex(t *testing.T) {
	static := fstest.MapFS{"index.html": {Data: []byte("<app-root></app-root>")}}
	h := NewRouter(Deps{Static: static})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/iniziative/123", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "<app-root></app-root>" {
		t.Fatalf("SPA fallback failed: %d %q", rec.Code, rec.Body.String())
	}
}

func TestNoCookiesNoCSRF(t *testing.T) {
	h := NewRouter(Deps{API: func(r chi.Router) {
		r.Post("/echo", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	}})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/echo", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("unsafe request without any CSRF header: %d %s", rec.Code, rec.Body)
	}
	if sc := rec.Header().Values("Set-Cookie"); len(sc) > 0 {
		t.Fatalf("router sets cookies: %q", sc)
	}
}
