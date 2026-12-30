package apitest

// US-29: the register of the consultations (fetta-7 §3.2).

import (
	"net/url"
	"slices"
	"testing"
	"time"
)

func (c *Client) consultationList(yearID string, params ...string) page[consultationItem] {
	c.t.Helper()
	path := consultationsOf(yearID)
	for _, p := range params {
		path += "&" + p
	}
	return getPage[consultationItem](c, path)
}

// wantRow compares an item with the consultation that was made.
func (s *registerScene) wantRow(got consultationItem, want expectedRow) {
	s.t.Helper()
	opt := func(p *string, want string) bool { return want == "" && p == nil || strIs(p, want) }
	first, last, role, name := s.P.FirstName, s.P.LastName, "principal", map[string]string{s.Math.ID: s.Math.Name, s.Langs.ID: s.Langs.Name}
	if want.UserID == s.Teacher.ID {
		first, last, role = "Adalgisa", "Bianchini", "teacher"
	}
	if got.User.ID != want.UserID || got.User.FirstName != first || got.User.LastName != last || got.User.Role != role {
		s.t.Errorf("user = %+v, want %s %s (%s)", got.User, first, last, role)
	}
	if want.InitiativeID == "" && got.Initiative != nil ||
		want.InitiativeID != "" && (got.Initiative == nil || got.Initiative.ID != want.InitiativeID || got.Initiative.Name != name[want.InitiativeID]) {
		s.t.Errorf("initiative = %+v, want %q", got.Initiative, name[want.InitiativeID])
	}
	if got.Operation != want.Operation || got.Outcome != want.Outcome || got.CredentialCount != want.Count ||
		!opt(got.Reason, want.Reason) || !opt(got.DenialCause, want.Cause) || absDur(got.OccurredAt.Sub(want.At)) > time.Second {
		s.t.Errorf("consultation = %+v, want %+v", got, want)
	}
	if got.HasNote != (want.Note != "") || (got.NoteEnc != nil) != (want.Note != "") {
		s.t.Errorf("%s: has_note = %v, note_enc present = %v, want %v", want.Operation, got.HasNote, got.NoteEnc != nil, want.Note != "")
	} else if want.Note != "" && string(openEnv(s.t, s.AuditKey, unb64(s.t, *got.NoteEnc))) != want.Note {
		s.t.Errorf("%s: note_enc does not open to the note", want.Operation)
	}
	if got.Device == nil || *got.Device == "" {
		s.t.Errorf("%s: no device", want.Operation)
	}
}

func TestUS29_ConsultationsNewestFirst(t *testing.T) {
	t.Parallel()
	s := newRegisterScene(t)
	seq := s.E.lastSeq()
	got := s.C.consultationList(s.Year.ID)
	if got.Total != len(s.Rows) || len(got.Items) != len(s.Rows) {
		t.Fatalf("items = %d, total = %d, want %d", len(got.Items), got.Total, len(s.Rows))
	}
	for i, item := range got.Items {
		s.wantRow(item, s.Rows[len(s.Rows)-1-i])
	}
	if now := s.E.lastSeq(); now != seq {
		t.Errorf("reading the register wrote %d audit rows", now-seq)
	}
	// Nothing about students, whose names the server does not know, nor about
	// the credentials involved.
	assertNoPseudonymFields(t, s.C.Log[len(s.C.Log)-1].Body)
}

