package users

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// Limits of the account management requests, in characters after trimming.
const (
	maxName   = 100
	maxReason = 500
)

// API errors of the account management (docs/specs/fetta-3.md §4.1).
var (
	ErrUserNotActive    = httpapi.NewError(http.StatusConflict, "user_not_active", "The user is not active or lacks the access keys.")
	ErrUserNotInvited   = httpapi.NewError(http.StatusConflict, "user_not_invited", "The user has already activated the account or is revoked.")
	ErrCannotRevokeSelf = httpapi.NewError(http.StatusConflict, "cannot_revoke_self", "You cannot revoke your own account.")
	ErrAlreadyRevoked   = httpapi.NewError(http.StatusConflict, "already_revoked", "The account is already revoked.")
)

// Account is the User schema: never TOTP secrets, hashes or private keys.
type Account struct {
	ID                  string   `json:"id"`
	FirstName           string   `json:"first_name"`
	LastName            string   `json:"last_name"`
	Role                string   `json:"role"`
	Status              string   `json:"status"`
	Username            *string  `json:"username"`
	PublicKey           *string  `json:"public_key"`
	KeyAttestation      *string  `json:"key_attestation"`
	CreatedAt           string   `json:"created_at"`
	ActivatedAt         *string  `json:"activated_at"`
	LockedUntil         *string  `json:"locked_until"`
	InvitationExpiresAt *string  `json:"invitation_expires_at"`
	HasRegistryKey      bool     `json:"has_registry_key"`
	SchoolYearIDs       []string `json:"school_year_ids"`
}

func optTime(v sql.NullInt64) *string {
	if !v.Valid {
		return nil
	}
	t := httpapi.FormatTime(v.Int64)
	return &t
}

// Load returns an account of the school, or 404 not_found.
func Load(ctx context.Context, q *sqlcdb.Queries, schoolID, id string) (sqlcdb.AppUser, error) {
	u, err := q.GetSchoolUser(ctx, sqlcdb.GetSchoolUserParams{ID: strings.ToLower(id), SchoolID: schoolID})
	if store.IsNotFound(err) {
		return sqlcdb.AppUser{}, httpapi.ErrNotFound
	}
	if err != nil {
		return sqlcdb.AppUser{}, fmt.Errorf("users: get: %w", err)
	}
	return u, nil
}

// Reason validates the required reason of a revocation.
func Reason(f httpapi.Fields, v *string) string {
	return requiredText(f, "reason", v, maxReason)
}

func requiredText(f httpapi.Fields, name string, v *string, maxLen int) string {
	if v == nil {
		f.Add(name, "Required.")
		return ""
	}
	s := strings.TrimSpace(*v)
	if n := utf8.RuneCountInString(s); n < 1 || n > maxLen {
		f.Add(name, fmt.Sprintf("Must be 1 to %d characters.", maxLen))
	}
	return s
}

// List returns the accounts of the school by creation time.
func (s *Service) List(ctx context.Context, schoolID string) ([]Account, error) {
	var out []Account
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		var err error
		out, err = s.accounts(ctx, q, schoolID)
		return err
	})
	return out, err
}

func (s *Service) accounts(ctx context.Context, q *sqlcdb.Queries, schoolID string) ([]Account, error) {
	rows, err := q.ListUsers(ctx, schoolID)
	if err != nil {
		return nil, fmt.Errorf("users: list: %w", err)
	}
	holders, err := q.ListRegistryKeyHolders(ctx, schoolID)
	if err != nil {
		return nil, fmt.Errorf("users: registry keys: %w", err)
	}
	hasRegistry := map[string]bool{}
	for _, id := range holders {
		hasRegistry[id] = true
	}
	yearKeys, err := q.ListYearKeyHolders(ctx, schoolID)
	if err != nil {
		return nil, fmt.Errorf("users: year keys: %w", err)
	}
	years := map[string][]string{}
	for _, k := range yearKeys {
		years[k.UserID] = append(years[k.UserID], k.SchoolYearID)
	}
	codes, err := q.ListUnusedActivationCodes(ctx, schoolID)
	if err != nil {
		return nil, fmt.Errorf("users: activation codes: %w", err)
	}
	codeExpiry := map[string]int64{}
	for _, c := range codes {
		codeExpiry[c.UserID] = c.ExpiresAt
	}
	now := s.d.Clock.Now()
	out := make([]Account, 0, len(rows))
	for _, u := range rows {
		a := Account{
			ID: u.ID, FirstName: u.FirstName, LastName: u.LastName, Role: u.Role, Status: u.Status,
			PublicKey: httpapi.OptB64(u.PublicKey), KeyAttestation: httpapi.OptB64(u.KeyAttestation),
			CreatedAt: httpapi.FormatTime(u.CreatedAt), ActivatedAt: optTime(u.ActivatedAt),
			HasRegistryKey: hasRegistry[u.ID], SchoolYearIDs: years[u.ID],
		}
		if u.Username.Valid {
			a.Username = &u.Username.String
		}
		if a.SchoolYearIDs == nil {
			a.SchoolYearIDs = []string{}
		}
		switch {
		case lockExpired(u, now):
			a.Status = StatusActive // the row changes at the next login
		case u.Status == StatusLocked:
			a.LockedUntil = optTime(u.LockedUntil)
		case u.Status == StatusInvited:
			if exp, ok := codeExpiry[u.ID]; ok {
				a.InvitationExpiresAt = optTime(sql.NullInt64{Int64: exp, Valid: true})
			}
		}
		out = append(out, a)
	}
	return out, nil
}

