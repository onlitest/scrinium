// Package rotation replaces the registry key and the keys of the initiatives
// (docs/specs/fetta-4.md §6; US-11): the browser receives a snapshot of the
// ciphertexts, encrypts them again with a new key and sends them back; the
// server stores them all in one transaction, between two backups. It also
// lists the keys whose rotation is advisable after a revocation (US-08).
package rotation

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/backup"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/keystore"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// Kinds of rotation notices.
const (
	kindRegistry   = "registry"
	kindInitiative = "initiative"
)

// Backups writes the verified backups around a rotation.
type Backups interface {
	Create(ctx context.Context, by identity.Actor) (backup.Created, error)
}

// Deps are the dependencies of the service.
type Deps struct {
	Store    *store.Store
	Audit    *audit.Logger
	Clock    clock.Clock
	Keystore keystore.Keystore
	Backups  Backups
}

// Service implements the rotation use cases.
type Service struct{ d Deps }

// New builds the service.
func New(d Deps) *Service { return &Service{d: d} }

// Result is the answer of a rotation. Backup is nil when the second backup
// failed: the rotation is valid anyway.
type Result struct {
	Records int          `json:"records"`
	Backup  *backup.File `json:"backup"`
}

// around runs a rotation between two backups: check, first backup, apply (a
// transaction that repeats the check), second backup.
func (s *Service) around(ctx context.Context, by identity.Actor, check, apply func(q *sqlcdb.Queries) error) (*backup.File, error) {
	if err := s.d.Store.Tx(ctx, check); err != nil {
		return nil, err
	}
	if _, err := s.d.Backups.Create(ctx, by); err != nil {
		return nil, err
	}
	if err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		if err := apply(q); err != nil {
			return err
		}
		// An open session keeps the old key in memory and could save data
		// that nobody would read.
		if err := q.DeleteSchoolSessions(ctx, sqlcdb.DeleteSchoolSessionsParams{SchoolID: by.SchoolID, ID: by.SessionID}); err != nil {
			return fmt.Errorf("rotation: sessions: %w", err)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	// The rotation is done: the client going away must not lose the backup.
	after, err := s.d.Backups.Create(context.WithoutCancel(ctx), by)
	if err != nil {
		slog.WarnContext(ctx, "backup after the rotation failed", "err", err)
		return nil, nil
	}
	return &after.File, nil
}

func (s *Service) audit(ctx context.Context, q *sqlcdb.Queries, by identity.Actor, entity, action, yearID, recordID string, records int) error {
	return s.d.Audit.Append(ctx, q, audit.Event{
		SchoolID: by.SchoolID, ActorID: by.UserID, ActorRole: by.Role, Entity: entity, Action: action,
		SchoolYearID: yearID, RecordID: recordID, After: map[string]int{"records": records},
	})
}

// Revoked is a revoked user who had a key.
type Revoked struct {
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	RevokedAt string `json:"revoked_at"`
}

// RegistryStatus is the state of the registry key.
type RegistryStatus struct {
	SuggestedBy []Revoked `json:"suggested_by"`
}

// InitiativeStatus is the state of the key of an initiative.
type InitiativeStatus struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Held        bool      `json:"held"`
	SuggestedBy []Revoked `json:"suggested_by"`
}

// Keys is the answer of GET /keys.
type Keys struct {
	Registry    RegistryStatus     `json:"registry"`
	Initiatives []InitiativeStatus `json:"initiatives"`
}

// List returns the keys that can be rotated with their notices.
func (s *Service) List(ctx context.Context, by identity.Actor) (Keys, error) {
	out := Keys{Registry: RegistryStatus{SuggestedBy: []Revoked{}}, Initiatives: []InitiativeStatus{}}
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		notices, err := q.ListRotationNotices(ctx, by.SchoolID)
		if err != nil {
			return fmt.Errorf("rotation: notices: %w", err)
		}
		byInitiative := map[string][]Revoked{}
		for _, n := range notices {
			r := Revoked{FirstName: n.FirstName, LastName: n.LastName, RevokedAt: httpapi.FormatTime(n.CreatedAt)}
			if n.Kind == kindRegistry {
				out.Registry.SuggestedBy = append(out.Registry.SuggestedBy, r)
			} else {
				byInitiative[n.InitiativeID] = append(byInitiative[n.InitiativeID], r)
			}
		}
		inits, err := q.ListKeyInitiatives(ctx, sqlcdb.ListKeyInitiativesParams{UserID: by.UserID, SchoolID: by.SchoolID})
		if err != nil {
			return fmt.Errorf("rotation: initiatives: %w", err)
		}
		for _, i := range inits {
			st := InitiativeStatus{ID: i.ID, Name: i.Name, Held: i.Held, SuggestedBy: byInitiative[i.ID]}
			if st.SuggestedBy == nil {
				st.SuggestedBy = []Revoked{}
			}
			out.Initiatives = append(out.Initiatives, st)
		}
		return nil
	})
	return out, err
}
