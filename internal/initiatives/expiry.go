package initiatives

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

const dateFormat = "2006-01-02"

// NoticeWindow is how many days before expiry an active initiative appears
// among the expiring ones.
const NoticeWindow = 30

// Today is the current date (YYYY-MM-DD) in Europe/Rome (spec fetta-2 §4.4).
func Today(c clock.Clock) string { return clock.RomeDate(c.Now()) }

// ExpireDue expires every active or suspended initiative whose expires_on is
// before today, with its active or suspended credentials, writing one
// initiative.expired audit row (without actor) per initiative. It is
// idempotent: it runs at startup and at the start of every request under
// /api/v1/initiatives and /api/v1/credentials.
func (s *Service) ExpireDue(ctx context.Context) error {
	today := Today(s.d.Clock)
	// Cheap check outside a transaction: nearly always nothing is due.
	due, err := s.d.Store.Queries.ListDueInitiatives(ctx, today)
	if err != nil {
		return fmt.Errorf("initiatives: due: %w", err)
	}
	if len(due) == 0 {
		return nil
	}
	return s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		due, err := q.ListDueInitiatives(ctx, today)
		if err != nil {
			return fmt.Errorf("initiatives: due: %w", err)
		}
		now := s.d.Clock.Now().UnixMilli()
		for _, d := range due {
			if err := q.SetInitiativeStatus(ctx, sqlcdb.SetInitiativeStatusParams{Status: StatusExpired, UpdatedAt: now, ID: d.ID}); err != nil {
				return fmt.Errorf("initiatives: expire: %w", err)
			}
			n, err := q.ExpireInitiativeCredentials(ctx, sqlcdb.ExpireInitiativeCredentialsParams{UpdatedAt: now, InitiativeID: d.ID})
			if err != nil {
				return fmt.Errorf("initiatives: expire credentials: %w", err)
			}
			if err := s.d.Audit.Append(ctx, q, audit.Event{
				SchoolID: d.SchoolID, Entity: "initiative", Action: "expired", SchoolYearID: d.SchoolYearID,
				RecordID: d.ID, After: map[string]any{"expires_on": d.ExpiresOn, "credentials": n},
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

// CheckExpiry is the middleware that runs ExpireDue before the request.
func (s *Service) CheckExpiry(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := s.ExpireDue(r.Context()); err != nil {
			httpapi.WriteError(w, r, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Notice is an initiative in the principal's notices.
type Notice struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	ExpiresOn string `json:"expires_on"`
	DaysLeft  *int   `json:"days_left,omitempty"`
}

// ReviewDue is an initiative whose teacher grants need a review (US-07).
type ReviewDue struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	DueSince string `json:"due_since"`
}

// Notices lists the expired initiatives not yet acknowledged, the active
// ones expiring within NoticeWindow days and the grants to review.
type Notices struct {
	Expired    []Notice    `json:"expired"`
	Expiring   []Notice    `json:"expiring"`
	ReviewsDue []ReviewDue `json:"reviews_due"`
}

// Notices returns the school's notices.
func (s *Service) Notices(ctx context.Context, a identity.Actor) (Notices, error) {
	q := s.d.Store.Queries
	todayStr := Today(s.d.Clock)
	today, _ := time.Parse(dateFormat, todayStr)
	out := Notices{Expired: []Notice{}, Expiring: []Notice{}}
	exp, err := q.ListUnacknowledgedExpired(ctx, a.SchoolID)
	if err != nil {
		return Notices{}, fmt.Errorf("initiatives: expired: %w", err)
	}
	for _, e := range exp {
		out.Expired = append(out.Expired, Notice{ID: e.ID, Name: e.Name, ExpiresOn: e.ExpiresOn})
	}
	soon, err := q.ListActiveExpiringBetween(ctx, sqlcdb.ListActiveExpiringBetweenParams{
		SchoolID: a.SchoolID, FromDate: todayStr, ToDate: today.AddDate(0, 0, NoticeWindow).Format(dateFormat),
	})
	if err != nil {
		return Notices{}, fmt.Errorf("initiatives: expiring: %w", err)
	}
	for _, e := range soon {
		d, ok := parseDate(e.ExpiresOn)
		if !ok {
			continue
		}
		days := int(d.Sub(today).Hours() / 24)
		out.Expiring = append(out.Expiring, Notice{ID: e.ID, Name: e.Name, ExpiresOn: e.ExpiresOn, DaysLeft: &days})
	}
	if out.ReviewsDue, err = s.d.Grants.ReviewsDue(ctx, q, a.SchoolID); err != nil {
		return Notices{}, err
	}
	return out, nil
}

// AcknowledgeExpired marks every expired initiative of the school as
// acknowledged by the principal.
func (s *Service) AcknowledgeExpired(ctx context.Context, a identity.Actor) error {
	if err := s.d.Store.Queries.AcknowledgeExpired(ctx, a.SchoolID); err != nil {
		return fmt.Errorf("initiatives: acknowledge: %w", err)
	}
	return nil
}
