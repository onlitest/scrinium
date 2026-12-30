package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
	"github.com/onlitest/scrinium/internal/users"
)

// Session lifetime.
const (
	IdleTimeout     = 30 * time.Minute
	AbsoluteTimeout = 8 * time.Hour
)

// Session is a valid server session.
type Session struct {
	ID        string
	UserID    string
	SchoolID  string
	Role      string
	AuthTime  time.Time
	ExpiresAt time.Time
}

type sessionKey struct{}

// SessionFrom returns the session stored in the context by RequireSession.
func SessionFrom(ctx context.Context) (Session, bool) {
	s, ok := ctx.Value(sessionKey{}).(Session)
	return s, ok
}

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// createSession stores a new session in q and returns its bearer token (256
// random bits, base64url) and its expiry. Only the token's SHA-256 is stored.
func (s *Service) createSession(ctx context.Context, q *sqlcdb.Queries, u users.User, authTime time.Time) (string, time.Time, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, fmt.Errorf("auth: random: %w", err)
	}
	token := httpapi.B64(raw)
	now := s.d.Clock.Now()
	if err := q.CreateSession(ctx, sqlcdb.CreateSessionParams{
		ID: uuid.NewString(), SchoolID: u.SchoolID, UserID: u.ID, TokenHash: hashToken(token),
		AuthTime: authTime.UnixMilli(), CreatedAt: now.UnixMilli(), LastSeenAt: now.UnixMilli(),
	}); err != nil {
		return "", time.Time{}, fmt.Errorf("auth: create session: %w", err)
	}
	return token, expiry(now, authTime), nil
}

// expiry is the nearer of the idle and the absolute timeout.
func expiry(lastSeen, authTime time.Time) time.Time {
	exp := lastSeen.Add(IdleTimeout)
	if abs := authTime.Add(AbsoluteTimeout); abs.Before(exp) {
		exp = abs
	}
	return exp
}

// lookupSession validates a bearer token, extends the idle timeout and
// returns the session. It returns httpapi.ErrUnauthenticated when the session
// is unknown, expired or its user is revoked. A locked user keeps the sessions
// left open by the lock (login failures close none, spec fetta-3 §4.7).
func (s *Service) lookupSession(ctx context.Context, token string) (Session, error) {
	q := s.d.Store.Queries
	row, err := q.GetSessionByTokenHash(ctx, hashToken(token))
	if store.IsNotFound(err) {
		return Session{}, httpapi.ErrUnauthenticated
	}
	if err != nil {
		return Session{}, fmt.Errorf("auth: session: %w", err)
	}
	now := s.d.Clock.Now()
	lastSeen := time.UnixMilli(row.LastSeenAt)
	authTime := time.UnixMilli(row.AuthTime)
	if now.Sub(lastSeen) > IdleTimeout || now.Sub(authTime) > AbsoluteTimeout {
		if err := q.DeleteSession(ctx, row.ID); err != nil {
			return Session{}, fmt.Errorf("auth: delete session: %w", err)
		}
		return Session{}, httpapi.ErrUnauthenticated
	}
	u, err := s.d.Users.Get(ctx, row.UserID)
	if err != nil || (u.Status != users.StatusActive && u.Status != users.StatusLocked) {
		return Session{}, httpapi.ErrUnauthenticated
	}
	if err := q.TouchSession(ctx, sqlcdb.TouchSessionParams{LastSeenAt: now.UnixMilli(), ID: row.ID}); err != nil {
		return Session{}, fmt.Errorf("auth: touch session: %w", err)
	}
	return Session{ID: row.ID, UserID: u.ID, SchoolID: u.SchoolID, Role: u.Role, AuthTime: authTime,
		ExpiresAt: expiry(now, authTime)}, nil
}

// bearerToken extracts the token of an "Authorization: Bearer <token>"
// header. Only the base64url alphabet is accepted, so malformed values never
// reach the database. Cookies and query parameters are ignored.
func bearerToken(r *http.Request) (string, bool) {
	vals := r.Header.Values("Authorization")
	if len(vals) != 1 {
		return "", false
	}
	scheme, token, ok := strings.Cut(vals[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" || len(token) > 256 {
		return "", false
	}
	for _, c := range token {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return "", false
		}
	}
	return token, true
}

// RequireSession is the middleware of every protected route: it answers
// 401 unauthenticated without a valid bearer token and otherwise puts the
// session and the identity.Actor in the context.
func (s *Service) RequireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r)
		if !ok {
			httpapi.WriteError(w, r, httpapi.ErrUnauthenticated)
			return
		}
		sess, err := s.lookupSession(r.Context(), token)
		if err != nil {
			httpapi.WriteError(w, r, err)
			return
		}
		ctx := context.WithValue(r.Context(), sessionKey{}, sess)
		ctx = identity.With(ctx, identity.Actor{
			SessionID: sess.ID, UserID: sess.UserID, SchoolID: sess.SchoolID, Role: sess.Role, AuthTime: sess.AuthTime,
			Device: s.d.Device(r),
		})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
