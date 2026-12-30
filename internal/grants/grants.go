package grants

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/envelope"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/initiatives"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
	"github.com/onlitest/scrinium/internal/users"
	"github.com/onlitest/scrinium/internal/years"
)

// Grant is the API representation: never the wrapped key.
type Grant struct {
	InitiativeID   string  `json:"initiative_id"`
	UserID         string  `json:"user_id"`
	FirstName      string  `json:"first_name"`
	LastName       string  `json:"last_name"`
	Role           string  `json:"role"`
	StartsOn       string  `json:"starts_on"`
	EndsOn         string  `json:"ends_on"`
	AuthorizedBy   string  `json:"authorized_by"`
	LastReviewedOn *string `json:"last_reviewed_on"`
	State          string  `json:"state"`
	// KeyMissing: the user was reactivated and waits for the key again
	// (docs/specs/fetta-6.md §4.3).
	KeyMissing bool `json:"key_missing"`
}

func (s *Service) audit(ctx context.Context, q *sqlcdb.Queries, by identity.Actor, action string, ini sqlcdb.Initiative, after any) error {
	return s.d.Audit.Append(ctx, q, audit.Event{
		SchoolID: by.SchoolID, ActorID: by.UserID, ActorRole: by.Role, Entity: "grant", Action: action,
		SchoolYearID: ini.SchoolYearID, RecordID: ini.ID, After: after,
	})
}

// List returns the grants of an initiative by last name, first name, user id.
func (s *Service) List(ctx context.Context, by identity.Actor, iniID string) ([]Grant, error) {
	var out []Grant
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		ini, err := initiatives.Load(ctx, q, by.SchoolID, iniID)
		if err != nil {
			return err
		}
		out, err = s.list(ctx, q, ini.ID)
		return err
	})
	return out, err
}

func (s *Service) list(ctx context.Context, q *sqlcdb.Queries, iniID string) ([]Grant, error) {
	rows, err := q.ListInitiativeGrants(ctx, iniID)
	if err != nil {
		return nil, fmt.Errorf("grants: list: %w", err)
	}
	today := s.today()
	out := make([]Grant, 0, len(rows))
	for _, r := range rows {
		out = append(out, toGrant(r, today))
	}
	return out, nil
}

func toGrant(r sqlcdb.ListInitiativeGrantsRow, today string) Grant {
	g := Grant{InitiativeID: r.InitiativeID, UserID: r.UserID, FirstName: r.FirstName, LastName: r.LastName,
		Role: r.Role, StartsOn: r.StartsOn, EndsOn: r.EndsOn, AuthorizedBy: r.AuthorizedBy,
		State: state(r.StartsOn, r.EndsOn, today), KeyMissing: r.KeyMissing}
	if r.LastReviewedOn.Valid {
		g.LastReviewedOn = &r.LastReviewedOn.String
	}
	return g
}

// UserGrant is a grant seen from the user: it also names the initiative.
type UserGrant struct {
	Grant
	InitiativeName   string `json:"initiative_name"`
	InitiativeStatus string `json:"initiative_status"`
}

