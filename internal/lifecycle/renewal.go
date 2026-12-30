package lifecycle

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/initiatives"
	"github.com/onlitest/scrinium/internal/snapshot"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
	"github.com/onlitest/scrinium/internal/years"
)

// maxRenewals is how many initiatives a snapshot may cover.
const maxRenewals = 100

// beyondEnd reports whether an initiative in progress lasts beyond the end of
// its year.
func beyondEnd(status, expiresOn string, year sqlcdb.SchoolYear) bool {
	return (status == initiatives.StatusActive || status == initiatives.StatusSuspended) && expiresOn > year.EndsOn
}

// Closing is the answer of GET /school-years/{id}/closing.
type Closing struct {
	SchoolYear           years.Year          `json:"school_year"`
	Early                bool                `json:"early"`
	Credentials          int64               `json:"credentials"`
	Initiatives          []ClosingInitiative `json:"initiatives"`
	TargetYears          []TargetYear        `json:"target_years"`
	RegistryRecoveryLeft bool                `json:"registry_recovery_left"`
}

// ClosingInitiative is an initiative of the year to close.
type ClosingInitiative struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	ExpiresOn   string `json:"expires_on"`
	Credentials int64  `json:"credentials"`
	BeyondEnd   bool   `json:"beyond_end"`
	TemplateID  string `json:"template_id"`
	// ToWithdraw are the ended accounts still to suspend on the platform,
	// ExportedLive those exported and still active or suspended.
	ToWithdraw   int64 `json:"to_withdraw"`
	ExportedLive int64 `json:"exported_live"`
}

// TargetYear is a year where initiatives can continue.
type TargetYear struct {
	ID                string `json:"id"`
	Label             string `json:"label"`
	EndsOn            string `json:"ends_on"`
	RecoveryPublicKey string `json:"recovery_public_key"`
	KeyHeld           bool   `json:"key_held"`
}

// Closing returns what closing a year would destroy.
func (s *Service) Closing(ctx context.Context, by identity.Actor, yearID string) (Closing, error) {
	out := Closing{Initiatives: []ClosingInitiative{}, TargetYears: []TargetYear{}}
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		y, err := loadYear(ctx, q, by.SchoolID, yearID)
		if err != nil {
			return err
		}
		if y.Status != years.StatusOpen {
			return initiatives.ErrYearNotOpen
		}
		out.SchoolYear = years.ToYear(y)
		out.Early = initiatives.Today(s.d.Clock) <= y.EndsOn
		rows, err := q.ListClosingInitiatives(ctx, y.ID)
		if err != nil {
			return fmt.Errorf("lifecycle: initiatives: %w", err)
		}
		for _, r := range rows {
			out.Credentials += r.Credentials
			out.Initiatives = append(out.Initiatives, ClosingInitiative{
				ID: r.ID, Name: r.Name, Status: r.Status, ExpiresOn: r.ExpiresOn, Credentials: r.Credentials,
				BeyondEnd: beyondEnd(r.Status, r.ExpiresOn, y), TemplateID: r.TemplateID,
				ToWithdraw: r.ToWithdraw, ExportedLive: r.ExportedLive,
			})
		}
		open, err := q.ListOpenSchoolYears(ctx, by.SchoolID)
		if err != nil {
			return fmt.Errorf("lifecycle: open years: %w", err)
		}
		for _, t := range open {
			if t.ID == y.ID {
				continue
			}
			out.RegistryRecoveryLeft = true
			if t.StartsOn <= y.StartsOn {
				continue
			}
			held, err := q.CountUserYearKey(ctx, sqlcdb.CountUserYearKeyParams{SchoolYearID: t.ID, UserID: by.UserID})
			if err != nil {
				return fmt.Errorf("lifecycle: year key: %w", err)
			}
			out.TargetYears = append(out.TargetYears, TargetYear{
				ID: t.ID, Label: t.Label, EndsOn: t.EndsOn, RecoveryPublicKey: httpapi.B64(t.RecoveryPublicKey), KeyHeld: held > 0,
			})
		}
		return nil
	})
	return out, err
}

