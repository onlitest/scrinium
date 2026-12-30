package apitest

// US-32: retention, cleanup and automatic backups (fetta-4 §3.2, §3.3).

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const day = 24 * time.Hour

// backups makes n backups one minute apart and returns their names in order.
func (f *KeyFixture) backups(n int) []string {
	f.t.Helper()
	var out []string
	for i := 0; i < n; i++ {
		f.E.Advance(time.Minute)
		out = append(out, f.C.backup().FileName)
	}
	return out
}

func (f *KeyFixture) wantFiles(want ...string) {
	f.t.Helper()
	have := map[string]bool{}
	for _, n := range backupNames(f.t, f.Dir) {
		have[n] = true
	}
	for _, n := range want {
		if !have[n] {
			f.t.Errorf("%s was deleted", n)
		}
		delete(have, n)
	}
	for n := range have {
		f.t.Errorf("unexpected file %s", n)
	}
}

func TestUS32_RetentionKeepsTheLastTenEvenIfOld(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	old := f.backups(12)
	f.relogin(f.E.Now().Add(31 * day))
	b := f.C.backup()
	if b.Deleted != 3 {
		t.Errorf("deleted = %d, want 3", b.Deleted)
	}
	f.wantFiles(append(old[3:], b.FileName)...)
	if n := f.C.backupStatus().BackupCount; n != 10 {
		t.Errorf("backup_count = %d, want 10", n)
	}
}

func TestUS32_RetentionKeepsThirtyDaysEvenIfMany(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	names := f.backups(12)
	f.relogin(f.E.Now().Add(29 * day))
	b := f.C.backup()
	if b.Deleted != 0 {
		t.Errorf("deleted = %d, want 0", b.Deleted)
	}
	f.wantFiles(append(names, b.FileName)...)
}

// plantForeign puts files that are not backups of this school in the folder
// and returns a check that they are all still there, unchanged.
func (f *KeyFixture) plantForeign() (check func()) {
	f.t.Helper()
	// Same school code, another school: only school_id tells them apart.
	other := newKeyFixture(f.t)
	foreign, _ := readBackup(f.t, filepath.Join(other.Dir, other.C.backup().FileName))
	own, _ := readBackup(f.t, filepath.Join(f.Dir, f.C.backup().FileName))
	files := map[string][]byte{
		"appunti.txt": []byte("synthetic"),
		"scrinium-" + schoolCode + "-20200101-000000" + backupSuffix: foreign,
		"scrinium-" + schoolCode + "-20200102-000000" + backupSuffix: []byte("not a backup"),
		"copia di sicurezza" + backupSuffix:                          own,
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(f.Dir, name), b, 0o600); err != nil {
			f.t.Fatal(err)
		}
	}
	return func() {
		f.t.Helper()
		for name, want := range files {
			got, err := os.ReadFile(filepath.Join(f.Dir, name))
			if err != nil || string(got) != string(want) {
				f.t.Errorf("foreign file %q touched (%v)", name, err)
			}
		}
	}
}

func TestUS32_RetentionLeavesForeignFilesAlone(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	check := f.plantForeign() // makes one backup
	f.backups(11)
	f.relogin(f.E.Now().Add(60 * day))
	if b := f.C.backup(); b.Deleted != 3 {
		t.Errorf("deleted = %d, want 3", b.Deleted)
	}
	check()
}

func TestUS32_CleanupKeepsOnlyTheLastBackup(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	check := f.plantForeign()
	names := f.backups(3)
	r := f.C.Post(backupCleanupPath, nil)
	wantStatus(t, r, http.StatusOK)
	var out struct {
		Deleted int `json:"deleted"`
	}
	r.JSON(t, &out)
	if out.Deleted != 3 { // names[0], names[1] and the one of plantForeign
		t.Errorf("deleted = %d, want 3", out.Deleted)
	}
	for i, name := range names {
		if got, want := fileExists(filepath.Join(f.Dir, name)), i == 2; got != want {
			t.Errorf("%s exists = %v, want %v", name, got, want)
		}
	}
	check()
	wantActor(t, f.oneAudit("backup", "cleaned"), f.UserID, "principal")
	if s := f.C.backupStatus(); s.LastBackup == nil || s.LastBackup.FileName != names[2] {
		t.Errorf("last_backup = %+v, want %s", s.LastBackup, names[2])
	}
}

