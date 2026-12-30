// Package identity carries the authenticated actor of a request through the
// context, so that domain modules can read it without depending on the
// authentication module.
package identity

import (
	"context"
	"net/http"
	"time"

	"github.com/onlitest/scrinium/internal/httpapi"
)

// Roles.
const (
	RolePrincipal = "principal"
	RoleTeacher   = "teacher"
)

// Actor is the authenticated user behind a request.
type Actor struct {
	// SessionID is the session of the request, spared when an operation
	// closes the other sessions of the school.
	SessionID string
	UserID    string
	SchoolID  string
	Role      string
	// AuthTime is when the user last authenticated (the session's
	// auth_time); step-up checks compare it with the clock.
	AuthTime time.Time
	// Device is the computer or the browser of the request, for the register of
	// the consultations (docs/specs/fetta-7.md §3.1).
	Device string
}

type ctxKey struct{}

// With returns a context carrying the actor.
func With(ctx context.Context, a Actor) context.Context { return context.WithValue(ctx, ctxKey{}, a) }

// From returns the actor of the context, if any.
func From(ctx context.Context) (Actor, bool) {
	a, ok := ctx.Value(ctxKey{}).(Actor)
	return a, ok
}

// RequireRole lets the request through only if the actor has one of the
// roles; otherwise it answers 401 (no actor) or 403 forbidden.
func RequireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			a, ok := From(r.Context())
			if !ok {
				httpapi.WriteError(w, r, httpapi.ErrUnauthenticated)
				return
			}
			for _, role := range roles {
				if a.Role == role {
					next.ServeHTTP(w, r)
					return
				}
			}
			httpapi.WriteError(w, r, httpapi.ErrForbidden)
		})
	}
}