// ListForUser returns the grants of a user on the initiatives of a year, by
// initiative name and id.
func (s *Service) ListForUser(ctx context.Context, by identity.Actor, userID, yearID string) ([]UserGrant, error) {
	var rows []sqlcdb.ListUserYearGrantsRow
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		year, err := initiatives.QueryYear(ctx, q, by.SchoolID, yearID)
		if err != nil {
			return err
		}
		u, err := users.Load(ctx, q, by.SchoolID, userID)
		if err != nil {
			return err
		}
		rows, err = q.ListUserYearGrants(ctx, sqlcdb.ListUserYearGrantsParams{UserID: u.ID, SchoolYearID: year})
		if err != nil {
			return fmt.Errorf("grants: list for user: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	today := s.today()
	out := make([]UserGrant, 0, len(rows))
	for _, r := range rows {
		out = append(out, UserGrant{
			Grant: toGrant(sqlcdb.ListInitiativeGrantsRow{
				InitiativeID: r.InitiativeID, UserID: r.UserID, FirstName: r.FirstName, LastName: r.LastName,
				Role: r.Role, StartsOn: r.StartsOn, EndsOn: r.EndsOn, AuthorizedBy: r.AuthorizedBy,
				LastReviewedOn: r.LastReviewedOn, KeyMissing: r.KeyMissing,
			}, today),
			InitiativeName: r.InitiativeName, InitiativeStatus: r.InitiativeStatus,
		})
	}
	return out, nil
}

// PutInput is the body of PUT /initiatives/{id}/grants/{user_id}.
type PutInput struct {
	PublicKey  *string `json:"public_key"`
	WrappedKey *string `json:"wrapped_key"`
	StartsOn   *string `json:"starts_on"`
	EndsOn     *string `json:"ends_on"`
}

// date validates a required YYYY-MM-DD date; "" when it is not valid.
func date(f httpapi.Fields, name string, v *string) string {
	if v == nil {
		f.Add(name, "Required.")
		return ""
	}
	if _, err := time.Parse(dateFormat, *v); err != nil {
		f.Add(name, "Must be a date YYYY-MM-DD.")
		return ""
	}
	return *v
}

// checkPeriod applies the rules that depend on today, on the initiative and
// on the start already stored ("" when the grant is new).
func checkPeriod(startsOn, endsOn, storedStart, today, expiresOn string) error {
	f := httpapi.Fields{}
	if startsOn < today && startsOn != storedStart {
		f.Add("starts_on", "Must not be before today.")
	}
	if endsOn < today {
		f.Add("ends_on", "Must not be before today.")
	}
	if endsOn > expiresOn {
		f.Add("ends_on", "Must not be after the expiry of the initiative.")
	}
	return f.Err()
}

const ownGrant = "You cannot change your own grant."

// Put creates or replaces the grant of a user (US-07).
func (s *Service) Put(ctx context.Context, by identity.Actor, iniID, userID string, in PutInput) (Grant, error) {
	var out Grant
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		ini, err := initiatives.Load(ctx, q, by.SchoolID, iniID)
		if err != nil {
			return err
		}
		u, err := users.Load(ctx, q, by.SchoolID, userID)
		if err != nil {
			return err
		}
		f := httpapi.Fields{}
		if u.ID == by.UserID {
			f.Add("user_id", ownGrant)
		}
		pub := decode(f, "public_key", in.PublicKey, envelope.ValidPublicKey)
		wrapped := decode(f, "wrapped_key", in.WrappedKey, envelope.ValidWrappedKey)
		startsOn, endsOn := date(f, "starts_on", in.StartsOn), date(f, "ends_on", in.EndsOn)
		if startsOn != "" && endsOn != "" && startsOn > endsOn {
			f.Add("starts_on", "Must not be after ends_on.")
			f.Add("ends_on", "Must not be before starts_on.")
		}
		if err := f.Err(); err != nil {
			return err
		}
		// An expired initiative admits no period at all: its status comes
		// before the rules on the dates.
		if ini.Status != initiatives.StatusActive && ini.Status != initiatives.StatusSuspended {
			return initiatives.ErrInitiativeNotActive
		}
		action, storedStart := "updated", ""
		cur, err := q.GetInitiativeGrant(ctx, sqlcdb.GetInitiativeGrantParams{InitiativeID: ini.ID, UserID: u.ID})
		switch {
		case err == nil:
			storedStart = cur.StartsOn
		case store.IsNotFound(err):
			action = "created"
		default:
			return fmt.Errorf("grants: get: %w", err)
		}
		if err := checkPeriod(startsOn, endsOn, storedStart, s.today(), ini.ExpiresOn); err != nil {
			return err
		}
		if err := checkRecipient(u, pub); err != nil {
			return err
		}
		if ok, err := hasAccessKeys(ctx, q, u.ID, ini.SchoolYearID); err != nil {
			return err
		} else if !ok {
			return users.ErrUserNotActive
		}
		sealed, err := years.SealEpoch(s.d.Keystore, ini.SchoolYearID, wrapped)
		if err != nil {
			return err
		}
		if err := q.PutInitiativeGrant(ctx, sqlcdb.PutInitiativeGrantParams{
			InitiativeID: ini.ID, UserID: u.ID, SchoolID: by.SchoolID, WrappedKey: sealed,
			StartsOn: startsOn, EndsOn: endsOn, AuthorizedBy: by.UserID,
		}); err != nil {
			return fmt.Errorf("grants: put: %w", err)
		}
		if err := s.audit(ctx, q, by, action, ini, map[string]string{
			"user_id": u.ID, "starts_on": startsOn, "ends_on": endsOn,
		}); err != nil {
			return err
		}
		all, err := s.list(ctx, q, ini.ID)
		if err != nil {
			return err
		}
		for _, g := range all {
			if g.UserID == u.ID {
				out = g
			}
		}
		return nil
	})
	return out, err
}

