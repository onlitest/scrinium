// Package users manages staff accounts: invitation with a one-time
// activation code, activation (password-derived auth secret, TOTP, key
// pair, OIDC identity binding) and the credential data used by the embedded
// OpenID Provider.
package users

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base32"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/envelope"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/keystore"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
	"github.com/onlitest/scrinium/internal/totp"
)

// User statuses.
const (
	StatusInvited = "invited"
	StatusActive  = "active"
	StatusLocked  = "locked"
	StatusRevoked = "revoked"
)

// ActivationCodeTTL is the validity of an activation code.
const ActivationCodeTTL = 72 * time.Hour

const (
	activationCodeBytes = 20 // 160 bits
	argon2SaltBytes     = 16
	authSecretBytes     = 32
	authSaltBytes       = 16
)

var usernameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,31}$`)

// API errors of this module.
var (
	ErrInvalidActivationCode = httpapi.NewError(http.StatusNotFound, "invalid_activation_code", "Unknown, used or expired activation code.")
	ErrActivationNotFound    = httpapi.NewError(http.StatusNotFound, "not_found", "Unknown activation.")
	ErrInvalidTOTP           = httpapi.NewError(http.StatusBadRequest, "invalid_totp", "The TOTP code is not valid.")
	ErrUsernameTaken         = httpapi.NewError(http.StatusConflict, "username_taken", "The username is already in use.")
)

// ErrNoUser is returned when no usable account matches.
var ErrNoUser = errors.New("users: no such user")

// Argon2Params are the password derivation parameters handed to the client.
type Argon2Params struct {
	Salt        []byte
	MemoryKiB   int
	Iterations  int
	Parallelism int
}

// User is the public view of an account.
type User struct {
	ID        string
	SchoolID  string
	Role      string
	Status    string
	FirstName string
	LastName  string
	Username  string
}

// Deps are the dependencies of the service.
type Deps struct {
	Store    *store.Store
	Audit    *audit.Logger
	Clock    clock.Clock
	Keystore keystore.Keystore
	// Argon2 holds the configured parameters (Salt is ignored).
	Argon2 Argon2Params
	// OIDCIssuer is the issuer bound to activated accounts.
	OIDCIssuer string
}

// Service implements the account use cases.
type Service struct {
	d       Deps
	totpKey []byte
	changes passwordChanges
}

// New builds the service, loading the TOTP encryption key (app.New creates it
// with a new database).
func New(d Deps) (*Service, error) {
	k, err := keystore.Require(d.Keystore, keystore.TOTPEncryption)
	if err != nil {
		return nil, fmt.Errorf("users: totp key: %w", err)
	}
	return &Service{d: d, totpKey: k}, nil
}

// Invite creates an invited account in the actor's school and returns its id
// and one-time activation code. It runs inside the caller's transaction and
// writes the user/invited audit row. At the first run there is no user yet:
// by carries only the school.
func (s *Service) Invite(ctx context.Context, q *sqlcdb.Queries, by identity.Actor, role, firstName, lastName string) (string, string, error) {
	userID := uuid.NewString()
	if err := q.CreateUser(ctx, sqlcdb.CreateUserParams{
		ID: userID, SchoolID: by.SchoolID, Role: role, FirstName: firstName, LastName: lastName,
		CreatedAt: s.d.Clock.Now().UnixMilli(),
	}); err != nil {
		return "", "", fmt.Errorf("users: create: %w", err)
	}
	code, err := s.newCode(ctx, q, by.SchoolID, userID)
	if err != nil {
		return "", "", err
	}
	if err := s.audit(ctx, q, by, "invited", userID, map[string]string{"user_id": userID, "role": role}); err != nil {
		return "", "", err
	}
	return userID, code, nil
}

// newCode stores a new activation code of a user (only its hash) and returns
// it.
func (s *Service) newCode(ctx context.Context, q *sqlcdb.Queries, schoolID, userID string) (string, error) {
	raw := make([]byte, activationCodeBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("users: random: %w", err)
	}
	code := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw)
	now := s.d.Clock.Now()
	if err := q.CreateActivationCode(ctx, sqlcdb.CreateActivationCodeParams{
		ID: uuid.NewString(), SchoolID: schoolID, UserID: userID, CodeHash: hashCode(code),
		ExpiresAt: now.Add(ActivationCodeTTL).UnixMilli(), CreatedAt: now.UnixMilli(),
	}); err != nil {
		return "", fmt.Errorf("users: activation code: %w", err)
	}
	return code, nil
}

// audit appends a "user" audit row about userID.
func (s *Service) audit(ctx context.Context, q *sqlcdb.Queries, by identity.Actor, action, userID string, after any) error {
	return s.d.Audit.Append(ctx, q, audit.Event{
		SchoolID: by.SchoolID, ActorID: by.UserID, ActorRole: by.Role, Entity: "user", Action: action,
		RecordID: userID, After: after,
	})
}

// hashCode normalizes an activation code and hashes it.
func hashCode(code string) []byte {
	c := strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(code)))
	h := sha256.Sum256([]byte(c))
	return h[:]
}

// ActivationStart is the result of StartActivation.
type ActivationStart struct {
	ActivationID string
	User         User
	Argon2       Argon2Params
}

// validCode returns the activation code row if it is unused and unexpired.
func (s *Service) validCode(ctx context.Context, q *sqlcdb.Queries, row sqlcdb.ActivationCode) error {
	if row.UsedAt.Valid || s.d.Clock.Now().UnixMilli() >= row.ExpiresAt {
		return ErrInvalidActivationCode
	}
	u, err := q.GetUser(ctx, row.UserID)
	if err != nil {
		return fmt.Errorf("users: get: %w", err)
	}
	if u.Status != StatusInvited {
		return ErrInvalidActivationCode
	}
	return nil
}

// StartActivation checks an activation code and creates a new activation with
// a fresh Argon2id salt.
func (s *Service) StartActivation(ctx context.Context, code string) (ActivationStart, error) {
	var out ActivationStart
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		row, err := q.GetActivationCodeByHash(ctx, hashCode(code))
		if store.IsNotFound(err) {
			return ErrInvalidActivationCode
		}
		if err != nil {
			return fmt.Errorf("users: activation code: %w", err)
		}
		if err := s.validCode(ctx, q, row); err != nil {
			return err
		}
		u, err := q.GetUser(ctx, row.UserID)
		if err != nil {
			return fmt.Errorf("users: get: %w", err)
		}
		salt := make([]byte, argon2SaltBytes)
		if _, err := rand.Read(salt); err != nil {
			return fmt.Errorf("users: random: %w", err)
		}
		p := s.d.Argon2
		id := uuid.NewString()
		if err := q.CreateActivation(ctx, sqlcdb.CreateActivationParams{
			ID: id, SchoolID: row.SchoolID, UserID: row.UserID, ActivationCodeID: row.ID, Argon2Salt: salt,
			Argon2MemoryKib: int64(p.MemoryKiB), Argon2Iterations: int64(p.Iterations), Argon2Parallelism: int64(p.Parallelism),
			CreatedAt: s.d.Clock.Now().UnixMilli(),
		}); err != nil {
			return fmt.Errorf("users: create activation: %w", err)
		}
		out = ActivationStart{
			ActivationID: id,
			User:         toUser(u),
			Argon2:       Argon2Params{Salt: salt, MemoryKiB: p.MemoryKiB, Iterations: p.Iterations, Parallelism: p.Parallelism},
		}
		return nil
	})
	return out, err
}

// activation loads an activation whose code is still valid.
func (s *Service) activation(ctx context.Context, q *sqlcdb.Queries, id string) (sqlcdb.Activation, error) {
	a, err := q.GetActivation(ctx, id)
	if store.IsNotFound(err) {
		return a, ErrActivationNotFound
	}
	if err != nil {
		return a, fmt.Errorf("users: activation: %w", err)
	}
	code, err := q.GetActivationCode(ctx, a.ActivationCodeID)
	if err != nil {
		return a, fmt.Errorf("users: activation code: %w", err)
	}
	if err := s.validCode(ctx, q, code); err != nil {
		return a, err
	}
	return a, nil
}

// TOTPInput is the request of CreateTOTP. A nil pointer is a missing field.
type TOTPInput struct {
	Username *string `json:"username"`
}

const usernameRule = "3–32 characters: lowercase letters, digits, '.', '_' or '-', starting with a letter or digit."

// validUsername normalizes and validates a username field, recording any
// error in f.
func validUsername(f httpapi.Fields, in *string) string {
	if in == nil {
		f.Add("username", "Required.")
		return ""
	}
	username := NormalizeUsername(*in)
	if !usernameRe.MatchString(username) {
		f.Add("username", usernameRule)
	}
	return username
}

// CreateTOTP generates (or replaces) the TOTP secret of an activation and
// returns it in base32 with its otpauth URI. The username chosen in the wizard
// is only the otpauth account name: the secret is bound to the activation, so
// complete may still use a different username.
func (s *Service) CreateTOTP(ctx context.Context, activationID string, in TOTPInput) (string, string, error) {
	f := httpapi.Fields{}
	username := validUsername(f, in.Username)
	if err := f.Err(); err != nil {
		return "", "", err
	}
	var secret []byte
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		if _, err := s.activation(ctx, q, activationID); err != nil {
			return err
		}
		var err error
		if secret, err = totp.NewSecret(); err != nil {
			return err
		}
		enc, err := s.sealTOTP(secret)
		if err != nil {
			return err
		}
		return q.SetActivationTOTP(ctx, sqlcdb.SetActivationTOTPParams{TotpSecretEnc: enc, ID: activationID})
	})
	if err != nil {
		return "", "", err
	}
	return totp.Encode(secret), totp.URI(secret, username), nil
}

func (s *Service) sealTOTP(secret []byte) ([]byte, error) {
	return envelope.Seal(s.totpKey, envelope.KeyIDOf(s.totpKey), secret)
}

func (s *Service) openTOTP(enc []byte) ([]byte, error) {
	b, err := envelope.Open(s.totpKey, envelope.KeyIDOf(s.totpKey), enc)
	if err != nil {
		return nil, fmt.Errorf("users: decrypt totp secret: %w", err)
	}
	return b, nil
}

// CompleteInput is the request of CompleteActivation (raw strings, validated
// here). nil pointers are missing fields.
type CompleteInput struct {
	Username *string `json:"username"`
	CredentialsInput
}

// NormalizeUsername trims and lowercases a username.
func NormalizeUsername(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// CompleteActivation validates the input, checks the TOTP code against the
// activation's latest secret and activates the account.
func (s *Service) CompleteActivation(ctx context.Context, activationID string, in CompleteInput) error {
	return s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		a, err := s.activation(ctx, q, activationID)
		if err != nil {
			return err
		}
		f := httpapi.Fields{}
		username := validUsername(f, in.Username)
		creds := parseCredentials(f, in.CredentialsInput)
		u, err := q.GetUser(ctx, a.UserID)
		if err != nil {
			return fmt.Errorf("users: get: %w", err)
		}
		reactivation := u.Username.Valid
		if reactivation && len(f) == 0 && username != u.Username.String {
			f.Add("username", "Must be the username of the account.")
		}
		if err := f.Err(); err != nil {
			return err
		}
		if !reactivation {
			if err := checkUsernameFree(ctx, q, username); err != nil {
				return err
			}
		}
		if a.TotpSecretEnc == nil {
			return ErrInvalidTOTP
		}
		secret, err := s.openTOTP(a.TotpSecretEnc)
		if err != nil {
			return err
		}
		creds.Username = username
		creds.Argon2 = Argon2Params{
			Salt: a.Argon2Salt, MemoryKiB: int(a.Argon2MemoryKib), Iterations: int(a.Argon2Iterations),
			Parallelism: int(a.Argon2Parallelism),
		}
		creds.TOTPSecret = secret
		if err := s.activate(ctx, q, u.ID, creds); err != nil {
			return err
		}
		now := s.d.Clock.Now()
		if rows, err := q.UseActivationCode(ctx, sqlcdb.UseActivationCodeParams{
			UsedAt: sql.NullInt64{Int64: now.UnixMilli(), Valid: true}, ID: a.ActivationCodeID,
		}); err != nil || rows != 1 {
			if err == nil {
				err = ErrInvalidActivationCode
			}
			return err
		}
		if reactivation {
			return s.auditActivation(ctx, q, u, "reactivated")
		}
		return s.auditActivation(ctx, q, u, "activated")
	})
}

// decodeField decodes a required base64url field and checks it.
func decodeField(f httpapi.Fields, name string, v *string, ok func([]byte) bool, msg string) []byte {
	if v == nil {
		f.Add(name, "Required.")
		return nil
	}
	b, valid := httpapi.FromB64(*v)
	if !valid || !ok(b) {
		f.Add(name, msg)
		return nil
	}
	return b
}

// HashAuthSecret returns SHA-256(salt ‖ authSecret).
func HashAuthSecret(salt, authSecret []byte) []byte {
	h := sha256.New()
	h.Write(salt)
	h.Write(authSecret)
	return h.Sum(nil)
}

// Get returns an account by id.
func (s *Service) Get(ctx context.Context, id string) (User, error) {
	u, err := s.d.Store.Queries.GetUser(ctx, id)
	if store.IsNotFound(err) {
		return User{}, ErrNoUser
	}
	if err != nil {
		return User{}, fmt.Errorf("users: get: %w", err)
	}
	return toUser(u), nil
}

// ByOIDC returns the account bound to an OIDC identity.
func (s *Service) ByOIDC(ctx context.Context, issuer, subject string) (User, error) {
	u, err := s.d.Store.Queries.GetUserByOIDC(ctx, sqlcdb.GetUserByOIDCParams{
		OidcIssuer: sql.NullString{String: issuer, Valid: true}, OidcSubject: sql.NullString{String: subject, Valid: true},
	})
	if store.IsNotFound(err) {
		return User{}, ErrNoUser
	}
	if err != nil {
		return User{}, fmt.Errorf("users: by oidc: %w", err)
	}
	return toUser(u), nil
}

func toUser(u sqlcdb.AppUser) User {
	return User{
		ID: u.ID, SchoolID: u.SchoolID, Role: u.Role, Status: u.Status,
		FirstName: u.FirstName, LastName: u.LastName, Username: u.Username.String,
	}
}

// KeyMaterial is the user's own key material, opaque to the server.
type KeyMaterial struct {
	PublicKey           []byte
	EncryptedPrivateKey []byte
	Argon2              Argon2Params
}

// Keys returns the key material of an activated account.
func (s *Service) Keys(ctx context.Context, userID string) (KeyMaterial, error) {
	u, err := s.d.Store.Queries.GetUser(ctx, userID)
	if store.IsNotFound(err) {
		return KeyMaterial{}, ErrNoUser
	}
	if err != nil {
		return KeyMaterial{}, fmt.Errorf("users: get: %w", err)
	}
	return KeyMaterial{PublicKey: u.PublicKey, EncryptedPrivateKey: u.EncryptedPrivateKey, Argon2: argon2Of(u)}, nil
}

func argon2Of(u sqlcdb.AppUser) Argon2Params {
	return Argon2Params{
		Salt: u.Argon2Salt, MemoryKiB: int(u.Argon2MemoryKib.Int64),
		Iterations: int(u.Argon2Iterations.Int64), Parallelism: int(u.Argon2Parallelism.Int64),
	}
}

// Credentials are the data the OpenID Provider needs to authenticate a user.
type Credentials struct {
	User         User
	Argon2       Argon2Params
	TOTPSecret   []byte
	TOTPLastStep int64
	authHash     []byte
	authSalt     []byte
}

// loginUser returns an activated (active or locked) account by username, or
// ErrNoUser.
func (s *Service) loginUser(ctx context.Context, username string) (sqlcdb.AppUser, error) {
	u, err := s.d.Store.Queries.GetUserByUsername(ctx, sql.NullString{String: NormalizeUsername(username), Valid: true})
	if store.IsNotFound(err) {
		return sqlcdb.AppUser{}, ErrNoUser
	}
	if err != nil {
		return sqlcdb.AppUser{}, fmt.Errorf("users: by username: %w", err)
	}
	if u.Status != StatusActive && u.Status != StatusLocked {
		return sqlcdb.AppUser{}, ErrNoUser
	}
	return u, nil
}

// LoginArgon2 returns the Argon2id parameters of an activated account by
// username, or ErrNoUser. It reads nothing else and decrypts nothing, so the
// login challenge answers the same way for known and unknown users.
func (s *Service) LoginArgon2(ctx context.Context, username string) (Argon2Params, error) {
	u, err := s.loginUser(ctx, username)
	if err != nil {
		return Argon2Params{}, err
	}
	return argon2Of(u), nil
}

// LoginCredentials returns the credentials of an activated (active or locked)
// account by username, with the decrypted TOTP secret, or ErrNoUser. Only the
// login step uses it.
func (s *Service) LoginCredentials(ctx context.Context, username string) (*Credentials, error) {
	u, err := s.loginUser(ctx, username)
	if err != nil {
		return nil, err
	}
	secret, err := s.openTOTP(u.TotpSecretEnc)
	if err != nil {
		return nil, err
	}
	return &Credentials{
		User: toUser(u), Argon2: argon2Of(u), TOTPSecret: secret, TOTPLastStep: u.TotpLastStep,
		authHash: u.AuthSecretHash, authSalt: u.AuthSecretSalt,
	}, nil
}

// CheckAuthSecret compares an auth secret with the stored hash in constant
// time.
func (c *Credentials) CheckAuthSecret(authSecret []byte) bool {
	return subtle.ConstantTimeCompare(HashAuthSecret(c.authSalt, authSecret), c.authHash) == 1
}

// UseTOTPStep records step as the last used TOTP step; it returns false if a
// later or equal step was already used (replay).
func (s *Service) UseTOTPStep(ctx context.Context, q *sqlcdb.Queries, userID string, step int64) (bool, error) {
	n, err := q.UseTOTPStep(ctx, sqlcdb.UseTOTPStepParams{TotpLastStep: step, ID: userID, TotpLastStep_2: step})
	if err != nil {
		return false, fmt.Errorf("users: totp step: %w", err)
	}
	return n == 1, nil
}

// FailCredentials records wrong credentials of a user, at the login or at the
// change of the password, with the auth/login_failed audit row, and locks
// the account when they are too many. It reports whether they are.
func (s *Service) FailCredentials(ctx context.Context, q *sqlcdb.Queries, u User) (bool, error) {
	now := s.d.Clock.Now()
	if err := q.AddLoginFailure(ctx, sqlcdb.AddLoginFailureParams{
		ID: uuid.NewString(), SchoolID: u.SchoolID, UserID: u.ID, OccurredAt: now.UnixMilli(),
	}); err != nil {
		return false, fmt.Errorf("users: login failure: %w", err)
	}
	if err := s.d.Audit.Append(ctx, q, audit.Event{
		SchoolID: u.SchoolID, Entity: "auth", Action: "login_failed", RecordID: u.ID,
		After: map[string]string{"reason": "invalid_credentials"},
	}); err != nil {
		return false, err
	}
	n, err := q.CountLoginFailuresSince(ctx, sqlcdb.CountLoginFailuresSinceParams{
		UserID: u.ID, OccurredAt: now.Add(-AttemptWindow).UnixMilli(),
	})
	if err != nil {
		return false, fmt.Errorf("users: count failures: %w", err)
	}
	if n < MaxAttempts {
		return false, nil
	}
	return true, s.Lock(ctx, q, u.ID, LockLoginFailures)
}

// ClearLoginFailures forgets the failures of a user after a successful login.
func (s *Service) ClearLoginFailures(ctx context.Context, q *sqlcdb.Queries, userID string) error {
	if err := q.ClearLoginFailures(ctx, userID); err != nil {
		return fmt.Errorf("users: clear failures: %w", err)
	}
	return nil
}