// source is an initiative to renew: what passes to the new one.
type source struct {
	row         sqlcdb.Initiative
	credentials []sqlcdb.ListRenewableCredentialsRow
	holders     []sqlcdb.ListRenewalHoldersRow // who receives the new key
	skipped     []sqlcdb.ListRenewalHoldersRow // without the key of the target year
}

// sources is what a snapshot covers, by initiative id.
type sources struct {
	target sqlcdb.SchoolYear
	items  []source
}

// loadTarget returns the year where the initiatives of y continue.
func loadTarget(ctx context.Context, q *sqlcdb.Queries, schoolID, id string, y sqlcdb.SchoolYear) (sqlcdb.SchoolYear, error) {
	t, err := loadYear(ctx, q, schoolID, id)
	if err != nil {
		return t, err
	}
	if t.Status != years.StatusOpen {
		return t, initiatives.ErrYearNotOpen
	}
	if t.StartsOn <= y.StartsOn {
		return t, httpapi.InvalidField("target_year_id", "Must be a later school year.")
	}
	return t, nil
}

// loadSources reads the initiatives to renew. The actor must hold the key of
// each of them and the key of the target year.
func (s *Service) loadSources(ctx context.Context, q *sqlcdb.Queries, by identity.Actor, target sqlcdb.SchoolYear, ids []string) (sources, error) {
	st := sources{target: target}
	today := initiatives.Today(s.d.Clock)
	for _, id := range slices.Sorted(slices.Values(ids)) {
		var (
			src source
			err error
		)
		if src.row, err = initiatives.Load(ctx, q, by.SchoolID, id); err != nil {
			return st, err
		}
		if src.credentials, err = q.ListRenewableCredentials(ctx, src.row.ID); err != nil {
			return st, fmt.Errorf("lifecycle: credentials: %w", err)
		}
		rows, err := q.ListRenewalHolders(ctx, sqlcdb.ListRenewalHoldersParams{TargetYearID: target.ID, InitiativeID: src.row.ID})
		if err != nil {
			return st, fmt.Errorf("lifecycle: holders: %w", err)
		}
		held := false
		for _, h := range rows {
			switch {
			case h.ID == by.UserID:
				if !h.HasYearKey {
					return st, snapshot.ErrNotHeld
				}
				held = true
				src.holders = append(src.holders, h)
			case h.EndsOn < today:
				// The grant has ended: it is not renewed.
			case h.HasYearKey:
				src.holders = append(src.holders, h)
			default:
				src.skipped = append(src.skipped, h)
			}
		}
		if !held {
			return st, snapshot.ErrNotHeld
		}
		st.items = append(st.items, src)
	}
	return st, nil
}

func (st sources) revision() string {
	var f snapshot.Fingerprint
	f.Add([]byte(st.target.ID), st.target.RecoveryPublicKey)
	for _, x := range st.items {
		f.Add([]byte("initiative"), []byte(x.row.ID), []byte(x.row.Status), x.row.KeyID)
		for _, c := range x.credentials {
			f.Add([]byte(c.ID), []byte(c.StudentID), []byte(c.Status), c.AiIDEnc, c.InitialPasswordEnc)
		}
		f.Add([]byte("holders"))
		for _, h := range x.holders {
			f.Add([]byte(h.ID), h.PublicKey, h.KeyAttestation, h.WrappedKey, []byte(h.StartsOn), []byte(h.EndsOn))
		}
		f.Add([]byte("skipped"))
		for _, h := range x.skipped {
			f.Add([]byte(h.ID))
		}
	}
	return f.Sum()
}

// SnapshotInput is the body of POST /school-years/{id}/closing/snapshot.
type SnapshotInput struct {
	TargetYearID  *string  `json:"target_year_id"`
	InitiativeIDs []string `json:"initiative_ids"`
}

// SnapshotCredential is a credential to renew.
type SnapshotCredential struct {
	ID                 string  `json:"id"`
	StudentID          string  `json:"student_id"`
	AIIDEnc            string  `json:"ai_id_enc"`
	InitialPasswordEnc *string `json:"initial_password_enc"`
}

