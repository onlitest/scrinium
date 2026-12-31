// Package compliance writes the documents that the annex to DM 215/2026 asks
// for, filled in with what the application can verify: the dossier of an
// initiative (US-39) and the technical sheet of the school (US-40). See
// docs/specs/fetta-8.md §2.
package compliance

import (
	"context"
	"fmt"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/onlitest/scrinium/api"
	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/docs"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/school"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// Anchoring tells whether the audit log is being anchored.
type Anchoring interface {
	Active(ctx context.Context) (bool, error)
}

// Deps are the dependencies of the service.
type Deps struct {
	Store     *store.Store
	Audit     *audit.Logger
	Clock     clock.Clock
	Anchoring Anchoring
	// Router returns the router of the application, built after this service.
	Router func() chi.Routes

	Version     string
	Desktop     bool
	ExternalIdP bool
}

// Service writes the documents.
type Service struct{ d Deps }

// New builds the service.
func New(d Deps) *Service { return &Service{d: d} }

// issue is what every document has in common.
type issue struct {
	facts     facts
	school    docs.School
	createdAt time.Time
	createdBy string
	audit     docs.AuditRow // the last row before the document
}

// outcome is what the audit log keeps of a document.
type outcome struct {
	RoutesOK bool `json:"routes_ok"`
	LogOK    bool `json:"log_ok"`
}

// record collects what every document needs, lets fill add its own data and
// writes the audit row that fill returns, all in one transaction.
func (s *Service) record(ctx context.Context, by identity.Actor, fill func(*sqlcdb.Queries, issue) (audit.Event, error)) error {
	f := facts{version: s.d.Version, desktop: s.d.Desktop, externalIdP: s.d.ExternalIdP}
	var err error
	if f.anchoring, err = s.d.Anchoring.Active(ctx); err != nil {
		return err
	}
	if f.routes, err = api.ExposedRoutes(s.d.Router()); err != nil {
		return fmt.Errorf("compliance: routes: %w", err)
	}
	f.unapproved = api.Unapproved(f.routes)
	return s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		is, err := s.collect(ctx, q, by, f)
		if err != nil {
			return err
		}
		ev, err := fill(q, is)
		if err != nil {
			return err
		}
		ev.SchoolID, ev.ActorID, ev.ActorRole = by.SchoolID, by.UserID, by.Role
		ev.After = outcome{RoutesOK: is.facts.routesOK(), LogOK: is.facts.log.OK}
		return s.d.Audit.Append(ctx, q, ev)
	})
}

// collect reads what is in the database.
func (s *Service) collect(ctx context.Context, q *sqlcdb.Queries, by identity.Actor, f facts) (issue, error) {
	is := issue{createdAt: s.d.Clock.Now()}
	users, err := q.CountActiveUsers(ctx, by.SchoolID)
	if err != nil {
		return is, fmt.Errorf("compliance: users: %w", err)
	}
	for _, u := range users {
		if u.Role == identity.RolePrincipal {
			f.principals = u.Users
		} else {
			f.teachers += u.Users
		}
	}
	if f.deletions, err = q.CountDeletionReports(ctx, by.SchoolID); err != nil {
		return is, fmt.Errorf("compliance: deletion reports: %w", err)
	}
	backup, err := q.GetBackupState(ctx)
	if err != nil {
		return is, fmt.Errorf("compliance: backup: %w", err)
	}
	if backup.LastCreatedAt.Valid {
		at := time.UnixMilli(backup.LastCreatedAt.Int64)
		f.lastBackup = &at
	}
	if f.log, err = s.d.Audit.Verify(ctx, q); err != nil {
		return is, fmt.Errorf("compliance: audit log: %w", err)
	}
	management, err := school.LoadManagement(ctx, q, by.SchoolID)
	if err != nil {
		return is, err
	}
	if management.ManagedBy != nil {
		f.managedBy = *management.ManagedBy
	}
	if management.Partner != nil {
		f.partner = docs.Partner(*management.Partner)
	}
	is.facts = f

	profile, err := q.GetSchool(ctx, by.SchoolID)
	if err != nil {
		return is, fmt.Errorf("compliance: school: %w", err)
	}
	is.school = docs.School{Code: profile.Code, Name: profile.Name}
	actor, err := q.GetUser(ctx, by.UserID)
	if err != nil {
		return is, fmt.Errorf("compliance: actor: %w", err)
	}
	is.createdBy = actor.FirstName + " " + actor.LastName
	last, err := q.LastAuditEntry(ctx)
	if err != nil {
		return is, fmt.Errorf("compliance: last audit row: %w", err)
	}
	is.audit = docs.AuditRow{Seq: last.Seq, Hash: last.Hash}
	return is, nil
}
