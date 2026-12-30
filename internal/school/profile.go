package school

import (
	"context"
	"fmt"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// maxProfileText is the length of the texts of the profile, in characters.
const maxProfileText = 1000

// Profile is the school data used in the documents (docs/specs/fetta-5.md
// §6).
type Profile struct {
	Code         string `json:"code"`
	Name         string `json:"name"`
	DPO          string `json:"dpo"`
	TrainingInfo string `json:"training_info"`
}

// ProfileInput is the body of PUT /school; nil pointers are missing fields.
type ProfileInput struct {
	DPO          *string `json:"dpo"`
	TrainingInfo *string `json:"training_info"`
}

func loadProfile(ctx context.Context, q *sqlcdb.Queries, id string) (Profile, error) {
	r, err := q.GetSchool(ctx, id)
	if err != nil {
		return Profile{}, fmt.Errorf("school: profile: %w", err)
	}
	return Profile{Code: r.Code, Name: r.Name, DPO: r.Dpo, TrainingInfo: r.TrainingInfo}, nil
}

// Profile returns the profile of the actor's school.
func (s *Service) Profile(ctx context.Context, by identity.Actor) (Profile, error) {
	return loadProfile(ctx, s.store.Queries, by.SchoolID)
}

// UpdateProfile changes the optional texts. The audit row does not carry
// them.
func (s *Service) UpdateProfile(ctx context.Context, by identity.Actor, in ProfileInput) (Profile, error) {
	f := httpapi.Fields{}
	p := sqlcdb.UpdateSchoolProfileParams{
		Dpo: text(f, "dpo", in.DPO, 0, maxProfileText), TrainingInfo: text(f, "training_info", in.TrainingInfo, 0, maxProfileText),
		ID: by.SchoolID,
	}
	if err := f.Err(); err != nil {
		return Profile{}, err
	}
	var out Profile
	err := s.store.Tx(ctx, func(q *sqlcdb.Queries) error {
		if err := q.UpdateSchoolProfile(ctx, p); err != nil {
			return fmt.Errorf("school: update: %w", err)
		}
		if err := s.audit.Append(ctx, q, audit.Event{
			SchoolID: by.SchoolID, ActorID: by.UserID, ActorRole: by.Role, Entity: "school", Action: "updated", RecordID: by.SchoolID,
		}); err != nil {
			return err
		}
		var err error
		out, err = loadProfile(ctx, q, by.SchoolID)
		return err
	})
	return out, err
}
