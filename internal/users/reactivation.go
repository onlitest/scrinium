package users

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// ErrNotATeacher refuses the reactivation of a principal, who uses the
// recovery sheet instead.
var ErrNotATeacher = httpapi.NewError(http.StatusConflict, "not_a_teacher", "Only a teacher can be reactivated.")

// Reactivate gives a new activation code to a teacher who forgot the
// password (US-38, docs/specs/fetta-6.md §4.1). The account goes back to
// invited: its credentials, key pair and wrapped keys are deleted at once,
// while username, grants (without their keys) and history stay.
func (s *Service) Reactivate(ctx context.Context, by identity.Actor, id string) (Invitation, error) {
	var out Invitation
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		u, err := Load(ctx, q, by.SchoolID, id)
		if err != nil {
			return err
		}
		if u.Role != identity.RoleTeacher {
			return ErrNotATeacher
		}
		if u.Status != StatusActive && u.Status != StatusLocked {
			return ErrUserNotActive
		}
		if err := checkLastHolder(ctx, q, u.ID); err != nil {
			return err
		}
		if n, err := q.StartReactivation(ctx, u.ID); err != nil {
			return fmt.Errorf("users: reactivate: %w", err)
		} else if n != 1 {
			return ErrUserNotActive
		}
		for _, drop := range []func(context.Context, string) error{
			q.DeleteUserRegistryKey, q.DeleteUserYearKeys, q.EmptyUserGrantKeys, q.DeleteUserSessions, q.ClearLoginFailures,
		} {
			if err := drop(ctx, u.ID); err != nil {
				return fmt.Errorf("users: reactivate: delete: %w", err)
			}
		}
		if err := s.audit(ctx, q, by, "reactivation_started", u.ID, map[string]string{"user_id": u.ID}); err != nil {
			return err
		}
		out, err = s.replaceCode(ctx, q, by.SchoolID, u.ID)
		return err
	})
	return out, err
}

// replaceCode gives an invited user a new activation code. The earlier codes
// are marked as used, which also stops the activations they started.
func (s *Service) replaceCode(ctx context.Context, q *sqlcdb.Queries, schoolID, userID string) (Invitation, error) {
	if err := q.InvalidateActivationCodes(ctx, sqlcdb.InvalidateActivationCodesParams{
		UsedAt: sql.NullInt64{Int64: s.d.Clock.Now().UnixMilli(), Valid: true}, UserID: userID,
	}); err != nil {
		return Invitation{}, fmt.Errorf("users: invalidate codes: %w", err)
	}
	code, err := s.newCode(ctx, q, schoolID, userID)
	if err != nil {
		return Invitation{}, err
	}
	return s.invitation(ctx, q, schoolID, userID, code)
}
