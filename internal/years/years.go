// Package years manages school years (US-09, US-10): opening a year with its
// keys, the server-side epoch layer on every year-bound wrapped key, the
// recovery-sheet check and the user's key material (/me/keys).
//
// The epoch key received from the client is stored only in the keystore
// (keystore.EpochKey); in the database every wrapped key bound to a year is
// stored as seal(epoch_key, wrapped) with key_id = the 16 bytes of the year's
// UUID.
package years

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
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
	"github.com/onlitest/scrinium/internal/users"
)

// Year statuses.
const (
	StatusOpen     = "open"
	StatusClosed   = "closed"   // data deleted, epoch key still to be destroyed
	StatusShredded = "shredded" // epoch key destroyed
)

// initiativeClosed is the status of the initiatives whose keys are no longer
// handed out (internal/initiatives depends on this package).
const initiativeClosed = "closed"

// OpenWindow is how close to its end the open year must be for the next one
// to be opened.
const OpenWindow = 60 * 24 * time.Hour

const dateFormat = "2006-01-02"

var labelRe = regexp.MustCompile(`^([0-9]{4})/([0-9]{4})$`)

// API errors of this module.
var (
	ErrYearAlreadyOpen   = httpapi.NewError(http.StatusConflict, "year_already_open", "Another school year is open and does not end within 60 days.")
	ErrYearExists        = httpapi.NewError(http.StatusConflict, "year_exists", "A school year with this label already exists.")
	ErrRegistryKeyExists = httpapi.NewError(http.StatusConflict, "registry_key_exists", "The school already has a registry key.")
	ErrCheckCodeMismatch = httpapi.NewError(http.StatusUnprocessableEntity, "check_code_mismatch", "The check code does not match the recovery sheet.")
)

// Year is a school year.
type Year struct {
	ID               string `json:"id"`
	Label            string `json:"label"`
	Status           string `json:"status"`
	StartsOn         string `json:"starts_on"`
	EndsOn           string `json:"ends_on"`
	RecoveryVerified bool   `json:"recovery_verified"`
	// RecoveryPublicKey (base64url, 65 bytes) lets the client wrap keys for
	// the year's recovery sheet (spec fetta-2 §4.6).
	RecoveryPublicKey string `json:"recovery_public_key"`
	// Set by the closing (internal/lifecycle).
	ClosedAt         *string `json:"closed_at"`
	ShreddedAt       *string `json:"shredded_at"`
	SheetDestroyedAt *string `json:"sheet_destroyed_at"`
}

// ToYear is the API representation of a row.
func ToYear(r sqlcdb.SchoolYear) Year {
	return Year{ID: r.ID, Label: r.Label, Status: r.Status, StartsOn: r.StartsOn, EndsOn: r.EndsOn,
		RecoveryVerified: r.RecoveryVerified, RecoveryPublicKey: httpapi.B64(r.RecoveryPublicKey),
		ClosedAt: httpapi.OptTime(r.ClosedAt), ShreddedAt: httpapi.OptTime(r.ShreddedAt), SheetDestroyedAt: httpapi.OptTime(r.SheetDestroyedAt)}
}

// Grants tells which initiative keys a user may receive (internal/grants,
// which depends on this package).
type Grants interface {
	// ListActive returns the actor's active grants.
	ListActive(ctx context.Context, q *sqlcdb.Queries, a identity.Actor) ([]sqlcdb.ListUserInitiativeGrantsRow, error)
}

// Deps are the dependencies of the service.
type Deps struct {
	Store    *store.Store
	Audit    *audit.Logger
	Clock    clock.Clock
	Keystore keystore.Keystore
	Users    *users.Service
	Grants   Grants
}

// Service implements the school-year use cases.
type Service struct{ d Deps }

// New builds the service.
func New(d Deps) *Service { return &Service{d: d} }

// List returns the school's years, newest first.
func (s *Service) List(ctx context.Context, schoolID string) ([]Year, error) {
	rows, err := s.d.Store.Queries.ListSchoolYears(ctx, schoolID)
	if err != nil {
		return nil, fmt.Errorf("years: list: %w", err)
	}
	out := make([]Year, 0, len(rows))
	for _, r := range rows {
		out = append(out, ToYear(r))
	}
	return out, nil
}

