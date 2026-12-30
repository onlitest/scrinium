package consultations

import (
	"context"
	"errors"
	"fmt"

	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/initiatives"
	"github.com/onlitest/scrinium/internal/stepup"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
	"github.com/onlitest/scrinium/internal/students"
	"github.com/onlitest/scrinium/internal/users"
)

// Grants tells whether a user holds an active grant (internal/grants). For
// lookups the grant is required of principals too.
type Grants interface {
	HasActive(ctx context.Context, q *sqlcdb.Queries, a identity.Actor, initiativeID string) (bool, error)
}

// Deps are the dependencies of the lookup service.
type Deps struct {
	Store    *store.Store
	Clock    clock.Clock
	Users    *users.Service
	Grants   Grants
	Recorder *Recorder
}

// Service implements the lookups.
type Service struct{ d Deps }

// NewService builds the lookup service.
func NewService(d Deps) *Service { return &Service{d: d} }

// Found is the only credential matching a lookup, with its student.
type Found struct {
	ConsultationID string
	InitiativeID   string
	Credential     sqlcdb.Credential
	Student        students.Student
}

// Lookup runs a lookup in one transaction, committed before it returns: the
// consultation is stored both when data is found and when the answer is an
// error. bodyErr is the error met decoding the body, if any; it is reported
// after the step-up check.
func (s *Service) Lookup(ctx context.Context, a identity.Actor, in LookupInput, bodyErr error) (Found, error) {
	req := parse(in)
	if bodyErr != nil {
		req.form = bodyErr
	}
	var out Found
	var refusal error
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		var err error
		out, refusal, err = s.lookup(ctx, q, a, req)
		return err
	})
	if err != nil {
		return Found{}, err
	}
	return out, refusal
}

// lookup follows the steps of spec fetta-3 §4.6. refusal is an answer whose
// consultation must be committed; err rolls everything back.
func (s *Service) lookup(ctx context.Context, q *sqlcdb.Queries, a identity.Actor, req request) (out Found, refusal, err error) {
	// The lock closed the sessions, but a request may already have been past
	// the session check: parallel attempts must not outrun the lock.
	if _, blocked, err := s.d.Users.DeniedAttemptsSince(ctx, q, a.UserID); err != nil {
		return Found{}, nil, err
	} else if blocked {
		return Found{}, nil, users.ErrAccountLocked
	}

	rec := Record{Actor: a, Operation: req.operation, Reason: req.reason, Note: req.note}
	if ini, ok, err := s.onlyInitiative(ctx, q, a, req); err != nil {
		return Found{}, nil, err
	} else if ok {
		rec.InitiativeID, rec.SchoolYearID = ini.ID, ini.SchoolYearID
	}
	deny := func(cause string, answer error) (Found, error, error) {
		refusal, err := s.d.Recorder.Deny(ctx, q, rec, cause, answer)
		return Found{}, refusal, err
	}

	if !stepup.Recent(s.d.Clock.Now(), a.AuthTime) {
		return deny(CauseStepUpExpired, stepup.ErrRequired)
	}
	if req.form != nil {
		return Found{}, nil, req.form
	}
	if req.reason == "" {
		return deny(CauseMissingReason, httpapi.InvalidField("reason", "Must be teaching_support, security or audit."))
	}
	inis, authorized, err := s.initiatives(ctx, q, a, req.targets)
	if err != nil {
		return Found{}, nil, err
	}
	if !authorized {
		return deny(CauseNotAuthorized, httpapi.ErrNotFound)
	}
	cred, found, err := s.search(ctx, q, a, req, inis)
	if err != nil {
		return Found{}, nil, err
	}
	if !found {
		return Found{}, httpapi.ErrNotFound, s.d.Recorder.NotFound(ctx, q, rec)
	}

	ini := inis[cred.InitiativeID]
	st, err := students.Load(ctx, q, a.SchoolID, cred.StudentID, ini.SchoolYearID)
	if err != nil {
		return Found{}, nil, err
	}
	rec.InitiativeID, rec.SchoolYearID, rec.CredentialIDs = ini.ID, ini.SchoolYearID, []string{cred.ID}
	id, err := s.d.Recorder.Record(ctx, q, rec)
	if err != nil {
		return Found{}, nil, err
	}
	return Found{ConsultationID: id, InitiativeID: ini.ID, Credential: cred, Student: st}, nil, nil
}

// onlyInitiative returns the initiative of a request that names a single
// existing one.
func (s *Service) onlyInitiative(ctx context.Context, q *sqlcdb.Queries, a identity.Actor, req request) (sqlcdb.Initiative, bool, error) {
	if len(req.targets) == 0 {
		return sqlcdb.Initiative{}, false, nil
	}
	id := req.targets[0].initiativeID
	for _, t := range req.targets {
		if t.initiativeID != id {
			return sqlcdb.Initiative{}, false, nil
		}
	}
	ini, err := initiatives.Load(ctx, q, a.SchoolID, id)
	if errors.Is(err, httpapi.ErrNotFound) {
		return sqlcdb.Initiative{}, false, nil
	}
	return ini, err == nil, err
}

// initiatives loads the existing initiatives of the request; authorized is
// false as soon as the user lacks an active grant for one of them.
func (s *Service) initiatives(ctx context.Context, q *sqlcdb.Queries, a identity.Actor, targets []target) (inis map[string]sqlcdb.Initiative, authorized bool, err error) {
	inis = map[string]sqlcdb.Initiative{}
	for _, t := range targets {
		if _, ok := inis[t.initiativeID]; ok {
			continue
		}
		ini, err := initiatives.Load(ctx, q, a.SchoolID, t.initiativeID)
		if errors.Is(err, httpapi.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, false, err
		}
		if ok, err := s.d.Grants.HasActive(ctx, q, a, ini.ID); err != nil || !ok {
			return nil, false, err
		}
		inis[ini.ID] = ini
	}
	return inis, true, nil
}

// search returns the first matching credential. A pseudonym matches in any
// credential status, but only in active initiatives.
func (s *Service) search(ctx context.Context, q *sqlcdb.Queries, a identity.Actor, req request, inis map[string]sqlcdb.Initiative) (sqlcdb.Credential, bool, error) {
	for _, t := range req.targets {
		ini, ok := inis[t.initiativeID]
		if !ok {
			continue
		}
		active := ini.Status == initiatives.StatusActive
		var c sqlcdb.Credential
		var err error
		switch {
		case t.index == nil && !active:
			return sqlcdb.Credential{}, false, initiatives.ErrInitiativeNotActive
		case t.index == nil:
			c, err = q.FindStudentCredential(ctx, sqlcdb.FindStudentCredentialParams{
				SchoolID: a.SchoolID, InitiativeID: ini.ID, StudentID: req.studentID,
			})
		case !active:
			continue
		default:
			c, err = q.FindCredentialByIndex(ctx, sqlcdb.FindCredentialByIndexParams{
				SchoolID: a.SchoolID, InitiativeID: ini.ID, AiIDIndex: t.index,
			})
		}
		if store.IsNotFound(err) {
			continue
		}
		if err != nil {
			return sqlcdb.Credential{}, false, fmt.Errorf("consultations: search: %w", err)
		}
		return c, true, nil
	}
	return sqlcdb.Credential{}, false, nil
}
