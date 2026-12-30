package recovery

import (
	"context"
	"fmt"
	"strings"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/envelope"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/keystore"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
	"github.com/onlitest/scrinium/internal/years"
)

// NamedInitiative is an initiative whose key goes on the new sheet.
type NamedInitiative struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// SheetMaterial is what the browser needs to print a new sheet.
type SheetMaterial struct {
	EpochKey    string            `json:"epoch_key"`
	Initiatives []NamedInitiative `json:"initiatives"`
}

func openYear(ctx context.Context, q *sqlcdb.Queries, schoolID, id string) (sqlcdb.SchoolYear, error) {
	y, err := q.GetSchoolYear(ctx, sqlcdb.GetSchoolYearParams{ID: strings.ToLower(id), SchoolID: schoolID})
	if store.IsNotFound(err) {
		return y, httpapi.ErrNotFound
	}
	if err != nil {
		return y, fmt.Errorf("recovery: year: %w", err)
	}
	if y.Status != years.StatusOpen {
		return y, ErrYearClosed
	}
	return y, nil
}

func (s *Service) auditSheet(ctx context.Context, q *sqlcdb.Queries, by identity.Actor, yearID, action string) error {
	return s.d.Audit.Append(ctx, q, audit.Event{
		SchoolID: by.SchoolID, ActorID: by.UserID, ActorRole: by.Role, Entity: "school_year", Action: action,
		SchoolYearID: yearID, RecordID: yearID,
	})
}

// PrepareSheet returns the epoch key of a year, which stays the same on the
// new sheet. The audit row is committed before the answer.
func (s *Service) PrepareSheet(ctx context.Context, by identity.Actor, yearID string) (SheetMaterial, error) {
	out := SheetMaterial{Initiatives: []NamedInitiative{}}
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		y, err := openYear(ctx, q, by.SchoolID, yearID)
		if err != nil {
			return err
		}
		inits, err := q.ListLiveYearInitiatives(ctx, y.ID)
		if err != nil {
			return fmt.Errorf("recovery: initiatives: %w", err)
		}
		for _, i := range inits {
			out.Initiatives = append(out.Initiatives, NamedInitiative{ID: i.ID, Name: i.Name})
		}
		epoch, err := keystore.Require(s.d.Keystore, keystore.EpochKey(y.ID))
		if err != nil {
			return err
		}
		out.EpochKey = httpapi.B64(epoch)
		return s.auditSheet(ctx, q, by, y.ID, "recovery_prepared")
	})
	if err != nil {
		return SheetMaterial{}, err
	}
	return out, nil
}

// SheetInput is the body of PUT /school-years/{id}/recovery.
type SheetInput struct {
	RecoveryPublicKey  *string     `json:"recovery_public_key"`
	RecoveryCheckHash  *string     `json:"recovery_check_hash"`
	WrappedYearKey     *string     `json:"wrapped_year_key"`
	WrappedRegistryKey *string     `json:"wrapped_registry_key"`
	Initiatives        []KeyForOne `json:"initiatives"`
}

func binaryField(f httpapi.Fields, name string, v *string, ok func([]byte) bool) []byte {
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

// ReplaceSheet stores the public key of the new sheet and the keys wrapped
// for it. The previous sheet stops working for the recovery.
func (s *Service) ReplaceSheet(ctx context.Context, by identity.Actor, yearID string, in SheetInput) error {
	f := httpapi.Fields{}
	pub := binaryField(f, "recovery_public_key", in.RecoveryPublicKey, envelope.ValidPublicKey)
	hash := binaryField(f, "recovery_check_hash", in.RecoveryCheckHash, func(b []byte) bool { return len(b) == 32 })
	yearKey := wrappedField(f, "wrapped_year_key", in.WrappedYearKey)
	registry := wrappedField(f, "wrapped_registry_key", in.WrappedRegistryKey)
	iniKeys := wrappedMap(f, "initiatives", in.Initiatives)
	invalid := f.Err()
	return s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		y, err := openYear(ctx, q, by.SchoolID, yearID)
		if err != nil {
			return err
		}
		if invalid != nil {
			return invalid
		}
		inits, err := q.ListLiveYearInitiatives(ctx, y.ID)
		if err != nil {
			return fmt.Errorf("recovery: initiatives: %w", err)
		}
		if len(inits) != len(iniKeys) {
			return ErrStale
		}
		for _, i := range inits {
			if iniKeys[i.ID] == nil {
				return ErrStale
			}
			sealed, err := years.SealEpoch(s.d.Keystore, y.ID, iniKeys[i.ID])
			if err != nil {
				return err
			}
			if err := q.SetInitiativeRecoveryKey(ctx, sqlcdb.SetInitiativeRecoveryKeyParams{WrappedKeyRecovery: sealed, ID: i.ID}); err != nil {
				return fmt.Errorf("recovery: initiative key: %w", err)
			}
		}
		sealedYear, err := years.SealEpoch(s.d.Keystore, y.ID, yearKey)
		if err != nil {
			return err
		}
		sealedRegistry, err := years.SealEpoch(s.d.Keystore, y.ID, registry)
		if err != nil {
			return err
		}
		if err := q.SetRecoverySheet(ctx, sqlcdb.SetRecoverySheetParams{
			RecoveryPublicKey: pub, RecoveryCheckHash: hash, WrappedYearKeyRecovery: sealedYear,
			WrappedRegistryKeyRecovery: sealedRegistry, ID: y.ID,
		}); err != nil {
			return fmt.Errorf("recovery: sheet: %w", err)
		}
		if err := q.DeleteSchoolSessions(ctx, sqlcdb.DeleteSchoolSessionsParams{SchoolID: by.SchoolID, ID: by.SessionID}); err != nil {
			return fmt.Errorf("recovery: sessions: %w", err)
		}
		return s.auditSheet(ctx, q, by, y.ID, "recovery_replaced")
	})
}
