package apitest

// US-42: what an export contains according to its scope, and the counts that
// follow (docs/specs/modelli-iniziativa.md §6.1, §6.2, §8).

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

const withdrawalReason = "platform_withdrawal"

// scopeBody is a valid export request; scope "" leaves the field out.
func scopeBody(scope string) map[string]any {
	b := map[string]any{"reason": "platform_provisioning"}
	if scope != "" {
		b["scope"] = scope
	}
	if scope == "withdraw" || scope == "withdraw_all" {
		b["reason"] = withdrawalReason
	}
	return b
}

// wantExportCounts checks the three counts of the exports.
func (f *Fixture) wantExportCounts(when, iniID string, toExport, toWithdraw, withdrawable int) {
	f.t.Helper()
	got := f.getInitiative(iniID).CredentialCounts
	for k, want := range map[string]int{"to_export": toExport, "to_withdraw": toWithdraw, "withdrawable": withdrawable} {
		if n, ok := got[k]; !ok || n != want {
			f.t.Errorf("%s: credential_counts[%s] = %d (present: %v), want %d", when, k, n, ok, want)
		}
	}
}

// wantScope exports with scope and checks rows and consultation. Passwords are
// those of want, or null in the withdrawal scopes.
func (f *Fixture) wantScope(when, iniID string, k *InitKeys, scope string, want ...*CredSecret) {
	f.t.Helper()
	before := len(f.E.consultations())
	recorded := countAudit(f.E.auditRows(), "consultation", "recorded")
	body := scopeBody(scope)
	r := f.C.Post(exportPath(iniID), body)
	d := decodeData(f.t, r)
	if len(d.Rows) != len(want) {
		f.t.Fatalf("%s: %q rows = %d, want %d", when, scope, len(d.Rows), len(want))
	}
	if len(want) == 0 {
		if rows := jsonKeys(f.t, r.Body)["rows"]; string(bytes.TrimSpace(rows)) != "[]" {
			f.t.Errorf("%s: rows = %s, want []", when, rows)
		}
		if d.ConsultationID != nil {
			f.t.Errorf("%s: consultation_id = %q, want null", when, *d.ConsultationID)
		}
		if n := len(f.E.consultations()); n != before {
			f.t.Errorf("%s: an empty export recorded a consultation", when)
		}
		if n := countAudit(f.E.auditRows(), "consultation", "recorded"); n != recorded {
			f.t.Errorf("%s: an empty export wrote consultation/recorded", when)
		}
		return
	}

	if bytes.Contains(r.Body, []byte("student_id")) {
		f.t.Errorf("%s: the rows contain student_id", when)
	}
	withdrawal := body["reason"] == withdrawalReason
	rows := map[string]DataRow{}
	for _, row := range d.Rows {
		rows[row.CredentialID] = row
	}
	var ids []string
	for i, s := range want {
		ids = append(ids, s.ID)
		row, ok := rows[s.ID]
		if !ok {
			f.t.Errorf("%s: %q lacks credential %d", when, scope, i)
			continue
		}
		if !bytes.Equal(openEnv(f.t, k.Key, unb64(f.t, row.AiIDEnc)), s.Raw) {
			f.t.Errorf("%s: credential %d does not open to its pseudonym", when, i)
		}
		switch {
		case withdrawal || s.Password == "":
			if row.InitialPasswordEnc != nil {
				f.t.Errorf("%s: credential %d has a password, want null", when, i)
			}
		case row.InitialPasswordEnc == nil:
			f.t.Errorf("%s: credential %d has no password", when, i)
		case string(openEnv(f.t, k.Key, unb64(f.t, *row.InitialPasswordEnc))) != s.Password:
			f.t.Errorf("%s: credential %d has another password", when, i)
		}
	}
	// The field is there even when it is null.
	var raw struct {
		Rows []map[string]json.RawMessage `json:"rows"`
	}
	r.JSON(f.t, &raw)
	for _, row := range raw.Rows {
		if _, ok := row["initial_password_enc"]; !ok {
			f.t.Errorf("%s: a row lacks initial_password_enc", when)
		}
	}

	if d.ConsultationID == nil {
		f.t.Fatalf("%s: export without consultation_id", when)
	}
	if n := len(f.E.consultations()); n != before+1 {
		f.t.Errorf("%s: %d new consultations, want 1", when, n-before)
	}
	c := f.consultationByID(*d.ConsultationID)
	if c.Operation != "export" || c.Reason != body["reason"] || c.InitiativeID != iniID || c.UserID != f.UserID ||
		c.Outcome != "allowed" || c.CredentialCount != int64(len(want)) {
		f.t.Errorf("%s: consultation = %+v", when, c)
	}
	f.wantConsultationHMACs(c.ID, ids)
	if n := countAudit(f.E.auditRows(), "consultation", "recorded"); n != recorded+1 {
		f.t.Errorf("%s: consultation/recorded rows = %d, want %d", when, n, recorded+1)
	}
}

