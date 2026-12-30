package apitest

// US-32: making a backup, the folder, the errors and the file (fetta-4 §3).

import (
	"bytes"
	"crypto/ed25519"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/onlitest/scrinium/internal/config"
)

func TestUS32_BackupWritesOneFileAndUpdatesStatus(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	s := f.C.backupStatus()
	if s.Folder == nil || *s.Folder != f.Dir || !s.FolderManaged || !s.FolderAvailable {
		t.Errorf("status = %+v, want the managed folder %s available", s, f.Dir)
	}
	if s.LastBackup != nil || s.LastError != nil || s.BackupCount != 0 || !s.Reminder {
		t.Errorf("status before any backup = %+v", s)
	}

	b := f.C.backup()
	m := backupNameRE.FindStringSubmatch(b.FileName)
	if m == nil || m[1] != b.CreatedAt.UTC().Format("20060102-150405") {
		t.Errorf("file name = %q, created_at %s", b.FileName, b.CreatedAt)
	}
	if absDur(b.CreatedAt.Sub(f.E.Now())) > time.Second || b.Deleted != 0 {
		t.Errorf("created = %+v, want now (%s) and nothing deleted", b, f.E.Now())
	}
	entries, err := os.ReadDir(f.Dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != b.FileName {
		t.Fatalf("folder = %v (%v), want only %s", entries, err, b.FileName)
	}
	info, err := entries[0].Info()
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != b.Size {
		t.Errorf("size = %d, file is %d bytes", b.Size, info.Size())
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("permissions = %o, want 600", info.Mode().Perm())
	}

	s = f.C.backupStatus()
	if s.LastBackup == nil || s.LastBackup.FileName != b.FileName || s.LastBackup.Size != b.Size ||
		!s.LastBackup.CreatedAt.Equal(b.CreatedAt) || s.BackupCount != 1 || s.Reminder || s.LastError != nil {
		t.Errorf("status after the backup = %+v (last %+v)", s, s.LastBackup)
	}
	row := f.oneAudit("backup", "created")
	wantActor(t, row, f.UserID, "principal")
	f.wantAuditOK()
}

func TestUS32_BackupsInTheSameSecondGetASuffix(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	base := strings.TrimSuffix(f.C.backup().FileName, backupSuffix)
	for _, want := range []string{base + "-2", base + "-3"} {
		if got := f.C.backup().FileName; got != want+backupSuffix {
			t.Errorf("file name = %s, want %s%s", got, want, backupSuffix)
		}
	}
	if n := f.C.backupStatus().BackupCount; n != 3 {
		t.Errorf("backup_count = %d, want 3", n)
	}
}

func TestUS32_ReminderAfterSevenDays(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	at := f.C.backup().CreatedAt
	f.relogin(at.Add(7*24*time.Hour - 5*time.Minute))
	if f.C.backupStatus().Reminder {
		t.Error("reminder before 7 days")
	}
	f.relogin(at.Add(7*24*time.Hour + 5*time.Minute))
	if !f.C.backupStatus().Reminder {
		t.Error("no reminder after 7 days")
	}
	f.C.backup()
	if f.C.backupStatus().Reminder {
		t.Error("reminder right after a backup")
	}
}

func TestUS32_NoOpenYear(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	e := newEnvWith(t, func(c *config.Config) { c.BackupDir = dir })
	c := e.newClient()
	c.login(c.activate(c.doSetup()), "/")
	if c.backupStatus().Reminder {
		t.Error("reminder without an open year")
	}
	wantError(t, c.Post(backupsPath, nil), http.StatusConflict, "no_open_year")
	if n := backupNames(t, dir); len(n) != 0 {
		t.Errorf("files = %v, want none", n)
	}
}

func TestUS32_ServerWithoutFolder(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	if s := f.C.backupStatus(); s.Folder != nil || !s.FolderManaged || s.FolderAvailable || !s.Reminder {
		t.Errorf("status = %+v, want no folder, managed", s)
	}
	wantError(t, f.C.Post(backupsPath, nil), http.StatusConflict, "backup_folder_missing")
	wantError(t, f.C.Post(backupCleanupPath, nil), http.StatusConflict, "backup_folder_missing")
	wantError(t, f.C.Put(backupFolderPath, map[string]any{"folder": t.TempDir()}), http.StatusConflict, "backup_folder_managed")
}

func TestUS32_ManagedFolderCannotBeChanged(t *testing.T) {
	t.Parallel()
	for name, tweaks := range map[string][]func(*config.Config){"server": nil, "desktop": {desktopMode}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newKeyFixture(t, tweaks...)
			wantError(t, f.C.Put(backupFolderPath, map[string]any{"folder": t.TempDir()}), http.StatusConflict, "backup_folder_managed")
			if s := f.C.backupStatus(); s.Folder == nil || *s.Folder != f.Dir || !s.FolderManaged {
				t.Errorf("status = %+v, want the managed folder", s)
			}
		})
	}
}

