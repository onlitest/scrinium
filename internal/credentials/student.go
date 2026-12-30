package credentials

import (
	"context"
	"fmt"
	"strings"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/initiatives"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// StudentInitiative is an initiative in which a student has a credential. It
// carries no credential id, ciphertext or index: reading it is not a
// consultation.
type StudentInitiative struct {
	InitiativeID     string `json:"initiative_id"`
	Name             string `json:"name"`
	InitiativeStatus string `json:"initiative_status"`
	CredentialStatus string `json:"credential_status"`
}

// StudentInitiatives returns the initiatives of a year in which the student
// has a credential and that the actor may use, by name and id. Each one has
// the status of the credential a lookup would return (spec fetta-3 §4.9).
func (s *Service) StudentInitiatives(ctx context.Context, a identity.Actor, studentID, yearID string) ([]StudentInitiative, error) {
	out := []StudentInitiative{}
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		year, err := initiatives.QueryYear(ctx, q, a.SchoolID, yearID)
		if err != nil {
			return err
		}
		studentID = strings.ToLower(studentID)
		if _, err := q.GetStudent(ctx, sqlcdb.GetStudentParams{ID: studentID, SchoolID: a.SchoolID}); store.IsNotFound(err) {
			return httpapi.ErrNotFound
		} else if err != nil {
			return fmt.Errorf("credentials: student: %w", err)
		}
		rows, err := q.ListStudentCredentials(ctx, sqlcdb.ListStudentCredentialsParams{
			SchoolID: a.SchoolID, SchoolYearID: year, StudentID: studentID,
		})
		if err != nil {
			return fmt.Errorf("credentials: student initiatives: %w", err)
		}
		last := ""
		for _, r := range rows {
			if r.InitiativeID == last {
				continue // the first row of an initiative is the one that counts
			}
			last = r.InitiativeID
			ok, err := s.d.Grants.MayOperate(ctx, q, a, r.InitiativeID)
			if err != nil {
				return err
			}
			if ok {
				out = append(out, StudentInitiative{InitiativeID: r.InitiativeID, Name: r.Name,
					InitiativeStatus: r.InitiativeStatus, CredentialStatus: r.CredentialStatus})
			}
		}
		return nil
	})
	return out, err
}