// resetPassword gives s a new initial password.
func (f *Fixture) resetPassword(k *InitKeys, s *CredSecret) {
	f.t.Helper()
	s.Password = genPassword(f.t)
	wantStatus(f.t, f.C.Post(credPath(s.ID)+"/password", pwdBody(f.t, k.Key, s.Password)), http.StatusNoContent)
}

// replaceCred replaces s and returns the new credential.
func (f *Fixture) replaceCred(k *InitKeys, s *CredSecret) *CredSecret {
	f.t.Helper()
	body, n := k.credInput(f.t, s.StudentID, s.Password != "")
	delete(body, "student_id")
	r := f.C.Post(credPath(s.ID)+"/replace", body)
	wantStatus(f.t, r, http.StatusCreated)
	var out struct {
		ID string `json:"id"`
	}
	r.JSON(f.t, &out)
	if out.ID == "" {
		f.t.Fatalf("replace without id: %s", r.Body)
	}
	n.ID = out.ID
	return n
}

// eachTemplate runs a test on an initiative from the template and on one
// without: the scopes are the same for both.
func eachTemplate(t *testing.T, run func(t *testing.T, mods ...func(map[string]any))) {
	t.Helper()
	t.Run("google-workspace", func(t *testing.T) {
		t.Parallel()
		run(t, fromGoogle(googleParams()))
	})
	t.Run("no template", func(t *testing.T) {
		t.Parallel()
		run(t)
	})
}

func TestUS42_ExportNewAndAll(t *testing.T) {
	t.Parallel()
	eachTemplate(t, func(t *testing.T, mods ...func(map[string]any)) {
		f := newFixture(t)
		ini, k := f.createInitiative(mods...)
		other, ko := f.createInitiative(append(mods, withField("name", "Altra iniziativa"))...)
		students := f.newStudents(3)
		f.wantExportCounts("empty", ini.ID, 0, 0, 0)
		f.wantScope("empty", ini.ID, k, "new")

		s := f.generate(ini, k, students[:2]...)
		so := f.generate(other, ko, students[0])
		f.wantExportCounts("generated", ini.ID, 2, 0, 0)
		// Printing is not exporting.
		f.printOK(ini.ID, []string{s[0].ID}, "")
		f.wantExportCounts("printed", ini.ID, 2, 0, 0)
		f.wantScope("first file", ini.ID, k, "new", s...)
		f.wantExportCounts("first file", ini.ID, 0, 0, 0)
		f.wantScope("nothing new", ini.ID, k, "new")

		s = append(s, f.generate(ini, k, students[2])...)
		f.wantExportCounts("one more", ini.ID, 1, 0, 0)
		f.wantScope("one more", ini.ID, k, "new", s[2])
		f.wantScope("nothing new again", ini.ID, k, "new")

		// A new password puts the account back.
		f.resetPassword(k, s[0])
		f.wantExportCounts("new password", ini.ID, 1, 0, 0)
		f.wantScope("new password", ini.ID, k, "new", s[0])
		f.wantExportCounts("new password exported", ini.ID, 0, 0, 0)

		// all does not depend on what was exported.
		f.wantScope("everything", ini.ID, k, "all", s...)
		f.wantScope("everything again", ini.ID, k, "all", s...)

		// The other initiative is untouched.
		f.wantExportCounts("other initiative", other.ID, 1, 0, 0)
		f.wantScope("other initiative", other.ID, ko, "new", so...)
	})
}

