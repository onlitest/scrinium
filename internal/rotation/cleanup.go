package rotation

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/backup"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/lifecycle"
	"github.com/onlitest/scrinium/internal/snapshot"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// ErrNothingToClean is returned when every student takes part in an
// initiative in progress.
var ErrNothingToClean = httpapi.NewError(http.StatusConflict, "nothing_to_clean", "There are no students to delete.")

// Cleanup lists the students to delete (docs/specs/fetta-5.md §5; US-15):
// those without any credential in an initiative in progress.
type Cleanup struct {
	StudentIDs []string `json:"student_ids"`
	Enrolled   int      `json:"enrolled"`
	Kept       int      `json:"kept"`
	// ToWithdraw are the accounts to suspend on a platform that go with the
	// students: after the cleanup nobody can write that file (US-42).
	ToWithdraw []Withdrawal `json:"to_withdraw"`
}

// Withdrawal counts the accounts of an initiative still to suspend.
type Withdrawal struct {
	InitiativeID string `json:"initiative_id"`
	Name         string `json:"name"`
	TemplateID   string `json:"template_id"`
	Credentials  int64  `json:"credentials"`
}

func loadCleanup(ctx context.Context, q *sqlcdb.Queries, schoolID string) (Cleanup, error) {
	out := Cleanup{StudentIDs: []string{}, ToWithdraw: []Withdrawal{}}
	rows, err := q.ListCleanupStudents(ctx, schoolID)
	if err != nil {
		return out, fmt.Errorf("rotation: students to delete: %w", err)
	}
	for _, r := range rows {
		out.StudentIDs = append(out.StudentIDs, r.ID)
		if r.Enrolled {
			out.Enrolled++
		}
	}
	all, err := q.CountStudents(ctx, schoolID)
	if err != nil {
		return out, fmt.Errorf("rotation: count students: %w", err)
	}
	out.Kept = int(all) - len(rows)
	return out, nil
}

// Cleanup returns the students a cleanup would delete.
func (s *Service) Cleanup(ctx context.Context, by identity.Actor) (Cleanup, error) {
	var out Cleanup
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		var err error
		if out, err = loadCleanup(ctx, q, by.SchoolID); err != nil {
			return err
		}
		rows, err := q.ListCleanupWithdrawals(ctx, by.SchoolID)
		if err != nil {
			return fmt.Errorf("rotation: accounts to suspend: %w", err)
		}
		for _, r := range rows {
			out.ToWithdraw = append(out.ToWithdraw, Withdrawal{
				InitiativeID: r.ID, Name: r.Name, TemplateID: r.TemplateID, Credentials: r.Credentials,
			})
		}
		return nil
	})
	return out, err
}

// CleanupInput is the body of POST /students/cleanup: a rotation of the
// registry key with only the students that remain, and those to delete.
type CleanupInput struct {
	RegistryInput
	DeleteStudentIDs []string `json:"delete_student_ids"`
}

// CleanupResult is the answer of a cleanup. Backup is nil when the second
// backup failed: the cleanup is valid anyway.
type CleanupResult struct {
	Deleted  int          `json:"deleted"`
	ReportID string       `json:"report_id"`
	Backup   *backup.File `json:"backup"`
}

// CleanUp deletes the students and rotates the registry key in the same
// transaction, so that nothing left opens the deleted profiles.
func (s *Service) CleanUp(ctx context.Context, by identity.Actor, in CleanupInput) (CleanupResult, error) {
	c, err := parseRegistry(in.RegistryInput, by.SchoolID)
	if err != nil {
		return CleanupResult{}, err
	}
	if in.DeleteStudentIDs == nil {
		return CleanupResult{}, httpapi.InvalidField("delete_student_ids", "Required.")
	}
	check := func(q *sqlcdb.Queries) error {
		st, err := loadRegistry(ctx, q, by)
		if err != nil {
			return err
		}
		if c.revision != st.revision() {
			return snapshot.ErrStale
		}
		current, err := loadCleanup(ctx, q, by.SchoolID)
		if err != nil {
			return err
		}
		f := httpapi.Fields{}
		snapshot.SameIDs(f, "delete_student_ids", current.StudentIDs, in.DeleteStudentIDs)
		if f.Err() != nil {
			return snapshot.ErrStale
		}
		if len(current.StudentIDs) == 0 {
			return ErrNothingToClean
		}
		return c.check(st, current.StudentIDs)
	}
	out := CleanupResult{Deleted: len(in.DeleteStudentIDs)}
	out.Backup, err = s.around(ctx, by, check, func(q *sqlcdb.Queries) error {
		if err := check(q); err != nil {
			return err
		}
		credentials, err := s.deleteStudents(ctx, q, by, in.DeleteStudentIDs)
		if err != nil {
			return err
		}
		if err := s.applyRegistry(ctx, q, by, c); err != nil {
			return err
		}
		out.ReportID, err = lifecycle.WriteCleanupReport(ctx, q, by, s.d.Clock.Now(), int64(out.Deleted), credentials)
		return err
	})
	if err != nil {
		return CleanupResult{}, err
	}
	// The rows are gone already: this removes their traces from the files.
	if err := s.d.Store.Scrub(context.WithoutCancel(ctx)); err != nil {
		slog.ErrorContext(ctx, "database not rebuilt after deleting students", "err", err)
	}
	return out, nil
}

// deleteStudents deletes students with their enrollments and the credentials
// of ended initiatives, which it counts.
func (s *Service) deleteStudents(ctx context.Context, q *sqlcdb.Queries, by identity.Actor, ids []string) (credentials int64, err error) {
	for _, id := range ids {
		n, err := q.DeleteStudentCredentials(ctx, id)
		if err != nil {
			return 0, fmt.Errorf("rotation: delete credentials: %w", err)
		}
		credentials += n
		if err := q.DeleteStudentEnrollments(ctx, id); err != nil {
			return 0, fmt.Errorf("rotation: delete enrollments: %w", err)
		}
		if err := q.DeleteStudent(ctx, sqlcdb.DeleteStudentParams{ID: id, SchoolID: by.SchoolID}); err != nil {
			return 0, fmt.Errorf("rotation: delete student: %w", err)
		}
	}
	return credentials, s.d.Audit.Append(ctx, q, audit.Event{
		SchoolID: by.SchoolID, ActorID: by.UserID, ActorRole: by.Role, Entity: "students", Action: "cleaned",
		After: map[string]int64{"students": int64(len(ids)), "credentials": credentials},
	})
}
