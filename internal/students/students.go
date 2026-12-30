package students

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/envelope"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// MaxClassesPerStudent bounds class_ids.
const MaxClassesPerStudent = 5

// lookupHMACSize is the size of a lookup HMAC.
const lookupHMACSize = 32

// Student is a student with its classes in one school year.
type Student struct {
	ID               string
	EncryptedProfile []byte
	LookupHMAC       []byte
	Status           string
	Classes          []Class
}

// StudentInput is the StudentInput schema; nil pointers are missing fields.
type StudentInput struct {
	SchoolYearID     *string   `json:"school_year_id"`
	EncryptedProfile *string   `json:"encrypted_profile"`
	LookupHMAC       *string   `json:"lookup_hmac"`
	ClassIDs         *[]string `json:"class_ids"`
}

type studentData struct {
	yearID   string
	profile  []byte
	lookup   []byte
	classIDs []string
}

// decodeProfile and decodeLookup validate the two binary fields of a row.
func decodeProfile(f httpapi.Fields, name string, v *string) []byte {
	if v == nil {
		f.Add(name, "Required.")
		return nil
	}
	b, ok := httpapi.FromB64(*v)
	if !ok || !envelope.ValidEnvelope(b) {
		f.Add(name, "Must be an envelope in base64url (45 to 65536 bytes).")
		return nil
	}
	return b
}

func decodeLookup(f httpapi.Fields, name string, v *string) []byte {
	if v == nil {
		return nil
	}
	b, ok := httpapi.FromB64(*v)
	if !ok || len(b) != lookupHMACSize {
		f.Add(name, "Must be 32 bytes in base64url, or null.")
		return nil
	}
	return b
}

func validUUID(s string) bool {
	_, err := uuid.Parse(s)
	return err == nil && len(s) == 36
}

func (in StudentInput) validate() (studentData, error) {
	f := httpapi.Fields{}
	var d studentData
	if in.SchoolYearID == nil {
		f.Add("school_year_id", "Required.")
	} else if d.yearID = strings.ToLower(*in.SchoolYearID); !validUUID(d.yearID) {
		f.Add("school_year_id", "Must be a UUID.")
	}
	d.profile = decodeProfile(f, "encrypted_profile", in.EncryptedProfile)
	d.lookup = decodeLookup(f, "lookup_hmac", in.LookupHMAC)
	if in.ClassIDs != nil {
		if len(*in.ClassIDs) > MaxClassesPerStudent {
			f.Add("class_ids", "At most 5 classes.")
		}
		seen := map[string]bool{}
		for _, id := range *in.ClassIDs {
			id = strings.ToLower(id)
			if !validUUID(id) {
				f.Add("class_ids", "Every class id must be a UUID.")
				continue
			}
			if !seen[id] {
				seen[id] = true
				d.classIDs = append(d.classIDs, id)
			}
		}
	}
	return d, f.Err()
}

// checkClasses verifies that every class belongs to the year.
func checkClasses(ctx context.Context, q *sqlcdb.Queries, schoolID, yearID string, ids []string) error {
	for _, id := range ids {
		c, err := q.GetClass(ctx, sqlcdb.GetClassParams{ID: id, SchoolID: schoolID})
		if store.IsNotFound(err) || (err == nil && c.SchoolYearID != yearID) {
			return httpapi.InvalidField("class_ids", "Every class must belong to school_year_id.")
		}
		if err != nil {
			return fmt.Errorf("students: class: %w", err)
		}
	}
	return nil
}

// checkLookup returns 409 when another student uses the lookup HMAC.
func checkLookup(ctx context.Context, q *sqlcdb.Queries, schoolID string, lookup []byte, self string) error {
	if lookup == nil {
		return nil
	}
	other, err := q.GetStudentByLookup(ctx, sqlcdb.GetStudentByLookupParams{SchoolID: schoolID, LookupHmac: lookup})
	if store.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("students: lookup: %w", err)
	}
	if other.ID != self {
		return ErrStudentExists
	}
	return nil
}