// all, also as the default, counts as an export like new.
func TestUS42_ExportAllMarksAsExported(t *testing.T) {
	t.Parallel()
	for _, scope := range []string{"", "all"} {
		t.Run("scope "+scope, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			ini, k := f.createInitiative()
			s := f.generate(ini, k, f.newStudents(2)...)
			f.wantScope("all", ini.ID, k, scope, s...)
			f.wantExportCounts("all", ini.ID, 0, 0, 0)
			f.wantScope("nothing new", ini.ID, k, "new")
			f.revoke(s[0].ID, "Prova")
			f.wantExportCounts("revoked", ini.ID, 0, 1, 1)
		})
	}
}

func TestUS42_ExportScopesWithoutPasswords(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative(withoutPassword())
	s := f.generate(ini, k, f.newStudents(2)...)
	f.wantScope("new", ini.ID, k, "new", s...)
	f.wantScope("nothing new", ini.ID, k, "new")
	f.revoke(s[0].ID, "Prova")
	f.wantScope("withdraw", ini.ID, k, "withdraw", s[0])
}

func TestUS42_Withdrawal(t *testing.T) {
	t.Parallel()
	eachTemplate(t, func(t *testing.T, mods ...func(map[string]any)) {
		f := newFixture(t)
		ini, k := f.createInitiative(mods...)
		students := f.newStudents(5)
		s := f.generate(ini, k, students[:4]...)
		f.wantScope("nothing to withdraw", ini.ID, k, "withdraw")
		f.wantScope("nothing to withdraw", ini.ID, k, "withdraw_all")

		// Never exported: the platform has no such account.
		f.revoke(s[3].ID, "Mai esportata")
		f.wantExportCounts("revoked before any export", ini.ID, 3, 0, 0)
		f.wantScope("revoked before any export", ini.ID, k, "withdraw")
		f.wantScope("revoked before any export", ini.ID, k, "withdraw_all")

		f.wantScope("first file", ini.ID, k, "new", s[:3]...)
		f.wantExportCounts("first file", ini.ID, 0, 0, 0)
		late := f.generate(ini, k, students[4])[0]

		// Revoked and replaced; a new password not yet exported does not
		// change that the account exists.
		f.resetPassword(k, s[0])
		f.wantExportCounts("new password", ini.ID, 2, 0, 0)
		f.revoke(s[0].ID, "Uscita dal progetto")
		f.wantExportCounts("revoked", ini.ID, 1, 1, 1)
		repl := f.replaceCred(k, s[1])
		f.wantExportCounts("replaced", ini.ID, 2, 2, 2)

		f.wantScope("withdraw", ini.ID, k, "withdraw", s[0], s[1])
		f.wantExportCounts("withdrawn", ini.ID, 2, 0, 2)
		f.wantScope("withdraw again", ini.ID, k, "withdraw")
		f.wantScope("lost file", ini.ID, k, "withdraw_all", s[0], s[1])
		f.wantExportCounts("lost file", ini.ID, 2, 0, 2)
		// Withdrawing does not export the active ones, nor the other way round.
		f.wantScope("new ones", ini.ID, k, "new", repl, late)
		f.wantExportCounts("new ones", ini.ID, 0, 0, 2)

		// withdraw_all marks the rows as well.
		f.revoke(late.ID, "Prova")
		f.wantExportCounts("one more revoked", ini.ID, 0, 1, 3)
		f.wantScope("withdraw_all", ini.ID, k, "withdraw_all", s[0], s[1], late)
		f.wantExportCounts("withdraw_all", ini.ID, 0, 0, 3)
		f.wantScope("nothing left", ini.ID, k, "withdraw")

		// Expired: the last two accounts still active.
		f.relogin(time.Date(2027, 7, 5, 9, 0, 0, 0, time.UTC))
		if got := f.getInitiative(ini.ID); got.Status != "expired" {
			t.Fatalf("status = %s, want expired", got.Status)
		}
		f.wantExportCounts("expired", ini.ID, 0, 2, 5)
		for _, scope := range []string{"", "all", "new"} {
			wantError(t, f.C.Post(exportPath(ini.ID), scopeBody(scope)), http.StatusConflict, "initiative_not_active")
		}
		f.wantScope("expired", ini.ID, k, "withdraw", s[2], repl)
		f.wantExportCounts("expired and withdrawn", ini.ID, 0, 0, 5)
		f.wantScope("expired, all", ini.ID, k, "withdraw_all", s[0], s[1], s[2], late, repl)
		f.wantAuditOK()
	})
}

