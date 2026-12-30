package apitest

// US-29: the audit log as the principal reads it (fetta-7 §3.2).

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"
)

type auditItem struct {
	Seq        int64     `json:"seq"`
	OccurredAt time.Time `json:"occurred_at"`
	Actor      *struct {
		ID        string `json:"id"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
	} `json:"actor"`
	ActorRole    *string `json:"actor_role"`
	Entity       string  `json:"entity"`
	Action       string  `json:"action"`
	SchoolYearID *string `json:"school_year_id"`
	Content      string  `json:"content"`
	BeforeData   *string `json:"before_data"`
	AfterData    *string `json:"after_data"`
}

// auditList reads every page and checks that together they are the whole
// list, newest first.
func (c *Client) auditList(query string) []auditItem {
	c.t.Helper()
	var out []auditItem
	for p := int64(1); ; p++ {
		got := getPage[auditItem](c, auditPath+"?per_page=200&page="+itoa(p)+"&"+query)
		out = append(out, got.Items...)
		if len(got.Items) == 0 || len(out) >= got.Total {
			if len(out) != got.Total {
				c.t.Fatalf("audit %q: %d rows in the pages, total %d", query, len(out), got.Total)
			}
			break
		}
	}
	for i := 1; i < len(out); i++ {
		if out[i].Seq >= out[i-1].Seq {
			c.t.Fatalf("audit %q: seq %d after %d, want newest first", query, out[i].Seq, out[i-1].Seq)
		}
	}
	return out
}

func samePtr(a, b *string) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

func sameValue(t *testing.T, got *string, want []byte, null bool) bool {
	t.Helper()
	if null {
		return got == nil
	}
	return got != nil && bytes.Equal(unb64(t, *got), want)
}

func TestUS29_AuditListMirrorsTheTable(t *testing.T) {
	t.Parallel()
	s := newRegisterScene(t)
	wantError(t, s.E.failLogin(s.P), 401, "invalid_credentials") // no actor
	rows := s.E.auditRows()
	names := map[string][2]string{s.UserID: {s.P.FirstName, s.P.LastName}, s.Teacher.ID: {"Adalgisa", "Bianchini"}}
	got := s.C.auditList("")
	if len(got) != len(rows) {
		t.Fatalf("items = %d, table has %d rows", len(got), len(rows))
	}
	seen := map[string]int{}
	for i, item := range got {
		r := rows[len(rows)-1-i]
		if item.Seq != r.Seq || item.Entity != r.Entity || item.Action != r.Action || !samePtr(item.ActorRole, r.ActorRole) ||
			!samePtr(item.SchoolYearID, r.SchoolYearID) || item.OccurredAt.UTC().Format("2006-01-02T15:04:05.000Z") != r.OccurredAt {
			t.Errorf("item %+v differs from seq %d %s/%s", item, r.Seq, r.Entity, r.Action)
		}
		if (item.Actor == nil) != (r.ActorID == nil) {
			t.Errorf("seq %d: actor = %+v, want %v", r.Seq, item.Actor, r.ActorID)
		} else if a := item.Actor; a != nil && (a.ID != *r.ActorID || [2]string{a.FirstName, a.LastName} != names[a.ID]) {
			t.Errorf("seq %d: actor = %+v, want %v", r.Seq, *a, names[*r.ActorID])
		}
		want := "sealed"
		switch {
		case r.BeforeNull && r.AfterNull:
			want = "none"
		case r.SchoolYearID == nil:
			want = "clear"
		}
		if item.Content != want {
			t.Errorf("seq %d %s/%s: content = %q, want %q", r.Seq, r.Entity, r.Action, item.Content, want)
		}
		if !sameValue(t, item.BeforeData, r.BeforeData, r.BeforeNull) || !sameValue(t, item.AfterData, r.AfterData, r.AfterNull) {
			t.Errorf("seq %d %s/%s: the data differ from the table", r.Seq, r.Entity, r.Action)
		}
		if want == "clear" && item.AfterData != nil && !json.Valid(unb64(t, *item.AfterData)) {
			t.Errorf("seq %d %s/%s: clear data are not JSON", r.Seq, r.Entity, r.Action)
		}
		seen[item.Content]++
	}
	if seen["sealed"] == 0 || seen["clear"] == 0 {
		t.Errorf("contents = %v, want sealed rows and clear ones from before the first year", seen)
	}
	if n := s.E.lastSeq(); n != rows[len(rows)-1].Seq {
		t.Error("reading the log wrote in it")
	}
}

func TestUS29_AuditFilters(t *testing.T) {
	t.Parallel()
	s := newRegisterScene(t)
	rows := s.E.auditRows()
	for _, c := range []struct {
		query string
		keep  func(r AuditRow) bool
	}{
		{"entity=consultation", func(r AuditRow) bool { return r.Entity == "consultation" }},
		{"entity=auth", func(r AuditRow) bool { return r.Entity == "auth" }},
		{"entity=inesistente", func(AuditRow) bool { return false }},
		{"user_id=" + s.Teacher.ID, func(r AuditRow) bool { return strIs(r.ActorID, s.Teacher.ID) }},
		{"user_id=" + newUUID(t), func(AuditRow) bool { return false }},
		{"school_year_id=" + s.Year.ID, func(r AuditRow) bool { return strIs(r.SchoolYearID, s.Year.ID) }},
		{"school_year_id=" + newUUID(t), func(AuditRow) bool { return false }},
		{"entity=consultation&user_id=" + s.Teacher.ID, func(r AuditRow) bool { return r.Entity == "consultation" && strIs(r.ActorID, s.Teacher.ID) }},
		{"from=2026-12-20&to=2026-12-20", func(AuditRow) bool { return true }},
		{"from=2026-12-21", func(AuditRow) bool { return false }},
	} {
		want := map[int64]bool{}
		for _, r := range rows {
			if c.keep(r) {
				want[r.Seq] = true
			}
		}
		got := s.C.auditList(c.query)
		if len(got) != len(want) {
			t.Errorf("%s: %d rows, want %d", c.query, len(got), len(want))
		}
		for _, item := range got {
			if !want[item.Seq] {
				t.Errorf("%s: unexpected seq %d %s/%s", c.query, item.Seq, item.Entity, item.Action)
			}
		}
	}
}

func TestUS29_AuditPagesAndValidation(t *testing.T) {
	t.Parallel()
	s := newRegisterScene(t)
	total := len(s.E.auditRows())
	first := getPage[auditItem](s.C, auditPath+"?per_page=10")
	second := getPage[auditItem](s.C, auditPath+"?per_page=10&page=2")
	if len(first.Items) != 10 || first.Total != total || len(second.Items) == 0 || second.Items[0].Seq != first.Items[9].Seq-1 {
		t.Errorf("pages = %d and %d items of %d, want 10 consecutive rows of %d", len(first.Items), len(second.Items), first.Total, total)
	}
	if past := getPage[auditItem](s.C, auditPath+"?page=1000"); len(past.Items) != 0 || past.Total != total {
		t.Errorf("page past the end = %d items of %d", len(past.Items), past.Total)
	}
	bad := map[string]string{"school_year_id=abc": "school_year_id", "entity=" + repeatStr("x", 41): "entity"}
	for q, field := range commonBadFilters {
		bad[q] = field
	}
	for q, field := range bad {
		t.Run(q, func(t *testing.T) { wantFieldError(t, s.C.Get(auditPath+"?"+q), field) })
	}
	wantFieldAny(t, s.C.Get(auditPath+"?from=2026-12-21&to=2026-12-20"), "from", "to")
}

// The values of a closed year are gone for good: only the events remain.
func TestUS29_AuditOfAClosedYear(t *testing.T) {
	t.Parallel()
	s := newRegisterScene(t)
	second := s.openSecond()
	s.closeYear(s.First, nil)
	s.C.createClass(second.Year.ID, 1, "B", "")
	rows := map[int64]AuditRow{}
	for _, r := range s.E.auditRows() {
		rows[r.Seq] = r
	}
	seen := map[string]int{}
	for _, item := range s.C.auditList("") {
		r := rows[item.Seq]
		want := "none"
		switch hasData := !r.BeforeNull || !r.AfterNull; {
		case hasData && strIs(r.SchoolYearID, s.Year.ID):
			want = "destroyed"
		case hasData && strIs(r.SchoolYearID, second.Year.ID):
			want = "sealed"
		case hasData:
			want = "clear"
		}
		if item.Content != want {
			t.Errorf("seq %d %s/%s: content = %q, want %q", item.Seq, item.Entity, item.Action, item.Content, want)
		}
		if want == "destroyed" && (item.BeforeData != nil || item.AfterData != nil) {
			t.Errorf("seq %d %s/%s: data of a closed year are returned", item.Seq, item.Entity, item.Action)
		}
		seen[item.Content]++
	}
	if seen["destroyed"] == 0 || seen["sealed"] == 0 {
		t.Errorf("contents = %v, want destroyed and sealed rows", seen)
	}
}

func TestUS29_AuditOnlyForPrincipals(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	f.wantPrincipalOnly(f.newTeacher("Adalgisa", "Bianchini"), apiCall{"GET", auditPath, nil})
	f.E.SetTime(f.C.session().AuthTime.Add(16 * time.Minute))
	wantStatus(t, f.C.Get(auditPath), 200) // no step-up
}