// setEnrollments replaces the student's enrollments in the year.
func setEnrollments(ctx context.Context, q *sqlcdb.Queries, schoolID, studentID, yearID string, classIDs []string) error {
	if err := q.DeleteYearEnrollments(ctx, sqlcdb.DeleteYearEnrollmentsParams{StudentID: studentID, SchoolYearID: yearID}); err != nil {
		return fmt.Errorf("students: clear enrollments: %w", err)
	}
	for _, id := range classIDs {
		if err := q.CreateEnrollment(ctx, sqlcdb.CreateEnrollmentParams{
			StudentID: studentID, ClassID: id, SchoolID: schoolID, SchoolYearID: yearID,
		}); err != nil {
			return fmt.Errorf("students: enroll: %w", err)
		}
	}
	return nil
}

// Load returns a student with its classes in the year.
func Load(ctx context.Context, q *sqlcdb.Queries, schoolID, id, yearID string) (Student, error) {
	row, err := q.GetStudent(ctx, sqlcdb.GetStudentParams{ID: id, SchoolID: schoolID})
	if err != nil {
		return Student{}, fmt.Errorf("students: get: %w", err)
	}
	cls, err := q.ListStudentEnrollments(ctx, sqlcdb.ListStudentEnrollmentsParams{StudentID: id, SchoolYearID: yearID})
	if err != nil {
		return Student{}, fmt.Errorf("students: enrollments: %w", err)
	}
	out := Student{ID: row.ID, EncryptedProfile: row.EncryptedProfile, LookupHMAC: row.LookupHmac, Status: row.Status, Classes: []Class{}}
	for _, c := range cls {
		out.Classes = append(out.Classes, toClass(c))
	}
	return out, nil
}

func (s *Service) auditStudent(ctx context.Context, q *sqlcdb.Queries, a identity.Actor, action, id, yearID string, classes int) error {
	return s.d.Audit.Append(ctx, q, audit.Event{
		SchoolID: a.SchoolID, ActorID: a.UserID, ActorRole: a.Role, Entity: "student", Action: action,
		SchoolYearID: yearID, RecordID: id, After: map[string]int{"classes": classes},
	})
}

// insertStudent creates a student and its enrollments in q.
func (s *Service) insertStudent(ctx context.Context, q *sqlcdb.Queries, a identity.Actor, d studentData) (string, error) {
	id := uuid.NewString()
	now := s.d.Clock.Now().UnixMilli()
	if err := q.CreateStudent(ctx, sqlcdb.CreateStudentParams{
		ID: id, SchoolID: a.SchoolID, EncryptedProfile: d.profile, LookupHmac: d.lookup, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		return "", fmt.Errorf("students: create: %w", err)
	}
	if err := setEnrollments(ctx, q, a.SchoolID, id, d.yearID, d.classIDs); err != nil {
		return "", err
	}
	return id, s.auditStudent(ctx, q, a, "created", id, d.yearID, len(d.classIDs))
}

// updateStudent replaces profile, lookup HMAC and the year's enrollments.
func (s *Service) updateStudent(ctx context.Context, q *sqlcdb.Queries, a identity.Actor, id string, d studentData) error {
	if err := q.UpdateStudent(ctx, sqlcdb.UpdateStudentParams{
		EncryptedProfile: d.profile, LookupHmac: d.lookup, UpdatedAt: s.d.Clock.Now().UnixMilli(), ID: id,
	}); err != nil {
		return fmt.Errorf("students: update: %w", err)
	}
	if err := setEnrollments(ctx, q, a.SchoolID, id, d.yearID, d.classIDs); err != nil {
		return err
	}
	return s.auditStudent(ctx, q, a, "updated", id, d.yearID, len(d.classIDs))
}

// Create adds one student (US-13).
func (s *Service) Create(ctx context.Context, a identity.Actor, in StudentInput) (Student, error) {
	d, err := in.validate()
	if err != nil {
		return Student{}, err
	}
	var out Student
	err = s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		if err := checkYear(ctx, q, a.SchoolID, d.yearID); err != nil {
			return err
		}
		if err := checkClasses(ctx, q, a.SchoolID, d.yearID, d.classIDs); err != nil {
			return err
		}
		if err := checkLookup(ctx, q, a.SchoolID, d.lookup, ""); err != nil {
			return err
		}
		id, err := s.insertStudent(ctx, q, a, d)
		if err != nil {
			return err
		}
		out, err = Load(ctx, q, a.SchoolID, id, d.yearID)
		return err
	})
	return out, err
}

