package credentials

import (
	"context"
	"fmt"

	"github.com/onlitest/scrinium/internal/consultations"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/initiatives"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// Export scopes (docs/specs/modelli-iniziativa.md §8).
const (
	ScopeAll         = "all"
	ScopeNew         = "new"
	ScopeWithdraw    = "withdraw"
	ScopeWithdrawAll = "withdraw_all"
)

// exportKind is what a scope selects and requires.
type exportKind struct {
	// withdraw selects the accounts to suspend on the platform instead of
	// those to create.
	withdraw bool
	// every also selects those of the previous exports.
	every    bool
	reasons  map[string]bool
	statuses map[string]bool // of the initiative
}

var (
	provisioningReasons = map[string]bool{
		consultations.ReasonPlatformProvisioning: true,
		consultations.ReasonSecurity:             true,
		consultations.ReasonAudit:                true,
	}
	withdrawalReasons = map[string]bool{consultations.ReasonPlatformWithdrawal: true}
	activeOnly        = map[string]bool{initiatives.StatusActive: true}
	activeOrExpired   = map[string]bool{initiatives.StatusActive: true, initiatives.StatusExpired: true}

	exportKinds = map[string]exportKind{
		ScopeAll:         {every: true, reasons: provisioningReasons, statuses: activeOnly},
		ScopeNew:         {reasons: provisioningReasons, statuses: activeOnly},
		ScopeWithdraw:    {withdraw: true, reasons: withdrawalReasons, statuses: activeOrExpired},
		ScopeWithdrawAll: {withdraw: true, every: true, reasons: withdrawalReasons, statuses: activeOrExpired},
	}
)

// ExportInput is the body of POST /initiatives/{id}/export.
type ExportInput struct {
	Reason *string `json:"reason"`
	Scope  *string `json:"scope"`
	Note   *string `json:"note"`
}

// ExportRow is a row of the export: never the student.
type ExportRow struct {
	CredentialID       string  `json:"credential_id"`
	AiIDEnc            string  `json:"ai_id_enc"`
	InitialPasswordEnc *string `json:"initial_password_enc"`
}

// ExportResult is the body of the export.
type ExportResult struct {
	ConsultationID *string     `json:"consultation_id"`
	Rows           []ExportRow `json:"rows"`
}

// Export returns the credentials of a scope, after recording the consultation
// (US-21, US-42), and marks them as exported or withdrawn.
func (s *Service) Export(ctx context.Context, a identity.Actor, iniID string, in ExportInput, bodyErr error) (ExportResult, error) {
	f := httpapi.Fields{}
	n := consultations.Note(f, in.Note)
	attempt := &consultations.Record{Operation: consultations.OpExport, Note: n}
	scope := ScopeAll
	if in.Scope != nil {
		scope = *in.Scope
	}
	kind, ok := exportKinds[scope]
	if !ok {
		f.Add("scope", "Must be all, new, withdraw or withdraw_all.")
		kind = exportKinds[ScopeAll]
	}
	if in.Reason == nil || !kind.reasons[*in.Reason] {
		f.Add("reason", "Must be platform_provisioning, security or audit; platform_withdrawal for the withdrawal scopes.")
	} else {
		attempt.Reason = *in.Reason
	}
	out := ExportResult{Rows: []ExportRow{}}
	err := s.onInitiative(ctx, a, iniID, attempt, func(q *sqlcdb.Queries, ini sqlcdb.Initiative) error {
		if err := firstErr(bodyErr, f.Err()); err != nil {
			return err
		}
		if !kind.statuses[ini.Status] {
			return initiatives.ErrInitiativeNotActive
		}
		rows, err := s.takeRows(ctx, q, ini.ID, kind)
		if err != nil {
			return fmt.Errorf("credentials: export: %w", err)
		}
		if len(rows) == 0 {
			return nil // nothing is shown: no consultation
		}
		out.Rows = rows
		ids := make([]string, 0, len(rows))
		for _, r := range rows {
			ids = append(ids, r.CredentialID)
		}
		cid, err := s.d.Consultations.Record(ctx, q, consultations.Record{
			Actor: a, SchoolYearID: ini.SchoolYearID, InitiativeID: ini.ID, Operation: consultations.OpExport,
			Reason: *in.Reason, Note: n, CredentialIDs: ids,
		})
		out.ConsultationID = &cid
		return err
	})
	if err != nil {
		return ExportResult{}, err
	}
	return out, nil
}

// takeRows reads the credentials of an export and marks them.
func (s *Service) takeRows(ctx context.Context, q *sqlcdb.Queries, iniID string, kind exportKind) ([]ExportRow, error) {
	now := s.d.Clock.Now().UnixMilli()
	var out []ExportRow
	if kind.withdraw {
		rows, err := q.ListWithdrawnCredentialSecrets(ctx, sqlcdb.ListWithdrawnCredentialSecretsParams{InitiativeID: iniID, Every: kind.every})
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out = append(out, ExportRow{CredentialID: r.ID, AiIDEnc: httpapi.B64(r.AiIDEnc)})
		}
		return out, q.MarkCredentialsWithdrawn(ctx, sqlcdb.MarkCredentialsWithdrawnParams{Now: now, InitiativeID: iniID, Every: kind.every})
	}
	rows, err := q.ListActiveCredentialSecrets(ctx, sqlcdb.ListActiveCredentialSecretsParams{InitiativeID: iniID, Every: kind.every})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out = append(out, ExportRow{CredentialID: r.ID, AiIDEnc: httpapi.B64(r.AiIDEnc),
			InitialPasswordEnc: httpapi.OptB64(r.InitialPasswordEnc)})
	}
	return out, q.MarkCredentialsExported(ctx, sqlcdb.MarkCredentialsExportedParams{Now: now, InitiativeID: iniID, Every: kind.every})
}