// An expired credential never exported is not on the platform.
func TestUS42_ExpiredWithoutExport(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	f.generate(ini, k, f.newStudents(1)...)
	f.relogin(time.Date(2027, 7, 5, 9, 0, 0, 0, time.UTC))
	f.wantExportCounts("expired", ini.ID, 0, 0, 0)
	f.wantScope("expired", ini.ID, k, "withdraw")
	f.wantScope("expired", ini.ID, k, "withdraw_all")
}

func TestUS42_SuspendedInitiativeExportsNothing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	students := f.newStudents(3)
	s := f.generate(ini, k, students[:2]...)
	f.wantScope("before", ini.ID, k, "new", s...)
	f.revoke(s[0].ID, "Prova")
	pending := f.generate(ini, k, students[2])[0]
	f.suspend(ini.ID)
	n := len(f.E.consultations())
	for _, scope := range []string{"", "all", "new", "withdraw", "withdraw_all"} {
		wantError(t, f.C.Post(exportPath(ini.ID), scopeBody(scope)), http.StatusConflict, "initiative_not_active")
	}
	if got := len(f.E.consultations()); got != n {
		t.Errorf("%d consultations recorded by refused exports", got-n)
	}
	// No credential is active; the revoked one is as it was.
	f.wantExportCounts("suspended", ini.ID, 0, 1, 1)
	// The validation comes before the status.
	bad := scopeBody("withdraw")
	bad["reason"] = "audit"
	wantOnlyField(t, f.C.Post(exportPath(ini.ID), bad), "reason")

	f.resume(ini.ID)
	f.wantExportCounts("resumed", ini.ID, 1, 1, 1)
	f.wantScope("resumed", ini.ID, k, "new", pending)
	f.wantScope("resumed", ini.ID, k, "withdraw", s[0])
}

func TestUS42_ExportScopeAndReasonValidation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	s := f.generate(ini, k, f.newStudents(3)...)
	f.wantScope("setup", ini.ID, k, "new", s[:3]...)
	f.revoke(s[0].ID, "Prova")
	f.resetPassword(k, s[1])
	n := len(f.E.consultations())

	refuse := func(field string, body map[string]any) {
		t.Helper()
		wantOnlyField(t, f.C.Post(exportPath(ini.ID), body), field)
	}
	for _, scope := range []any{"altro", "ALL", "New", "withdraw-all", " all", 3} {
		refuse("scope", map[string]any{"reason": "audit", "scope": scope})
	}
	for _, scope := range []string{"withdraw", "withdraw_all"} {
		for _, reason := range []string{"platform_provisioning", "security", "audit", "credential_delivery", "teaching_support", "altro", ""} {
			refuse("reason", map[string]any{"reason": reason, "scope": scope})
		}
		refuse("reason", map[string]any{"scope": scope})
		long := scopeBody(scope)
		long["note"] = repeatStr("n", 501)
		refuse("note", long)
	}
	refuse("reason", map[string]any{"reason": withdrawalReason})
	for _, scope := range []string{"all", "new"} {
		for _, reason := range []string{withdrawalReason, "credential_delivery", "teaching_support", "altro"} {
			refuse("reason", map[string]any{"reason": reason, "scope": scope})
		}
	}
	if got := len(f.E.consultations()); got != n {
		t.Errorf("%d consultations recorded by refused exports", got-n)
	}
	f.wantExportCounts("after refused exports", ini.ID, 1, 1, 1)

	// The other reasons are fine with new, and all of them with a note.
	for _, reason := range []string{"security", "audit", "platform_provisioning"} {
		f.resetPassword(k, s[1])
		d := f.exportOK(ini.ID, map[string]any{"reason": reason, "scope": "new", "note": "Prova"})
		if len(d.Rows) != 1 || d.ConsultationID == nil || f.consultationByID(*d.ConsultationID).Reason != reason {
			t.Errorf("new with %s = %+v", reason, d)
		}
	}
	body := scopeBody("withdraw")
	body["note"] = "Account non più necessari"
	d := f.exportOK(ini.ID, body)
	if len(d.Rows) != 1 || d.ConsultationID == nil {
		t.Fatalf("withdraw with a note = %+v", d)
	}
	if c := f.consultationByID(*d.ConsultationID); c.NoteNull || string(openEnv(t, f.AuditKey, c.NoteEnc)) != body["note"] {
		t.Error("note_enc does not open to the note")
	}
}

