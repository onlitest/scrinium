package grants

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/envelope"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/initiatives"
	"github.com/onlitest/scrinium/internal/snapshot"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
	"github.com/onlitest/scrinium/internal/users"
	"github.com/onlitest/scrinium/internal/years"
)

// attestationSize is the size of a key attestation (HMAC-SHA-256).
const attestationSize = 32

// ErrPublicKeyMismatch means that the browser wrapped a key for a public key
// that is not the user's.
var ErrPublicKeyMismatch = httpapi.NewError(http.StatusConflict, "public_key_mismatch",
	"The public key is not the one registered by the user.")

func decode(f httpapi.Fields, name string, v *string, ok func([]byte) bool) []byte {
	if v == nil {
		f.Add(name, "Required.")
		return nil
	}
	b, valid := httpapi.FromB64(*v)
	if !valid || !ok(b) {
		f.Add(name, "Invalid format.")
		return nil
	}
	return b
}

// checkRecipient verifies that keys may be wrapped for the user: activated
// (even if locked) and with the given public key.
func checkRecipient(u sqlcdb.AppUser, publicKey []byte) error {
	if u.Status != users.StatusActive && u.Status != users.StatusLocked {
		return users.ErrUserNotActive
	}
	if !bytes.Equal(u.PublicKey, publicKey) {
		return ErrPublicKeyMismatch
	}
	return nil
}

// KeysInput is the body of PUT /users/{id}/keys; nil is missing.
type KeysInput struct {
	PublicKey          *string `json:"public_key"`
	WrappedRegistryKey *string `json:"wrapped_registry_key"`
	SchoolYearID       *string `json:"school_year_id"`
	WrappedYearKey     *string `json:"wrapped_year_key"`
	KeyAttestation     *string `json:"key_attestation"`
	// Initiatives gives back the keys of the grants that a reactivation left
	// without one (US-38).
	Initiatives []InitiativeKey `json:"initiatives"`
}

// InitiativeKey is an initiative key wrapped for the recipient.
type InitiativeKey struct {
	ID         string  `json:"id"`
	WrappedKey *string `json:"wrapped_key"`
}

// maxInitiativeKeys limits the initiative keys of a delivery.
const maxInitiativeKeys = 100

// parseInitiativeKeys validates the optional initiative keys, by initiative id.
func parseInitiativeKeys(f httpapi.Fields, in []InitiativeKey) map[string][]byte {
	const field = "initiatives"
	if len(in) > maxInitiativeKeys {
		f.Add(field, fmt.Sprintf("Must hold at most %d keys.", maxInitiativeKeys))
		return nil
	}
	out := make(map[string][]byte, len(in))
	for _, k := range in {
		id := strings.ToLower(k.ID)
		if !initiatives.ValidUUID(id) || k.WrappedKey == nil {
			f.Add(field, "Every key needs the initiative id and the wrapped key.")
			return nil
		}
		b, ok := httpapi.FromB64(*k.WrappedKey)
		if !ok || !envelope.ValidWrappedKey(b) {
			f.Add(field, "Invalid format.")
			return nil
		}
		if _, repeated := out[id]; repeated {
			f.Add(field, "Repeated initiative.")
			return nil
		}
		out[id] = b
	}
	return out
}

