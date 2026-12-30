// Package lifecycle closes the school years (docs/specs/fetta-5.md §3, §4;
// US-35, US-36): it renews the initiatives that continue in another year,
// deletes the credentials, destroys every key of the year and keeps the
// deletion reports.
//
// A closing has two steps. One transaction renews, deletes, empties the
// wrapped keys, writes the report and marks the year closed. Then the epoch
// key is deleted from the keystore and the year becomes shredded. A crash or
// a keystore that does not answer leaves the year closed: Finish completes it
// at the next start and every hour.
package lifecycle

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/backup"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/initiatives"
	"github.com/onlitest/scrinium/internal/keystore"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
	"github.com/onlitest/scrinium/internal/years"
)

// ErrYearOpen is returned for an operation on closed years only.
var ErrYearOpen = httpapi.NewError(http.StatusConflict, "year_open", "The school year is still open.")

// Backups writes the backup after a closing.
type Backups interface {
	Create(ctx context.Context, by identity.Actor) (backup.Created, error)
}

// Anchors gives the external proofs of the audit log.
type Anchors interface {
	// Covering returns the first anchor that covers an audit row, or nil.
	Covering(ctx context.Context, schoolID string, seq int64) (*sqlcdb.AuditAnchor, error)
	// Active reports whether new anchors are being made.
	Active(ctx context.Context) (bool, error)
}

// Deps are the dependencies of the service.
type Deps struct {
	Store    *store.Store
	Audit    *audit.Logger
	Clock    clock.Clock
	Keystore keystore.Keystore
	Backups  Backups
	Anchors  Anchors
}

// Service implements the closing of a year and its reports.
type Service struct {
	d Deps
	// mu lets one destruction of epoch keys run at a time.
	mu sync.Mutex
}

// New builds the service.
func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) audit(ctx context.Context, q *sqlcdb.Queries, by identity.Actor, entity, action, yearID, recordID string, after any) error {
	return s.d.Audit.Append(ctx, q, audit.Event{
		SchoolID: by.SchoolID, ActorID: by.UserID, ActorRole: by.Role, Entity: entity, Action: action,
		SchoolYearID: yearID, RecordID: recordID, After: after,
	})
}

// loadYear returns a year of the school, or 404 not_found.
func loadYear(ctx context.Context, q *sqlcdb.Queries, schoolID, id string) (sqlcdb.SchoolYear, error) {
	if !initiatives.ValidUUID(id) {
		return sqlcdb.SchoolYear{}, httpapi.ErrNotFound
	}
	y, err := q.GetSchoolYear(ctx, sqlcdb.GetSchoolYearParams{ID: strings.ToLower(id), SchoolID: schoolID})
	if store.IsNotFound(err) {
		return y, httpapi.ErrNotFound
	}
	if err != nil {
		return y, fmt.Errorf("lifecycle: year: %w", err)
	}
	return y, nil
}

// ConfirmSheetDestroyed records that the principal destroyed the recovery
// sheet of a closed year. Repeating it changes nothing.
func (s *Service) ConfirmSheetDestroyed(ctx context.Context, by identity.Actor, yearID string) (years.Year, error) {
	var out years.Year
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		y, err := loadYear(ctx, q, by.SchoolID, yearID)
		if err != nil {
			return err
		}
		if y.Status == years.StatusOpen {
			return ErrYearOpen
		}
		if !y.SheetDestroyedAt.Valid {
			y.SheetDestroyedAt = sql.NullInt64{Int64: s.d.Clock.Now().UnixMilli(), Valid: true}
			if err := q.SetSheetDestroyed(ctx, sqlcdb.SetSheetDestroyedParams{SheetDestroyedAt: y.SheetDestroyedAt, ID: y.ID}); err != nil {
				return fmt.Errorf("lifecycle: sheet: %w", err)
			}
			if err := s.audit(ctx, q, by, "school_year", "sheet_destroyed", y.ID, y.ID, map[string]string{"label": y.Label}); err != nil {
				return err
			}
		}
		out = years.ToYear(y)
		return nil
	})
	return out, err
}

// Finish completes the closed years: it removes what is left of their data in
// the database files and destroys their epoch keys. Every step can be
// repeated, and one that fails does not stop the others: the year stays
// closed until all of them succeed.
func (s *Service) Finish(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids, err := s.d.Store.Queries.ListClosedSchoolYearIDs(ctx)
	if err != nil {
		return fmt.Errorf("lifecycle: closed years: %w", err)
	}
	if len(ids) == 0 {
		return nil
	}
	scrubbed := s.d.Store.Scrub(ctx)
	errs := []error{scrubbed}
	for _, id := range ids {
		if err := s.destroyEpochKey(id); err != nil {
			errs = append(errs, err)
		} else if scrubbed == nil {
			errs = append(errs, s.markShredded(ctx, id))
		}
	}
	return errors.Join(errs...)
}

// destroyEpochKey deletes the epoch key of a year from the keystore and the
// audit key derived from it from the memory.
func (s *Service) destroyEpochKey(yearID string) error {
	s.d.Audit.Forget(yearID)
	if err := s.d.Keystore.Delete(keystore.EpochKey(yearID)); err != nil && !errors.Is(err, keystore.ErrNotFound) {
		return fmt.Errorf("lifecycle: destroy epoch key: %w", err)
	}
	return nil
}

func (s *Service) markShredded(ctx context.Context, yearID string) error {
	return s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		if err := q.DeleteKeystoreKey(ctx, keystore.EpochKey(yearID)); err != nil {
			return fmt.Errorf("lifecycle: forget epoch key: %w", err)
		}
		if err := q.ShredSchoolYear(ctx, sqlcdb.ShredSchoolYearParams{
			ShreddedAt: sql.NullInt64{Int64: s.d.Clock.Now().UnixMilli(), Valid: true}, ID: yearID,
		}); err != nil {
			return fmt.Errorf("lifecycle: shredded: %w", err)
		}
		return nil
	})
}

// Run completes the pending closings at every interval, until ctx is done.
func (s *Service) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.Finish(ctx); err != nil && ctx.Err() == nil {
				slog.ErrorContext(ctx, "closing of a school year not completed", "err", err)
			}
		}
	}
}