// OpenInput is the body of POST /school-years; nil pointers are missing.
type OpenInput struct {
	Label                         *string `json:"label"`
	RecoveryPublicKey             *string `json:"recovery_public_key"`
	RecoveryCheckHash             *string `json:"recovery_check_hash"`
	EpochKey                      *string `json:"epoch_key"`
	WrappedYearKeyForUser         *string `json:"wrapped_year_key_for_user"`
	WrappedYearKeyForRecovery     *string `json:"wrapped_year_key_for_recovery"`
	WrappedRegistryKeyForUser     *string `json:"wrapped_registry_key_for_user"`
	WrappedRegistryKeyForRecovery *string `json:"wrapped_registry_key_for_recovery"`
}

func is32(b []byte) bool { return len(b) == 32 }

func decode(f httpapi.Fields, name string, v *string, required bool, ok func([]byte) bool) []byte {
	if v == nil {
		if required {
			f.Add(name, "Required.")
		}
		return nil
	}
	b, valid := httpapi.FromB64(*v)
	if !valid || !ok(b) {
		f.Add(name, "Invalid format.")
		return nil
	}
	return b
}

// parseLabel checks "YYYY/YYYY" with consecutive years and returns the dates.
func parseLabel(label string) (start, end time.Time, ok bool) {
	m := labelRe.FindStringSubmatch(label)
	if m == nil {
		return time.Time{}, time.Time{}, false
	}
	y1, _ := strconv.Atoi(m[1])
	y2, _ := strconv.Atoi(m[2])
	if y2 != y1+1 {
		return time.Time{}, time.Time{}, false
	}
	return time.Date(y1, time.September, 1, 0, 0, 0, 0, time.UTC), time.Date(y2, time.August, 31, 0, 0, 0, 0, time.UTC), true
}

// epochKeyID is the key id of the epoch layer: the 16 bytes of the year UUID.
func epochKeyID(yearID string) ([]byte, error) {
	u, err := uuid.Parse(yearID)
	if err != nil {
		return nil, fmt.Errorf("years: bad year id: %w", err)
	}
	return u[:], nil
}

func sealEpoch(epoch []byte, yearID string, wrapped []byte) ([]byte, error) {
	id, err := epochKeyID(yearID)
	if err != nil {
		return nil, err
	}
	return envelope.Seal(epoch, id, wrapped)
}

// SealEpoch adds the epoch layer of a year to a wrapped key, with the epoch
// key from the keystore. Other modules use it for keys bound to a year (for
// example initiative keys).
func SealEpoch(ks keystore.Keystore, yearID string, wrapped []byte) ([]byte, error) {
	epoch, err := ks.Get(keystore.EpochKey(yearID))
	if err != nil {
		return nil, fmt.Errorf("years: epoch key: %w", err)
	}
	return sealEpoch(epoch, yearID, wrapped)
}

// OpenEpoch removes the epoch layer; ok is false when the epoch key is not in
// the keystore (year shredded or keystore lost: the key is unusable).
func OpenEpoch(ks keystore.Keystore, yearID string, sealed []byte) (inner []byte, ok bool, err error) {
	epoch, err := ks.Get(keystore.EpochKey(yearID))
	if errors.Is(err, keystore.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("years: epoch key: %w", err)
	}
	id, err := epochKeyID(yearID)
	if err != nil {
		return nil, false, err
	}
	inner, err = envelope.Open(epoch, id, sealed)
	if err != nil {
		return nil, false, fmt.Errorf("years: open epoch layer: %w", err)
	}
	return inner, true, nil
}

