// Package recovery gives access back with the recovery sheet
// (docs/specs/fetta-4.md §5; US-34): who holds the private recovery key of an
// open year can reset a principal's account or take its place. It also
// replaces the sheet of a year.
//
// The private key never leaves the browser: the server challenges it with a
// random value wrapped for the public key it knows.
package recovery

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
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
	"github.com/onlitest/scrinium/internal/years"
)

const (
	// TTL is the validity of a recovery.
	TTL = 30 * time.Minute
	// maxSheets is the largest number of sheets used together.
	maxSheets = 5
	// maxOpen limits the recoveries kept in memory: the oldest gives way.
	maxOpen = 50
)

// Modes of a recovery.
const (
	ModeReset    = "reset"
	ModeTakeover = "takeover"
)

// API errors of this module.
var (
	ErrUnknownKey = httpapi.NewError(http.StatusNotFound, "unknown_recovery_key", "The recovery key does not belong to an open school year.")
	ErrFailed     = httpapi.NewError(http.StatusForbidden, "recovery_failed", "The recovery key was not proven.")
	ErrStale      = httpapi.NewError(http.StatusConflict, "stale_snapshot", "The data changed in the meantime: start again.")
	ErrYearClosed = httpapi.NewError(http.StatusConflict, "year_not_open", "The school year is not open.")
)

// Deps are the dependencies of the service.
type Deps struct {
	Store    *store.Store
	Audit    *audit.Logger
	Clock    clock.Clock
	Keystore keystore.Keystore
	Users    *users.Service
}

// attempt is a recovery in progress. It lives only in memory.
type attempt struct {
	started  time.Time
	schoolID string
	answers  map[string][]byte // school year id → expected answer
	proven   bool
	argon2   users.Argon2Params
	totp     []byte
	// years proven, in the order of the request, and the state of their keys
	// when they were handed out.
	years    []string
	revision [sha256.Size]byte
}

// Service implements the recovery use cases.
type Service struct {
	d Deps

	mu       sync.Mutex
	attempts map[string]*attempt
}

// New builds the service.
func New(d Deps) *Service { return &Service{d: d, attempts: map[string]*attempt{}} }

// get returns a valid recovery. The caller holds mu.
func (s *Service) get(id string) (*attempt, error) {
	a, ok := s.attempts[id]
	if !ok {
		return nil, httpapi.ErrNotFound
	}
	if s.d.Clock.Now().Sub(a.started) >= TTL {
		delete(s.attempts, id)
		return nil, httpapi.ErrNotFound
	}
	return a, nil
}

// add stores a new recovery, dropping the expired ones and, when they are too
// many, the oldest. The caller holds mu.
func (s *Service) add(a *attempt) string {
	oldest := ""
	for id, o := range s.attempts {
		if s.d.Clock.Now().Sub(o.started) >= TTL {
			delete(s.attempts, id)
		} else if oldest == "" || o.started.Before(s.attempts[oldest].started) {
			oldest = id
		}
	}
	if len(s.attempts) >= maxOpen {
		delete(s.attempts, oldest)
	}
	id := uuid.NewString()
	s.attempts[id] = a
	return id
}

// StartInput is the body of POST /recovery.
type StartInput struct {
	RecoveryPublicKeys []string `json:"recovery_public_keys"`
}

// Challenge is a random value wrapped for the recovery key of a year.
type Challenge struct {
	SchoolYearID string `json:"school_year_id"`
	Challenge    string `json:"challenge"`
}

// Started is the answer of POST /recovery.
type Started struct {
	RecoveryID string      `json:"recovery_id"`
	Challenges []Challenge `json:"challenges"`
}

