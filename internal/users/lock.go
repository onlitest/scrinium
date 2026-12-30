package users

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// Lock policy, the same for every cause (docs/specs/fetta-3.md §4.7):
// MaxAttempts attempts within AttemptWindow lock the account for LockDuration.
const (
	MaxAttempts   = 5
	AttemptWindow = 10 * time.Minute
	LockDuration  = 30 * time.Minute
)

// Causes of a lock.
const (
	LockLoginFailures  = "login_failures"
	LockDeniedAttempts = "denied_attempts"
)

// ErrAccountLocked is the answer to a locked user.
var ErrAccountLocked = httpapi.NewError(http.StatusLocked, "account_locked", "The account is locked.")

// lockExpired reports whether the lock of a locked account is over.
func lockExpired(u sqlcdb.AppUser, now time.Time) bool {
	return u.Status == StatusLocked && now.UnixMilli() >= u.LockedUntil.Int64
}

// Lock locks an account in q (a transaction) until LockDuration from now,
// with its account_lock row and the auth/account_locked audit row. Denied
// attempts also close every session; login failures do not, and never extend
// a lock in place.
func (s *Service) Lock(ctx context.Context, q *sqlcdb.Queries, userID, cause string) error {
	u, err := q.GetUser(ctx, userID)
	if err != nil {
		return fmt.Errorf("users: get: %w", err)
	}
	if cause == LockLoginFailures && u.Status != StatusActive {
		return nil
	}
	now := s.d.Clock.Now()
	until := now.Add(LockDuration).UnixMilli()
	n, err := q.LockUser(ctx, sqlcdb.LockUserParams{LockedUntil: sql.NullInt64{Int64: until, Valid: true}, ID: userID})
	if err != nil {
		return fmt.Errorf("users: lock: %w", err)
	}
	if n == 0 {
		return nil // neither active nor locked
	}
	if err := q.CreateAccountLock(ctx, sqlcdb.CreateAccountLockParams{
		ID: uuid.NewString(), SchoolID: u.SchoolID, UserID: userID, Cause: cause,
		LockedAt: now.UnixMilli(), LockedUntil: until,
	}); err != nil {
		return fmt.Errorf("users: account lock: %w", err)
	}
	if cause == LockDeniedAttempts {
		if err := q.DeleteUserSessions(ctx, userID); err != nil {
			return fmt.Errorf("users: close sessions: %w", err)
		}
	}
	return s.d.Audit.Append(ctx, q, audit.Event{
		SchoolID: u.SchoolID, Entity: "auth", Action: "account_locked", RecordID: userID,
		After: map[string]string{"user_id": userID, "cause": cause, "locked_until": httpapi.FormatTime(until)},
	})
}

// Admit checks in q (a transaction) that an account may log in. A lock that
// is over is removed here, with the earlier login failures and the
// auth/account_unlocked audit row. It returns ErrAccountLocked during a lock
// and ErrNoUser for an account that is not activated or is revoked.
func (s *Service) Admit(ctx context.Context, q *sqlcdb.Queries, userID string) error {
	u, err := q.GetUser(ctx, userID)
	if store.IsNotFound(err) {
		return ErrNoUser
	}
	if err != nil {
		return fmt.Errorf("users: get: %w", err)
	}
	switch {
	case u.Status == StatusActive:
		return nil
	case u.Status != StatusLocked:
		return ErrNoUser
	case !lockExpired(u, s.d.Clock.Now()):
		return ErrAccountLocked
	}
	if _, err := q.UnlockUser(ctx, userID); err != nil {
		return fmt.Errorf("users: unlock: %w", err)
	}
	if err := s.ClearLoginFailures(ctx, q, userID); err != nil {
		return err
	}
	return s.d.Audit.Append(ctx, q, audit.Event{
		SchoolID: u.SchoolID, Entity: "auth", Action: "account_unlocked", RecordID: userID,
		After: map[string]string{"user_id": userID},
	})
}

// DeniedAttemptsSince returns the instant (Unix milliseconds, included) from
// which the denied attempts of a user count towards the next lock: the
// attempt window, but never before the last lock. blocked is true while a
// lock for denied attempts is in force: its sessions are closed, so only a
// request that was already running can see it.
func (s *Service) DeniedAttemptsSince(ctx context.Context, q *sqlcdb.Queries, userID string) (since int64, blocked bool, err error) {
	now := s.d.Clock.Now()
	since = now.Add(-AttemptWindow).UnixMilli() + 1
	last, err := q.GetLastAccountLock(ctx, userID)
	if store.IsNotFound(err) {
		return since, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("users: last lock: %w", err)
	}
	from := last.LockedAt
	if last.Cause == LockDeniedAttempts {
		// The attempt that caused the lock has its same instant.
		from++
		blocked = now.UnixMilli() < last.LockedUntil
	}
	return max(since, from), blocked, nil
}

// LockNotice is an account lock not yet acknowledged by the principal.
type LockNotice struct {
	ID          string `json:"id"`
	UserID      string `json:"user_id"`
	FirstName   string `json:"first_name"`
	LastName    string `json:"last_name"`
	Cause       string `json:"cause"`
	LockedAt    string `json:"locked_at"`
	LockedUntil string `json:"locked_until"`
}

// LockNotices returns the school's unacknowledged locks, most recent first.
func (s *Service) LockNotices(ctx context.Context, schoolID string) ([]LockNotice, error) {
	rows, err := s.d.Store.Queries.ListUnacknowledgedLocks(ctx, schoolID)
	if err != nil {
		return nil, fmt.Errorf("users: lock notices: %w", err)
	}
	out := make([]LockNotice, 0, len(rows))
	for _, r := range rows {
		out = append(out, LockNotice{ID: r.ID, UserID: r.UserID, FirstName: r.FirstName, LastName: r.LastName,
			Cause: r.Cause, LockedAt: httpapi.FormatTime(r.LockedAt), LockedUntil: httpapi.FormatTime(r.LockedUntil)})
	}
	return out, nil
}

// AcknowledgeLocks marks every lock of the school as seen.
func (s *Service) AcknowledgeLocks(ctx context.Context, schoolID string) error {
	if err := s.d.Store.Queries.AcknowledgeLocks(ctx, schoolID); err != nil {
		return fmt.Errorf("users: acknowledge locks: %w", err)
	}
	return nil
}
