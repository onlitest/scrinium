// Package httpapi provides the HTTP plumbing shared by every module: the root
// router with common middleware (security headers, no-store), JSON and
// error helpers, and the SPA handler. It does not know the domain modules:
// internal/app mounts their routes through Deps.
//
// Project rule (DM 215/2026, Annex §4 point 3): no public or machine-to-machine
// endpoint towards AI systems (Domain B). Every new route must be added to
// api/allowed_routes.txt and justified in review.
package httpapi

import (
	"context"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// Pinger is the subset of the store used by the health check.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Deps are the router dependencies.
type Deps struct {
	DB      Pinger
	Static  fs.FS
	Version string
	// Routes registers routes on the root router (for example /auth, /oidc).
	Routes func(r chi.Router)
	// API registers routes under /api/v1.
	API func(r chi.Router)
}

// NewRouter builds the complete HTTP handler. It sets no cookies and needs
// no CSRF token: the session travels only in the Authorization header, which
// browsers never attach on their own (docs/specs/fetta-1.md §3.2).
func NewRouter(d Deps) chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	r.Use(securityHeaders)
	r.Use(noStore)

	r.Route("/api/v1", func(r chi.Router) {
		r.NotFound(func(w http.ResponseWriter, r *http.Request) { WriteError(w, r, ErrNotFound) })
		r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
			WriteError(w, r, NewError(http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed."))
		})
		r.Get("/health", health(d))
		if d.API != nil {
			d.API(r)
		}
	})
	if d.Routes != nil {
		d.Routes(r)
	}

	r.Handle("/*", spaHandler(d.Static))
	return r
}

func health(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if d.DB != nil {
			if err := d.DB.Ping(ctx); err != nil {
				WriteError(w, r, NewError(http.StatusServiceUnavailable, "db_unavailable", "The database is not reachable."))
				return
			}
		}
		WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": d.Version})
	}
}

// noStore forbids caching of every API, auth and OIDC response.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/auth/") || strings.HasPrefix(p, "/oidc/") {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Pragma", "no-cache")
		}
		next.ServeHTTP(w, r)
	})
}

// securityHeaders sets restrictive headers: the SPA is the only place where
// identities are in clear text, so no third-party scripts or frames.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Permissions-Policy", "camera=(self), microphone=(), geolocation=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}