// RevokeInput is the body of POST /initiatives/{id}/grants/{user_id}/revoke.
type RevokeInput struct {
	Reason *string `json:"reason"`
}

// Revoke deletes a grant and its wrapped key, whatever the initiative's
// status (US-08), unless no other principal holds one on an initiative in use.
func (s *Service) Revoke(ctx context.Context, by identity.Actor, iniID, userID string, in RevokeInput) error {
	return s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		ini, err := initiatives.Load(ctx, q, by.SchoolID, iniID)
		if err != nil {
			return err
		}
		u, err := users.Load(ctx, q, by.SchoolID, userID)
		if err != nil {
			return err
		}
		f := httpapi.Fields{}
		if u.ID == by.UserID {
			f.Add("user_id", ownGrant)
		}
		reason := users.Reason(f, in.Reason)
		if err := f.Err(); err != nil {
			return err
		}
		sole, err := q.ListSoleGrants(ctx, u.ID)
		if err != nil {
			return fmt.Errorf("grants: sole grants: %w", err)
		}
		if slices.Contains(sole, ini.ID) {
			return users.ErrLastKeyHolder
		}
		if err := q.NoteGrantLoss(ctx, sqlcdb.NoteGrantLossParams{
			CreatedAt: s.d.Clock.Now().UnixMilli(), UserID: u.ID, InitiativeID: ini.ID,
		}); err != nil {
			return fmt.Errorf("grants: rotation notice: %w", err)
		}
		n, err := q.DeleteInitiativeGrant(ctx, sqlcdb.DeleteInitiativeGrantParams{InitiativeID: ini.ID, UserID: u.ID})
		if err != nil {
			return fmt.Errorf("grants: delete: %w", err)
		}
		if n == 0 {
			return httpapi.ErrNotFound
		}
		return s.audit(ctx, q, by, "revoked", ini, map[string]string{"user_id": u.ID, "reason": reason})
	})
}

// Review records today's review of the teachers' grants of an initiative.
func (s *Service) Review(ctx context.Context, by identity.Actor, iniID string) error {
	return s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		ini, err := initiatives.Load(ctx, q, by.SchoolID, iniID)
		if err != nil {
			return err
		}
		today := s.today()
		n, err := q.ReviewTeacherGrants(ctx, sqlcdb.ReviewTeacherGrantsParams{
			LastReviewedOn: sql.NullString{String: today, Valid: true}, InitiativeID: ini.ID,
		})
		if err != nil {
			return fmt.Errorf("grants: review: %w", err)
		}
		return s.audit(ctx, q, by, "reviewed", ini, map[string]any{"reviewed_on": today, "grants": n})
	})
}