// Open opens a school year for the actor (a principal).
func (s *Service) Open(ctx context.Context, a identity.Actor, in OpenInput) (Year, error) {
	f := httpapi.Fields{}
	label := ""
	var start, end time.Time
	if in.Label == nil {
		f.Add("label", "Required.")
	} else {
		label = strings.TrimSpace(*in.Label)
		var ok bool
		if start, end, ok = parseLabel(label); !ok {
			f.Add("label", "Must be YYYY/YYYY with consecutive years.")
		}
	}
	recPub := decode(f, "recovery_public_key", in.RecoveryPublicKey, true, envelope.ValidPublicKey)
	checkHash := decode(f, "recovery_check_hash", in.RecoveryCheckHash, true, is32)
	epoch := decode(f, "epoch_key", in.EpochKey, true, is32)
	yearUser := decode(f, "wrapped_year_key_for_user", in.WrappedYearKeyForUser, true, envelope.ValidWrappedKey)
	yearRec := decode(f, "wrapped_year_key_for_recovery", in.WrappedYearKeyForRecovery, true, envelope.ValidWrappedKey)
	regUser := decode(f, "wrapped_registry_key_for_user", in.WrappedRegistryKeyForUser, false, envelope.ValidWrappedKey)
	regRec := decode(f, "wrapped_registry_key_for_recovery", in.WrappedRegistryKeyForRecovery, true, envelope.ValidWrappedKey)
	if err := f.Err(); err != nil {
		return Year{}, err
	}

	q := s.d.Store.Queries
	if n, err := q.CountSchoolYearLabel(ctx, sqlcdb.CountSchoolYearLabelParams{SchoolID: a.SchoolID, Label: label}); err != nil {
		return Year{}, fmt.Errorf("years: label: %w", err)
	} else if n > 0 {
		return Year{}, ErrYearExists
	}
	open, err := q.ListOpenSchoolYears(ctx, a.SchoolID)
	if err != nil {
		return Year{}, fmt.Errorf("years: open years: %w", err)
	}
	now := s.d.Clock.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	for _, y := range open {
		ends, err := time.Parse(dateFormat, y.EndsOn)
		if err != nil {
			return Year{}, fmt.Errorf("years: bad end date: %w", err)
		}
		if ends.Sub(today) > OpenWindow {
			return Year{}, ErrYearAlreadyOpen
		}
	}
	regCount, err := q.CountSchoolRegistryKeys(ctx, a.SchoolID)
	if err != nil {
		return Year{}, fmt.Errorf("years: registry key: %w", err)
	}
	if regCount > 0 && in.WrappedRegistryKeyForUser != nil {
		return Year{}, ErrRegistryKeyExists
	}
	if regCount == 0 && regUser == nil {
		return Year{}, httpapi.InvalidField("wrapped_registry_key_for_user", "Required: the school has no registry key yet.")
	}

	id := uuid.NewString()
	sealedUser, err := sealEpoch(epoch, id, yearUser)
	if err != nil {
		return Year{}, err
	}
	sealedRec, err := sealEpoch(epoch, id, yearRec)
	if err != nil {
		return Year{}, err
	}
	sealedReg, err := sealEpoch(epoch, id, regRec)
	if err != nil {
		return Year{}, err
	}
	// The epoch key goes to the keystore before the transaction, so that the
	// audit row of this transaction can already use the year's audit key.
	if err := s.d.Keystore.Put(keystore.EpochKey(id), epoch); err != nil {
		return Year{}, fmt.Errorf("years: store epoch key: %w", err)
	}
	row := sqlcdb.CreateSchoolYearParams{
		ID: id, SchoolID: a.SchoolID, Label: label, StartsOn: start.Format(dateFormat), EndsOn: end.Format(dateFormat),
		RecoveryPublicKey: recPub, RecoveryCheckHash: checkHash,
		WrappedYearKeyRecovery: sealedRec, WrappedRegistryKeyRecovery: sealedReg, CreatedAt: now.UnixMilli(),
	}
	err = s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		if err := q.CreateSchoolYear(ctx, row); err != nil {
			return fmt.Errorf("years: create: %w", err)
		}
		// The database recognizes its epoch key at the next start (spec
		// §3.1 «Database legato al keystore», rule 4).
		if err := q.CreateKeystoreKey(ctx, sqlcdb.CreateKeystoreKeyParams{
			Name: keystore.EpochKey(id), Fingerprint: keystore.Fingerprint(epoch), CreatedAt: now.UnixMilli(),
		}); err != nil {
			return fmt.Errorf("years: record epoch key: %w", err)
		}
		if err := q.CreateUserYearKey(ctx, sqlcdb.CreateUserYearKeyParams{
			SchoolYearID: id, UserID: a.UserID, SchoolID: a.SchoolID, WrappedKey: sealedUser,
		}); err != nil {
			return fmt.Errorf("years: user year key: %w", err)
		}
		if regUser != nil {
			if err := q.CreateUserRegistryKey(ctx, sqlcdb.CreateUserRegistryKeyParams{
				UserID: a.UserID, SchoolID: a.SchoolID, WrappedKey: regUser,
			}); err != nil {
				return fmt.Errorf("years: registry key: %w", err)
			}
		}
		return s.d.Audit.Append(ctx, q, audit.Event{
			SchoolID: a.SchoolID, ActorID: a.UserID, ActorRole: a.Role, Entity: "school_year", Action: "opened",
			SchoolYearID: id, RecordID: id,
			After: map[string]any{"label": label, "registry_key_created": regUser != nil},
		})
	})
	if err != nil {
		if derr := s.d.Keystore.Delete(keystore.EpochKey(id)); derr != nil {
			err = errors.Join(err, derr)
		}
		return Year{}, err
	}
	return Year{ID: id, Label: label, Status: StatusOpen, StartsOn: row.StartsOn, EndsOn: row.EndsOn,
		RecoveryPublicKey: httpapi.B64(recPub)}, nil
}