// SkippedHolder is a user who would lose the initiative.
type SkippedHolder struct {
	UserID    string `json:"user_id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

// SnapshotInitiative is an initiative to renew.
type SnapshotInitiative struct {
	ID             string               `json:"id"`
	KeyID          string               `json:"key_id"`
	Credentials    []SnapshotCredential `json:"credentials"`
	Holders        []snapshot.Holder    `json:"holders"`
	SkippedHolders []SkippedHolder      `json:"skipped_holders"`
}

// Snapshot is what the browser encrypts again.
type Snapshot struct {
	Revision    string               `json:"revision"`
	Initiatives []SnapshotInitiative `json:"initiatives"`
}

// Snapshot returns the initiatives to renew; the audit rows are committed
// first.
func (s *Service) Snapshot(ctx context.Context, by identity.Actor, yearID string, in SnapshotInput) (Snapshot, error) {
	f := httpapi.Fields{}
	if in.TargetYearID == nil {
		f.Add("target_year_id", "Required.")
	} else if !initiatives.ValidUUID(*in.TargetYearID) {
		f.Add("target_year_id", "Must be a UUID.")
	}
	ids := make([]string, 0, len(in.InitiativeIDs))
	for _, id := range in.InitiativeIDs {
		ids = append(ids, strings.ToLower(id))
	}
	if n := len(ids); n < 1 || n > maxRenewals {
		f.Add("initiative_ids", fmt.Sprintf("Must be 1 to %d initiatives.", maxRenewals))
	}
	if err := f.Err(); err != nil {
		return Snapshot{}, err
	}
	var st sources
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		y, err := loadYear(ctx, q, by.SchoolID, yearID)
		if err != nil {
			return err
		}
		if y.Status != years.StatusOpen {
			return initiatives.ErrYearNotOpen
		}
		target, err := loadTarget(ctx, q, by.SchoolID, *in.TargetYearID, y)
		if err != nil {
			return err
		}
		rows, err := q.ListClosingInitiatives(ctx, y.ID)
		if err != nil {
			return fmt.Errorf("lifecycle: initiatives: %w", err)
		}
		allowed := map[string]bool{}
		for _, r := range rows {
			allowed[r.ID] = beyondEnd(r.Status, r.ExpiresOn, y)
		}
		for _, id := range ids {
			if !allowed[id] {
				return httpapi.InvalidField("initiative_ids", "Must be distinct initiatives that last beyond the end of the year.")
			}
			delete(allowed, id)
		}
		if st, err = s.loadSources(ctx, q, by, target, ids); err != nil {
			return err
		}
		for _, x := range st.items {
			if err := s.audit(ctx, q, by, "initiative_key", "snapshot", y.ID, x.row.ID, map[string]int{"records": len(x.credentials)}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Snapshot{}, err
	}
	out := Snapshot{Revision: st.revision(), Initiatives: make([]SnapshotInitiative, 0, len(st.items))}
	for _, x := range st.items {
		out.Initiatives = append(out.Initiatives, x.json())
	}
	// In the order of the request.
	slices.SortFunc(out.Initiatives, func(a, b SnapshotInitiative) int {
		return cmp.Compare(slices.Index(ids, a.ID), slices.Index(ids, b.ID))
	})
	return out, nil
}

func (x source) json() SnapshotInitiative {
	out := SnapshotInitiative{
		ID: x.row.ID, KeyID: httpapi.B64(x.row.KeyID), Credentials: make([]SnapshotCredential, 0, len(x.credentials)),
		Holders: make([]snapshot.Holder, 0, len(x.holders)), SkippedHolders: make([]SkippedHolder, 0, len(x.skipped)),
	}
	for _, c := range x.credentials {
		out.Credentials = append(out.Credentials, SnapshotCredential{
			ID: c.ID, StudentID: c.StudentID, AIIDEnc: httpapi.B64(c.AiIDEnc), InitialPasswordEnc: httpapi.OptB64(c.InitialPasswordEnc),
		})
	}
	for _, h := range x.holders {
		out.Holders = append(out.Holders, snapshot.Holder{UserID: h.ID, FirstName: h.FirstName, LastName: h.LastName, Role: h.Role,
			PublicKey: httpapi.B64(h.PublicKey), KeyAttestation: httpapi.OptB64(h.KeyAttestation)})
	}
	for _, h := range x.skipped {
		out.SkippedHolders = append(out.SkippedHolders, SkippedHolder{UserID: h.ID, FirstName: h.FirstName, LastName: h.LastName})
	}
	return out
}
