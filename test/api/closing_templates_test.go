package apitest

// US-42 at the closing of the year: what the overview says about the accounts
// on the platform, and what a renewal keeps
// (docs/specs/modelli-iniziativa.md §6.2, §8).

import (
	"net/http"
	"testing"
)

// closingTemplate is what the overview adds to every initiative.
type closingTemplate struct {
	ID           string  `json:"id"`
	TemplateID   *string `json:"template_id"`
	ToWithdraw   *int    `json:"to_withdraw"`
	ExportedLive *int    `json:"exported_live"`
}

func (f *KeyFixture) wantClosingTemplate(ini *IniData, templateID string, toWithdraw, exportedLive int) {
	f.t.Helper()
	r := f.C.Get(closingPath(f.Year.ID))
	wantStatus(f.t, r, http.StatusOK)
	var info struct {
		Initiatives []closingTemplate `json:"initiatives"`
	}
	r.JSON(f.t, &info)
	is := func(p *int, want int) bool { return p != nil && *p == want }
	for _, i := range info.Initiatives {
		if i.ID != ini.ID {
			continue
		}
		if !strIs(i.TemplateID, templateID) || !is(i.ToWithdraw, toWithdraw) || !is(i.ExportedLive, exportedLive) {
			f.t.Errorf("%s = %s, want template %q, to_withdraw %d, exported_live %d", ini.Name, mustJSON(f.t, i), templateID, toWithdraw, exportedLive)
		}
		return
	}
	f.t.Errorf("%s is not in the overview", ini.Name)
}

func TestUS42_ClosingOverview(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	students := f.addStudents("Rossini", "Verdini", "Gialli")
	google := fromGoogle(googleParams())
	mixed := f.inYear(f.First, "Tutor di matematica", "2027-10-31", students, google)
	fresh := f.inYear(f.First, "Laboratorio di lingue", "2027-10-31", students, google)
	expired := f.inYear(f.First, "Progetto breve", "2027-03-31", students[:2], google)
	suspended := f.inYear(f.First, "Giornalino", "2027-08-31", students, google)
	plain := f.inYear(f.First, "Biblioteca", "2027-08-31", students)
	for _, i := range []*IniData{mixed, expired, suspended, plain} {
		f.exportOK(i.ID, scopeBody("new"))
	}
	f.wantClosingTemplate(mixed, googleID, 0, 3)
	f.wantClosingTemplate(fresh, googleID, 0, 0)

	f.revoke(mixed.Secrets[0].ID, "Prova")
	f.revoke(plain.Secrets[0].ID, "Prova")
	// Never exported.
	f.revoke(fresh.Secrets[0].ID, "Prova")
	f.suspend(suspended.ID)
	// A new password to export: the account is there anyway.
	f.resetPassword(mixed.K, mixed.Secrets[1])
	f.wantClosingTemplate(mixed, googleID, 1, 2)

	f.openSecond()
	f.getInitiative(expired.ID) // the expiry check runs on this route
	f.wantClosingTemplate(mixed, googleID, 1, 2)
	f.wantClosingTemplate(fresh, googleID, 0, 0)
	f.wantClosingTemplate(expired, googleID, 2, 0)
	f.wantClosingTemplate(suspended, googleID, 0, 3)
	f.wantClosingTemplate(plain, "", 1, 2)

	// The withdrawal file settles the first count only.
	f.exportOK(mixed.ID, scopeBody("withdraw"))
	f.exportOK(expired.ID, scopeBody("withdraw"))
	f.wantClosingTemplate(mixed, googleID, 0, 2)
	f.wantClosingTemplate(expired, googleID, 0, 0)
}

