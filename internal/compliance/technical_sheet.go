package compliance

import (
	"context"
	"net/http"
	"time"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/docs"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/school"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// ErrManagementNotSet is returned by TechnicalSheet until the principal says who
// manages Scrinium: the sheet must not make the school answer for measures that
// someone else manages.
var ErrManagementNotSet = httpapi.NewError(http.StatusConflict, "management_not_set", "Say who manages Scrinium first.")

// TechnicalSheet renders the technical sheet of the school, after recording it.
func (s *Service) TechnicalSheet(ctx context.Context, by identity.Actor) (name string, pdf []byte, err error) {
	var doc docs.TechnicalSheet
	err = s.record(ctx, by, func(_ *sqlcdb.Queries, is issue) (audit.Event, error) {
		if is.facts.managedBy == "" {
			return audit.Event{}, ErrManagementNotSet
		}
		doc = docs.TechnicalSheet{
			School: is.school, CreatedAt: is.createdAt, CreatedBy: is.createdBy,
			Version: is.facts.version, Installation: is.facts.installation(),
			Technical: technicalChecks(is.facts), Declaration: selfAttestation, Limits: limits, Audit: is.audit,
		}
		if is.facts.managedBy == school.ManagedByPartner {
			doc.Partner, doc.Declaration = &is.facts.partner, declaration
		}
		return audit.Event{Entity: "technical_sheet", Action: "created"}, nil
	})
	if err != nil {
		return "", nil, err
	}
	pdf, err = docs.RenderTechnicalSheet(doc)
	return docs.FileName("scheda-tecnica", clock.InRome(doc.CreatedAt).Format(time.DateOnly)), pdf, err
}
