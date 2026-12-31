package apitest

// US-40: who installs and manages Scrinium (docs/specs/fetta-8.md §2.8). What
// it changes in the documents is in technical_sheet_test.go and
// initiative_dossier_test.go.

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"
)

// partnerBody is the body of PUT with the sample partner and some fields
// replaced; a nil value removes the field.
func partnerBody(changes map[string]any) map[string]any {
	p := samplePartner
	partner := map[string]any{"name": p.Name, "tax_code": p.TaxCode, "address": p.Address, "representative": p.Representative, "email": p.Email}
	maps.Copy(partner, changes)
	maps.DeleteFunc(partner, func(_ string, v any) bool { return v == nil })
	return map[string]any{"managed_by": "partner", "partner": partner}
}

// wantManagement checks what GET answers.
func (c *Client) wantManagement(want management) {
	c.t.Helper()
	if got := decodeManagement(c.t, c.Get(managementPath)); !reflect.DeepEqual(got, want) {
		c.t.Errorf("management = %+v, want %+v", got, want)
	}
}

// wantNoPartner checks that a text has none of the details of the partner.
func wantNoPartner(t *testing.T, where, text string) {
	t.Helper()
	for _, v := range samplePartner.values() {
		if strings.Contains(text, v) {
			t.Errorf("%s contains %q", where, v)
		}
	}
}

// wantManagementRow checks an audit row: who manages Scrinium and nothing else.
func (f *Fixture) wantManagementRow(row *AuditRow, managedBy string) {
	f.t.Helper()
	wantActor(f.t, row, f.UserID, "principal")
	var got map[string]any
	if err := json.Unmarshal([]byte(f.afterData(row)), &got); err != nil {
		f.t.Fatal(err)
	}
	if want := map[string]any{"managed_by": managedBy}; !reflect.DeepEqual(got, want) {
		f.t.Errorf("after_data = %v, want %v", got, want)
	}
	if !row.BeforeNull {
		wantNoPartner(f.t, "before_data", string(openEnv(f.t, f.AuditKey, row.BeforeData)))
	}
}

func TestUS40_Management(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	first := f.C.Get(managementPath)
	f.C.wantManagement(management{})
	if keys := jsonKeys(t, first.Body); string(keys["managed_by"]) != "null" || string(keys["partner"]) != "null" {
		t.Errorf("management at first = %s, want two nulls", first.Body)
	}

	steps := []management{bySchool, byPartner(samplePartner), bySchool}
	for _, m := range steps {
		f.C.setManagement(m)
		f.C.wantManagement(m)
	}
	// The details of the previous partner are deleted, not only hidden.
	for _, row := range f.E.query("SELECT * FROM school_management") {
		for _, column := range row {
			wantNoPartner(t, "the database", fmt.Sprintf("%s", column))
		}
	}

	rows := auditRowsFor(f.E.auditRows(), "school", "management_updated")
	if len(rows) != len(steps) {
		t.Fatalf("school/management_updated rows = %d, want %d", len(rows), len(steps))
	}
	for i := range rows {
		f.wantManagementRow(&rows[i], steps[i].ManagedBy)
	}
	f.wantAuditOK()
}

// With the school the partner may also be absent, not only null.
func TestUS40_ManagementWithoutPartnerKey(t *testing.T) {
	t.Parallel()
	_, c, _ := bootstrap(t)
	if got := decodeManagement(t, c.Put(managementPath, map[string]any{"managed_by": "school"})); !reflect.DeepEqual(got, bySchool) {
		t.Errorf("management = %+v, want %+v", got, bySchool)
	}
}

