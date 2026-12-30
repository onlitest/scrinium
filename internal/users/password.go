package users

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/onlitest/scrinium/internal/envelope"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
	"github.com/onlitest/scrinium/internal/totp"
)

// PasswordChangeTTL is how long the parameters of a new password are valid.
const PasswordChangeTTL = 30 * time.Minute

// API errors of the change of the password (docs/specs/fetta-6.md §3).
var (
	ErrChangeNotStarted = httpapi.NewError(http.StatusConflict, "password_change_not_started", "The change was not started or has expired.")
	// ErrWrongCredentials is a 403, not a 401: the session stays valid.
	ErrWrongCredentials = httpapi.NewError(http.StatusForbidden, "invalid_credentials", "Invalid credentials.")
)

// passwordChange holds the parameters handed out for a new password.
type passwordChange struct {
	argon2  Argon2Params
	started time.Time
}

// passwordChanges are the changes in progress, one per user. They live only
// in memory.
type passwordChanges struct {
	mu     sync.Mutex
	byUser map[string]*passwordChange
}

func (c *passwordChanges) put(userID string, p *passwordChange) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byUser == nil {
		c.byUser = map[string]*passwordChange{}
	}
	c.byUser[userID] = p
}

// get returns the change of a user, or nil if there is none or it is over.
func (c *passwordChanges) get(userID string, now time.Time) *passwordChange {
	c.mu.Lock()
	defer c.mu.Unlock()
	p := c.byUser[userID]
	if p != nil && now.Sub(p.started) >= PasswordChangeTTL {
		delete(c.byUser, userID)
		return nil
	}
	return p
}

// remove forgets p, unless a newer change has replaced it.
func (c *passwordChanges) remove(userID string, p *passwordChange) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byUser[userID] == p {
		delete(c.byUser, userID)
	}
}

// StartPasswordChange returns the parameters to derive the secrets of the
// actor's new password (US-37). They replace the ones given before.
func (s *Service) StartPasswordChange(by identity.Actor) (Argon2Params, error) {
	p, err := s.newArgon2()
	if err != nil {
		return Argon2Params{}, err
	}
	s.changes.put(by.UserID, &passwordChange{argon2: p, started: s.d.Clock.Now()})
	return p, nil
}

// PasswordInput is the body of POST /me/password; nil is missing.
type PasswordInput struct {
	CurrentAuthSecret   *string `json:"current_auth_secret"`
	TOTPCode            *string `json:"totp_code"`
	AuthSecret          *string `json:"auth_secret"`
	EncryptedPrivateKey *string `json:"encrypted_private_key"`
}

// ChangePassword replaces the actor's first factor and encrypted private key
// after checking both current factors. Wrong ones count as a failed login; the
// lock they may cause also closes the sessions, because the attempts come from
// one of them.
func (s *Service) ChangePassword(ctx context.Context, by identity.Actor, in PasswordInput) error {
	f := httpapi.Fields{}
	is32 := func(b []byte) bool { return len(b) == authSecretBytes }
	current := decodeField(f, "current_auth_secret", in.CurrentAuthSecret, is32, "Must be 32 bytes in base64url.")
	secret := decodeField(f, "auth_secret", in.AuthSecret, is32, "Must be 32 bytes in base64url.")
	privateKey := decodeField(f, "encrypted_private_key", in.EncryptedPrivateKey, envelope.ValidEnvelope, "Must be an envelope in base64url.")
	code := parseTOTPCode(f, in.TOTPCode)
	if err := f.Err(); err != nil {
		return err
	}
	change := s.changes.get(by.UserID, s.d.Clock.Now())
	if change == nil {
		return ErrChangeNotStarted
	}
	salt := make([]byte, authSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return fmt.Errorf("users: random: %w", err)
	}

	// A refusal that must be recorded: the transaction commits it.
	var refused error
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		if err := s.Admit(ctx, q, by.UserID); errors.Is(err, ErrNoUser) {
			return httpapi.ErrUnauthenticated // revoked in the meantime
		} else if err != nil {
			return err
		}
		u, err := q.GetUser(ctx, by.UserID)
		if err != nil {
			return fmt.Errorf("users: get: %w", err)
		}
		ok, err := s.checkFactors(ctx, q, u, current, code)
		if err != nil {
			return err
		}
		if !ok {
			refused, err = s.refuseChange(ctx, q, toUser(u))
			return err
		}
		n, err := q.ChangePassword(ctx, sqlcdb.ChangePasswordParams{
			AuthSecretHash: HashAuthSecret(salt, secret), AuthSecretSalt: salt,
			Argon2Salt: change.argon2.Salt, Argon2MemoryKib: nullInt(change.argon2.MemoryKiB),
			Argon2Iterations: nullInt(change.argon2.Iterations), Argon2Parallelism: nullInt(change.argon2.Parallelism),
			EncryptedPrivateKey: privateKey, ID: u.ID,
		})
		if err != nil {
			return fmt.Errorf("users: change password: %w", err)
		}
		if n != 1 {
			return httpapi.ErrUnauthenticated
		}
		if err := s.ClearLoginFailures(ctx, q, u.ID); err != nil {
			return err
		}
		if err := q.DeleteOtherUserSessions(ctx, sqlcdb.DeleteOtherUserSessionsParams{UserID: u.ID, ID: by.SessionID}); err != nil {
			return fmt.Errorf("users: close sessions: %w", err)
		}
		return s.audit(ctx, q, by, "password_changed", u.ID, map[string]string{"user_id": u.ID})
	})
	if err != nil {
		return err
	}
	if refused != nil {
		return refused
	}
	s.changes.remove(by.UserID, change)
	return nil
}

// checkFactors verifies the auth secret and an unused TOTP code, which it uses
// up only if both are right.
func (s *Service) checkFactors(ctx context.Context, q *sqlcdb.Queries, u sqlcdb.AppUser, authSecret []byte, code string) (bool, error) {
	totpSecret, err := s.openTOTP(u.TotpSecretEnc)
	if err != nil {
		return false, err
	}
	secretOK := (&Credentials{authHash: u.AuthSecretHash, authSalt: u.AuthSecretSalt}).CheckAuthSecret(authSecret)
	step, totpOK := totp.Verify(totpSecret, code, s.d.Clock.Now(), u.TotpLastStep)
	if !secretOK || !totpOK {
		return false, nil
	}
	return s.UseTOTPStep(ctx, q, u.ID, step)
}

// refuseChange records the wrong credentials and returns the answer.
func (s *Service) refuseChange(ctx context.Context, q *sqlcdb.Queries, u User) (answer, err error) {
	locked, err := s.FailCredentials(ctx, q, u)
	if err != nil {
		return nil, err
	}
	if !locked {
		return ErrWrongCredentials, nil
	}
	if err := q.DeleteUserSessions(ctx, u.ID); err != nil {
		return nil, fmt.Errorf("users: close sessions: %w", err)
	}
	return ErrAccountLocked, nil
}
