package users

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"regexp"

	"github.com/google/uuid"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/envelope"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
	"github.com/onlitest/scrinium/internal/totp"
)

var totpCodeRe = regexp.MustCompile(`^[0-9]{6}$`)

// CredentialsInput are the fields with which a user sets password, TOTP and
// key pair, at the activation and at the recovery; nil pointers are missing
// fields.
type CredentialsInput struct {
	AuthSecret          *string `json:"auth_secret"`
	TOTPCode            *string `json:"totp_code"`
	PublicKey           *string `json:"public_key"`
	EncryptedPrivateKey *string `json:"encrypted_private_key"`
}

// NewCredentials are validated credentials ready to be stored. Argon2 and
// TOTPSecret come from the server, not from the request.
type NewCredentials struct {
	Username            string
	AuthSecret          []byte
	PublicKey           []byte
	EncryptedPrivateKey []byte
	TOTPCode            string
	Argon2              Argon2Params
	TOTPSecret          []byte
}

func parseCredentials(f httpapi.Fields, in CredentialsInput) NewCredentials {
	c := NewCredentials{
		AuthSecret:          decodeField(f, "auth_secret", in.AuthSecret, func(b []byte) bool { return len(b) == authSecretBytes }, "Must be 32 bytes in base64url."),
		PublicKey:           decodeField(f, "public_key", in.PublicKey, envelope.ValidPublicKey, "Must be an uncompressed P-256 point in base64url."),
		EncryptedPrivateKey: decodeField(f, "encrypted_private_key", in.EncryptedPrivateKey, envelope.ValidEnvelope, "Must be an envelope in base64url."),
	}
	c.TOTPCode = parseTOTPCode(f, in.TOTPCode)
	return c
}

func parseTOTPCode(f httpapi.Fields, code *string) string {
	if code == nil {
		f.Add("totp_code", "Required.")
		return ""
	}
	if !totpCodeRe.MatchString(*code) {
		f.Add("totp_code", "Must be 6 digits.")
	}
	return *code
}

func checkUsernameFree(ctx context.Context, q *sqlcdb.Queries, username string) error {
	n, err := q.CountUsername(ctx, sql.NullString{String: username, Valid: true})
	if err != nil {
		return fmt.Errorf("users: username: %w", err)
	}
	if n > 0 {
		return ErrUsernameTaken
	}
	return nil
}

// newArgon2 returns the configured derivation parameters with a fresh salt.
func (s *Service) newArgon2() (Argon2Params, error) {
	p := s.d.Argon2
	p.Salt = make([]byte, argon2SaltBytes)
	if _, err := rand.Read(p.Salt); err != nil {
		return Argon2Params{}, fmt.Errorf("users: random: %w", err)
	}
	return p, nil
}

// stored holds the column values derived from new credentials.
type stored struct {
	authHash, authSalt, totpEnc []byte
	totpStep                    int64
}

// prepare checks the TOTP code against its secret and derives the values to
// store.
func (s *Service) prepare(c NewCredentials) (stored, error) {
	step, ok := totp.Verify(c.TOTPSecret, c.TOTPCode, s.d.Clock.Now(), 0)
	if !ok {
		return stored{}, ErrInvalidTOTP
	}
	enc, err := s.sealTOTP(c.TOTPSecret)
	if err != nil {
		return stored{}, err
	}
	salt := make([]byte, authSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return stored{}, fmt.Errorf("users: random: %w", err)
	}
	return stored{authHash: HashAuthSecret(salt, c.AuthSecret), authSalt: salt, totpEnc: enc, totpStep: step}, nil
}

func nullInt(v int) sql.NullInt64 { return sql.NullInt64{Int64: int64(v), Valid: true} }

// activate gives an invited account its credentials.
func (s *Service) activate(ctx context.Context, q *sqlcdb.Queries, userID string, c NewCredentials) error {
	v, err := s.prepare(c)
	if err != nil {
		return err
	}
	rows, err := q.ActivateUser(ctx, sqlcdb.ActivateUserParams{
		Username:            sql.NullString{String: c.Username, Valid: true},
		AuthSecretHash:      v.authHash,
		AuthSecretSalt:      v.authSalt,
		Argon2Salt:          c.Argon2.Salt,
		Argon2MemoryKib:     nullInt(c.Argon2.MemoryKiB),
		Argon2Iterations:    nullInt(c.Argon2.Iterations),
		Argon2Parallelism:   nullInt(c.Argon2.Parallelism),
		TotpSecretEnc:       v.totpEnc,
		TotpLastStep:        v.totpStep,
		PublicKey:           c.PublicKey,
		EncryptedPrivateKey: c.EncryptedPrivateKey,
		OidcIssuer:          sql.NullString{String: s.d.OIDCIssuer, Valid: true},
		OidcSubject:         sql.NullString{String: userID, Valid: true},
		ActivatedAt:         sql.NullInt64{Int64: s.d.Clock.Now().UnixMilli(), Valid: true},
		ID:                  userID,
	})
	if err != nil {
		return fmt.Errorf("users: activate: %w", err)
	}
	if rows != 1 {
		return ErrInvalidActivationCode
	}
	return nil
}

