package integrity

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/onlitest/scrinium/internal/anchoring"
	"github.com/onlitest/scrinium/internal/ots"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

const (
	// maxBlocks is how many proofs, from the newest, are compared with their
	// block: each one covers all the log before it.
	maxBlocks = 30
	// blocksTimeout limits the requests of a verification, all together.
	blocksTimeout = 20 * time.Second
	// parallelBlocks is how many blocks are asked for at a time.
	parallelBlocks = 5
)

// anchor is an anchor under verification.
type anchor struct {
	seq       int64
	broken    bool
	bitcoin   *ots.BitcoinAttestation // nil until confirmed
	verified  bool
	blockTime time.Time
}

// loadAnchors makes the checks that need only the database, newest first.
func loadAnchors(ctx context.Context, q *sqlcdb.Queries, schoolID string) ([]anchor, error) {
	rows, err := q.ListAllAnchors(ctx, schoolID)
	if err != nil {
		return nil, fmt.Errorf("integrity: anchors: %w", err)
	}
	out := make([]anchor, 0, len(rows))
	for _, r := range rows {
		hash, err := q.GetAuditHash(ctx, r.Seq)
		if err != nil && !store.IsNotFound(err) {
			return nil, fmt.Errorf("integrity: anchored row: %w", err)
		}
		a := anchor{seq: r.Seq, broken: err != nil || !bytes.Equal(hash, r.RowHash)}
		if r.Status != anchoring.StatusQueued {
			a.readProof(r)
		}
		out = append(out, a)
	}
	return out, nil
}

func (a *anchor) readProof(r sqlcdb.AuditAnchor) {
	proof, err := ots.Parse(r.Proof)
	if err != nil || proof.Digest != anchoring.Digest(r.Seq, r.RowHash) {
		a.broken = true
		return
	}
	if found := proof.Bitcoin(); len(found) > 0 {
		a.bitcoin = &found[0]
	} else if r.Status == anchoring.StatusConfirmed {
		a.broken = true
	}
}

// checkBlocks compares the newest proofs with the headers of their blocks. An
// explorer that does not answer leaves a proof confirmed but not verified.
func (s *Service) checkBlocks(ctx context.Context, anchors []anchor) {
	ctx, cancel := context.WithTimeout(ctx, blocksTimeout)
	defer cancel()
	var wg sync.WaitGroup
	slots := make(chan struct{}, parallelBlocks)
	left := maxBlocks
	for i := range anchors {
		a := &anchors[i]
		if a.bitcoin == nil || left == 0 {
			continue
		}
		left--
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			at, err := s.d.Client.CheckBlock(ctx, *a.bitcoin)
			switch {
			case err == nil:
				a.verified, a.blockTime = true, at
			case errors.Is(err, ots.ErrMismatch):
				a.broken = true
			}
		})
	}
	wg.Wait()
}

func summarize(anchors []anchor) AnchorsResult {
	var out AnchorsResult
	for _, a := range anchors { // newest first
		out.Checked++
		if a.broken {
			out.FirstBrokenSeq = &a.seq
		}
		if a.bitcoin == nil {
			continue
		}
		out.Confirmed++
		if a.verified {
			out.Verified++
		}
		if out.Latest == nil {
			out.Latest = &Latest{Seq: a.seq, BlockHeight: int64(a.bitcoin.Height)}
			if a.verified {
				out.Latest.BlockTime = &a.blockTime
			}
		}
	}
	return out
}
