package lifecycle

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

	"github.com/google/uuid"

	"github.com/onlitest/scrinium/internal/backup"
	"github.com/onlitest/scrinium/internal/credentials"
	"github.com/onlitest/scrinium/internal/docs"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/initiatives"
	"github.com/onlitest/scrinium/internal/snapshot"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
	"github.com/onlitest/scrinium/internal/years"
)

// Renewed is an initiative that continues in the target year.
type Renewed struct {
	FromID string `json:"from_id"`
	ID     string `json:"id"`
	Name   string `json:"name"`
}

// Closed is the answer of a closing. Backup is nil when it could not be made:
// the closing is valid anyway.
type Closed struct {
	SchoolYear years.Year   `json:"school_year"`
	ReportID   string       `json:"report_id"`
	Renewed    []Renewed    `json:"renewed"`
	Backup     *backup.File `json:"backup"`
}

// Close closes a year. It cannot be undone.
func (s *Service) Close(ctx context.Context, by identity.Actor, yearID string, in CloseInput) (Closed, error) {
	f := httpapi.Fields{}
	c := in.parse(f)
	out := Closed{Renewed: []Renewed{}}
	var year sqlcdb.SchoolYear
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		var err error
		if year, err = loadYear(ctx, q, by.SchoolID, yearID); err != nil {
			return err
		}
		if in.Label != nil && c.label != year.Label {
			f.Add("label", "Must be the label of the school year.")
		}
		rows, err := q.ListClosingInitiatives(ctx, year.ID)
		if err != nil {
			return fmt.Errorf("lifecycle: initiatives: %w", err)
		}
		if year.Status == years.StatusOpen && in.Decisions != nil {
			c.checkDecisions(f, year, rows)
		}
		if err := f.Err(); err != nil {
			return err
		}
		if year.Status != years.StatusOpen {
			return initiatives.ErrYearNotOpen
		}
		var st sources
		if ids := c.renewed(); len(ids) > 0 {
			target, err := loadTarget(ctx, q, by.SchoolID, c.targetID, year)
			if err != nil {
				return err
			}
			if st, err = s.loadSources(ctx, q, by, target, ids); err != nil {
				return err
			}
			if c.revision != st.revision() {
				return snapshot.ErrStale
			}
		}
		if out.Renewed, err = s.renew(ctx, q, by, c, st); err != nil {
			return err
		}
		out.ReportID, err = s.destroy(ctx, q, by, year, c, st.target.Label, rows)
		return err
	})
	if err != nil {
		return Closed{}, err
	}

	// The year is closed: the client going away must not stop the rest.
	ctx = context.WithoutCancel(ctx)
	if err := s.Finish(ctx); err != nil {
		slog.ErrorContext(ctx, "closing of a school year not completed: it will be tried again", "err", err)
	}
	out.Backup = s.backup(ctx, by)
	if year, err = loadYear(ctx, s.d.Store.Queries, by.SchoolID, year.ID); err != nil {
		return Closed{}, err
	}
	out.SchoolYear = years.ToYear(year)
	return out, nil
}

// backup writes a backup if there is a folder and an open year; nil when it
// cannot.
func (s *Service) backup(ctx context.Context, by identity.Actor) *backup.File {
	b, err := s.d.Backups.Create(ctx, by)
	if err != nil {
		slog.WarnContext(ctx, "no backup after closing the school year", "err", err)
		return nil
	}
	return &b.File
}

