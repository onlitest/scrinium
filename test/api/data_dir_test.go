package apitest

// The data folder can have any name that the system allows: characters with a
// meaning in a URL or in a SQLite DSN are ordinary characters of the path.

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/onlitest/scrinium/internal/config"
)

func oddDirNames() map[string]string {
	names := map[string]string{
		"percent escape":     "dati%30b",
		"percent":            "100% dati",
		"hash":               "dati #1",
		"spaces and accents": "Società è già  così",
		"together":           "Città %30 #1 & perché",
	}
	if runtime.GOOS != "windows" {
		names["question mark"] = "dati?mode=memory"
		names["together"] += "?x=1"
	}
	return names
}

// oddDir creates a folder with the given name, alone in its parent.
func oddDir(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// dataIn puts the data folder, and the database in it, in dir.
func dataIn(dir string) func(*config.Config) {
	return func(c *config.Config) {
		c.DataDir, c.DBDSN = dir, filepath.Join(dir, "scrinium.db")
	}
}

// wantDataOnlyIn checks that the database with the school is in dir and that
// nothing was created beside dir. The app must be stopped.
func wantDataOnlyIn(t *testing.T, dir string) {
	t.Helper()
	db := (&Env{t: t, DSN: filepath.Join(dir, "scrinium.db")}).dbFileBytes()
	if !bytes.HasPrefix(db, []byte("SQLite format 3\x00")) || !bytes.Contains(db, []byte(schoolCode)) {
		t.Error("scrinium.db in the data folder is not the database of the school")
	}
	entries, err := os.ReadDir(filepath.Dir(dir))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != filepath.Base(dir) {
			t.Errorf("%q was created beside the data folder %q", e.Name(), filepath.Base(dir))
		}
	}
}

func TestDataDir_AnyNameKeepsTheData(t *testing.T) {
	t.Parallel()
	bin := buildServer(t)
	for title, name := range oddDirNames() {
		t.Run(title, func(t *testing.T) {
			t.Parallel()
			dir := oddDir(t, name)
			f := newKeyFixture(t, dataIn(dir))
			st := f.addStudent("Rossini", "A1")

			f.E.Restart()
			f.C.login(f.P, "/")
			if list := f.C.listStudents(f.Year.ID, nil); len(list) != 1 || list[0].ID != st.ID {
				t.Errorf("students after a restart = %+v, want %s", list, st.ID)
			}
			f.wantAuditOK()
			f.E.Stop()
			wantDataOnlyIn(t, dir)

			// The real server, told only the data folder, finds the same data.
			in := newInstall(t, bin)
			in.env.DataDir = dir
			in.start()
			if s := getSetupStatus(t, in.newClient()); !s.Configured || !s.PrincipalActive || !s.SchoolYearOpen {
				t.Errorf("setup status from the server = %+v, want everything done", s)
			}
			in.kill()
			wantDataOnlyIn(t, dir)
		})
	}
}

func TestDataDir_AnyNameBacksUpAndRestores(t *testing.T) {
	t.Parallel()
	for title, name := range oddDirNames() {
		t.Run(title, func(t *testing.T) {
			t.Parallel()
			source, backups, target := oddDir(t, name), oddDir(t, name), oddDir(t, name)
			f := newKeyFixture(t, dataIn(source), func(c *config.Config) { c.BackupDir = backups })
			f.Dir = backups
			st := f.addStudent("Rossini", "A1")
			data, made := f.backupBytes()
			f.wantFiles(made.FileName)

			e := newTarget(t, f, dataIn(target))
			c := e.newClient()
			wantStatus(t, c.restore(c.uploadOK(data).RestoreID, epochEntry(f.Year.ID, f.YearKeys.EpochKey)), http.StatusNoContent)
			c.login(f.P, "/")
			e.Restart() // the restored database is the one found at the next start
			c.login(f.P, "/")
			list := c.listStudents(f.Year.ID, nil)
			if len(list) != 1 || !bytes.Equal(openEnv(t, f.Registry, unb64(t, list[0].EncryptedProfile)), st.Profile) {
				t.Errorf("students after the restore = %+v, want %s", list, st.ID)
			}
			f.E.Stop()
			e.Stop()
			wantDataOnlyIn(t, source)
			wantDataOnlyIn(t, target)
		})
	}
}