func TestUS29_ConsultationFilters(t *testing.T) {
	t.Parallel()
	s := newRegisterScene(t)
	for _, c := range []struct {
		params []string
		want   []int // indexes in s.Rows, newest first
	}{
		{[]string{"user_id=" + s.UserID}, []int{6, 1, 0}},
		{[]string{"user_id=" + s.Teacher.ID}, []int{5, 4, 3, 2}},
		{[]string{"user_id=" + newUUID(t)}, nil},
		{[]string{"initiative_id=" + s.Math.ID}, []int{3, 2, 1, 0}},
		{[]string{"initiative_id=" + s.Langs.ID}, []int{6, 5}},
		{[]string{"initiative_id=" + newUUID(t)}, nil},
		{[]string{"operation=export"}, []int{6, 0}},
		{[]string{"operation=print"}, []int{1}},
		{[]string{"operation=read"}, []int{5, 4}},
		{[]string{"operation=reidentify"}, []int{3, 2}},
		{[]string{"outcome=allowed"}, []int{6, 2, 1, 0}},
		{[]string{"outcome=denied"}, []int{5, 4}},
		{[]string{"outcome=not_found"}, []int{3}},
		{[]string{"reason=audit"}, []int{6, 5}},
		{[]string{"reason=credential_delivery"}, []int{1}},
		{[]string{"reason=audit", "outcome=allowed", "user_id=" + s.UserID, "operation=export", "initiative_id=" + s.Langs.ID}, []int{6}},
		{[]string{"operation=print", "outcome=denied"}, nil},
		{[]string{"from=2026-12-20", "to=2026-12-20"}, []int{6, 5, 4, 3, 2, 1, 0}},
		{[]string{"to=2026-12-19"}, nil},
		{[]string{"from=2026-12-21"}, nil},
	} {
		got := s.C.consultationList(s.Year.ID, c.params...)
		var idx []int
		for _, item := range got.Items {
			idx = append(idx, slices.IndexFunc(s.Rows, func(r expectedRow) bool { return absDur(r.At.Sub(item.OccurredAt)) < time.Second }))
		}
		if !slices.Equal(idx, c.want) || got.Total != len(c.want) {
			t.Errorf("%v: rows %v, total %d, want %v", c.params, idx, got.Total, c.want)
		}
	}
	// The year is always a filter.
	second := s.openSecond()
	if got := s.C.consultationList(second.Year.ID); got.Total != 0 || len(got.Items) != 0 {
		t.Errorf("consultations of the new year = %+v, want none", got)
	}
}

// legacyReset stores another password reset as the first versions did, with
// operation read, right after the newest consultation, which must be a reset.
// It returns its id. It has no audit row: do not verify the integrity.
func (e *Env) legacyReset() string {
	e.t.Helper()
	const columns = `school_id, school_year_id, initiative_id, user_id, reason, note_enc, outcome,
		credential_count, denial_cause, device`
	id := newUUID(e.t)
	e.exec(sqlChange(`INSERT INTO consultation (id, occurred_at, operation, `+columns+`)
		SELECT ?, occurred_at + 1, 'read', `+columns+` FROM consultation
		WHERE id = (SELECT id FROM consultation ORDER BY occurred_at DESC, rowid DESC LIMIT 1)
			AND operation = 'password' AND reason = 'credential_delivery'`, id))
	return id
}

// resetPassword adds a new password for the first credential of Math.
func (s *registerScene) resetPassword() expectedRow {
	s.t.Helper()
	wantStatus(s.t, s.C.Post(credPath(s.Math.Secrets[0].ID)+"/password", pwdBody(s.t, s.Math.K.Key, genPassword(s.t))), 204)
	return expectedRow{At: s.E.Now(), UserID: s.UserID, InitiativeID: s.Math.ID, Operation: "password",
		Reason: "credential_delivery", Outcome: "allowed", Count: 1}
}