func TestUS42_RenewalKeepsTheTemplate(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	students := f.addStudents("Rossini", "Verdini", "Gialli")
	params := paramsWith("recovery_email", "recupero@scuola.example")
	extend := f.inYear(f.First, "Tutor di matematica", "2027-10-31", students, fromGoogle(params))
	replace := f.inYear(f.First, "Laboratorio di lingue", "2027-10-31", students[:2], fromGoogle(googleParams()))
	plain := f.inYear(f.First, "Biblioteca", "2027-10-31", students[:1])

	// Exported; exported and then with a new password; never exported.
	f.revoke(extend.Secrets[2].ID, "Prova")
	f.exportOK(extend.ID, scopeBody("new"))
	extend.Secrets[2] = f.generate(extend.Initiative, extend.K, students[2].Student)[0]
	f.resetPassword(extend.K, extend.Secrets[1])
	f.wantExportCounts("before, extended", extend.ID, 2, 0, 0)
	f.exportOK(replace.ID, scopeBody("new"))
	f.wantExportCounts("before, replaced", replace.ID, 0, 0, 0)
	f.exportOK(plain.ID, scopeBody("new"))

	second := f.openSecond()
	ds := []*decision{decide(extend, "extend", reasonExtend), decide(replace, "replace", reasonReplace), decide(plain, "extend", reasonExtend)}
	f.closeYear(f.First, second, ds...)
	for _, scope := range []string{"new", "withdraw", "withdraw_all"} {
		wantError(t, f.C.Post(exportPath(extend.ID), scopeBody(scope)), http.StatusConflict, "initiative_not_active")
	}
	f.Year = second.Year // read and listed in the new year from here on

	// renewed returns the new initiative and its credentials, in the order of
	// the students.
	renewed := func(d *decision) (string, *InitKeys, []*CredSecret) {
		t.Helper()
		id := f.E.renewedID(d.From.ID)
		byStudent := map[string]*CredSecret{}
		for _, s := range d.New {
			byStudent[s.StudentID] = s
		}
		for _, c := range f.listCredentials(id) {
			if s := byStudent[c.StudentID]; s != nil {
				s.ID = c.ID
			}
		}
		var out []*CredSecret
		for _, s := range students {
			if n := byStudent[s.ID]; n != nil {
				out = append(out, n)
			}
		}
		return id, &InitKeys{Key: d.Key, KeyID: keyIDOf(d.Key)}, out
	}
	// rows checks an export without looking at the consultation, whose HMACs
	// use the audit key of the new year.
	rows := func(when, id, scope string, want ...*CredSecret) {
		t.Helper()
		got := map[string]bool{}
		for _, r := range f.exportOK(id, scopeBody(scope)).Rows {
			got[r.CredentialID] = true
		}
		if len(got) != len(want) {
			t.Errorf("%s: %s rows = %d, want %d", when, scope, len(got), len(want))
		}
		for i, s := range want {
			if !got[s.ID] {
				t.Errorf("%s: %s lacks credential %d", when, scope, i)
			}
		}
	}

	// Extended: same accounts, same state.
	id, _, creds := renewed(ds[0])
	if len(creds) != 3 {
		t.Fatalf("extended credentials = %d, want 3", len(creds))
	}
	f.wantTemplateRead(f.C, id, googleID, params)
	f.wantExportCounts("extended", id, 2, 0, 0)
	for _, s := range creds {
		f.revoke(s.ID, "Prova")
	}
	f.wantExportCounts("extended and revoked", id, 0, 2, 2)
	rows("extended and revoked", id, "withdraw", creds[0], creds[1])

	// Replaced: new accounts, never exported.
	id, _, creds = renewed(ds[1])
	if len(creds) != 2 {
		t.Fatalf("replaced credentials = %d, want 2", len(creds))
	}
	f.wantTemplateRead(f.C, id, googleID, savedParams())
	f.wantExportCounts("replaced", id, 2, 0, 0)
	f.revoke(creds[0].ID, "Prova")
	f.wantExportCounts("replaced and revoked", id, 1, 0, 0)
	rows("replaced and revoked", id, "withdraw_all")
	rows("replaced", id, "new", creds[1])

	// Without a template the export state is kept as well.
	id, _, _ = renewed(ds[2])
	f.wantTemplateRead(f.C, id, "", map[string]any{})
	f.wantExportCounts("extended without template", id, 0, 0, 0)
}
