// Package school implements the first-run setup (US-02, US-03): creation of
// the school and of the first principal, and the setup status used by the
// SPA to pick the first-run step.
package school

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
	"github.com/onlitest/scrinium/internal/users"
)

var schoolCodeRe = regexp.MustCompile(`^[A-Z]{4}[A-Z0-9]{6}$`)

// ErrAlreadyConfigured is returned by Setup when a school exists.
var ErrAlreadyConfigured = httpapi.NewError(http.StatusConflict, "already_configured", "The school is already configured.")

// ErrNotFound is returned when the school does not exist.
var ErrNotFound = httpapi.ErrNotFound

// School is a configured school.
type School struct {
	ID   string
	Code string
	Name string
}

// Status tells which first-run steps are done.
type Status struct {
	Configured      bool `json:"configured"`
	PrincipalActive bool `json:"principal_active"`
	SchoolYearOpen  bool `json:"school_year_open"`
	// SchoolYearExists stays true after a closing: the first run is over.
	SchoolYearExists bool `json:"school_year_exists"`
}

// Service implements setup and school lookups.
type Service struct {
	store *store.Store
	audit *audit.Logger
	clock clock.Clock
	users *users.Service
}

// New builds the service.
func New(st *store.Store, a *audit.Logger, c clock.Clock, u *users.Service) *Service {
	return &Service{store: st, audit: a, clock: c, users: u}
}

// Status returns the setup status.
func (s *Service) Status(ctx context.Context) (Status, error) {
	q := s.store.Queries
	schools, err := q.CountSchools(ctx)
	if err != nil {
		return Status{}, fmt.Errorf("school: count: %w", err)
	}
	principals, err := q.CountActivePrincipals(ctx)
	if err != nil {
		return Status{}, fmt.Errorf("school: principals: %w", err)
	}
	years, err := q.CountOpenSchoolYears(ctx)
	if err != nil {
		return Status{}, fmt.Errorf("school: years: %w", err)
	}
	all, err := q.CountSchoolYears(ctx)
	if err != nil {
		return Status{}, fmt.Errorf("school: all years: %w", err)
	}
	return Status{Configured: schools > 0, PrincipalActive: principals > 0, SchoolYearOpen: years > 0, SchoolYearExists: all > 0}, nil
}

// SetupInput is the body of POST /setup; nil pointers are missing fields.
type SetupInput struct {
	NoticeAcknowledged *bool `json:"notice_acknowledged"`
	School             *struct {
		Code *string `json:"code"`
		Name *string `json:"name"`
	} `json:"school"`
	Principal *struct {
		FirstName *string `json:"first_name"`
		LastName  *string `json:"last_name"`
	} `json:"principal"`
}

// Setup validates the input, creates the school and the invited principal and
// returns the principal's activation code.
func (s *Service) Setup(ctx context.Context, in SetupInput) (string, error) {
	f := httpapi.Fields{}
	if in.NoticeAcknowledged == nil || !*in.NoticeAcknowledged {
		f.Add("notice_acknowledged", "The initial notice must be acknowledged.")
	}
	var code, name, first, last *string
	if in.School != nil {
		code, name = in.School.Code, in.School.Name
	}
	if in.Principal != nil {
		first, last = in.Principal.FirstName, in.Principal.LastName
	}
	schoolCode := ""
	if code == nil {
		f.Add("school.code", "Required.")
	} else if schoolCode = strings.ToUpper(strings.TrimSpace(*code)); !schoolCodeRe.MatchString(schoolCode) {
		f.Add("school.code", "Must be a ministry school code: 4 letters and 6 letters or digits.")
	}
	schoolName := text(f, "school.name", name, 1, 200)
	firstName := text(f, "principal.first_name", first, 1, 100)
	lastName := text(f, "principal.last_name", last, 1, 100)
	if err := f.Err(); err != nil {
		return "", err
	}

	var activationCode string
	err := s.store.Tx(ctx, func(q *sqlcdb.Queries) error {
		n, err := q.CountSchools(ctx)
		if err != nil {
			return fmt.Errorf("school: count: %w", err)
		}
		if n > 0 {
			return ErrAlreadyConfigured
		}
		schoolID := uuid.NewString()
		if err := s.audit.Append(ctx, q, audit.Event{
			SchoolID: schoolID, Entity: "setup", Action: "notice_acknowledged",
			After: map[string]bool{"notice_acknowledged": true},
		}); err != nil {
			return err
		}
		if err := q.CreateSchool(ctx, sqlcdb.CreateSchoolParams{
			ID: schoolID, Code: schoolCode, Name: schoolName, CreatedAt: s.clock.Now().UnixMilli(),
		}); err != nil {
			return fmt.Errorf("school: create: %w", err)
		}
		if err := s.audit.Append(ctx, q, audit.Event{
			SchoolID: schoolID, Entity: "school", Action: "created", RecordID: schoolID,
			After: map[string]string{"school_id": schoolID, "code": schoolCode},
		}); err != nil {
			return err
		}
		_, activationCode, err = s.users.Invite(ctx, q, identity.Actor{SchoolID: schoolID}, identity.RolePrincipal, firstName, lastName)
		return err
	})
	return activationCode, err
}

// text validates a required text field of min..max characters after trimming.
func text(f httpapi.Fields, name string, v *string, min, max int) string {
	if v == nil {
		f.Add(name, "Required.")
		return ""
	}
	s := strings.TrimSpace(*v)
	if n := utf8.RuneCountInString(s); n < min || n > max {
		f.Add(name, fmt.Sprintf("Must be %d to %d characters.", min, max))
	}
	return s
}

// Get returns a school by id.
func (s *Service) Get(ctx context.Context, id string) (School, error) {
	row, err := s.store.Queries.GetSchool(ctx, id)
	if store.IsNotFound(err) {
		return School{}, ErrNotFound
	}
	if err != nil {
		return School{}, fmt.Errorf("school: get: %w", err)
	}
	return School{ID: row.ID, Code: row.Code, Name: row.Name}, nil
}