// A new password is not a lookup, not even in the rows of the first versions,
// which have operation read and reason credential_delivery.
func TestUS29_PasswordResetsAreNotReads(t *testing.T) {
	t.Parallel()
	s := newRegisterScene(t)
	reset := s.resetPassword()
	s.wantVerified(0, 0)
	legacy := s.E.legacyReset()

	total := len(s.Rows) + 2
	all := s.C.consultationList(s.Year.ID)
	if all.Total != total || len(all.Items) != total {
		t.Fatalf("items = %d, total = %d, want %d", len(all.Items), all.Total, total)
	}
	if all.Items[0].ID != legacy {
		t.Fatalf("newest consultation = %+v, want the legacy row %s", all.Items[0], legacy)
	}
	s.wantRow(all.Items[0], reset)
	s.wantRow(all.Items[1], reset)
	current := all.Items[1].ID
	ids := []string{legacy, current}
	reads := []string{all.Items[total-1-5].ID, all.Items[total-1-4].ID} // the lookups of a student in s.Rows

	for _, c := range []struct {
		params []string
		want   []string
	}{
		{[]string{"operation=password"}, ids},
		{[]string{"operation=password", "reason=credential_delivery"}, ids},
		{[]string{"operation=password", "outcome=allowed", "user_id=" + s.UserID, "initiative_id=" + s.Math.ID}, ids},
		{[]string{"operation=password", "reason=audit"}, nil},
		{[]string{"operation=password", "initiative_id=" + s.Langs.ID}, nil},
		{[]string{"operation=read"}, reads},
		{[]string{"operation=read", "reason=audit"}, reads[:1]},
		{[]string{"operation=read", "reason=credential_delivery"}, nil},
		{[]string{"operation=read", "user_id=" + s.UserID}, nil},
	} {
		got := s.C.consultationList(s.Year.ID, c.params...)
		var found []string
		for _, item := range got.Items {
			found = append(found, item.ID)
		}
		if !slices.Equal(found, c.want) || got.Total != len(c.want) {
			t.Errorf("%v: ids %v, total %d, want %v", c.params, found, got.Total, c.want)
		}
	}

	// The stored rows stay as they were written.
	for id, want := range map[string]string{legacy: "read", current: "password"} {
		if got := asText(s.E.query("SELECT operation FROM consultation WHERE id = ?", id)[0][0]); got != want {
			t.Errorf("stored operation = %q, want %q", got, want)
		}
	}
}

// The dates are days of Europe/Rome, both included, in winter and in summer.
func TestUS29_ConsultationDatesAreRomeDays(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	ini := f.inYear(f.First, "Tutor di matematica", "2027-06-30", f.addStudents("Rossini"))
	var at []time.Time
	for _, s := range []string{
		"2026-12-31T22:59:59Z", "2026-12-31T23:00:00Z", // midnight in Rome, UTC+1
		"2027-01-01T22:59:59Z", "2027-01-01T23:00:00Z",
		"2027-03-31T21:59:59Z", "2027-03-31T22:00:00Z", // midnight in Rome, UTC+2
	} {
		tm, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		f.relogin(tm)
		if !f.E.Now().Equal(tm) {
			t.Fatalf("the login moved the clock to %s", f.E.Now())
		}
		f.exportOK(ini.ID, map[string]any{"reason": "audit"})
		at = append(at, tm)
	}
	for _, c := range []struct {
		query string
		want  []int
	}{
		{"from=2027-01-01&to=2027-01-01", []int{2, 1}},
		{"to=2026-12-31", []int{0}},
		{"from=2027-01-02&to=2027-03-31", []int{4, 3}},
		{"from=2027-04-01", []int{5}},
		{"from=2026-12-31&to=2027-04-01", []int{5, 4, 3, 2, 1, 0}},
	} {
		var got []int
		for _, item := range f.C.consultationList(f.Year.ID, c.query).Items {
			got = append(got, slices.IndexFunc(at, item.OccurredAt.Equal))
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: rows %v, want %v", c.query, got, c.want)
		}
	}
	// The audit log follows the same days: one login and one consultation each.
	for query, want := range map[string]int{"from=2027-01-01&to=2027-01-01": 4, "from=2027-04-01": 2, "from=2027-04-02": 0} {
		if got := getPage[auditItem](f.C, auditPath+"?"+query).Total; got != want {
			t.Errorf("audit rows with %s = %d, want %d", query, got, want)
		}
	}
}

