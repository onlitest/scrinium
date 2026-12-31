package compliance

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/docs"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/initiatives"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// Dossier renders the dossier of an initiative, whatever its status, after
// recording it.
func (s *Service) Dossier(ctx context.Context, by identity.Actor, initiativeID string) (name string, pdf []byte, err error) {
	var doc docs.Dossier
	err = s.record(ctx, by, func(q *sqlcdb.Queries, is issue) (audit.Event, error) {
		i, err := initiatives.Load(ctx, q, by.SchoolID, initiativeID)
		if err != nil {
			return audit.Event{}, err
		}
		year, err := q.GetSchoolYear(ctx, sqlcdb.GetSchoolYearParams{ID: i.SchoolYearID, SchoolID: by.SchoolID})
		if err != nil {
			return audit.Event{}, fmt.Errorf("compliance: school year: %w", err)
		}
		grants, err := q.ListInitiativeTeacherGrants(ctx, sqlcdb.ListInitiativeTeacherGrantsParams{SchoolID: by.SchoolID, InitiativeID: i.ID})
		if err != nil {
			return audit.Event{}, fmt.Errorf("compliance: teachers: %w", err)
		}
		doc = docs.Dossier{
			School: is.school, Initiative: i.Name, Purpose: i.Purpose, AISystem: i.AiSystem, AIPartner: i.AiPartner,
			StartsOn: i.ActivatedOn, EndsOn: i.ExpiresOn, CreatedAt: is.createdAt, CreatedBy: is.createdBy,
			Documents: dossierDocuments(is.facts, i.AiPartner),
			Principal: principalChecks(is.facts, initiativeFacts{
				aiPartner: i.AiPartner, expiresOn: day(i.ExpiresOn), yearEndsOn: day(year.EndsOn), teachers: len(grants),
				dpoOpinion: strings.TrimSpace(i.DpoOpinion) != "", trainingNotes: strings.TrimSpace(i.TrainingNotes) != "",
			}),
			Supplier: supplierChecks(), Audit: is.audit,
		}
		for _, g := range grants {
			doc.Teachers = append(doc.Teachers, docs.AuthorizedTeacher{
				Teacher: g.LastName + " " + g.FirstName, StartsOn: g.StartsOn, EndsOn: g.EndsOn,
				AuthorizedBy: g.AuthorizerFirstName + " " + g.AuthorizerLastName, ReviewedOn: g.LastReviewedOn.String,
			})
		}
		return audit.Event{Entity: "initiative", Action: "dossier_created", SchoolYearID: i.SchoolYearID, RecordID: i.ID}, nil
	})
	if err != nil {
		return "", nil, err
	}
	pdf, err = docs.RenderDossier(doc)
	return docs.FileName("fascicolo", doc.Initiative), pdf, err
}

// day turns YYYY-MM-DD, as stored, into DD/MM/YYYY.
func day(iso string) string {
	t, err := time.Parse(time.DateOnly, iso)
	if err != nil {
		return iso
	}
	return t.Format("02/01/2006")
}
