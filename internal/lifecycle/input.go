package lifecycle

import (
	"strings"
	"unicode/utf8"

	"github.com/onlitest/scrinium/internal/docs"
	"github.com/onlitest/scrinium/internal/envelope"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/initiatives"
	"github.com/onlitest/scrinium/internal/snapshot"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// maxReason is the length of a reason, in characters after trimming.
const maxReason = 500

// CloseInput is the body of POST /school-years/{id}/close; nil pointers are
// missing fields.
type CloseInput struct {
	Label        *string         `json:"label"`
	TargetYearID *string         `json:"target_year_id"`
	Revision     *string         `json:"revision"`
	Decisions    []DecisionInput `json:"decisions"`
}

// DecisionInput is the choice for an initiative that lasts beyond the end of
// the year.
type DecisionInput struct {
	InitiativeID string        `json:"initiative_id"`
	Action       string        `json:"action"`
	Reason       *string       `json:"reason"`
	Renewal      *RenewalInput `json:"renewal"`
}

// RenewalInput is a renewed initiative, encrypted with its new key.
type RenewalInput struct {
	KeyID              *string `json:"key_id"`
	WrappedKeyRecovery *string `json:"wrapped_key_recovery"`
	Holders            []struct {
		UserID     string  `json:"user_id"`
		WrappedKey *string `json:"wrapped_key"`
	} `json:"holders"`
	Credentials []struct {
		SourceID           string  `json:"source_id"`
		AIIDEnc            *string `json:"ai_id_enc"`
		AIIDIndex          *string `json:"ai_id_index"`
		InitialPasswordEnc *string `json:"initial_password_enc"`
	} `json:"credentials"`
}

// closing is a parsed CloseInput.
type closing struct {
	label     string
	targetID  string
	revision  string
	decisions []decision
}

// decision is a parsed DecisionInput; renewal is nil with ActionClose.
type decision struct {
	initiativeID string
	action       string
	reason       string
	renewal      *renewal
}

type renewal struct {
	field       string // path in the request
	keyID       []byte
	recovery    []byte
	holders     map[string][]byte // wrapped key by user id
	holderIDs   []string
	credentials []renewedCredential
}

type renewedCredential struct {
	sourceID string
	aiIDEnc  []byte
	index    []byte
	password []byte
}

// parse checks everything that does not depend on the database and collects
// the errors in f.
func (in CloseInput) parse(f httpapi.Fields) closing {
	var c closing
	if in.Label == nil {
		f.Add("label", "Required.")
	} else {
		c.label = *in.Label
	}
	if in.Decisions == nil {
		f.Add("decisions", "Required.")
	}
	renews := false
	keyIDs, indexes := snapshot.Unique{}, snapshot.Unique{}
	for i, x := range in.Decisions {
		d := decision{initiativeID: strings.ToLower(x.InitiativeID), action: x.Action}
		if x.Reason != nil {
			d.reason = strings.TrimSpace(*x.Reason)
		}
		if n := utf8.RuneCountInString(d.reason); n < 1 || n > maxReason {
			f.Add(snapshot.Item("decisions", i, "reason"), "Must be 1 to 500 characters.")
		}
		field := snapshot.Item("decisions", i, "renewal")
		switch x.Action {
		case docs.ActionClose:
			if x.Renewal != nil {
				f.Add(field, "Only for an initiative that continues.")
			}
		case docs.ActionExtend, docs.ActionReplace:
			renews = true
			if x.Renewal == nil {
				f.Add(field, "Required.")
			} else {
				d.renewal = x.Renewal.parse(f, field, keyIDs, indexes)
			}
		default:
			f.Add(snapshot.Item("decisions", i, "action"), "Must be close, extend or replace.")
		}
		c.decisions = append(c.decisions, d)
	}
	for name, v := range map[string]*string{"target_year_id": in.TargetYearID, "revision": in.Revision} {
		switch {
		case renews && v == nil:
			f.Add(name, "Required.")
		case !renews && v != nil:
			f.Add(name, "Only when an initiative continues.")
		}
	}
	if in.TargetYearID != nil {
		if c.targetID = *in.TargetYearID; renews && !initiatives.ValidUUID(c.targetID) {
			f.Add("target_year_id", "Must be a UUID.")
		}
	}
	if in.Revision != nil {
		c.revision = *in.Revision
	}
	return c
}

func (in RenewalInput) parse(f httpapi.Fields, field string, keyIDs, indexes snapshot.Unique) *renewal {
	r := &renewal{field: field, holders: map[string][]byte{}}
	r.keyID = snapshot.Field(f, field+".key_id", in.KeyID, snapshot.IsKeyID)
	keyIDs.Check(f, field+".key_id", r.keyID)
	r.recovery = snapshot.Field(f, field+".wrapped_key_recovery", in.WrappedKeyRecovery, envelope.ValidWrappedKey)
	for i, h := range in.Holders {
		r.holderIDs = append(r.holderIDs, h.UserID)
		r.holders[h.UserID] = snapshot.Field(f, snapshot.Item(field+".holders", i, "wrapped_key"), h.WrappedKey, envelope.ValidWrappedKey)
	}
	for i, x := range in.Credentials {
		item := func(name string) string { return snapshot.Item(field+".credentials", i, name) }
		c := renewedCredential{
			sourceID: x.SourceID,
			aiIDEnc:  snapshot.Field(f, item("ai_id_enc"), x.AIIDEnc, snapshot.SealedWith(r.keyID)),
			index:    snapshot.Field(f, item("ai_id_index"), x.AIIDIndex, snapshot.Is32),
		}
		indexes.Check(f, item("ai_id_index"), c.index)
		if x.InitialPasswordEnc != nil {
			c.password = snapshot.Field(f, item("initial_password_enc"), x.InitialPasswordEnc, snapshot.SealedWith(r.keyID))
		}
		r.credentials = append(r.credentials, c)
	}
	return r
}

// checkDecisions wants one decision for each initiative beyond the end of the
// year and no other.
func (c closing) checkDecisions(f httpapi.Fields, y sqlcdb.SchoolYear, rows []sqlcdb.ListClosingInitiativesRow) {
	missing := map[string]bool{}
	for _, r := range rows {
		if beyondEnd(r.Status, r.ExpiresOn, y) {
			missing[r.ID] = true
		}
	}
	for _, d := range c.decisions {
		if !missing[d.initiativeID] {
			f.Add("decisions", "One for each initiative that lasts beyond the end of the year, and no other.")
			return
		}
		delete(missing, d.initiativeID)
	}
	if len(missing) > 0 {
		f.Add("decisions", "One for each initiative that lasts beyond the end of the year, and no other.")
	}
}

// renewed returns the ids of the initiatives that continue.
func (c closing) renewed() []string {
	var ids []string
	for _, d := range c.decisions {
		if d.renewal != nil {
			ids = append(ids, d.initiativeID)
		}
	}
	return ids
}

// check compares a renewal with the initiative it comes from.
func (d decision) check(f httpapi.Fields, src source) {
	r := d.renewal
	var want, got []string
	for _, h := range src.holders {
		want = append(want, h.ID)
	}
	snapshot.SameIDs(f, r.field+".holders", want, r.holderIDs)
	want = nil
	hasPassword := map[string]bool{}
	for _, c := range src.credentials {
		want = append(want, c.ID)
		hasPassword[c.ID] = c.InitialPasswordEnc != nil
		if d.action == docs.ActionReplace {
			hasPassword[c.ID] = src.row.RequiresInitialPassword
		}
	}
	for i, c := range r.credentials {
		got = append(got, c.sourceID)
		if hasPassword[c.sourceID] != (c.password != nil) {
			f.Add(snapshot.Item(r.field+".credentials", i, "initial_password_enc"), "Present if and only if the credential has an initial password.")
		}
	}
	snapshot.SameIDs(f, r.field+".credentials", want, got)
}
