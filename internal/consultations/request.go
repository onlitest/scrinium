package consultations

import (
	"fmt"
	"strings"

	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/initiatives"
)

// Kinds of lookup.
const (
	KindPseudonym = "pseudonym" // from the pseudonym to the student (US-26)
	KindStudent   = "student"   // from the student to the pseudonym (US-27)
)

// MaxLookups bounds the indexes of a pseudonym lookup.
const MaxLookups = 200

const indexSize = 32

var lookupReasons = map[string]bool{ReasonTeachingSupport: true, ReasonSecurity: true, ReasonAudit: true}

// LookupItem is the index of the searched pseudonym for one initiative.
type LookupItem struct {
	InitiativeID *string `json:"initiative_id"`
	AiIDIndex    *string `json:"ai_id_index"`
}

// LookupInput is the body of POST /consultations; nil is missing. Reason
// accepts any JSON value, so that a wrong type counts as a missing reason.
type LookupInput struct {
	Kind         *string       `json:"kind"`
	Reason       any           `json:"reason"`
	Note         *string       `json:"note"`
	Lookups      *[]LookupItem `json:"lookups"`
	InitiativeID *string       `json:"initiative_id"`
	StudentID    *string       `json:"student_id"`
}

// target is one initiative to search in; index is nil for a student lookup.
type target struct {
	initiativeID string
	index        []byte
}

// request is a parsed lookup. Every valid part is available even when form
// reports an error, because a denied attempt records what it can.
type request struct {
	operation string
	reason    string // "" when missing or not allowed
	note      string
	targets   []target
	studentID string
	form      error // shape errors, the reason excluded
}

func parse(in LookupInput) request {
	f := httpapi.Fields{}
	// An unknown kind is recorded as the most sensitive operation.
	req := request{operation: OpReidentify, note: Note(f, in.Note)}
	if r, ok := in.Reason.(string); ok && lookupReasons[r] {
		req.reason = r
	}
	switch {
	case in.Kind != nil && *in.Kind == KindPseudonym:
		req.targets = parseLookups(f, in.Lookups)
	case in.Kind != nil && *in.Kind == KindStudent:
		req.operation = OpRead
		req.studentID = parseID(f, "student_id", in.StudentID)
		if id := parseID(f, "initiative_id", in.InitiativeID); id != "" {
			req.targets = []target{{initiativeID: id}}
		}
	default:
		f.Add("kind", "Must be pseudonym or student.")
	}
	req.form = f.Err()
	return req
}

func parseLookups(f httpapi.Fields, items *[]LookupItem) []target {
	if items == nil || len(*items) == 0 || len(*items) > MaxLookups {
		f.Add("lookups", fmt.Sprintf("Must contain 1 to %d elements.", MaxLookups))
		return nil
	}
	out := make([]target, 0, len(*items))
	for i, it := range *items {
		p := fmt.Sprintf("lookups[%d].", i)
		t := target{initiativeID: parseID(f, p+"initiative_id", it.InitiativeID)}
		if it.AiIDIndex == nil {
			f.Add(p+"ai_id_index", "Required.")
		} else if b, ok := httpapi.FromB64(*it.AiIDIndex); !ok || len(b) != indexSize {
			f.Add(p+"ai_id_index", "Must be 32 bytes in base64url.")
		} else {
			t.index = b
		}
		if t.initiativeID != "" {
			out = append(out, t)
		}
	}
	return out
}

// parseID validates a required UUID; "" when it is not valid.
func parseID(f httpapi.Fields, name string, v *string) string {
	if v == nil {
		f.Add(name, "Required.")
		return ""
	}
	id := strings.ToLower(*v)
	if !initiatives.ValidUUID(id) {
		f.Add(name, "Must be a UUID.")
		return ""
	}
	return id
}