// What is saved, and answered, is the normal form. Lengths are in characters.
func TestUS40_ManagementNormalizesThePartner(t *testing.T) {
	t.Parallel()
	_, c, _ := bootstrap(t)
	text200, text300, email254 := repeatStr("è", 200), repeatStr("è", 300), repeatStr("a", 247)+"@b.test"
	taxCode := func(s string) techPartner {
		p := samplePartner
		p.TaxCode = s
		return p
	}
	for name, tc := range map[string]struct {
		changes map[string]any
		want    techPartner
	}{
		"spaces around": {map[string]any{"name": "  Ditta Finta ", "tax_code": " IT00000000000 ", "address": " Via Finta 2 ",
			"representative": " Ada Finta  ", "email": " ada@finta.example "},
			techPartner{"Ditta Finta", "IT00000000000", "Via Finta 2", "Ada Finta", "ada@finta.example"}},
		"tax code":          {map[string]any{"tax_code": "it 000 000 00 000"}, taxCode("IT00000000000")},
		"shortest tax code": {map[string]any{"tax_code": "a b1234 56"}, taxCode("AB123456")},
		"longest tax code":  {map[string]any{"tax_code": "abcdefgh 12345678"}, taxCode("ABCDEFGH12345678")},
		"shortest texts": {map[string]any{"name": "D", "address": "V", "representative": "A", "email": "a@b"},
			techPartner{"D", samplePartner.TaxCode, "V", "A", "a@b"}},
		"longest texts": {map[string]any{"name": text200, "address": text300, "representative": text200, "email": email254},
			techPartner{text200, samplePartner.TaxCode, text300, text200, email254}},
	} {
		if got := decodeManagement(t, c.Put(managementPath, partnerBody(tc.changes))); !reflect.DeepEqual(got, byPartner(tc.want)) {
			t.Errorf("%s: saved %+v, want %+v", name, got.Partner, tc.want)
		}
		c.wantManagement(byPartner(tc.want))
	}
}

// A refused update names the field, changes nothing and leaves no trace.
func TestUS40_ManagementErrors(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	f.C.setManagement(byPartner(samplePartner))
	seq := f.E.lastSeq()
	refused := func(field string, body any) {
		t.Run(field, func(t *testing.T) {
			wantFieldError(t, f.C.Put(managementPath, body), field)
		})
	}

	refused("managed_by", map[string]any{})
	for _, by := range []any{nil, "", "nobody", "School"} {
		refused("managed_by", map[string]any{"managed_by": by, "partner": nil})
	}
	refused("partner", map[string]any{"managed_by": "partner"})
	refused("partner", map[string]any{"managed_by": "partner", "partner": nil})
	refused("partner", map[string]any{"managed_by": "school", "partner": samplePartner})

	for field, wrong := range map[string][]any{
		"name":           {repeatStr("x", 201)},
		"tax_code":       {"1234567", "12345678901234567", "IT-0000000000", "IT0000000000À"},
		"address":        {repeatStr("x", 301)},
		"representative": {repeatStr("x", 201)},
		"email": {"assistenza.example", "@assistenza.example", "pec@", "pec@@assistenza.example", "pec@uno@assistenza.example",
			"pec uno@assistenza.example", repeatStr("a", 248) + "@b.test"},
	} {
		for _, v := range append(wrong, nil, "", "   ") {
			refused("partner."+field, partnerBody(map[string]any{field: v}))
		}
	}

	f.C.wantManagement(byPartner(samplePartner))
	if got := f.E.lastSeq(); got != seq {
		t.Errorf("refused updates wrote %d audit rows", got-seq)
	}
}

func TestUS40_ManagementAccess(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	f.wantPrincipalOnly(f.newTeacher("Adalgisa", "Bianchini"),
		apiCall{"GET", managementPath, nil}, apiCall{"PUT", managementPath, bySchool})
	f.C.wantManagement(management{})
	if n := countAudit(f.E.auditRows(), "school", "management_updated"); n != 0 {
		t.Errorf("refused requests wrote %d audit rows", n)
	}
	f.E.SetTime(f.C.session().AuthTime.Add(16 * time.Minute)) // no step-up
	f.C.setManagement(bySchool)
}