// DeliverKeys stores the registry key and the key of an open year for a user
// (US-06). Repeating it replaces the values.
func (s *Service) DeliverKeys(ctx context.Context, by identity.Actor, userID string, in KeysInput) error {
	f := httpapi.Fields{}
	pub := decode(f, "public_key", in.PublicKey, envelope.ValidPublicKey)
	registry := decode(f, "wrapped_registry_key", in.WrappedRegistryKey, envelope.ValidWrappedKey)
	yearKey := decode(f, "wrapped_year_key", in.WrappedYearKey, envelope.ValidWrappedKey)
	attestation := decode(f, "key_attestation", in.KeyAttestation, func(b []byte) bool { return len(b) == attestationSize })
	initiativeKeys := parseInitiativeKeys(f, in.Initiatives)
	yearID := ""
	if in.SchoolYearID == nil {
		f.Add("school_year_id", "Required.")
	} else if yearID = strings.ToLower(*in.SchoolYearID); !initiatives.ValidUUID(yearID) {
		f.Add("school_year_id", "Must be a UUID.")
	}
	if err := f.Err(); err != nil {
		return err
	}
	return s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		u, err := users.Load(ctx, q, by.SchoolID, userID)
		if err != nil {
			return err
		}
		if err := checkRecipient(u, pub); err != nil {
			return err
		}
		year, err := q.GetSchoolYear(ctx, sqlcdb.GetSchoolYearParams{ID: yearID, SchoolID: by.SchoolID})
		if store.IsNotFound(err) {
			return httpapi.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("grants: year: %w", err)
		}
		if year.Status != years.StatusOpen {
			return initiatives.ErrYearNotOpen
		}
		sealed, err := years.SealEpoch(s.d.Keystore, year.ID, yearKey)
		if err != nil {
			return err
		}
		if err := q.PutUserRegistryKey(ctx, sqlcdb.PutUserRegistryKeyParams{
			UserID: u.ID, SchoolID: by.SchoolID, WrappedKey: registry,
		}); err != nil {
			return fmt.Errorf("grants: registry key: %w", err)
		}
		if err := q.PutUserYearKey(ctx, sqlcdb.PutUserYearKeyParams{
			SchoolYearID: year.ID, UserID: u.ID, SchoolID: by.SchoolID, WrappedKey: sealed,
		}); err != nil {
			return fmt.Errorf("grants: year key: %w", err)
		}
		if err := q.SetKeyAttestation(ctx, sqlcdb.SetKeyAttestationParams{KeyAttestation: attestation, ID: u.ID}); err != nil {
			return fmt.Errorf("grants: attestation: %w", err)
		}
		if err := s.restoreGrantKeys(ctx, q, u.ID, year.ID, initiativeKeys); err != nil {
			return err
		}
		after := map[string]any{"user_id": u.ID}
		if n := len(initiativeKeys); n > 0 {
			after["initiatives"] = n
		}
		return s.d.Audit.Append(ctx, q, audit.Event{
			SchoolID: by.SchoolID, ActorID: by.UserID, ActorRole: by.Role, Entity: "user", Action: "keys_delivered",
			SchoolYearID: year.ID, RecordID: u.ID, After: after,
		})
	})
}

// restoreGrantKeys gives the keys back to grants of the user that have none.
// Any other initiative means that the principal's view is outdated.
func (s *Service) restoreGrantKeys(ctx context.Context, q *sqlcdb.Queries, userID, yearID string, keys map[string][]byte) error {
	for id, wrapped := range keys {
		sealed, err := years.SealEpoch(s.d.Keystore, yearID, wrapped)
		if err != nil {
			return err
		}
		n, err := q.PutMissingGrantKey(ctx, sqlcdb.PutMissingGrantKeyParams{
			WrappedKey: sealed, InitiativeID: id, UserID: userID, SchoolYearID: yearID,
		})
		if err != nil {
			return fmt.Errorf("grants: initiative key: %w", err)
		}
		if n == 0 {
			return snapshot.ErrStale
		}
	}
	return nil
}

// hasAccessKeys reports whether the user holds the registry key and the key
// of the year.
func hasAccessKeys(ctx context.Context, q *sqlcdb.Queries, userID, yearID string) (bool, error) {
	if _, err := q.GetUserRegistryKey(ctx, userID); store.IsNotFound(err) {
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("grants: registry key: %w", err)
	}
	n, err := q.CountUserYearKey(ctx, sqlcdb.CountUserYearKeyParams{SchoolYearID: yearID, UserID: userID})
	if err != nil {
		return false, fmt.Errorf("grants: year key: %w", err)
	}
	return n > 0, nil
}
