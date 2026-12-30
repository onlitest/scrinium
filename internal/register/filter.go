package register

import (
	"net/url"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/consultations"
	"github.com/onlitest/scrinium/internal/httpapi"
)

// maxEntity is the length of the entity filter, in characters.
const maxEntity = 40

var (
	operations = []string{consultations.OpExport, consultations.OpPrint, consultations.OpPassword, consultations.OpRead, consultations.OpReidentify}
	outcomes   = []string{consultations.OutcomeAllowed, consultations.OutcomeDenied, consultations.OutcomeNotFound}
	reasons    = []string{
		consultations.ReasonPlatformProvisioning, consultations.ReasonCredentialDelivery,
		consultations.ReasonTeachingSupport, consultations.ReasonSecurity, consultations.ReasonAudit,
		consultations.ReasonPlatformWithdrawal,
	}
)

// Period is a range of days in Europe/Rome, both included; nil means without
// a limit.
type Period struct {
	From *string `json:"from,omitempty"`
	To   *string `json:"to,omitempty"`

	since, before *time.Time // before is excluded
}

func (p *Period) validate(f httpapi.Fields) {
	p.since = day(f, "from", p.From)
	if to := day(f, "to", p.To); to != nil {
		next := clock.InRome(*to).AddDate(0, 0, 1)
		p.before = &next
	}
	if p.since != nil && p.before != nil && !p.since.Before(*p.before) {
		f.Add("to", "Must not be before from.")
	}
}

func day(f httpapi.Fields, field string, v *string) *time.Time {
	if v == nil {
		return nil
	}
	t, err := clock.RomeMidnight(*v)
	if err != nil {
		f.Add(field, "Must be a date (YYYY-MM-DD).")
		return nil
	}
	return &t
}

// ConsultationFilter selects rows of the register of the consultations. Its
// JSON is the one of the export, also in the audit log.
type ConsultationFilter struct {
	SchoolYearID string  `json:"school_year_id"`
	UserID       *string `json:"user_id,omitempty"`
	InitiativeID *string `json:"initiative_id,omitempty"`
	Operation    *string `json:"operation,omitempty"`
	Outcome      *string `json:"outcome,omitempty"`
	Reason       *string `json:"reason,omitempty"`
	Period
}

func (c *ConsultationFilter) validate(f httpapi.Fields) {
	if c.SchoolYearID == "" {
		f.Add("school_year_id", "Required.")
	} else {
		checkID(f, "school_year_id", &c.SchoolYearID)
	}
	checkID(f, "user_id", c.UserID)
	checkID(f, "initiative_id", c.InitiativeID)
	checkCode(f, "operation", c.Operation, operations)
	checkCode(f, "outcome", c.Outcome, outcomes)
	checkCode(f, "reason", c.Reason, reasons)
	c.Period.validate(f)
}

func readConsultationFilter(f httpapi.Fields, query url.Values) ConsultationFilter {
	c := ConsultationFilter{
		SchoolYearID: query.Get("school_year_id"), UserID: param(query, "user_id"), InitiativeID: param(query, "initiative_id"),
		Operation: param(query, "operation"), Outcome: param(query, "outcome"), Reason: param(query, "reason"),
		Period: Period{From: param(query, "from"), To: param(query, "to")},
	}
	c.validate(f)
	return c
}

// AuditFilter selects rows of the audit log.
type AuditFilter struct {
	SchoolYearID *string
	UserID       *string
	Entity       *string
	Period
}

func readAuditFilter(f httpapi.Fields, query url.Values) AuditFilter {
	a := AuditFilter{
		SchoolYearID: param(query, "school_year_id"), UserID: param(query, "user_id"), Entity: param(query, "entity"),
		Period: Period{From: param(query, "from"), To: param(query, "to")},
	}
	checkID(f, "school_year_id", a.SchoolYearID)
	checkID(f, "user_id", a.UserID)
	if a.Entity != nil && (*a.Entity == "" || utf8.RuneCountInString(*a.Entity) > maxEntity) {
		f.Add("entity", "Must have 1 to 40 characters.")
	}
	a.Period.validate(f)
	return a
}

func param(query url.Values, name string) *string {
	if !query.Has(name) {
		return nil
	}
	v := query.Get(name)
	return &v
}

func checkID(f httpapi.Fields, field string, v *string) {
	if v != nil && uuid.Validate(*v) != nil {
		f.Add(field, "Must be a UUID.")
	}
}

func checkCode(f httpapi.Fields, field string, v *string, allowed []string) {
	if v != nil && !slices.Contains(allowed, *v) {
		f.Add(field, "Unknown value.")
	}
}

// optional turns a filter into a query argument: SQL NULL means no filter, and
// a typed nil pointer would not be one.
func optional[T any](v *T) any {
	if v == nil {
		return nil
	}
	return *v
}
