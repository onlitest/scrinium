package students

import (
	"context"
	"fmt"
	"strings"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// MaxImportRows bounds the rows of one import.
const MaxImportRows = 5000

// ImportRow is one row prepared by the client from the Excel file.
type ImportRow struct {
	EncryptedProfile *string     `json:"encrypted_profile"`
	LookupHMAC       *string     `json:"lookup_hmac"`
	Class            *ClassInput `json:"class"`
}

// ImportInput is the ImportRequest schema.
type ImportInput struct {
	SchoolYearID *string      `json:"school_year_id"`
	Rows         *[]ImportRow `json:"rows"`
}

// ImportResult counts what an import changed.
type ImportResult struct {
	Created        int `json:"created"`
	Updated        int `json:"updated"`
	ClassesCreated int `json:"classes_created"`
}

type importRow struct {
	profile []byte
	lookup  []byte
	class   *classKey
}

// Import applies all rows or none (US-12). Rows whose lookup HMAC matches an
// existing student update it; missing classes are created.
func (s *Service) Import(ctx context.Context, a identity.Actor, in ImportInput) (ImportResult, error) {
	f := httpapi.Fields{}
	yearID := ""
	if in.SchoolYearID == nil {
		f.Add("school_year_id", "Required.")
	} else if yearID = strings.ToLower(*in.SchoolYearID); !validUUID(yearID) {
		f.Add("school_year_id", "Must be a UUID.")
	}
	var rows []importRow
	switch {
	case in.Rows == nil:
		f.Add("rows", "Required.")
	case len(*in.Rows) < 1 || len(*in.Rows) > MaxImportRows:
		f.Add("rows", fmt.Sprintf("Must contain 1 to %d rows.", MaxImportRows))
	default:
		seen := map[string]int{}
		for i, r := range *in.Rows {
			p := fmt.Sprintf("rows[%d].", i)
			row := importRow{
				profile: decodeProfile(f, p+"encrypted_profile", r.EncryptedProfile),
				lookup:  decodeLookup(f, p+"lookup_hmac", r.LookupHMAC),
			}
			if r.Class != nil {
				k := r.Class.normalize(f, p+"class.")
				row.class = &k
			}
			if row.lookup != nil {
				if j, dup := seen[string(row.lookup)]; dup {
					f.Add(p+"lookup_hmac", fmt.Sprintf("Same lookup HMAC as rows[%d].", j))
				} else {
					seen[string(row.lookup)] = i
				}
			}
			rows = append(rows, row)
		}
	}
	if err := f.Err(); err != nil {
		return ImportResult{}, err
	}

	var res ImportResult
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		if err := checkYear(ctx, q, a.SchoolID, yearID); err != nil {
			return err
		}
		classes := map[classKey]string{}
		for _, r := range rows {
			d := studentData{yearID: yearID, profile: r.profile, lookup: r.lookup}
			if r.class != nil {
				id, ok := classes[*r.class]
				if !ok {
					c, created, err := s.ensureClass(ctx, q, a, yearID, *r.class)
					if err != nil {
						return err
					}
					if created {
						res.ClassesCreated++
					}
					id = c.ID
					classes[*r.class] = id
				}
				d.classIDs = []string{id}
			}
			existing := ""
			if r.lookup != nil {
				st, err := q.GetStudentByLookup(ctx, sqlcdb.GetStudentByLookupParams{SchoolID: a.SchoolID, LookupHmac: r.lookup})
				switch {
				case err == nil:
					existing = st.ID
				case !store.IsNotFound(err):
					return fmt.Errorf("students: lookup: %w", err)
				}
			}
			if existing != "" {
				if err := s.updateStudent(ctx, q, a, existing, d); err != nil {
					return err
				}
				res.Updated++
				continue
			}
			if _, err := s.insertStudent(ctx, q, a, d); err != nil {
				return err
			}
			res.Created++
		}
		return s.d.Audit.Append(ctx, q, audit.Event{
			SchoolID: a.SchoolID, ActorID: a.UserID, ActorRole: a.Role, Entity: "students", Action: "imported",
			SchoolYearID: yearID, After: res,
		})
	})
	return res, err
}
