package apitest

// US-32: ".partial" files left in the backup folder by a crash (fetta-4 §3.2).

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const partialSuffix = backupSuffix + ".partial"

// plant writes files in the backup folder.
func (f *KeyFixture) plant(files map[string][]byte) {
	f.t.Helper()
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(f.Dir, name), data, 0o600); err != nil {
			f.t.Fatal(err)
		}
	}
}

// plantLeftovers puts in the folder what a crash can leave, made from a real
// backup, and returns the names. One name is more recent than any backup.
func (f *KeyFixture) plantLeftovers(data []byte) []string {
	f.t.Helper()
	p := parseBackup(f.t, data)
	dbStart := len(backupMagic) + 4 + len(p.RawHeader)
	base := "scrinium-" + schoolCode
	files := map[string][]byte{
		base + "-20200101-000000" + partialSuffix:    data,
		base + "-20200101-000000-2" + partialSuffix:  data[:dbStart+len(p.DB)/2],
		base + "-20200102-000000-10" + partialSuffix: data[:len(data)-1],
		base + "-20991231-235959" + partialSuffix:    data[:dbStart+len(p.DB)/2],
	}
	f.plant(files)
	var names []string
	for name := range files {
		names = append(names, name)
	}
	return names
}

func (f *KeyFixture) wantGone(names []string) {
	f.t.Helper()
	for _, name := range names {
		if fileExists(filepath.Join(f.Dir, name)) {
			f.t.Errorf("%s was not deleted", name)
		}
	}
}

func (f *KeyFixture) cleanup() (deleted int) {
	f.t.Helper()
	r := f.C.Post(backupCleanupPath, nil)
	wantStatus(f.t, r, http.StatusOK)
	var out struct {
		Deleted int `json:"deleted"`
	}
	r.JSON(f.t, &out)
	return out.Deleted
}

func TestUS32_LeftoversAreNotBackups(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	data, made := f.backupBytes()
	f.plantLeftovers(data)
	if s := f.C.backupStatus(); s.BackupCount != 1 || s.LastBackup == nil || s.LastBackup.FileName != made.FileName {
		t.Errorf("status = %+v (last %+v), want only %s", s, s.LastBackup, made.FileName)
	}
}

func TestUS32_NextBackupDeletesLeftovers(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	data, first := f.backupBytes()
	names := f.plantLeftovers(data)
	f.E.Advance(time.Minute)
	b := f.C.backup()
	if b.Deleted != 0 {
		t.Errorf("deleted = %d, want 0: leftovers do not count", b.Deleted)
	}
	f.wantGone(names)
	f.wantFiles(first.FileName, b.FileName)
	if n := f.C.backupStatus().BackupCount; n != 2 {
		t.Errorf("backup_count = %d, want 2", n)
	}
}

// They go away before the backup, so also when the backup then fails.
func TestUS32_LeftoversAreDeletedBeforeTheBackup(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	data, first := f.backupBytes()
	names := f.plantLeftovers(data)
	f.E.Advance(time.Minute)
	f.blockBackups(1)
	wantError(t, f.C.Post(backupsPath, nil), http.StatusServiceUnavailable, "backup_failed")
	f.wantGone(names)
	f.wantFiles(first.FileName)
}

func TestUS32_CleanupDeletesLeftovers(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	backups := f.backups(2)
	data, _ := readBackup(t, filepath.Join(f.Dir, backups[1]))
	names := f.plantLeftovers(data)
	if n := f.cleanup(); n != 1 {
		t.Errorf("deleted = %d, want 1: leftovers do not count", n)
	}
	f.wantGone(names)
	f.wantFiles(backups[1])

	// Leftovers alone are enough reason to clean up.
	names = f.plantLeftovers(data)
	if n := f.cleanup(); n != 0 {
		t.Errorf("deleted = %d, want 0", n)
	}
	f.wantGone(names)
	f.wantFiles(backups[1])
}

func TestUS32_OtherPartialFilesAreLeftAlone(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	own, _ := f.backupBytes()
	other := newKeyFixture(t) // same school code, another school_id
	foreign, _ := other.backupBytes()

	base := "scrinium-" + schoolCode
	files := map[string][]byte{
		// Valid content, other names.
		"copia" + partialSuffix:                                own,
		base + partialSuffix:                                   own,
		base + "-20200101" + partialSuffix:                     own,
		base + "-20200101-000000-copia" + partialSuffix:        own,
		"copia-" + base + "-20200101-000000" + partialSuffix:   own,
		base + "-20200101-000000.partial":                      own,
		base + "-20200101-000000" + partialSuffix + ".partial": own,
		base + "-20200101-000000" + partialSuffix + ".txt":     own,
		// Right name, no valid header of this school.
		base + "-20200102-000000" + partialSuffix: foreign,
		base + "-20200103-000000" + partialSuffix: []byte("not a backup"),
		base + "-20200104-000000" + partialSuffix: {},
		base + "-20200105-000000" + partialSuffix: own[:len(backupMagic)+4+10],
	}
	f.plant(files)
	emptyDir := filepath.Join(f.Dir, base+"-20200106-000000"+partialSuffix)
	fullDir := filepath.Join(f.Dir, base+"-20200107-000000"+partialSuffix)
	for _, d := range []string{emptyDir, fullDir} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	inner := filepath.Join(fullDir, base+"-20200101-000000"+partialSuffix)
	if err := os.WriteFile(inner, own, 0o600); err != nil {
		t.Fatal(err)
	}
	// A real leftover shows that the deletion does run.
	leftover := base + "-20200108-000000" + partialSuffix

	check := func(when string) {
		t.Helper()
		f.wantGone([]string{leftover})
		for name, want := range files {
			got, err := os.ReadFile(filepath.Join(f.Dir, name))
			if err != nil || !bytes.Equal(got, want) {
				t.Errorf("%s: %q touched (%v)", when, name, err)
			}
		}
		for _, path := range []string{emptyDir, inner} {
			if !fileExists(path) {
				t.Errorf("%s: %s was deleted", when, path)
			}
		}
	}
	f.plant(map[string][]byte{leftover: own})
	f.E.Advance(time.Minute)
	f.C.backup()
	check("backup")
	f.plant(map[string][]byte{leftover: own})
	f.cleanup()
	check("cleanup")
}

// After a rotation the user is invited to delete the old backups: a leftover
// written before it opens with the old key too, so it must not survive.
func TestUS11_CleanupAfterRotationDeletesLeftoversWithTheOldKey(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	old := unb64(t, f.addStudent("Rossini", "A1").EncryptedProfile)
	data, _ := f.backupBytes()
	if !bytes.Contains(data, old) {
		t.Fatal("the backup lacks the old ciphertext: the test proves nothing")
	}
	f.E.Advance(time.Minute)
	out := f.rotateRegistry()
	if out.Backup == nil {
		t.Fatal("no backup after the rotation")
	}
	f.plantLeftovers(data)
	f.cleanup()
	entries, err := os.ReadDir(f.Dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != out.Backup.FileName {
			t.Errorf("%s survived the cleanup", e.Name())
		}
	}
	if left, _ := readBackup(t, filepath.Join(f.Dir, out.Backup.FileName)); bytes.Contains(left, old) {
		t.Error("the last backup contains data encrypted with the old key")
	}
}