func TestUS29_ConsultationPages(t *testing.T) {
	t.Parallel()
	s := newRegisterScene(t)
	s.E.copyConsultation(53)
	total := len(s.Rows) + 53
	if got := s.C.consultationList(s.Year.ID); len(got.Items) != 50 || got.Total != total {
		t.Errorf("default page = %d items of %d, want 50 of %d", len(got.Items), got.Total, total)
	}
	all := s.C.consultationList(s.Year.ID, "per_page=200").Items
	var paged []consultationItem
	for _, p := range []string{"page=1", "page=2", "page=3", "page=4"} {
		got := s.C.consultationList(s.Year.ID, p, "per_page=25")
		if got.Total != total {
			t.Errorf("%s: total = %d, want %d", p, got.Total, total)
		}
		paged = append(paged, got.Items...)
	}
	if len(all) != total || len(paged) != total {
		t.Fatalf("rows = %d in one page and %d in four, want %d", len(all), len(paged), total)
	}
	for i := range all {
		if all[i].ID != paged[i].ID {
			t.Fatalf("row %d differs between the pages", i)
		}
	}
}

// commonBadFilters are the invalid parameters of both lists, with the field
// that the answer must name.
var commonBadFilters = map[string]string{
	"page=0": "page", "page=-1": "page", "page=uno": "page",
	"per_page=9": "per_page", "per_page=201": "per_page", "per_page=x": "per_page",
	"user_id=abc":     "user_id",
	"from=2026-13-01": "from", "from=01/12/2026": "from", "from=2027-02-29": "from",
	"to=ieri": "to", "to=2026-12-20T10:00:00Z": "to",
}

func TestUS29_ConsultationValidation(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	bad := map[string]string{
		"initiative_id=abc": "initiative_id", "operation=delete": "operation",
		"outcome=forse": "outcome", "reason=curiosity": "reason",
	}
	for q, field := range commonBadFilters {
		bad[q] = field
	}
	for q, field := range bad {
		t.Run(q, func(t *testing.T) { wantFieldError(t, f.C.Get(consultationsOf(f.Year.ID)+"&"+q), field) })
	}
	wantFieldAny(t, f.C.Get(consultationsOf(f.Year.ID)+"&from=2026-12-21&to=2026-12-20"), "from", "to")
	wantFieldError(t, f.C.Get(consultationsPath), "school_year_id")
	wantFieldError(t, f.C.Get(consultationsOf("abc")), "school_year_id")
	wantError(t, f.C.Get(consultationsOf(newUUID(t))), 404, "not_found")
	for _, q := range []string{"per_page=10", "per_page=200", "page=99", "from=2026-12-20&to=2026-12-20"} {
		if got := f.C.consultationList(f.Year.ID, q); len(got.Items) != 0 || got.Total != 0 {
			t.Errorf("%s = %+v, want an empty list", q, got)
		}
	}
}

// After the closing the register stays, but the notes cannot be read.
func TestUS29_ConsultationsOfAClosedYear(t *testing.T) {
	t.Parallel()
	s := newRegisterScene(t)
	s.closeYear(s.First, nil)
	got := s.C.consultationList(s.Year.ID)
	if got.Total != len(s.Rows) || len(got.Items) != len(s.Rows) {
		t.Fatalf("items = %d, total = %d, want %d", len(got.Items), got.Total, len(s.Rows))
	}
	for i, item := range got.Items {
		want := s.Rows[len(s.Rows)-1-i]
		if item.HasNote != (want.Note != "") || item.NoteEnc != nil {
			t.Errorf("%s: has_note = %v, note_enc = %v, want %v and null", want.Operation, item.HasNote, item.NoteEnc, want.Note != "")
		}
		if item.User.ID != want.UserID || item.Outcome != want.Outcome || item.CredentialCount != want.Count {
			t.Errorf("consultation = %+v, want %+v", item, want)
		}
	}
}

func TestUS29_ConsultationsOnlyForPrincipals(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	f.wantPrincipalOnly(tc, apiCall{"GET", consultationsOf(f.Year.ID), nil})
	// Reading needs no step-up.
	f.E.SetTime(f.C.session().AuthTime.Add(16 * time.Minute))
	q := url.Values{"school_year_id": {f.Year.ID}}
	wantStatus(t, f.C.Get(consultationsPath+"?"+q.Encode()), 200)
}