// Start finds the years of the sheets and challenges their keys.
func (s *Service) Start(ctx context.Context, in StartInput) (Started, error) {
	f := httpapi.Fields{}
	if n := len(in.RecoveryPublicKeys); n < 1 || n > maxSheets {
		f.Add("recovery_public_keys", fmt.Sprintf("Must hold 1 to %d keys.", maxSheets))
	}
	pubs := make([][]byte, 0, len(in.RecoveryPublicKeys))
	for i, k := range in.RecoveryPublicKeys {
		name := "recovery_public_keys[" + strconv.Itoa(i) + "]"
		b, ok := httpapi.FromB64(k)
		if !ok || !envelope.ValidPublicKey(b) {
			f.Add(name, "Must be an uncompressed P-256 point in base64url.")
		}
		if slices.Contains(in.RecoveryPublicKeys[:i], k) {
			f.Add(name, "Repeated.")
		}
		pubs = append(pubs, b)
	}
	if err := f.Err(); err != nil {
		return Started{}, err
	}

	a := &attempt{started: s.d.Clock.Now(), answers: map[string][]byte{}}
	out := Started{Challenges: []Challenge{}}
	for _, pub := range pubs {
		y, err := s.d.Store.Queries.GetOpenYearByRecoveryKey(ctx, pub)
		if store.IsNotFound(err) {
			return Started{}, ErrUnknownKey
		}
		if err != nil {
			return Started{}, fmt.Errorf("recovery: year: %w", err)
		}
		answer := make([]byte, 32)
		if _, err := rand.Read(answer); err != nil {
			return Started{}, fmt.Errorf("recovery: random: %w", err)
		}
		wrapped, err := envelope.Wrap(answer, pub)
		if err != nil {
			return Started{}, fmt.Errorf("recovery: challenge: %w", err)
		}
		a.schoolID = y.SchoolID
		a.answers[y.ID] = answer
		a.years = append(a.years, y.ID)
		out.Challenges = append(out.Challenges, Challenge{SchoolYearID: y.ID, Challenge: httpapi.B64(wrapped)})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out.RecoveryID = s.add(a)
	return out, nil
}

// ProveInput is the body of POST /recovery/{id}/prove.
type ProveInput struct {
	Answers []struct {
		SchoolYearID string `json:"school_year_id"`
		Answer       string `json:"answer"`
	} `json:"answers"`
}

func (a *attempt) check(in ProveInput) bool {
	if len(in.Answers) != len(a.answers) {
		return false
	}
	ok := 1
	seen := map[string]bool{}
	for _, x := range in.Answers {
		b, valid := httpapi.FromB64(x.Answer)
		want, known := a.answers[x.SchoolYearID]
		if !valid || !known || seen[x.SchoolYearID] {
			return false
		}
		seen[x.SchoolYearID] = true
		ok &= subtle.ConstantTimeCompare(b, want)
	}
	return ok == 1
}

// Principal is an account that can be recovered.
type Principal struct {
	ID        string `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
}

// NamedKey is the key of an initiative wrapped for the recovery key.
type NamedKey struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	WrappedKey string `json:"wrapped_key"`
}

// Year holds the keys of a year wrapped for its recovery key.
type Year struct {
	ID                 string     `json:"id"`
	Label              string     `json:"label"`
	WrappedYearKey     string     `json:"wrapped_year_key"`
	WrappedRegistryKey string     `json:"wrapped_registry_key"`
	Initiatives        []NamedKey `json:"initiatives"`
}

// Material is the answer of a successful proof.
type Material struct {
	Argon2       users.Argon2JSON `json:"argon2"`
	Principals   []Principal      `json:"principals"`
	SchoolYears  []Year           `json:"school_years"`
	MissingYears []string         `json:"missing_years"`
}

// Prove checks the answers and hands out the keys wrapped for the sheets.
func (s *Service) Prove(ctx context.Context, id string, in ProveInput) (Material, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, err := s.get(id)
	if err != nil {
		return Material{}, err
	}
	if a.proven || !a.check(in) {
		// The challenge is single use.
		delete(s.attempts, id)
		if err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
			return s.d.Audit.Append(ctx, q, audit.Event{SchoolID: a.schoolID, Entity: "recovery", Action: "failed"})
		}); err != nil {
			return Material{}, err
		}
		return Material{}, ErrFailed
	}
	argon2, err := s.d.Users.RecoveryArgon2()
	if err != nil {
		return Material{}, err
	}
	out := Material{Argon2: argon2.JSON(), Principals: []Principal{}, SchoolYears: []Year{}, MissingYears: []string{}}
	err = s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		principals, err := q.ListSchoolPrincipals(ctx, a.schoolID)
		if err != nil {
			return fmt.Errorf("recovery: principals: %w", err)
		}
		for _, p := range principals {
			out.Principals = append(out.Principals, Principal{ID: p.ID, FirstName: p.FirstName, LastName: p.LastName, Username: p.Username.String})
		}
		st, err := loadYears(ctx, q, a.schoolID, a.years)
		if err != nil {
			return err
		}
		a.revision = st.revision()
		for _, y := range st.years {
			v, err := s.wrappedKeys(y)
			if err != nil {
				return err
			}
			out.SchoolYears = append(out.SchoolYears, v)
		}
		out.MissingYears = append(out.MissingYears, st.missing...)
		return nil
	})
	if err != nil {
		return Material{}, err
	}
	a.proven, a.argon2 = true, argon2
	return out, nil
}

// open removes the epoch layer of a key of an open year.
func (s *Service) open(yearID string, sealed []byte) (string, error) {
	inner, ok, err := years.OpenEpoch(s.d.Keystore, yearID, sealed)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("recovery: the epoch key of an open year is missing")
	}
	return httpapi.B64(inner), nil
}

func (s *Service) wrappedKeys(y yearState) (Year, error) {
	out := Year{ID: y.row.ID, Label: y.row.Label, Initiatives: []NamedKey{}}
	var err error
	if out.WrappedYearKey, err = s.open(y.row.ID, y.row.WrappedYearKeyRecovery); err != nil {
		return Year{}, err
	}
	if out.WrappedRegistryKey, err = s.open(y.row.ID, y.row.WrappedRegistryKeyRecovery); err != nil {
		return Year{}, err
	}
	for _, i := range y.initiatives {
		k, err := s.open(y.row.ID, i.WrappedKeyRecovery)
		if err != nil {
			return Year{}, err
		}
		out.Initiatives = append(out.Initiatives, NamedKey{ID: i.ID, Name: i.Name, WrappedKey: k})
	}
	return out, nil
}

// yearsState is the current state of the keys of the proven years.
type yearsState struct {
	years   []yearState
	missing []string // labels of the other open years
}

type yearState struct {
	row         sqlcdb.SchoolYear
	initiatives []sqlcdb.Initiative
}

// loadYears reads the given open years; one no longer open gives ErrStale.
func loadYears(ctx context.Context, q *sqlcdb.Queries, schoolID string, ids []string) (yearsState, error) {
	open, err := q.ListOpenSchoolYears(ctx, schoolID)
	if err != nil {
		return yearsState{}, fmt.Errorf("recovery: open years: %w", err)
	}
	var st yearsState
	for _, y := range open {
		if !slices.Contains(ids, y.ID) {
			st.missing = append(st.missing, y.Label)
			continue
		}
		inits, err := q.ListLiveYearInitiatives(ctx, y.ID)
		if err != nil {
			return yearsState{}, fmt.Errorf("recovery: initiatives: %w", err)
		}
		st.years = append(st.years, yearState{row: y, initiatives: inits})
	}
	if len(st.years) != len(ids) {
		return yearsState{}, ErrStale
	}
	return st, nil
}

// revision changes when an initiative appears or disappears and when a key
// is rotated or a sheet replaced.
func (st yearsState) revision() [sha256.Size]byte {
	h := sha256.New()
	for _, y := range st.years {
		h.Write([]byte(y.row.ID))
		h.Write(y.row.RecoveryPublicKey)
		h.Write(y.row.WrappedYearKeyRecovery)
		h.Write(y.row.WrappedRegistryKeyRecovery)
		for _, i := range y.initiatives {
			h.Write([]byte(i.ID))
			h.Write(i.WrappedKeyRecovery)
		}
	}
	return [sha256.Size]byte(h.Sum(nil))
}

// TOTP creates (or replaces) the TOTP secret of a proven recovery.
func (s *Service) TOTP(id string, in users.TOTPInput) (secret, uri string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, err := s.get(id)
	if err != nil {
		return "", "", err
	}
	if !a.proven {
		return "", "", ErrFailed
	}
	raw, secret, uri, err := s.d.Users.RecoveryTOTP(in)
	if err != nil {
		return "", "", err
	}
	a.totp = raw
	return secret, uri, nil
}

// CompleteInput is the body of POST /recovery/{id}/complete.
type CompleteInput struct {
	Mode      *string `json:"mode"`
	UserID    *string `json:"user_id"`
	FirstName *string `json:"first_name"`
	LastName  *string `json:"last_name"`
	Username  *string `json:"username"`
	users.CredentialsInput
	WrappedRegistryKey *string     `json:"wrapped_registry_key"`
	SchoolYears        []YearKey   `json:"school_years"`
	Initiatives        []KeyForOne `json:"initiatives"`
}

// YearKey is a year key wrapped for the recovered user.
type YearKey struct {
	ID             string  `json:"id"`
	WrappedYearKey *string `json:"wrapped_year_key"`
}

// KeyForOne is an initiative key wrapped for someone.
type KeyForOne struct {
	ID         string  `json:"id"`
	WrappedKey *string `json:"wrapped_key"`
}

// wrappedField decodes a required wrapped key.
func wrappedField(f httpapi.Fields, name string, v *string) []byte {
	if v == nil {
		f.Add(name, "Required.")
		return nil
	}
	b, ok := httpapi.FromB64(*v)
	if !ok || !envelope.ValidWrappedKey(b) {
		f.Add(name, "Must be a wrapped key in base64url.")
		return nil
	}
	return b
}

// wrappedMap decodes a list of wrapped keys without repetitions.
func wrappedMap(f httpapi.Fields, name string, in []KeyForOne) map[string][]byte {
	out := make(map[string][]byte, len(in))
	for i, k := range in {
		if _, dup := out[k.ID]; dup {
			f.Add(name, "Repeated id.")
		}
		out[k.ID] = wrappedField(f, name+"["+strconv.Itoa(i)+"].wrapped_key", k.WrappedKey)
	}
	return out
}

// Complete resets the account or replaces the principal, in one transaction.
func (s *Service) Complete(ctx context.Context, id string, in CompleteInput) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, err := s.get(id)
	if err != nil {
		return err
	}
	if !a.proven {
		return ErrFailed
	}

	f := httpapi.Fields{}
	mode := ""
	if in.Mode == nil {
		f.Add("mode", "Required.")
	} else if mode = *in.Mode; mode != ModeReset && mode != ModeTakeover {
		f.Add("mode", "Must be reset or takeover.")
	}
	if in.UserID == nil {
		f.Add("user_id", "Required.")
	}
	creds := users.ParseCredentials(f, in.CredentialsInput)
	var person users.Person
	if mode == ModeTakeover {
		person = users.ParsePerson(f, in.FirstName, in.LastName, in.Username)
	}
	registry := wrappedField(f, "wrapped_registry_key", in.WrappedRegistryKey)
	yearInput := make([]KeyForOne, 0, len(in.SchoolYears))
	for _, y := range in.SchoolYears {
		yearInput = append(yearInput, KeyForOne{ID: y.ID, WrappedKey: y.WrappedYearKey})
	}
	yearKeys := wrappedMap(f, "school_years", yearInput)
	iniKeys := wrappedMap(f, "initiatives", in.Initiatives)
	if len(yearKeys) != len(a.years) || slices.ContainsFunc(a.years, func(id string) bool { return yearKeys[id] == nil }) {
		f.Add("school_years", "Must be exactly the proven school years.")
	}
	if err := f.Err(); err != nil {
		return err
	}
	if a.totp == nil {
		return users.ErrInvalidTOTP
	}
	creds.Argon2, creds.TOTPSecret = a.argon2, a.totp

	err = s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		st, err := loadYears(ctx, q, a.schoolID, a.years)
		if err != nil {
			return err
		}
		if st.revision() != a.revision {
			return ErrStale
		}
		n := 0
		for _, y := range st.years {
			for _, i := range y.initiatives {
				n++
				if iniKeys[i.ID] == nil {
					return httpapi.InvalidField("initiatives", "Must be exactly the initiatives of the proven school years.")
				}
			}
		}
		if n != len(iniKeys) {
			return httpapi.InvalidField("initiatives", "Must be exactly the initiatives of the proven school years.")
		}
		principals, err := q.ListSchoolPrincipals(ctx, a.schoolID)
		if err != nil {
			return fmt.Errorf("recovery: principals: %w", err)
		}
		target := slices.IndexFunc(principals, func(u sqlcdb.AppUser) bool { return u.ID == strings.ToLower(*in.UserID) })
		if target < 0 {
			return httpapi.InvalidField("user_id", "Must be a principal of the school.")
		}
		u := principals[target]
		actor := identity.Actor{UserID: u.ID, SchoolID: u.SchoolID, Role: u.Role}
		if mode == ModeReset {
			err = s.d.Users.ResetCredentials(ctx, q, u, creds)
		} else {
			actor, err = s.d.Users.Replace(ctx, q, u, person, creds)
		}
		if err != nil {
			return err
		}
		if err := s.giveKeys(ctx, q, actor, st, registry, yearKeys, iniKeys); err != nil {
			return err
		}
		if err := q.DeleteSchoolSessions(ctx, sqlcdb.DeleteSchoolSessionsParams{SchoolID: a.schoolID}); err != nil {
			return fmt.Errorf("recovery: sessions: %w", err)
		}
		return s.d.Audit.Append(ctx, q, audit.Event{
			SchoolID: a.schoolID, ActorID: actor.UserID, ActorRole: actor.Role, Entity: "recovery", Action: "completed",
			RecordID: actor.UserID, After: map[string]string{"mode": mode, "user_id": actor.UserID, "recovered_user_id": u.ID},
		})
	})
	if err != nil {
		return err
	}
	// The keys handed out by the other recoveries in progress are stale too.
	s.attempts = map[string]*attempt{}
	return nil
}

// giveKeys stores the keys wrapped for the recovered user.
func (s *Service) giveKeys(ctx context.Context, q *sqlcdb.Queries, to identity.Actor, st yearsState, registry []byte, yearKeys, iniKeys map[string][]byte) error {
	if err := q.PutUserRegistryKey(ctx, sqlcdb.PutUserRegistryKeyParams{UserID: to.UserID, SchoolID: to.SchoolID, WrappedKey: registry}); err != nil {
		return fmt.Errorf("recovery: registry key: %w", err)
	}
	for _, y := range st.years {
		sealed, err := years.SealEpoch(s.d.Keystore, y.row.ID, yearKeys[y.row.ID])
		if err != nil {
			return err
		}
		if err := q.PutUserYearKey(ctx, sqlcdb.PutUserYearKeyParams{
			SchoolYearID: y.row.ID, UserID: to.UserID, SchoolID: to.SchoolID, WrappedKey: sealed,
		}); err != nil {
			return fmt.Errorf("recovery: year key: %w", err)
		}
		for _, i := range y.initiatives {
			sealed, err := years.SealEpoch(s.d.Keystore, y.row.ID, iniKeys[i.ID])
			if err != nil {
				return err
			}
			if err := q.PutInitiativeGrant(ctx, sqlcdb.PutInitiativeGrantParams{
				InitiativeID: i.ID, UserID: to.UserID, SchoolID: to.SchoolID, WrappedKey: sealed,
				StartsOn: min(clock.RomeDate(s.d.Clock.Now()), i.ExpiresOn), EndsOn: i.ExpiresOn, AuthorizedBy: to.UserID,
			}); err != nil {
				return fmt.Errorf("recovery: grant: %w", err)
			}
		}
	}
	return nil
}