// NormalizeCheckCode returns the canonical form of a recovery check code:
// uppercase, without spaces and hyphens, with the Crockford aliases
// O→0 and I, L→1.
func NormalizeCheckCode(s string) string {
	s = strings.ToUpper(s)
	s = strings.NewReplacer(" ", "", "-", "", "\t", "", "O", "0", "I", "1", "L", "1").Replace(s)
	return s
}

// VerifyRecovery compares a typed check code with the stored hash.
func (s *Service) VerifyRecovery(ctx context.Context, a identity.Actor, yearID, code string) error {
	return s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		y, err := q.GetSchoolYear(ctx, sqlcdb.GetSchoolYearParams{ID: yearID, SchoolID: a.SchoolID})
		if store.IsNotFound(err) {
			return httpapi.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("years: get: %w", err)
		}
		c := NormalizeCheckCode(code)
		sum := sha256.Sum256([]byte(c))
		if len(c) != 8 || subtle.ConstantTimeCompare(sum[:], y.RecoveryCheckHash) != 1 {
			return ErrCheckCodeMismatch
		}
		if err := q.SetRecoveryVerified(ctx, y.ID); err != nil {
			return fmt.Errorf("years: verified: %w", err)
		}
		return s.d.Audit.Append(ctx, q, audit.Event{
			SchoolID: a.SchoolID, ActorID: a.UserID, ActorRole: a.Role, Entity: "school_year", Action: "recovery_verified",
			SchoolYearID: y.ID, RecordID: y.ID, After: map[string]bool{"recovery_verified": true},
		})
	})
}

// YearKey is a year key wrapped for the user (inner layer only).
type YearKey struct {
	SchoolYearID string
	Wrapped      []byte
}

// InitiativeKey is an initiative key wrapped for the user (inner layer only).
type InitiativeKey struct {
	InitiativeID string
	Wrapped      []byte
}

// MyKeys is the key material of a user.
type MyKeys struct {
	User        users.KeyMaterial
	RegistryKey []byte // nil when the school has none for the user
	Years       []YearKey
	Initiatives []InitiativeKey
}

// Keys returns the user's key material, removing the epoch layer.
func (s *Service) Keys(ctx context.Context, a identity.Actor) (MyKeys, error) {
	km, err := s.d.Users.Keys(ctx, a.UserID)
	if err != nil {
		return MyKeys{}, err
	}
	out := MyKeys{User: km, Years: []YearKey{}, Initiatives: []InitiativeKey{}}
	q := s.d.Store.Queries
	reg, err := q.GetUserRegistryKey(ctx, a.UserID)
	switch {
	case err == nil:
		out.RegistryKey = reg
	case !store.IsNotFound(err):
		return MyKeys{}, fmt.Errorf("years: registry key: %w", err)
	}
	rows, err := q.ListUserYearKeys(ctx, a.UserID)
	if err != nil {
		return MyKeys{}, fmt.Errorf("years: year keys: %w", err)
	}
	for _, r := range rows {
		inner, ok, err := OpenEpoch(s.d.Keystore, r.SchoolYearID, r.WrappedKey)
		if err != nil {
			return MyKeys{}, err
		}
		if ok {
			out.Years = append(out.Years, YearKey{SchoolYearID: r.SchoolYearID, Wrapped: inner})
		}
	}
	grants, err := s.d.Grants.ListActive(ctx, q, a)
	if err != nil {
		return MyKeys{}, err
	}
	for _, g := range grants {
		if g.Status == initiativeClosed {
			continue
		}
		inner, ok, err := OpenEpoch(s.d.Keystore, g.SchoolYearID, g.WrappedKey)
		if err != nil {
			return MyKeys{}, err
		}
		if ok {
			out.Initiatives = append(out.Initiatives, InitiativeKey{InitiativeID: g.InitiativeID, Wrapped: inner})
		}
	}
	return out, nil
}
