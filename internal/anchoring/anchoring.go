// Package anchoring proves when the audit log existed (docs/specs/fetta-7.md
// §4; US-31). Once a day it takes the hash of the last audit row, which
// depends on every row before it, and sends its fingerprint to the
// OpenTimestamps calendars. Without a connection the anchors wait in a queue;
// later the calendars complete each proof with a Bitcoin block.
//
// An anchor writes nothing to the audit log, otherwise every anchor would
// call for another one.
package anchoring

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/ots"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// Status of an anchor.
const (
	StatusQueued    = "queued"    // waiting for a connection
	StatusSubmitted = "submitted" // a calendar promised to include it in a block
	StatusConfirmed = "confirmed" // the proof reaches a Bitcoin block
)

var (
	errUnavailable  = httpapi.NewError(http.StatusConflict, "anchoring_unavailable", "This installation has no anchoring calendar.")
	errNotSubmitted = httpapi.NewError(http.StatusConflict, "anchor_not_submitted", "The anchor has no proof yet.")
)

// Deps are the dependencies of the service.
type Deps struct {
	Store  *store.Store
	Audit  *audit.Logger
	Clock  clock.Clock
	Client *ots.Client
	// Available: the installation has at least one calendar.
	Available bool
}

// Service anchors the audit log.
type Service struct {
	d Deps
	// wake asks Run for a round before its time.
	wake chan struct{}
	// mu lets one round run at a time.
	mu sync.Mutex
}

// New builds the service.
func New(d Deps) *Service { return &Service{d: d, wake: make(chan struct{}, 1)} }

// Active reports whether anchors are being made: anchoring is available and
// the principal did not turn it off. Without it nothing leaves the computer.
func (s *Service) Active(ctx context.Context) (bool, error) {
	if !s.d.Available {
		return false, nil
	}
	st, err := s.d.Store.Queries.GetAnchoringState(ctx)
	if err != nil {
		return false, fmt.Errorf("anchoring: state: %w", err)
	}
	return st.Enabled, nil
}

// Run anchors until ctx ends: at once, every interval and when anchoring is
// turned on.
func (s *Service) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if err := s.round(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "anchoring of the audit log", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.wake:
		}
	}
}

// round adds today's anchor, sends the queue and completes the proofs. No
// transaction stays open during a request.
func (s *Service) round(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if active, err := s.Active(ctx); err != nil || !active {
		return err
	}
	school, err := s.d.Store.Queries.GetOnlySchool(ctx)
	if store.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("anchoring: school: %w", err)
	}
	if err := s.enqueue(ctx, school.ID); err != nil {
		return err
	}
	return errors.Join(s.submit(ctx, school.ID), s.complete(ctx, school.ID))
}

// enqueue adds today's anchor, unless there is one or the log has no new row.
func (s *Service) enqueue(ctx context.Context, schoolID string) error {
	now := s.d.Clock.Now()
	day := clock.RomeDate(now)
	return s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		n, err := q.CountAnchorsOfDay(ctx, sqlcdb.CountAnchorsOfDayParams{SchoolID: schoolID, Day: day})
		if err != nil {
			return fmt.Errorf("anchoring: today: %w", err)
		}
		if n > 0 {
			return nil
		}
		row, err := q.LastAuditEntry(ctx)
		if store.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("anchoring: last audit row: %w", err)
		}
		last, err := q.LastAnchor(ctx, schoolID)
		if err != nil && !store.IsNotFound(err) {
			return fmt.Errorf("anchoring: last anchor: %w", err)
		}
		if err == nil && last.Seq >= row.Seq {
			return nil
		}
		if err := q.CreateAnchor(ctx, sqlcdb.CreateAnchorParams{
			ID: uuid.NewString(), SchoolID: schoolID, Day: day, Seq: row.Seq, RowHash: row.Hash, CreatedAt: now.UnixMilli(),
		}); err != nil {
			return fmt.Errorf("anchoring: create: %w", err)
		}
		return nil
	})
}

// submit sends the queue, oldest first, and stops when no calendar answers.
func (s *Service) submit(ctx context.Context, schoolID string) error {
	q := s.d.Store.Queries
	queue, err := q.ListAnchorsByStatus(ctx, sqlcdb.ListAnchorsByStatusParams{SchoolID: schoolID, Status: StatusQueued})
	if err != nil {
		return fmt.Errorf("anchoring: queue: %w", err)
	}
	for _, a := range queue {
		if active, err := s.Active(ctx); err != nil || !active {
			return err // turned off meanwhile
		}
		proof, err := s.d.Client.Stamp(ctx, Digest(a.Seq, a.RowHash))
		if ctx.Err() != nil {
			return nil
		}
		now := s.d.Clock.Now().UnixMilli()
		if err != nil {
			// Usually there is just no connection: the queue waits.
			slog.WarnContext(ctx, "audit log anchor not sent", "queued", len(queue), "err", err)
			if err := q.SetAnchoringError(ctx, sql.NullInt64{Int64: now, Valid: true}); err != nil {
				return fmt.Errorf("anchoring: record error: %w", err)
			}
			return nil
		}
		if err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
			if err := q.SubmitAnchor(ctx, sqlcdb.SubmitAnchorParams{
				Proof: proof.Marshal(), SubmittedAt: sql.NullInt64{Int64: now, Valid: true}, ID: a.ID,
			}); err != nil {
				return err
			}
			return q.SetAnchoringError(ctx, sql.NullInt64{})
		}); err != nil {
			return fmt.Errorf("anchoring: save proof: %w", err)
		}
	}
	return nil
}