func TestUS32_CleanupWithoutAValidBackup(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	wantError(t, f.C.Post(backupCleanupPath, nil), http.StatusConflict, "backup_missing")
	name := f.C.backup().FileName
	corrupt(t, filepath.Join(f.Dir, name))
	wantError(t, f.C.Post(backupCleanupPath, nil), http.StatusConflict, "backup_missing")
	if n := countAudit(f.E.auditRows(), "backup", "cleaned"); n != 0 {
		t.Errorf("backup/cleaned rows = %d, want 0", n)
	}
}

// corrupt flips a bit in the middle of the file.
func corrupt(t *testing.T, path string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b[len(b)/2] ^= 0x01
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// Whatever the answer is, a damaged last backup never costs the good one.
func TestUS32_CleanupNeverDeletesTheOnlyGoodBackup(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	names := f.backups(2)
	corrupt(t, filepath.Join(f.Dir, names[1]))
	f.C.Post(backupCleanupPath, nil)
	if !fileExists(filepath.Join(f.Dir, names[0])) {
		t.Error("the only good backup was deleted")
	}
}

func TestUS32_CleanupNeedsStepUpBackupDoesNot(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	names := f.backups(2)
	f.E.Advance(16 * time.Minute)
	wantError(t, f.C.Post(backupCleanupPath, nil), http.StatusUnauthorized, "step_up_required")
	f.wantFiles(names...)
	f.C.backup()
	f.C.stepUpLogin(f.P)
	wantStatus(t, f.C.Post(backupCleanupPath, nil), http.StatusOK)
	if n := backupNames(t, f.Dir); len(n) != 1 {
		t.Errorf("files = %v, want one", n)
	}
}

// waitBackups polls until the folder holds n backups.
func (f *KeyFixture) waitBackups(n int) []string {
	f.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		names := backupNames(f.t, f.Dir)
		if len(names) == n {
			return names
		}
		if len(names) > n || time.Now().After(deadline) {
			f.t.Fatalf("backups = %v, want %d", names, n)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// waitLastBackup polls until the status reports name as the last backup and
// the audit row is there.
func (f *KeyFixture) waitLastBackup(name string) {
	f.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		s := f.C.backupStatus()
		if s.LastBackup != nil && s.LastBackup.FileName == name && countAudit(f.E.auditRows(), "backup", "created") > 0 {
			return
		}
		if time.Now().After(deadline) {
			f.t.Fatalf("last_backup = %+v, want %s", s.LastBackup, name)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestUS32_AutomaticBackupAtStartOncePerDay(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	f.E.Restart()
	first := f.waitBackups(1)[0]
	f.waitLastBackup(first)
	f.oneAudit("backup", "created")
	_, p := readBackup(t, filepath.Join(f.Dir, first))
	if !p.signatureOK(t) {
		t.Error("the automatic backup is not signed correctly")
	}

	// Same day: nothing to do. Next day: one more, and only one.
	f.E.Advance(time.Hour)
	f.E.Restart()
	f.E.Stop()
	f.E.SetTime(startTime.Add(day))
	f.E.Start()
	names := f.waitBackups(2)
	if got := backupNameRE.FindStringSubmatch(names[1]); names[0] != first || got == nil || got[1][:8] != "20261221" {
		t.Errorf("backups = %v, want one for each day", names)
	}
}

// The day is the one of Europe/Rome: 23:30 UTC in December is already the
// next day there.
func TestUS32_AutomaticBackupFollowsTheRomeDay(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	f.relogin(time.Date(2026, 12, 20, 22, 30, 0, 0, time.UTC))
	manual := f.C.backup().FileName
	f.E.Stop()
	f.E.SetTime(time.Date(2026, 12, 20, 23, 30, 0, 0, time.UTC))
	f.E.Start()
	if names := f.waitBackups(2); names[0] != manual {
		t.Errorf("backups = %v, want %s first", names, manual)
	}
}