func TestUS32_DesktopChoosesTheFolder(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir, desktopMode)
	if s := f.C.backupStatus(); s.Folder != nil || s.FolderManaged || s.FolderAvailable {
		t.Errorf("status = %+v, want no folder, not managed", s)
	}
	wantError(t, f.C.Post(backupsPath, nil), http.StatusConflict, "backup_folder_missing")

	r := f.C.Put(backupFolderPath, map[string]any{"folder": f.Dir})
	wantStatus(t, r, http.StatusOK)
	var s backupStatus
	r.JSON(t, &s)
	if s.Folder == nil || *s.Folder != f.Dir || s.FolderManaged || !s.FolderAvailable {
		t.Errorf("status = %+v, want folder %s", s, f.Dir)
	}
	row := f.oneAudit("backup", "folder_changed")
	wantActor(t, row, f.UserID, "principal")
	if !row.AfterNull && strings.Contains(f.afterData(row), filepath.Base(f.Dir)) {
		t.Error("the audit row contains the path")
	}
	name := f.C.backup().FileName
	if !fileExists(filepath.Join(f.Dir, name)) {
		t.Errorf("%s is not in the chosen folder", name)
	}
	f.E.Restart()
	if s := f.C.backupStatus(); s.Folder == nil || *s.Folder != f.Dir {
		t.Errorf("folder after a restart = %v, want %s", s.Folder, f.Dir)
	}
}

func TestUS32_FolderValidation(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir, desktopMode)
	file := filepath.Join(f.Dir, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	bad := map[string]map[string]any{
		"missing field": {}, "empty": {"folder": ""}, "relative": {"folder": "backup"},
		"nonexistent": {"folder": filepath.Join(f.Dir, "assente")}, "a file": {"folder": file},
	}
	if runtime.GOOS != "windows" && os.Getuid() != 0 {
		ro := filepath.Join(f.Dir, "sola-lettura")
		if err := os.Mkdir(ro, 0o500); err != nil {
			t.Fatal(err)
		}
		bad["read-only"] = map[string]any{"folder": ro}
	}
	for name, body := range bad {
		t.Run(name, func(t *testing.T) { wantFieldError(t, f.C.Put(backupFolderPath, body), "folder") })
	}
	if s := f.C.backupStatus(); s.Folder != nil {
		t.Errorf("folder = %q after refused choices", *s.Folder)
	}
	if n := countAudit(f.E.auditRows(), "backup", "folder_changed"); n != 0 {
		t.Errorf("folder_changed rows = %d, want 0", n)
	}
}

func TestUS32_UnavailableFolder(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	away := f.Dir + "-scollegata"
	if err := os.Rename(f.Dir, away); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(away) })
	if s := f.C.backupStatus(); s.FolderAvailable || s.Folder == nil {
		t.Errorf("status = %+v, want the folder configured but not available", s)
	}
	wantError(t, f.C.Post(backupsPath, nil), http.StatusConflict, "backup_folder_unavailable")
	wantError(t, f.C.Post(backupCleanupPath, nil), http.StatusConflict, "backup_folder_unavailable")
	// The app must not create a folder where the drive used to be.
	if fileExists(f.Dir) {
		t.Error("the missing folder was created")
	}
	// The app starts even if the drive is not connected.
	f.E.Restart()
	if err := os.Rename(away, f.Dir); err != nil {
		t.Fatal(err)
	}
	f.C.backup()
}

func TestUS32_FailedBackupIsReportedUntilOneSucceeds(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	good := f.C.backup()
	f.E.Advance(time.Minute)
	unblock := f.blockBackups(1)
	wantError(t, f.C.Post(backupsPath, nil), http.StatusServiceUnavailable, "backup_failed")
	s := f.C.backupStatus()
	if s.LastError == nil || s.LastError.Code != "backup_failed" || absDur(s.LastError.OccurredAt.Sub(f.E.Now())) > time.Second {
		t.Errorf("last_error = %+v, want backup_failed now", s.LastError)
	}
	if s.LastBackup == nil || s.LastBackup.FileName != good.FileName {
		t.Errorf("last_backup = %+v, want still %s", s.LastBackup, good.FileName)
	}
	if n := backupNames(t, f.Dir); !equalStrings(n, []string{good.FileName}) {
		t.Errorf("files = %v, want only %s", n, good.FileName)
	}
	f.oneAudit("backup", "created")

	unblock()
	f.C.backup()
	if s := f.C.backupStatus(); s.LastError != nil {
		t.Errorf("last_error = %+v after a successful backup, want null", s.LastError)
	}
	leftovers, _ := filepath.Glob(filepath.Join(f.Dir, "*.partial"))
	if len(leftovers) != 0 {
		t.Errorf("partial files left: %v", leftovers)
	}
}

func TestUS32_OnlyPrincipals(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	tc := f.holder("Adalgisa", "Bianchini", "teacher")
	anon := f.E.newClient()
	for _, call := range []struct{ method, path string }{
		{"GET", backupsPath}, {"POST", backupsPath}, {"PUT", backupFolderPath}, {"POST", backupCleanupPath},
	} {
		wantError(t, tc.C.Do(call.method, call.path, nil), http.StatusForbidden, "forbidden")
		wantError(t, anon.Do(call.method, call.path, nil), http.StatusUnauthorized, "unauthenticated")
	}
	if n := backupNames(t, f.Dir); len(n) != 0 {
		t.Errorf("files = %v, want none", n)
	}
}

