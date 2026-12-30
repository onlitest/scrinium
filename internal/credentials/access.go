package credentials

import (
	"context"
	"fmt"
	"strings"

	"github.com/onlitest/scrinium/internal/consultations"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/initiatives"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// Every operation runs inside onInitiative or onCredential, which check in
// the same transaction that the actor may use the initiative. The check comes
// before the validation of the request, so the operations receive the error
// met decoding the body (bodyErr) and report it only inside fn.

// onInitiative runs fn in a transaction on an initiative the actor may use.
// Otherwise it answers 404 and, when attempt is given (its operation and the
// valid parts of the request), records a denied attempt: that is committed
// although the answer is an error, and may lock the account (423).
func (s *Service) onInitiative(ctx context.Context, a identity.Actor, iniID string, attempt *consultations.Record,
	fn func(q *sqlcdb.Queries, ini sqlcdb.Initiative) error) error {
	var refusal error
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		ini, err := initiatives.Load(ctx, q, a.SchoolID, iniID)
		if err != nil {
			return err
		}
		var ok bool
		if ok, refusal, err = s.authorize(ctx, q, a, ini, attempt); err != nil || !ok {
			return err
		}
		return fn(q, ini)
	})
	return firstErr(err, refusal)
}

// onCredential is onInitiative for the initiative of a credential.
func (s *Service) onCredential(ctx context.Context, a identity.Actor, credID string, attempt *consultations.Record,
	fn func(q *sqlcdb.Queries, c sqlcdb.Credential, ini sqlcdb.Initiative) error) error {
	var refusal error
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		c, ini, err := loadCredential(ctx, q, a.SchoolID, credID)
		if err != nil {
			return err
		}
		var ok bool
		if ok, refusal, err = s.authorize(ctx, q, a, ini, attempt); err != nil || !ok {
			return err
		}
		return fn(q, c, ini)
	})
	return firstErr(err, refusal)
}

// authorize checks the grant. When ok is false, refusal is the answer to send
// after the commit.
func (s *Service) authorize(ctx context.Context, q *sqlcdb.Queries, a identity.Actor, ini sqlcdb.Initiative,
	attempt *consultations.Record) (ok bool, refusal, err error) {
	if ok, err = s.d.Grants.MayOperate(ctx, q, a, ini.ID); err != nil || ok {
		return ok, nil, err
	}
	if attempt == nil {
		return false, httpapi.ErrNotFound, nil
	}
	rec := *attempt
	rec.Actor, rec.InitiativeID, rec.SchoolYearID = a, ini.ID, ini.SchoolYearID
	refusal, err = s.d.Consultations.Deny(ctx, q, rec, consultations.CauseNotAuthorized, httpapi.ErrNotFound)
	return false, refusal, err
}

func firstErr(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// loadCredential returns a credential of the school with its initiative.
func loadCredential(ctx context.Context, q *sqlcdb.Queries, schoolID, id string) (sqlcdb.Credential, sqlcdb.Initiative, error) {
	id = strings.ToLower(id)
	if !initiatives.ValidUUID(id) {
		return sqlcdb.Credential{}, sqlcdb.Initiative{}, httpapi.ErrNotFound
	}
	c, err := q.GetCredential(ctx, sqlcdb.GetCredentialParams{ID: id, SchoolID: schoolID})
	if store.IsNotFound(err) {
		return sqlcdb.Credential{}, sqlcdb.Initiative{}, httpapi.ErrNotFound
	}
	if err != nil {
		return sqlcdb.Credential{}, sqlcdb.Initiative{}, fmt.Errorf("credentials: get: %w", err)
	}
	ini, err := initiatives.Load(ctx, q, schoolID, c.InitiativeID)
	if err != nil {
		return sqlcdb.Credential{}, sqlcdb.Initiative{}, err
	}
	return c, ini, nil
}