// auditActivation records that the user completed an activation.
func (s *Service) auditActivation(ctx context.Context, q *sqlcdb.Queries, u sqlcdb.AppUser, action string) error {
	return s.d.Audit.Append(ctx, q, audit.Event{
		SchoolID: u.SchoolID, ActorID: u.ID, ActorRole: u.Role, Entity: "user", Action: action,
		RecordID: u.ID, After: map[string]string{"user_id": u.ID, "status": StatusActive},
	})
}

// ---------------------------------------------------------------------------
// Recovery with the recovery sheet (docs/specs/fetta-4.md §5). The caller has
// already checked who may do it.
// ---------------------------------------------------------------------------

// TakeoverReason is the recorded reason when a new principal replaces
// another one.
const TakeoverReason = "takeover"

// RecoveryArgon2 returns the derivation parameters for new credentials.
func (s *Service) RecoveryArgon2() (Argon2Params, error) { return s.newArgon2() }

// RecoveryTOTP returns a new TOTP secret with its base32 form and otpauth
// URI. Nothing is stored.
func (s *Service) RecoveryTOTP(in TOTPInput) (secret []byte, encoded, uri string, err error) {
	f := httpapi.Fields{}
	username := validUsername(f, in.Username)
	if err := f.Err(); err != nil {
		return nil, "", "", err
	}
	if secret, err = totp.NewSecret(); err != nil {
		return nil, "", "", err
	}
	return secret, totp.Encode(secret), totp.URI(secret, username), nil
}

// ParseCredentials validates the credentials of a recovery request.
func ParseCredentials(f httpapi.Fields, in CredentialsInput) NewCredentials {
	return parseCredentials(f, in)
}

// Person is the new principal of a takeover.
type Person struct{ FirstName, LastName, Username string }

// ParsePerson validates name and username of a takeover request.
func ParsePerson(f httpapi.Fields, first, last, username *string) Person {
	return Person{
		FirstName: requiredText(f, "first_name", first, maxName),
		LastName:  requiredText(f, "last_name", last, maxName),
		Username:  validUsername(f, username),
	}
}

// ResetCredentials replaces password, TOTP and key pair of an active or
// locked account, which becomes active. Everything wrapped for the old key
// pair is deleted: the caller stores the new wrapped keys.
func (s *Service) ResetCredentials(ctx context.Context, q *sqlcdb.Queries, u sqlcdb.AppUser, c NewCredentials) error {
	v, err := s.prepare(c)
	if err != nil {
		return err
	}
	rows, err := q.ReplaceUserCredentials(ctx, sqlcdb.ReplaceUserCredentialsParams{
		AuthSecretHash:      v.authHash,
		AuthSecretSalt:      v.authSalt,
		Argon2Salt:          c.Argon2.Salt,
		Argon2MemoryKib:     nullInt(c.Argon2.MemoryKiB),
		Argon2Iterations:    nullInt(c.Argon2.Iterations),
		Argon2Parallelism:   nullInt(c.Argon2.Parallelism),
		TotpSecretEnc:       v.totpEnc,
		TotpLastStep:        v.totpStep,
		PublicKey:           c.PublicKey,
		EncryptedPrivateKey: c.EncryptedPrivateKey,
		ID:                  u.ID,
	})
	if err != nil {
		return fmt.Errorf("users: reset: %w", err)
	}
	if rows != 1 {
		return ErrUserNotActive
	}
	for _, del := range []func(context.Context, string) error{
		q.DeleteUserRegistryKey, q.DeleteUserYearKeys, q.DeleteUserGrants, q.ClearLoginFailures,
	} {
		if err := del(ctx, u.ID); err != nil {
			return fmt.Errorf("users: reset: delete: %w", err)
		}
	}
	return nil
}

// Replace creates an active principal in place of old, which is revoked at
// once. Unlike Revoke it accepts the last holder of a key, because the new
// principal receives the same keys in the same transaction.
func (s *Service) Replace(ctx context.Context, q *sqlcdb.Queries, old sqlcdb.AppUser, p Person, c NewCredentials) (identity.Actor, error) {
	if err := checkUsernameFree(ctx, q, p.Username); err != nil {
		return identity.Actor{}, err
	}
	id := uuid.NewString()
	by := identity.Actor{UserID: id, SchoolID: old.SchoolID, Role: identity.RolePrincipal}
	if err := q.CreateUser(ctx, sqlcdb.CreateUserParams{
		ID: id, SchoolID: old.SchoolID, Role: by.Role, FirstName: p.FirstName, LastName: p.LastName,
		CreatedAt: s.d.Clock.Now().UnixMilli(),
	}); err != nil {
		return identity.Actor{}, fmt.Errorf("users: create: %w", err)
	}
	c.Username = p.Username
	if err := s.activate(ctx, q, id, c); err != nil {
		return identity.Actor{}, err
	}
	if err := s.auditActivation(ctx, q, sqlcdb.AppUser{ID: id, SchoolID: old.SchoolID, Role: by.Role}, "activated"); err != nil {
		return identity.Actor{}, err
	}
	return by, s.revoke(ctx, q, by, old, TakeoverReason)
}
