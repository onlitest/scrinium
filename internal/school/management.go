package school

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// Who manages Scrinium.
const (
	ManagedBySchool  = "school"
	ManagedByPartner = "partner"
)

const maxEmail = 254

var (
	// taxCodeRe also fits the VAT numbers of other countries.
	taxCodeRe = regexp.MustCompile(`^[A-Z0-9]{8,16}$`)
	emailRe   = regexp.MustCompile(`^[^\s@]+@[^\s@]+$`)
)

// Partner is the school's technology partner (annex to DM 215/2026, §3).
type Partner struct {
	Name           string `json:"name"`
	TaxCode        string `json:"tax_code"`
	Address        string `json:"address"`
	Representative string `json:"representative"`
	Email          string `json:"email"`
}

// Management is who installs and manages Scrinium (docs/specs/fetta-8.md
// §2.8). ManagedBy is nil until the principal says so; Partner is nil unless
// it is the one who manages.
type Management struct {
	ManagedBy *string  `json:"managed_by"`
	Partner   *Partner `json:"partner"`
}

// PartnerInput is a partner as received; nil pointers are missing fields.
type PartnerInput struct {
	Name           *string `json:"name"`
	TaxCode        *string `json:"tax_code"`
	Address        *string `json:"address"`
	Representative *string `json:"representative"`
	Email          *string `json:"email"`
}

// ManagementInput is the body of PUT /school/management.
type ManagementInput struct {
	ManagedBy *string       `json:"managed_by"`
	Partner   *PartnerInput `json:"partner"`
}

// LoadManagement reads who manages Scrinium.
func LoadManagement(ctx context.Context, q *sqlcdb.Queries, schoolID string) (Management, error) {
	r, err := q.GetSchoolManagement(ctx, schoolID)
	if store.IsNotFound(err) {
		return Management{}, nil
	}
	if err != nil {
		return Management{}, fmt.Errorf("school: management: %w", err)
	}
	m := Management{ManagedBy: &r.ManagedBy}
	if r.ManagedBy == ManagedByPartner {
		m.Partner = &Partner{
			Name: r.PartnerName, TaxCode: r.PartnerTaxCode, Address: r.PartnerAddress,
			Representative: r.PartnerRepresentative, Email: r.PartnerEmail,
		}
	}
	return m, nil
}

// Management returns who manages Scrinium in the actor's school.
func (s *Service) Management(ctx context.Context, by identity.Actor) (Management, error) {
	return LoadManagement(ctx, s.store.Queries, by.SchoolID)
}

// UpdateManagement replaces who manages Scrinium. The audit row does not carry
// the details of the partner.
func (s *Service) UpdateManagement(ctx context.Context, by identity.Actor, in ManagementInput) (Management, error) {
	m, err := in.validate()
	if err != nil {
		return Management{}, err
	}
	row := sqlcdb.SetSchoolManagementParams{SchoolID: by.SchoolID, ManagedBy: *m.ManagedBy}
	if p := m.Partner; p != nil {
		row.PartnerName, row.PartnerTaxCode, row.PartnerAddress = p.Name, p.TaxCode, p.Address
		row.PartnerRepresentative, row.PartnerEmail = p.Representative, p.Email
	}
	err = s.store.Tx(ctx, func(q *sqlcdb.Queries) error {
		if err := q.SetSchoolManagement(ctx, row); err != nil {
			return fmt.Errorf("school: update management: %w", err)
		}
		return s.audit.Append(ctx, q, audit.Event{
			SchoolID: by.SchoolID, ActorID: by.UserID, ActorRole: by.Role,
			Entity: "school", Action: "management_updated", RecordID: by.SchoolID,
			After: struct {
				ManagedBy string `json:"managed_by"`
			}{row.ManagedBy},
		})
	})
	if err != nil {
		return Management{}, err
	}
	return m, nil
}

func (in ManagementInput) validate() (Management, error) {
	f := httpapi.Fields{}
	m := Management{ManagedBy: in.ManagedBy}
	switch {
	case in.ManagedBy == nil:
		f.Add("managed_by", "Required.")
	case *in.ManagedBy == ManagedBySchool:
		if in.Partner != nil {
			f.Add("partner", "Not allowed when the school manages Scrinium.")
		}
	case *in.ManagedBy == ManagedByPartner:
		if in.Partner == nil {
			f.Add("partner", "Required.")
			break
		}
		m.Partner = in.Partner.validate(f)
	default:
		f.Add("managed_by", "Must be school or partner.")
	}
	return m, f.Err()
}

func (in PartnerInput) validate(f httpapi.Fields) *Partner {
	return &Partner{
		Name:           text(f, "partner.name", in.Name, 1, 200),
		TaxCode:        taxCode(f, "partner.tax_code", in.TaxCode),
		Address:        text(f, "partner.address", in.Address, 1, 300),
		Representative: text(f, "partner.representative", in.Representative, 1, 200),
		Email:          email(f, "partner.email", in.Email),
	}
}

func taxCode(f httpapi.Fields, name string, v *string) string {
	if v == nil {
		f.Add(name, "Required.")
		return ""
	}
	s := strings.ToUpper(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, *v))
	if !taxCodeRe.MatchString(s) {
		f.Add(name, "Must be 8 to 16 letters or digits.")
	}
	return s
}

func email(f httpapi.Fields, name string, v *string) string {
	if v == nil {
		f.Add(name, "Required.")
		return ""
	}
	s := strings.TrimSpace(*v)
	if utf8.RuneCountInString(s) > maxEmail || !emailRe.MatchString(s) {
		f.Add(name, "Must be an email address.")
	}
	return s
}
