package initiatives

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/onlitest/scrinium/internal/docs"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// maxAuthorizationText is the length of the texts, in characters.
const maxAuthorizationText = 2000

// Authorization is the optional data of the authorization report of an
// initiative (docs/specs/fetta-5.md §6; US-17). In a request nil is missing.
type Authorization struct {
	TrainingNotes *string `json:"training_notes"`
	DPOOpinion    *string `json:"dpo_opinion"`
	ReviewOn      *string `json:"review_on"`
}

func toAuthorization(r sqlcdb.Initiative) Authorization {
	out := Authorization{TrainingNotes: &r.TrainingNotes, DPOOpinion: &r.DpoOpinion}
	if r.ReviewOn.Valid {
		out.ReviewOn = &r.ReviewOn.String
	}
	return out
}

// Authorization returns the data, whatever the status of the initiative.
func (s *Service) Authorization(ctx context.Context, a identity.Actor, id string) (Authorization, error) {
	r, err := Load(ctx, s.d.Store.Queries, a.SchoolID, id)
	if err != nil {
		return Authorization{}, err
	}
	return toAuthorization(r), nil
}

// UpdateAuthorization replaces the data. The audit row does not carry the
// texts.
func (s *Service) UpdateAuthorization(ctx context.Context, a identity.Actor, id string, in Authorization) (Authorization, error) {
	f := httpapi.Fields{}
	for name, v := range map[string]*string{"training_notes": in.TrainingNotes, "dpo_opinion": in.DPOOpinion} {
		if v == nil {
			f.Add(name, "Required.")
		}
	}
	p := sqlcdb.SetAuthorizationDataParams{
		TrainingNotes: textField(f, "training_notes", in.TrainingNotes, 0, maxAuthorizationText),
		DpoOpinion:    textField(f, "dpo_opinion", in.DPOOpinion, 0, maxAuthorizationText),
		UpdatedAt:     s.d.Clock.Now().UnixMilli(),
	}
	if in.ReviewOn != nil {
		if _, ok := parseDate(*in.ReviewOn); !ok {
			f.Add("review_on", "Must be a date YYYY-MM-DD.")
		}
		p.ReviewOn = sql.NullString{String: *in.ReviewOn, Valid: true}
	}
	if err := f.Err(); err != nil {
		return Authorization{}, err
	}
	var out Authorization
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		r, err := Load(ctx, q, a.SchoolID, id)
		if err != nil {
			return err
		}
		p.ID = r.ID
		if err := q.SetAuthorizationData(ctx, p); err != nil {
			return fmt.Errorf("initiatives: authorization: %w", err)
		}
		if err := s.audit(ctx, q, a, "authorization_updated", r.SchoolYearID, r.ID, map[string]any{"review_on": in.ReviewOn}); err != nil {
			return err
		}
		if r, err = Load(ctx, q, a.SchoolID, r.ID); err != nil {
			return err
		}
		out = toAuthorization(r)
		return nil
	})
	return out, err
}

// AuthorizationReport renders the report and names its file. The internal
// description of the initiative is not part of it.
func (s *Service) AuthorizationReport(ctx context.Context, a identity.Actor, id string) (name string, pdf []byte, err error) {
	var d docs.Authorization
	err = s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		r, err := Load(ctx, q, a.SchoolID, id)
		if err != nil {
			return err
		}
		school, err := q.GetSchool(ctx, a.SchoolID)
		if err != nil {
			return fmt.Errorf("initiatives: school: %w", err)
		}
		grants, err := q.ListInitiativeGrants(ctx, r.ID)
		if err != nil {
			return fmt.Errorf("initiatives: grants: %w", err)
		}
		d = docs.Authorization{
			School: docs.School{Code: school.Code, Name: school.Name}, Name: r.Name, Purpose: r.Purpose,
			AISystem: r.AiSystem, AIPartner: r.AiPartner, Cohorts: r.Cohorts, StartsOn: r.ActivatedOn, EndsOn: r.ExpiresOn,
			TrainingInfo: school.TrainingInfo, TrainingNotes: r.TrainingNotes, DPO: school.Dpo, DPOOpinion: r.DpoOpinion,
			ReviewOn: r.ReviewOn.String, CreatedAt: s.d.Clock.Now(),
		}
		for _, g := range grants {
			if g.Role == identity.RoleTeacher {
				d.Teachers = append(d.Teachers, docs.Teacher{FirstName: g.FirstName, LastName: g.LastName, StartsOn: g.StartsOn, EndsOn: g.EndsOn})
			}
		}
		return nil
	})
	if err != nil {
		return "", nil, err
	}
	pdf, err = docs.RenderAuthorization(d)
	return docs.FileName("verbale-autorizzazione", d.Name), pdf, err
}