// Invitation is the only answer that carries an activation code.
type Invitation struct {
	User           Account `json:"user"`
	ActivationCode string  `json:"activation_code"`
	ExpiresAt      string  `json:"expires_at"`
}

func (s *Service) invitation(ctx context.Context, q *sqlcdb.Queries, schoolID, userID, code string) (Invitation, error) {
	list, err := s.accounts(ctx, q, schoolID)
	if err != nil {
		return Invitation{}, err
	}
	for _, a := range list {
		if a.ID == userID && a.InvitationExpiresAt != nil {
			return Invitation{User: a, ActivationCode: code, ExpiresAt: *a.InvitationExpiresAt}, nil
		}
	}
	return Invitation{}, fmt.Errorf("users: invitation not found after writing it")
}

// InviteInput is the body of POST /users; nil pointers are missing fields.
type InviteInput struct {
	FirstName *string `json:"first_name"`
	LastName  *string `json:"last_name"`
	Role      *string `json:"role"`
}

// InviteUser invites a teacher or another principal (US-04).
func (s *Service) InviteUser(ctx context.Context, by identity.Actor, in InviteInput) (Invitation, error) {
	f := httpapi.Fields{}
	first := requiredText(f, "first_name", in.FirstName, maxName)
	last := requiredText(f, "last_name", in.LastName, maxName)
	if in.Role == nil {
		f.Add("role", "Required.")
	} else if *in.Role != identity.RoleTeacher && *in.Role != identity.RolePrincipal {
		f.Add("role", "Must be teacher or principal.")
	}
	if err := f.Err(); err != nil {
		return Invitation{}, err
	}
	var out Invitation
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		id, code, err := s.Invite(ctx, q, by, *in.Role, first, last)
		if err != nil {
			return err
		}
		out, err = s.invitation(ctx, q, by.SchoolID, id, code)
		return err
	})
	return out, err
}

// RenewInvitation gives an invited user a new activation code in place of the
// earlier ones.
func (s *Service) RenewInvitation(ctx context.Context, by identity.Actor, id string) (Invitation, error) {
	var out Invitation
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		u, err := Load(ctx, q, by.SchoolID, id)
		if err != nil {
			return err
		}
		if u.Status != StatusInvited {
			return ErrUserNotInvited
		}
		if err := s.audit(ctx, q, by, "invitation_renewed", u.ID, map[string]string{"user_id": u.ID}); err != nil {
			return err
		}
		out, err = s.replaceCode(ctx, q, by.SchoolID, u.ID)
		return err
	})
	return out, err
}

// RevokeInput is the body of POST /users/{id}/revoke.
type RevokeInput struct {
	Reason *string `json:"reason"`
}

// Revoke closes an account for good (US-08): its wrapped keys, initiative
// grants, sessions and activation codes are deleted. The row stays, so the
// username remains taken. The last holder of a key in use cannot be revoked
// (checkLastHolder).
func (s *Service) Revoke(ctx context.Context, by identity.Actor, id string, in RevokeInput) error {
	f := httpapi.Fields{}
	reason := Reason(f, in.Reason)
	if err := f.Err(); err != nil {
		return err
	}
	return s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		u, err := Load(ctx, q, by.SchoolID, id)
		if err != nil {
			return err
		}
		if u.ID == by.UserID {
			return ErrCannotRevokeSelf
		}
		// Two principals revoking each other at the same time must not leave
		// the school without any.
		if me, err := q.GetUser(ctx, by.UserID); err != nil {
			return fmt.Errorf("users: get: %w", err)
		} else if me.Status == StatusRevoked {
			return httpapi.ErrUnauthenticated
		}
		if u.Status == StatusRevoked {
			return ErrAlreadyRevoked
		}
		if err := checkLastHolder(ctx, q, u.ID); err != nil {
			return err
		}
		return s.revoke(ctx, q, by, u, reason)
	})
}

// revoke closes the account u inside the caller's transaction, leaving a
// rotation notice for every key the user had, and writes the audit row.
func (s *Service) revoke(ctx context.Context, q *sqlcdb.Queries, by identity.Actor, u sqlcdb.AppUser, reason string) error {
	now := s.d.Clock.Now().UnixMilli()
	if err := q.NoteRegistryKeyLoss(ctx, sqlcdb.NoteRegistryKeyLossParams{CreatedAt: now, UserID: u.ID}); err != nil {
		return fmt.Errorf("users: rotation notice: %w", err)
	}
	if err := q.NoteUserGrantsLoss(ctx, sqlcdb.NoteUserGrantsLossParams{CreatedAt: now, UserID: u.ID}); err != nil {
		return fmt.Errorf("users: rotation notices: %w", err)
	}
	n, err := q.RevokeUser(ctx, sqlcdb.RevokeUserParams{RevokedAt: sql.NullInt64{Int64: now, Valid: true}, ID: u.ID})
	if err != nil {
		return fmt.Errorf("users: revoke: %w", err)
	}
	if n == 0 {
		return ErrAlreadyRevoked
	}
	// Activations reference their code: they go first.
	for _, del := range []func(context.Context, string) error{
		q.DeleteUserRegistryKey, q.DeleteUserYearKeys, q.DeleteUserGrants, q.DeleteUserSessions,
		q.DeleteUserActivations, q.DeleteUserActivationCodes,
	} {
		if err := del(ctx, u.ID); err != nil {
			return fmt.Errorf("users: revoke: delete: %w", err)
		}
	}
	return s.audit(ctx, q, by, "revoked", u.ID, map[string]string{
		"user_id": u.ID, "previous_status": u.Status, "reason": reason,
	})
}
