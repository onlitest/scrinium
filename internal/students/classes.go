// Package students manages classes, students and their enrollments (US-12,
// US-13, US-14), including the all-or-nothing import prepared by the client
// from the Excel file. Student profiles are envelopes encrypted with the
// registry key: the server stores them without opening them.
package students

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// Limits of the class attributes.
const (
	MinGrade       = 1
	MaxGrade       = 5
	MaxTrackLength = 60
)

var sectionRe = regexp.MustCompile(`^[A-Z]{1,3}$`)

// API errors of this module.
var (
	ErrClassExists   = httpapi.NewError(http.StatusConflict, "class_exists", "This class already exists in the school year.")
	ErrStudentExists = httpapi.NewError(http.StatusConflict, "student_exists", "Another student has the same lookup HMAC.")
)

// Class is a class of a school year.
type Class struct {
	ID           string `json:"id"`
	SchoolYearID string `json:"school_year_id"`
	Grade        int    `json:"grade"`
	Section      string `json:"section"`
	Track        string `json:"track"`
	Name         string `json:"name"`
}

func toClass(c sqlcdb.Class) Class {
	return Class{ID: c.ID, SchoolYearID: c.SchoolYearID, Grade: int(c.Grade), Section: c.Section, Track: c.Track,
		Name: strconv.FormatInt(c.Grade, 10) + c.Section}
}

// ClassInput is the ClassInput schema; nil pointers are missing fields.
type ClassInput struct {
	Grade   *int    `json:"grade"`
	Section *string `json:"section"`
	Track   *string `json:"track"`
}

// classKey is a normalized class identity within a year.
type classKey struct {
	grade   int
	section string
	track   string
}

// normalize validates the input; field names are prefixed with prefix.
func (in ClassInput) normalize(f httpapi.Fields, prefix string) classKey {
	var k classKey
	if in.Grade == nil {
		f.Add(prefix+"grade", "Required.")
	} else if *in.Grade < MinGrade || *in.Grade > MaxGrade {
		f.Add(prefix+"grade", "Must be between 1 and 5.")
	} else {
		k.grade = *in.Grade
	}
	if in.Section == nil {
		f.Add(prefix+"section", "Required.")
	} else if k.section = strings.ToUpper(strings.TrimSpace(*in.Section)); !sectionRe.MatchString(k.section) {
		f.Add(prefix+"section", "Must be 1 to 3 letters.")
	}
	if in.Track != nil {
		k.track = strings.TrimSpace(*in.Track)
		if utf8.RuneCountInString(k.track) > MaxTrackLength {
			f.Add(prefix+"track", "At most 60 characters.")
		}
	}
	return k
}

// Deps are the dependencies of the service.
type Deps struct {
	Store *store.Store
	Audit *audit.Logger
	Clock clock.Clock
}

// Service implements the class and student use cases.
type Service struct{ d Deps }

// New builds the service.
func New(d Deps) *Service { return &Service{d: d} }

// checkYear returns 404 when the year does not belong to the school.
func checkYear(ctx context.Context, q *sqlcdb.Queries, schoolID, yearID string) error {
	if _, err := uuid.Parse(yearID); err != nil {
		return httpapi.ErrNotFound
	}
	_, err := q.GetSchoolYear(ctx, sqlcdb.GetSchoolYearParams{ID: yearID, SchoolID: schoolID})
	if store.IsNotFound(err) {
		return httpapi.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("students: year: %w", err)
	}
	return nil
}

// ListClasses returns the classes of a year ordered by grade, section, track.
func (s *Service) ListClasses(ctx context.Context, a identity.Actor, yearID string) ([]Class, error) {
	q := s.d.Store.Queries
	if err := checkYear(ctx, q, a.SchoolID, yearID); err != nil {
		return nil, err
	}
	rows, err := q.ListClasses(ctx, yearID)
	if err != nil {
		return nil, fmt.Errorf("students: list classes: %w", err)
	}
	out := make([]Class, 0, len(rows))
	for _, r := range rows {
		out = append(out, toClass(r))
	}
	return out, nil
}

// CreateClass creates a class in a year.
func (s *Service) CreateClass(ctx context.Context, a identity.Actor, yearID string, in ClassInput) (Class, error) {
	f := httpapi.Fields{}
	k := in.normalize(f, "")
	if err := f.Err(); err != nil {
		return Class{}, err
	}
	var out Class
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		if err := checkYear(ctx, q, a.SchoolID, yearID); err != nil {
			return err
		}
		c, created, err := s.ensureClass(ctx, q, a, yearID, k)
		if err != nil {
			return err
		}
		if !created {
			return ErrClassExists
		}
		out = c
		return nil
	})
	return out, err
}

// ensureClass returns the class with key k in the year, creating it (with its
// audit row) when missing.
func (s *Service) ensureClass(ctx context.Context, q *sqlcdb.Queries, a identity.Actor, yearID string, k classKey) (Class, bool, error) {
	row, err := q.FindClass(ctx, sqlcdb.FindClassParams{SchoolYearID: yearID, Grade: int64(k.grade), Section: k.section, Track: k.track})
	if err == nil {
		return toClass(row), false, nil
	}
	if !store.IsNotFound(err) {
		return Class{}, false, fmt.Errorf("students: find class: %w", err)
	}
	row = sqlcdb.Class{
		ID: uuid.NewString(), SchoolID: a.SchoolID, SchoolYearID: yearID, Grade: int64(k.grade),
		Section: k.section, Track: k.track, CreatedAt: s.d.Clock.Now().UnixMilli(),
	}
	if err := q.CreateClass(ctx, sqlcdb.CreateClassParams{
		ID: row.ID, SchoolID: row.SchoolID, SchoolYearID: row.SchoolYearID, Grade: row.Grade,
		Section: row.Section, Track: row.Track, CreatedAt: row.CreatedAt,
	}); err != nil {
		return Class{}, false, fmt.Errorf("students: create class: %w", err)
	}
	c := toClass(row)
	err = s.d.Audit.Append(ctx, q, audit.Event{
		SchoolID: a.SchoolID, ActorID: a.UserID, ActorRole: a.Role, Entity: "class", Action: "created",
		SchoolYearID: yearID, RecordID: c.ID,
		After: map[string]any{"grade": c.Grade, "section": c.Section, "track": c.Track},
	})
	return c, true, err
}
