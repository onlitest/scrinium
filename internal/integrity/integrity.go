// Package integrity checks that nobody altered the audit log, the register of
// the consultations and the proofs of the anchors, and keeps signed reports
// of the checks (docs/specs/fetta-7.md §5; US-30). It works for closed years
// too.
package integrity

import (
	"context"
	"fmt"
	"time"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/ots"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// Status of a verification.
const (
	statusOK     = "ok"
	statusBroken = "broken"
)

// Anchoring tells whether the principal allows external requests.
type Anchoring interface {
	Active(ctx context.Context) (bool, error)
}

// Deps are the dependencies of the service.
type Deps struct {
	Store     *store.Store
	Audit     *audit.Logger
	Clock     clock.Clock
	Anchoring Anchoring
	// Client reaches the block explorers.
	Client *ots.Client
}

// Service verifies the registers.
type Service struct{ d Deps }

// New builds the service.
func New(d Deps) *Service { return &Service{d: d} }

// Result is the outcome of a verification.
type Result struct {
	Status      string `json:"status"`
	RowsChecked int64  `json:"rows_checked"`
	// FirstBrokenSeq is the first broken row of the chain.
	FirstBrokenSeq *int64              `json:"first_broken_seq"`
	Consultations  ConsultationsResult `json:"consultations"`
	Anchors        AnchorsResult       `json:"anchors"`
}

// ConsultationsResult compares the consultations with their audit rows.
type ConsultationsResult struct {
	RowsChecked int64 `json:"rows_checked"`
	Mismatches  int64 `json:"mismatches"`
}

// AnchorsResult is the check of the OpenTimestamps proofs.
type AnchorsResult struct {
	Checked        int64   `json:"checked"`
	FirstBrokenSeq *int64  `json:"first_broken_seq"`
	Confirmed      int64   `json:"confirmed"` // with a Bitcoin attestation
	Verified       int64   `json:"verified"`  // that match the header of their block
	Latest         *Latest `json:"latest"`
}

// Latest is the newest confirmed anchor.
type Latest struct {
	Seq         int64 `json:"seq"`
	BlockHeight int64 `json:"block_height"`
	// BlockTime is nil when the block was not checked.
	BlockTime *time.Time `json:"block_time"`
}

// Verify makes every check. The database is read in one transaction, so that
// a consultation recorded meanwhile is not taken for a difference; the
// requests to the explorers come after it.
func (s *Service) Verify(ctx context.Context, by identity.Actor) (Result, error) {
	out := Result{Status: statusOK}
	var anchors []anchor
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		chain, err := s.d.Audit.Verify(ctx, q)
		if err != nil {
			return err
		}
		out.RowsChecked = chain.RowsChecked
		if !chain.OK {
			out.FirstBrokenSeq = &chain.FirstBrokenSeq
		}
		if out.Consultations, err = s.consultations(ctx, q, by.SchoolID); err != nil {
			return err
		}
		anchors, err = loadAnchors(ctx, q, by.SchoolID)
		return err
	})
	if err != nil {
		return Result{}, err
	}
	online, err := s.d.Anchoring.Active(ctx)
	if err != nil {
		return Result{}, err
	}
	if online {
		s.checkBlocks(ctx, anchors)
	}
	if err := ctx.Err(); err != nil {
		return Result{}, fmt.Errorf("integrity: %w", err)
	}
	out.Anchors = summarize(anchors)
	if out.FirstBrokenSeq != nil || out.Consultations.Mismatches > 0 || out.Anchors.FirstBrokenSeq != nil {
		out.Status = statusBroken
	}
	return out, nil
}
