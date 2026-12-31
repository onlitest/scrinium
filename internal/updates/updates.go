// Package updates tells the principal when a newer version of Scrinium is out
// (docs/specs/aggiornamenti.md; US-43). Once a day it downloads a file of the
// site that is the same for everyone and compares it here with the version in
// use, which is never sent. It installs nothing.
package updates

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// checkEvery is the time between two successful checks.
const checkEvery = 24 * time.Hour

var (
	errUnavailable = httpapi.NewError(http.StatusConflict, "updates_unavailable", "This installation has no address to check.")
	errDisabled    = httpapi.NewError(http.StatusConflict, "updates_disabled", "The check of new versions is turned off.")
	errUnreachable = httpapi.NewError(http.StatusBadGateway, "updates_unreachable", "The list of the versions could not be downloaded.")
)

// Deps are the dependencies of the service.
type Deps struct {
	Store *store.Store
	Audit *audit.Logger
	Clock clock.Clock
	// URL of updates.json; empty means that the check is not available.
	URL string
	// Version in use.
	Version string
}

// Service checks for newer versions.
type Service struct {
	d       Deps
	client  *client
	version version
	name    string
	// wake asks Run for a check before its time.
	wake chan struct{}
	// mu lets one check run at a time.
	mu sync.Mutex
}

// New builds the service.
func New(d Deps) *Service {
	v, name := parseInUse(d.Version)
	return &Service{d: d, client: newClient(d.URL), version: v, name: name, wake: make(chan struct{}, 1)}
}

// Run checks until ctx ends: at once, every interval and when the check is
// turned on, if the last success is old enough.
func (s *Service) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if err := s.checkIfDue(ctx); err != nil && ctx.Err() == nil {
			// Usually there is just no connection.
			slog.WarnContext(ctx, "new versions not checked", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.wake:
		}
	}
}

func (s *Service) checkIfDue(ctx context.Context) error {
	if s.d.URL == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	q := s.d.Store.Queries
	st, err := q.GetUpdateState(ctx)
	if err != nil {
		return fmt.Errorf("updates: state: %w", err)
	}
	if !st.Enabled || st.CheckedAt.Valid && !s.old(st.CheckedAt.Int64) {
		return nil
	}
	// Before the first run is over nobody has been told about the request.
	if _, err := q.GetOnlySchool(ctx); store.IsNotFound(err) {
		return nil
	} else if err != nil {
		return fmt.Errorf("updates: school: %w", err)
	}
	return s.download(ctx)
}

// old also holds for an instant in the future, left by a wrong clock.
func (s *Service) old(checkedAt int64) bool {
	age := s.d.Clock.Now().Sub(time.UnixMilli(checkedAt))
	return age >= checkEvery || age < 0
}

// download replaces the file with the one of the site, or records the
// failure. The caller holds mu.
func (s *Service) download(ctx context.Context) error {
	data, err := s.client.download(ctx)
	if err == nil {
		_, err = parseFeed(data)
	}
	if ctx.Err() != nil {
		return ctx.Err() // closing, not a failure of the site
	}
	q, now := s.d.Store.Queries, sql.NullInt64{Int64: s.d.Clock.Now().UnixMilli(), Valid: true}
	if err != nil {
		if e := q.SetUpdateError(ctx, now); e != nil {
			return fmt.Errorf("updates: record error: %w", e)
		}
		return err
	}
	if err := q.SaveUpdateFeed(ctx, sqlcdb.SaveUpdateFeedParams{
		Feed: sql.NullString{String: string(data), Valid: true}, CheckedAt: now,
	}); err != nil {
		return fmt.Errorf("updates: save: %w", err)
	}
	return nil
}

// State is what the principal sees.
type State struct {
	Available   bool      `json:"available"`
	Enabled     bool      `json:"enabled"`
	Current     string    `json:"current"`
	CheckedAt   *string   `json:"checked_at"`
	LastErrorAt *string   `json:"last_error_at"`
	Outdated    bool      `json:"outdated"`
	Versions    []Release `json:"versions"`
	Notices     []Notice  `json:"notices"`
}

// State compares the last file with the version in use; it makes no request.
func (s *Service) State(ctx context.Context) (State, error) {
	st, err := s.d.Store.Queries.GetUpdateState(ctx)
	if err != nil {
		return State{}, fmt.Errorf("updates: state: %w", err)
	}
	out := State{
		Available: s.d.URL != "", Enabled: st.Enabled, Current: s.name,
		CheckedAt: httpapi.OptTime(st.CheckedAt), LastErrorAt: httpapi.OptTime(st.LastErrorAt),
		Versions: []Release{}, Notices: []Notice{},
	}
	if !out.Available || !out.Enabled || !st.Feed.Valid {
		return out, nil
	}
	f, err := parseFeed([]byte(st.Feed.String))
	if err != nil {
		// Checked before it was saved: another version of the app wrote it.
		slog.WarnContext(ctx, "saved list of the versions not readable", "err", err)
		return out, nil
	}
	out.Versions, out.Notices = f.newerThan(s.version), f.about(s.version)
	out.Outdated = len(out.Versions) > 0
	return out, nil
}

// SetEnabled turns the check on or off. Off, what was downloaded is deleted;
// on, a check starts in the background.
func (s *Service) SetEnabled(ctx context.Context, by identity.Actor, enabled bool) (State, error) {
	if s.d.URL == "" {
		return State{}, errUnavailable
	}
	changed := false
	if err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		st, err := q.GetUpdateState(ctx)
		if err != nil {
			return fmt.Errorf("updates: state: %w", err)
		}
		if changed = st.Enabled != enabled; !changed {
			return nil
		}
		if err := q.SetUpdatesEnabled(ctx, enabled); err != nil {
			return fmt.Errorf("updates: set: %w", err)
		}
		action := "disabled"
		if enabled {
			action = "enabled"
		}
		return s.d.Audit.Append(ctx, q, audit.Event{
			SchoolID: by.SchoolID, ActorID: by.UserID, ActorRole: by.Role, Entity: "updates", Action: action,
		})
	}); err != nil {
		return State{}, err
	}
	if changed && enabled {
		select {
		case s.wake <- struct{}{}:
		default: // a check is already due
		}
	}
	return s.State(ctx)
}

// Check downloads the file now.
func (s *Service) Check(ctx context.Context) (State, error) {
	if s.d.URL == "" {
		return State{}, errUnavailable
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.d.Store.Queries.GetUpdateState(ctx)
	if err != nil {
		return State{}, fmt.Errorf("updates: state: %w", err)
	}
	if !st.Enabled {
		return State{}, errDisabled
	}
	if err := s.download(ctx); err != nil {
		slog.WarnContext(ctx, "new versions not checked", "err", err)
		return State{}, errUnreachable
	}
	return s.State(ctx)
}