func TestUS32_FileFormat(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	_, p := readBackup(t, filepath.Join(f.Dir, f.C.backup().FileName))
	h := p.Header
	sess := f.C.session()
	if h.Version != 1 || h.SchoolID != sess.School.ID || h.SchoolCode != schoolCode || h.SchoolName != schoolName {
		t.Errorf("header = %+v", h)
	}
	if h.AppVersion == nil || h.SchemaVersion < 10 || absDur(h.CreatedAt.Sub(f.E.Now())) > time.Second {
		t.Errorf("header versions or date = %s", p.RawHeader)
	}
	if h.DBSize != int64(len(p.DB)) || !bytes.HasPrefix(p.DB, []byte("SQLite format 3\x00")) {
		t.Errorf("db_size = %d, database part is %d bytes", h.DBSize, len(p.DB))
	}
	if !p.signatureOK(t) {
		t.Error("the signature does not verify with signing_public_key")
	}
	if len(h.SchoolYears) != 1 || h.SchoolYears[0].ID != f.Year.ID || h.SchoolYears[0].Label != f.Year.Label {
		t.Fatalf("school_years = %+v", h.SchoolYears)
	}
}

// Without users/totp nobody could log in on a new PC: the application keys
// travel sealed with a key derived from the epoch key.
func TestUS32_FileCarriesTheApplicationKeys(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	second := f.openSecond()
	_, p := readBackup(t, filepath.Join(f.Dir, f.C.backup().FileName))
	if len(p.Header.SchoolYears) != 2 {
		t.Fatalf("years = %d, want both open years", len(p.Header.SchoolYears))
	}
	for i, y := range p.Header.SchoolYears {
		epoch := f.YearKeys.EpochKey
		if y.ID == second.Year.ID {
			epoch = second.Keys.EpochKey
		}
		keys := p.appKeys(t, i, epoch)
		if len(keys) != 4 {
			t.Errorf("year %s: %d application keys, want 4", y.Label, len(keys))
		}
		for _, name := range []string{"users/totp", "audit/signing", "oidc/signing", "oidc/fake-salt"} {
			if len(keys[name]) == 0 {
				t.Errorf("year %s: %s missing", y.Label, name)
			}
		}
		pub := signingKey(t, keys["audit/signing"]).Public().(ed25519.PublicKey)
		if !bytes.Equal(pub, unb64(t, p.Header.SigningPublicKey)) {
			t.Errorf("year %s: audit/signing is not the key of signing_public_key", y.Label)
		}
	}
}

func TestUS32_NoEpochKeyInTheFile(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	f.createInitiative()
	f.holder("Adalgisa", "Bianchini", "teacher")
	second := f.openSecond()
	data, p := readBackup(t, filepath.Join(f.Dir, f.C.backup().FileName))
	secrets := map[string][]byte{
		"epoch key 1": f.YearKeys.EpochKey, "epoch key 2": second.Keys.EpochKey,
		"registry key": f.Registry, "year key": f.First.YearKey, "recovery key": f.RecoveryPriv.Bytes(),
	}
	for name, key := range p.appKeys(t, 0, map[string][]byte{
		f.Year.ID: f.YearKeys.EpochKey, second.Year.ID: second.Keys.EpochKey,
	}[p.Header.SchoolYears[0].ID]) {
		secrets[name] = key
	}
	for name, secret := range secrets {
		for enc, b := range encodings(secret) {
			if bytes.Contains(data, b) {
				t.Errorf("%s found in the backup (%s)", name, enc)
			}
		}
	}
}

func TestUS32_DatabaseInTheFileIsUsableAndHasNoSessions(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	f.addStudent("Rossini", "A1")
	f.addStudent("Verdini", "")
	if n := f.E.userRows("user_session", f.UserID); n == 0 {
		t.Fatal("no live session: the test proves nothing")
	}
	_, p := readBackup(t, filepath.Join(f.Dir, f.C.backup().FileName))
	if got := asText(p.query(t, "PRAGMA integrity_check")[0][0]); got != "ok" {
		t.Errorf("integrity_check = %s", got)
	}
	count := func(q string) int64 { return asInt(p.query(t, q)[0][0]) }
	if n := count("SELECT COUNT(*) FROM user_session"); n != 0 {
		t.Errorf("user_session rows = %d, want 0", n)
	}
	if n := count("SELECT COUNT(*) FROM user_registry_key"); n != 1 {
		t.Errorf("user_registry_key rows = %d, want 1", n)
	}
	if n := count("SELECT COUNT(*) FROM audit_log WHERE entity = 'student'"); n != 2 {
		t.Errorf("student audit rows = %d, want 2", n)
	}
	// The row is written after the file.
	if n := count("SELECT COUNT(*) FROM audit_log WHERE entity = 'backup'"); n != 0 {
		t.Errorf("backup audit rows inside the file = %d, want 0", n)
	}
	f.C.session() // the live session is untouched
}