// complete asks the calendars for the Bitcoin part of the proofs.
func (s *Service) complete(ctx context.Context, schoolID string) error {
	q := s.d.Store.Queries
	anchors, err := q.ListAnchorsByStatus(ctx, sqlcdb.ListAnchorsByStatusParams{SchoolID: schoolID, Status: StatusSubmitted})
	if err != nil {
		return fmt.Errorf("anchoring: submitted: %w", err)
	}
	for _, a := range anchors {
		if active, err := s.Active(ctx); err != nil || !active {
			return err
		}
		proof, err := ots.Parse(a.Proof)
		if err != nil {
			// Altered in the database: the verification reports it.
			slog.WarnContext(ctx, "audit log anchor with an unreadable proof", "seq", a.Seq)
			continue
		}
		changed, err := s.d.Client.Upgrade(ctx, proof)
		if ctx.Err() != nil {
			return nil
		}
		if !changed {
			if err != nil {
				slog.WarnContext(ctx, "calendar not reached; the other proofs wait", "err", err)
				return nil
			}
			continue
		}
		if err := q.ConfirmAnchor(ctx, sqlcdb.ConfirmAnchorParams{
			Proof: proof.Marshal(), ConfirmedAt: sql.NullInt64{Int64: s.d.Clock.Now().UnixMilli(), Valid: true},
			BlockHeight: sql.NullInt64{Int64: int64(proof.Bitcoin()[0].Height), Valid: true}, ID: a.ID,
		}); err != nil {
			return fmt.Errorf("anchoring: confirm: %w", err)
		}
	}
	return nil
}

// Digest is what is sent for an audit row.
func Digest(seq int64, rowHash []byte) [32]byte { return sha256.Sum256(ots.Statement(seq, rowHash)) }

// State is the state of the anchoring.
type State struct {
	Available   bool    `json:"available"`
	Enabled     bool    `json:"enabled"`
	Queued      int64   `json:"queued"`
	Submitted   int64   `json:"submitted"`
	Confirmed   int64   `json:"confirmed"`
	LastErrorAt *string `json:"last_error_at"`
}

// State returns the settings and how many anchors are in each status.
func (s *Service) State(ctx context.Context, by identity.Actor) (State, error) {
	q := s.d.Store.Queries
	st, err := q.GetAnchoringState(ctx)
	if err != nil {
		return State{}, fmt.Errorf("anchoring: state: %w", err)
	}
	out := State{Available: s.d.Available, Enabled: st.Enabled, LastErrorAt: httpapi.OptTime(st.LastErrorAt)}
	counts, err := q.CountAnchorsByStatus(ctx, by.SchoolID)
	if err != nil {
		return State{}, fmt.Errorf("anchoring: counts: %w", err)
	}
	for _, c := range counts {
		switch c.Status {
		case StatusQueued:
			out.Queued = c.Anchors
		case StatusSubmitted:
			out.Submitted = c.Anchors
		case StatusConfirmed:
			out.Confirmed = c.Anchors
		}
	}
	return out, nil
}

// SetEnabled turns the anchoring on or off; turning it on starts a round.
func (s *Service) SetEnabled(ctx context.Context, by identity.Actor, enabled bool) (State, error) {
	if !s.d.Available {
		return State{}, errUnavailable
	}
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		st, err := q.GetAnchoringState(ctx)
		if err != nil {
			return fmt.Errorf("anchoring: state: %w", err)
		}
		if st.Enabled == enabled {
			return nil
		}
		if err := q.SetAnchoringEnabled(ctx, enabled); err != nil {
			return fmt.Errorf("anchoring: set: %w", err)
		}
		action := "disabled"
		if enabled {
			action = "enabled"
		}
		return s.d.Audit.Append(ctx, q, audit.Event{
			SchoolID: by.SchoolID, ActorID: by.UserID, ActorRole: by.Role, Entity: "anchoring", Action: action,
		})
	})
	if err != nil {
		return State{}, err
	}
	if enabled {
		select {
		case s.wake <- struct{}{}:
		default: // a round is already due
		}
	}
	return s.State(ctx, by)
}

// Covering returns the first anchor that covers an audit row, nil when there
// is none yet.
func (s *Service) Covering(ctx context.Context, schoolID string, seq int64) (*sqlcdb.AuditAnchor, error) {
	a, err := s.d.Store.Queries.FirstAnchorFrom(ctx, sqlcdb.FirstAnchorFromParams{SchoolID: schoolID, Seq: seq})
	if store.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("anchoring: covering anchor: %w", err)
	}
	return &a, nil
}
