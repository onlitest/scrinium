package apitest

// US-42 at the cleanup of the students: the accounts on the platform that can
// no longer be suspended once their students are deleted
// (docs/specs/modelli-iniziativa.md §6.2, §8).

import (
	"bytes"
	"net/http"
	"slices"
	"testing"
	"time"
)

// cleanupAccounts is an item of to_withdraw.
type cleanupAccounts struct {
	InitiativeID string `json:"initiative_id"`
	Name         string `json:"name"`
	TemplateID   string `json:"template_id"`
	Credentials  int    `json:"credentials"`
}

// accountsOf is what the cleanup says about an initiative from the template.
func accountsOf(ini *IniData, credentials int) cleanupAccounts {
	return cleanupAccounts{InitiativeID: ini.ID, Name: ini.Name, TemplateID: googleID, Credentials: credentials}
}

// wantCleanupAccounts checks the students to delete and to_withdraw, in order.
func (f *KeyFixture) wantCleanupAccounts(when string, students []string, want ...cleanupAccounts) {
	f.t.Helper()
	r := f.C.Get(studentCleanupPath)
	wantStatus(f.t, r, http.StatusOK)
	var out struct {
		StudentIDs []string          `json:"student_ids"`
		ToWithdraw []cleanupAccounts `json:"to_withdraw"`
	}
	r.JSON(f.t, &out)
	slices.Sort(out.StudentIDs)
	if !slices.Equal(out.StudentIDs, students) {
		f.t.Errorf("%s: student_ids = %v, want %v", when, out.StudentIDs, students)
	}
	if !slices.Equal(out.ToWithdraw, want) {
		f.t.Errorf("%s: to_withdraw = %+v, want %+v", when, out.ToWithdraw, want)
	}
	if raw := bytes.TrimSpace(jsonKeys(f.t, r.Body)["to_withdraw"]); len(want) == 0 && string(raw) != "[]" {
		f.t.Errorf("%s: to_withdraw = %q, want []", when, raw)
	}
}

// expire moves past the expiry of the initiatives of January.
func (f *KeyFixture) expire(inis ...*IniData) {
	f.t.Helper()
	f.relogin(time.Date(2027, 2, 1, 9, 0, 0, 0, time.UTC))
	for _, i := range inis {
		if s := f.getInitiative(i.ID).Status; s != "expired" {
			f.t.Fatalf("%s: status = %s, want expired", i.Name, s)
		}
	}
}

func TestUS42_CleanupCountsTheAccountsToSuspend(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	f.wantCleanupAccounts("no students", []string{})
	st := f.addStudents("Rossini", "Verdini", "Gialli", "Azzurrini", "Viola")
	kept, twice, withdrawn, exported, late := st[0], st[1], st[2], st[3], st[4]
	f.wantCleanupAccounts("no initiatives", idsOf(st...))

	google := fromGoogle(googleParams())
	// Creation order is neither the order of the names nor that of the expiries.
	first := f.inYear(f.First, "Zoologia", "2027-01-20", []*RealStudent{kept, twice, withdrawn, exported}, google)
	f.E.Advance(time.Minute)
	second := f.inYear(f.First, "Astronomia", "2027-01-10", []*RealStudent{kept, twice}, google)
	f.E.Advance(time.Minute)
	never := f.inYear(f.First, "Mai esportata", "2027-01-10", st, google)
	plain := f.inYear(f.First, "Biblioteca", "2027-01-10", st)
	onlyKept := f.inYear(f.First, "Giornalino", "2027-01-10", []*RealStudent{kept}, google)
	running := f.inYear(f.First, "Tutor di matematica", "2027-06-30", []*RealStudent{kept}, google)
	for _, i := range []*IniData{first, second, plain, onlyKept, running} {
		f.exportOK(i.ID, scopeBody("new"))
	}
	// A revoked credential of a running initiative keeps its student.
	f.revoke(running.Secrets[0].ID, "Prova")

	// In the first one: an account already in a withdrawal file, a replaced
	// account with its exported replacement, one created after the last export.
	f.revoke(first.Secrets[2].ID, "Prova")
	f.exportOK(first.ID, scopeBody("withdraw"))
	f.replaceCred(first.K, first.Secrets[1])
	f.exportOK(first.ID, scopeBody("new"))
	f.generate(first.Initiative, first.K, late.Student)
	f.wantCleanupAccounts("before the expiry", []string{})

	f.expire(first, second, never, plain, onlyKept)
	// Those of the student who stays are to withdraw too, but not counted here.
	f.wantExportCounts("first", first.ID, 0, 4, 5)
	f.wantExportCounts("second", second.ID, 0, 2, 2)
	f.wantExportCounts("plain", plain.ID, 0, 5, 5)
	f.wantExportCounts("only kept", onlyKept.ID, 0, 1, 1)
	f.wantExportCounts("running", running.ID, 0, 1, 1)
	gone := idsOf(twice, withdrawn, exported, late)
	f.wantCleanupAccounts("expired", gone, accountsOf(first, 3), accountsOf(second, 1))

	// The withdrawal file settles them, one initiative at a time.
	f.exportOK(first.ID, scopeBody("withdraw"))
	f.wantCleanupAccounts("first withdrawn", gone, accountsOf(second, 1))
	f.exportOK(second.ID, scopeBody("withdraw_all"))
	f.wantCleanupAccounts("both withdrawn", gone)
}

// The accounts to suspend are a warning: the cleanup goes on, and afterwards
// the file can no longer be made for the deleted students.
func TestUS42_CleanupIsNotBlockedByTheAccounts(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	st := f.addStudents("Rossini", "Verdini", "Gialli")
	google := fromGoogle(googleParams())
	short := f.inYear(f.First, "Progetto breve", "2027-01-10", st, google)
	f.inYear(f.First, "Tutor di matematica", "2027-06-30", st[:1], google)
	f.exportOK(short.ID, scopeBody("new"))
	f.expire(short)
	gone := idsOf(st[1:]...)
	f.wantCleanupAccounts("before", gone, accountsOf(short, 2))

	out := decodeCleanup(t, f.C.Post(studentCleanupPath, f.cleanupBody(randBytes(t, 32), gone...)))
	if out.Deleted != 2 {
		t.Errorf("deleted = %d, want 2", out.Deleted)
	}
	f.wantCleanupAccounts("after", []string{})
	f.wantExportCounts("after", short.ID, 0, 1, 1)
	f.wantScope("after", short.ID, short.K, "withdraw", short.Secrets[0])
}
