package compliance

import (
	"context"
	"time"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/docs"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// TechnicalSheet renders the technical sheet of the school, after recording it.
func (s *Service) TechnicalSheet(ctx context.Context, by identity.Actor) (name string, pdf []byte, err error) {
	var doc docs.TechnicalSheet
	err = s.record(ctx, by, func(_ *sqlcdb.Queries, is issue) (audit.Event, error) {
		doc = docs.TechnicalSheet{
			School: is.school, CreatedAt: is.createdAt, CreatedBy: is.createdBy,
			Version: is.facts.version, Installation: is.facts.installation(),
			Technical: technicalChecks(is.facts), Declaration: declaration, Limits: limits, Audit: is.audit,
		}
		return audit.Event{Entity: "technical_sheet", Action: "created"}, nil
	})
	if err != nil {
		return "", nil, err
	}
	pdf, err = docs.RenderTechnicalSheet(doc)
	return docs.FileName("scheda-tecnica", clock.InRome(doc.CreatedAt).Format(time.DateOnly)), pdf, err
}