func TestUS42_ExportScopesNeedStepUp(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	s := f.generate(ini, k, f.newStudents(2)...)
	f.exportOK(ini.ID, scopeBody("all"))
	f.revoke(s[0].ID, "Prova")
	f.resetPassword(k, s[1])
	n := len(f.E.consultations())

	f.E.SetTime(f.C.session().AuthTime.Add(16 * time.Minute))
	for _, scope := range []string{"all", "new", "withdraw", "withdraw_all", "altro"} {
		wantError(t, f.C.Post(exportPath(ini.ID), scopeBody(scope)), http.StatusUnauthorized, "step_up_required")
	}
	if got := len(f.E.consultations()); got != n {
		t.Errorf("%d consultations recorded without step-up", got-n)
	}
	f.wantExportCounts("without step-up", ini.ID, 1, 1, 1)
	f.C.stepUpLogin(f.P)
	f.wantScope("after step-up", ini.ID, k, "new", s[1])
	f.wantScope("after step-up", ini.ID, k, "withdraw", s[0])
}

func TestUS42_TeacherExportScopes(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative(fromGoogle(googleParams()))
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	outsider := f.readyTeacher("Bruno", "Abatelli")
	f.grantAll(ini, k, tc)
	s := f.generate(ini, k, f.newStudents(2)...)
	if d := decodeData(t, tc.C.Post(exportPath(ini.ID), scopeBody("new"))); len(d.Rows) != 2 {
		t.Errorf("new rows = %d, want 2", len(d.Rows))
	}
	f.revoke(s[0].ID, "Prova")
	for _, scope := range []string{"new", "withdraw", "withdraw_all"} {
		wantError(t, outsider.C.Post(exportPath(ini.ID), scopeBody(scope)), http.StatusNotFound, "not_found")
	}
	f.wantExportCounts("refused to the outsider", ini.ID, 0, 1, 1)
	d := decodeData(t, tc.C.Post(exportPath(ini.ID), scopeBody("withdraw")))
	if len(d.Rows) != 1 || d.Rows[0].CredentialID != s[0].ID || d.Rows[0].InitialPasswordEnc != nil {
		t.Errorf("withdraw rows = %+v, want the revoked one without password", d.Rows)
	}
	f.wantExportCounts("withdrawn by the teacher", ini.ID, 0, 0, 1)
}

func TestUS42_WithdrawalInTheRegister(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	s := f.generate(ini, k, f.newStudents(2)...)
	f.exportOK(ini.ID, scopeBody("new"))
	if got := f.C.consultationList(f.Year.ID, "reason="+withdrawalReason); got.Total != 0 || len(got.Items) != 0 {
		t.Errorf("withdrawals before any = %+v", got)
	}
	f.revoke(s[0].ID, "Prova")
	d := f.exportOK(ini.ID, scopeBody("withdraw"))
	if d.ConsultationID == nil {
		t.Fatal("withdraw without consultation_id")
	}
	got := f.C.consultationList(f.Year.ID, "reason="+withdrawalReason)
	if got.Total != 1 || len(got.Items) != 1 {
		t.Fatalf("withdrawals = %+v, want 1", got)
	}
	c := got.Items[0]
	if c.ID != *d.ConsultationID || c.Operation != "export" || !strIs(c.Reason, withdrawalReason) || c.CredentialCount != 1 ||
		c.Outcome != "allowed" || c.Initiative == nil || c.Initiative.ID != ini.ID {
		t.Errorf("consultation = %+v", c)
	}
	if all := f.C.consultationList(f.Year.ID); all.Total != 2 {
		t.Errorf("consultations = %d, want 2", all.Total)
	}
}