// Update replaces a student's profile, lookup HMAC and enrollments in the
// given year; enrollments in other years are untouched.
func (s *Service) Update(ctx context.Context, a identity.Actor, id string, in StudentInput) (Student, error) {
	d, err := in.validate()
	if err != nil {
		return Student{}, err
	}
	var out Student
	err = s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		if _, err := q.GetStudent(ctx, sqlcdb.GetStudentParams{ID: id, SchoolID: a.SchoolID}); store.IsNotFound(err) {
			return httpapi.ErrNotFound
		} else if err != nil {
			return fmt.Errorf("students: get: %w", err)
		}
		if err := checkYear(ctx, q, a.SchoolID, d.yearID); err != nil {
			return err
		}
		if err := checkClasses(ctx, q, a.SchoolID, d.yearID, d.classIDs); err != nil {
			return err
		}
		if err := checkLookup(ctx, q, a.SchoolID, d.lookup, id); err != nil {
			return err
		}
		if err := s.updateStudent(ctx, q, a, id, d); err != nil {
			return err
		}
		out, err = Load(ctx, q, a.SchoolID, id, d.yearID)
		return err
	})
	return out, err
}

// Filter selects students of a year (US-14). Zero values mean "any".
type Filter struct {
	SchoolYearID      string
	Grade             int
	Section           string
	Track             *string
	ClassID           string
	IncludeUnassigned bool
}

// List returns the students matching the filter, in creation order, each
// with its classes of the year only.
func (s *Service) List(ctx context.Context, a identity.Actor, f Filter) ([]Student, error) {
	q := s.d.Store.Queries
	if err := checkYear(ctx, q, a.SchoolID, f.SchoolYearID); err != nil {
		return nil, err
	}
	p := sqlcdb.ListStudentsParams{SchoolID: a.SchoolID, SchoolYearID: f.SchoolYearID, IncludeUnassigned: 0}
	if f.Grade != 0 {
		p.Grade = int64(f.Grade)
	}
	if f.Section != "" {
		p.Section = f.Section
	}
	if f.Track != nil {
		p.Track = *f.Track
	}
	if f.ClassID != "" {
		p.ClassID = f.ClassID
	}
	if f.IncludeUnassigned {
		p.IncludeUnassigned = 1
	}
	rows, err := q.ListStudents(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("students: list: %w", err)
	}
	enr, err := q.ListYearEnrollments(ctx, f.SchoolYearID)
	if err != nil {
		return nil, fmt.Errorf("students: enrollments: %w", err)
	}
	byStudent := map[string][]Class{}
	for _, e := range enr {
		byStudent[e.StudentID] = append(byStudent[e.StudentID], toClass(sqlcdb.Class{
			ID: e.ID, SchoolYearID: e.SchoolYearID, Grade: e.Grade, Section: e.Section, Track: e.Track,
		}))
	}
	out := make([]Student, 0, len(rows))
	for _, r := range rows {
		cls := byStudent[r.ID]
		if cls == nil {
			cls = []Class{}
		}
		out = append(out, Student{ID: r.ID, EncryptedProfile: r.EncryptedProfile, LookupHMAC: r.LookupHmac, Status: r.Status, Classes: cls})
	}
	return out, nil
}
