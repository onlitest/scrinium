// Package stepup guards the sensitive operations (docs/specs/fetta-2.md
// §4.2): they require that the user authenticated recently. An older
// authentication gives 401 step_up_required; the session stays valid and the
// client repeats the login with step_up: true.
package stepup

import (
	"net/http"
	"time"

	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
)

// MaxAge is how long an authentication is recent enough.
const MaxAge = 15 * time.Minute

// ErrRequired is the answer when the authentication is too old.
var ErrRequired = httpapi.NewError(http.StatusUnauthorized, "step_up_required",
	"This operation requires a recent authentication: log in again.")

// Require returns the middleware. It runs after the session and role checks
// and before any validation of the request.
func Require(c clock.Clock) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			a, ok := identity.From(r.Context())
			if !ok {
				httpapi.WriteError(w, r, httpapi.ErrUnauthenticated)
				return
			}
			if !Recent(c.Now(), a.AuthTime) {
				httpapi.WriteError(w, r, ErrRequired)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Recent reports whether now − authTime ≤ MaxAge.
func Recent(now, authTime time.Time) bool {
	return !authTime.IsZero() && now.Sub(authTime) <= MaxAge
}
