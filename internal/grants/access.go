// Package grants manages who may read the school's data and use an AI
// initiative (docs/specs/fetta-3.md §4.3, §4.4; US-06, US-07, US-08): the
// delivery of the access keys, the initiative grants with their period and
// periodic review. It is the only place that answers "may this user use this
// initiative?"; the other modules ask it through small interfaces.
//
// Keys reach the server already wrapped by the principal's browser for the
// user's public key.
package grants

import (
	"context"
	"fmt"
	"time"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/initiatives"
	"github.com/onlitest/scrinium/internal/keystore"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// Grant states, relative to today (Europe/Rome).
const (
	StateActive    = "active"
	StateScheduled = "scheduled"
	StateEnded     = "ended"
)

// ReviewDays is how many days after the last review (or the start) a
// teacher's grant must be reviewed.
const ReviewDays = 90

const dateFormat = "2006-01-02"

// Deps are the dependencies of the service.
type Deps struct {
	Store    *store.Store
	Audit    *audit.Logger
	Clock    clock.Clock
	Keystore keystore.Keystore
}

// Service implements the access-key and grant use cases.
type Service struct{ d Deps }

// New builds the service.
func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) today() string { return initiatives.Today(s.d.Clock) }

// state places today in the period of a grant; dates compare as text. A
// scheduled grant cut by an earlier expiry ends before it starts: it is ended.
func state(startsOn, endsOn, today string) string {
	switch {
	case today > endsOn, startsOn > endsOn:
		return StateEnded
	case today < startsOn:
		return StateScheduled
	default:
		return StateActive
	}
}

// valid is the rule of an active grant (spec §4.4): a teacher's grant counts
// within its dates, a principal's one always.
func valid(role, startsOn, endsOn, today string) bool {
	return role == identity.RolePrincipal || state(startsOn, endsOn, today) == StateActive
}

// HasActive reports whether the actor holds an active grant on the
// initiative. It applies to principals too. Call it in the transaction of the
// operation it guards.
func (s *Service) HasActive(ctx context.Context, q *sqlcdb.Queries, a identity.Actor, initiativeID string) (bool, error) {
	g, err := q.GetUsableGrant(ctx, sqlcdb.GetUsableGrantParams{InitiativeID: initiativeID, UserID: a.UserID})
	if store.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("grants: get: %w", err)
	}
	return valid(a.Role, g.StartsOn, g.EndsOn, s.today()), nil
}

// MayOperate reports whether the actor may work on the initiative and its
// credentials (spec §4.5): a principal always, a teacher with an active grant.
func (s *Service) MayOperate(ctx context.Context, q *sqlcdb.Queries, a identity.Actor, initiativeID string) (bool, error) {
	if a.Role == identity.RolePrincipal {
		return true, nil
	}
	return s.HasActive(ctx, q, a, initiativeID)
}

// ListActive returns the active grants of the actor, with their keys.
func (s *Service) ListActive(ctx context.Context, q *sqlcdb.Queries, a identity.Actor) ([]sqlcdb.ListUserInitiativeGrantsRow, error) {
	rows, err := q.ListUserInitiativeGrants(ctx, a.UserID)
	if err != nil {
		return nil, fmt.Errorf("grants: list active: %w", err)
	}
	today := s.today()
	out := rows[:0]
	for _, g := range rows {
		if valid(a.Role, g.StartsOn, g.EndsOn, today) {
			out = append(out, g)
		}
	}
	return out, nil
}

// ReviewsDue returns the active initiatives with an active teacher grant last
// reviewed (or started) ReviewDays or more days ago.
func (s *Service) ReviewsDue(ctx context.Context, q *sqlcdb.Queries, schoolID string) ([]initiatives.ReviewDue, error) {
	rows, err := q.ListTeacherGrants(ctx, schoolID)
	if err != nil {
		return nil, fmt.Errorf("grants: reviews due: %w", err)
	}
	today := s.today()
	out := []initiatives.ReviewDue{}
	at := map[string]int{} // initiative id → index in out
	for _, g := range rows {
		if state(g.StartsOn, g.EndsOn, today) != StateActive {
			continue
		}
		since := g.StartsOn
		if g.LastReviewedOn.Valid {
			since = g.LastReviewedOn.String
		}
		d, err := time.Parse(dateFormat, since)
		if err != nil {
			return nil, fmt.Errorf("grants: bad review date: %w", err)
		}
		due := d.AddDate(0, 0, ReviewDays).Format(dateFormat)
		if due > today {
			continue
		}
		if i, ok := at[g.ID]; ok {
			out[i].DueSince = min(out[i].DueSince, due)
			continue
		}
		at[g.ID] = len(out)
		out = append(out, initiatives.ReviewDue{ID: g.ID, Name: g.Name, DueSince: due})
	}
	return out, nil
}