// renew creates the initiatives that continue in the target year.
func (s *Service) renew(ctx context.Context, q *sqlcdb.Queries, by identity.Actor, c closing, st sources) ([]Renewed, error) {
	bySource := map[string]source{}
	for _, x := range st.items {
		bySource[x.row.ID] = x
	}
	f := httpapi.Fields{}
	for _, d := range c.decisions {
		if d.renewal == nil {
			continue
		}
		d.check(f, bySource[d.initiativeID])
		if n, err := q.CountInitiativeKeyID(ctx, d.renewal.keyID); err != nil {
			return nil, fmt.Errorf("lifecycle: key id: %w", err)
		} else if n > 0 {
			f.Add(d.renewal.field+".key_id", "Must be a new key.")
		}
	}
	if err := f.Err(); err != nil {
		return nil, err
	}
	out := []Renewed{}
	for _, d := range c.decisions {
		if d.renewal == nil {
			continue
		}
		r, err := s.renewOne(ctx, q, by, d, bySource[d.initiativeID], st.target)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func (s *Service) renewOne(ctx context.Context, q *sqlcdb.Queries, by identity.Actor, d decision, src source, target sqlcdb.SchoolYear) (Renewed, error) {
	now := s.d.Clock.Now().UnixMilli()
	recovery, err := years.SealEpoch(s.d.Keystore, target.ID, d.renewal.recovery)
	if err != nil {
		return Renewed{}, err
	}
	p := sqlcdb.RenewInitiativeParams{
		ID: uuid.NewString(), SchoolYearID: target.ID, ActivatedOn: src.row.ActivatedOn, KeyID: d.renewal.keyID,
		WrappedKeyRecovery: recovery, CreatedBy: by.UserID, CreatedAt: now, SourceID: src.row.ID,
	}
	if d.action == docs.ActionReplace {
		p.ActivatedOn = initiatives.Today(s.d.Clock)
	}
	if src.row.ExpiresOn > target.EndsOn {
		p.ExpiryOverrideReason = sql.NullString{String: d.reason, Valid: true}
	}
	if err := q.RenewInitiative(ctx, p); err != nil {
		return Renewed{}, fmt.Errorf("lifecycle: renew initiative: %w", err)
	}
	for _, h := range src.holders {
		wrapped, err := years.SealEpoch(s.d.Keystore, target.ID, d.renewal.holders[h.ID])
		if err != nil {
			return Renewed{}, err
		}
		if err := q.CreateInitiativeGrant(ctx, sqlcdb.CreateInitiativeGrantParams{
			InitiativeID: p.ID, UserID: h.ID, SchoolID: by.SchoolID, WrappedKey: wrapped,
			StartsOn: h.StartsOn, EndsOn: h.EndsOn, AuthorizedBy: h.AuthorizedBy, LastReviewedOn: h.LastReviewedOn,
		}); err != nil {
			return Renewed{}, fmt.Errorf("lifecycle: renew grant: %w", err)
		}
	}
	if err := renewCredentials(ctx, q, by, d, src, p.ID, now); err != nil {
		return Renewed{}, err
	}
	err = s.audit(ctx, q, by, "initiative", "renewed", target.ID, p.ID, map[string]any{
		"renewed_from": src.row.ID, "action": d.action, "reason": d.reason,
		"credentials": len(src.credentials), "expires_on": src.row.ExpiresOn,
	})
	return Renewed{FromID: src.row.ID, ID: p.ID, Name: src.row.Name}, err
}

func renewCredentials(ctx context.Context, q *sqlcdb.Queries, by identity.Actor, d decision, src source, initiativeID string, now int64) error {
	old := map[string]sqlcdb.ListRenewableCredentialsRow{}
	for _, c := range src.credentials {
		old[c.ID] = c
	}
	for _, c := range d.renewal.credentials {
		n, err := q.CountCredentialIndex(ctx, c.index)
		if err != nil {
			return fmt.Errorf("lifecycle: index: %w", err)
		}
		if n > 0 {
			return credentials.ErrAiIDCollision
		}
		from := old[c.sourceID]
		p := sqlcdb.RenewCredentialParams{
			ID: uuid.NewString(), SchoolID: by.SchoolID, InitiativeID: initiativeID, StudentID: from.StudentID,
			AiIDEnc: c.aiIDEnc, AiIDIndex: c.index, InitialPasswordEnc: c.password, Status: from.Status,
			ExportPending: true, CreatedBy: by.UserID, CreatedAt: now, UpdatedAt: now,
		}
		if d.action == docs.ActionExtend {
			// The accounts on the platform stay the same.
			p.PrintedAt, p.ExportPending, p.ExportedAt = from.PrintedAt, from.ExportPending, from.ExportedAt
		}
		if err := q.RenewCredential(ctx, p); err != nil {
			return fmt.Errorf("lifecycle: renew credential: %w", err)
		}
	}
	return nil
}

// destroy deletes the credentials of the year, empties its wrapped keys,
// closes it and writes the report. The audit row of the closing is protected
// by the key about to disappear, so it comes before the change of status.
func (s *Service) destroy(ctx context.Context, q *sqlcdb.Queries, by identity.Actor, year sqlcdb.SchoolYear, c closing, target string, rows []sqlcdb.ListClosingInitiativesRow) (reportID string, err error) {
	now := s.d.Clock.Now()
	deleted, err := q.DeleteYearCredentials(ctx, year.ID)
	if err != nil {
		return "", fmt.Errorf("lifecycle: delete credentials: %w", err)
	}
	closed, err := q.CloseYearInitiatives(ctx, sqlcdb.CloseYearInitiativesParams{UpdatedAt: now.UnixMilli(), SchoolYearID: year.ID})
	if err != nil {
		return "", fmt.Errorf("lifecycle: close initiatives: %w", err)
	}
	for _, step := range []struct {
		name string
		run  func(context.Context, string) error
	}{
		{"grant keys", q.EmptyYearGrantKeys},
		{"user keys", q.DeleteYearUserKeys},
		{"rotation notices", q.ClearYearRotationNotices},
	} {
		if err := step.run(ctx, year.ID); err != nil {
			return "", fmt.Errorf("lifecycle: %s: %w", step.name, err)
		}
	}
	// An open session keeps the destroyed keys in memory.
	if err := q.DeleteSchoolSessions(ctx, sqlcdb.DeleteSchoolSessionsParams{SchoolID: by.SchoolID, ID: by.SessionID}); err != nil {
		return "", fmt.Errorf("lifecycle: sessions: %w", err)
	}
	if err := s.audit(ctx, q, by, "school_year", "closed", year.ID, year.ID, map[string]any{
		"label": year.Label, "credentials": deleted, "initiatives": closed, "renewed": len(c.renewed()),
	}); err != nil {
		return "", err
	}
	if err := q.CloseSchoolYear(ctx, sqlcdb.CloseSchoolYearParams{
		ClosedAt: sql.NullInt64{Int64: now.UnixMilli(), Valid: true}, ID: year.ID,
	}); err != nil {
		return "", fmt.Errorf("lifecycle: close year: %w", err)
	}

	names := map[string]string{}
	for _, r := range rows {
		names[r.ID] = r.Name
	}
	data := reportData{Year: year.Label, Credentials: deleted, Initiatives: closed}
	for _, d := range c.decisions {
		b := docs.BeyondEnd{Name: names[d.initiativeID], Action: d.action, Reason: d.reason}
		if d.renewal != nil {
			b.TargetYear = target
		}
		data.BeyondEnd = append(data.BeyondEnd, b)
	}
	return writeReport(ctx, q, by, kindYearClosing, year.ID, now, data)
}
