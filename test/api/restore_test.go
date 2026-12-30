package apitest

// US-33: restoring a backup on a new installation (fetta-4 §4).

import (
	"bytes"
	"crypto/ed25519"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/onlitest/scrinium/internal/config"
)

func memoryKeystore(c *config.Config) { c.Keystore = "memory" }

// newTarget is an empty installation, one minute after the source.
func newTarget(t *testing.T, src *KeyFixture, tweaks ...func(*config.Config)) *Env {
	t.Helper()
	e := newEnvWith(t, func(c *config.Config) {
		for _, tw := range tweaks {
			tw(c)
		}
	})
	e.SetTime(src.E.Now().Add(time.Minute))
	return e
}

// backupBytes makes a backup and returns the file.
func (f *KeyFixture) backupBytes() ([]byte, backupCreated) {
	f.t.Helper()
	b := f.C.backup()
	data, _ := readBackup(f.t, filepath.Join(f.Dir, b.FileName))
	return data, b
}

// wantStillEmpty checks that the installation is not configured and that a
// first setup is still possible.
func wantStillEmpty(t *testing.T, e *Env) {
	t.Helper()
	c := e.newClient()
	if getSetupStatus(t, c).Configured {
		t.Fatal("configured after a failed restore")
	}
	c.login(c.activate(c.doSetup()), "/")
}

func TestUS33_RestoreBringsBackDataKeysAndLogins(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	students := []*RealStudent{f.addStudent("Rossini", "A1"), f.addStudent("Verdini", "")}
	ini, k := f.createInitiative()
	secrets := f.generate(ini, k, students[0].Student, students[1].Student)
	tc := f.holder("Adalgisa", "Bianchini", "teacher")
	f.grantAll(ini, k, tc)
	data, made := f.backupBytes()

	e := newTarget(t, f, memoryKeystore)
	c := e.newClient()
	cand := c.uploadOK(data)
	if !cand.CreatedAt.Equal(made.CreatedAt) || cand.SchoolCode != schoolCode || cand.SchoolName != schoolName ||
		len(cand.SchoolYears) != 1 || cand.SchoolYears[0].ID != f.Year.ID || cand.SchoolYears[0].Label != f.Year.Label {
		t.Errorf("candidate = %+v", cand)
	}
	if getSetupStatus(t, c).Configured {
		t.Error("configured by the upload alone")
	}
	wantStatus(t, c.restore(cand.RestoreID, epochEntry(f.Year.ID, f.YearKeys.EpochKey)), http.StatusNoContent)

	// The very next request sees the restored data; old sessions are gone.
	if s := getSetupStatus(t, c); !s.Configured || !s.PrincipalActive || !s.SchoolYearOpen {
		t.Errorf("setup status = %+v, want everything done", s)
	}
	stale := e.newClient()
	stale.Token = f.C.Token
	wantSessionClosed(t, "the source PC", stale)

	c.login(f.P, "/")
	if got := c.session().User.ID; got != f.UserID {
		t.Errorf("user = %s, want %s", got, f.UserID)
	}
	wantRegistryKey(t, c, f.UserPriv, f.Registry)
	wantYearKeys(t, c, f.UserPriv, f.First)
	wantInitiativeKeys(t, c, f.UserPriv, map[string][]byte{ini.ID: k.Key})
	list := c.listStudents(f.Year.ID, nil)
	if len(list) != 2 {
		t.Fatalf("students = %d, want 2", len(list))
	}
	// Students and credentials created at the same instant are listed by
	// random id: compare them by id.
	profiles := map[string][]byte{students[0].ID: students[0].Profile, students[1].ID: students[1].Profile}
	for _, s := range list {
		if want := profiles[s.ID]; want == nil || !bytes.Equal(openEnv(t, f.Registry, unb64(t, s.EncryptedProfile)), want) {
			t.Errorf("student %s differs from the source", s.ID)
		}
		delete(profiles, s.ID)
	}
	d := decodeData(t, c.Post(exportPath(ini.ID), map[string]any{"reason": "audit"}))
	got := map[string]bool{}
	for _, r := range d.Rows {
		got[string(openEnv(t, k.Key, unb64(t, r.AiIDEnc)))] = true
	}
	if len(got) != 2 || !got[string(secrets[0].Raw)] || !got[string(secrets[1].Raw)] {
		t.Errorf("export of the restored initiative = %+v", d.Rows)
	}

	t2 := e.newClient()
	t2.login(tc.P, "/")
	wantRegistryKey(t, t2, tc.Priv, f.Registry)
	wantInitiativeKeys(t, t2, tc.Priv, map[string][]byte{ini.ID: k.Key})

	row := wantAudit(t, e.auditRows(), "backup", "restored")
	if row.ActorID != nil {
		t.Errorf("backup/restored actor = %s, want none", *row.ActorID)
	}
	f.wantAfterContains(row, made.CreatedAt.UTC().Format("2006-01-02"))
	if v := c.verifyAudit(); v.Status != "ok" {
		t.Errorf("audit verify = %+v, want ok", v)
	}
}

func TestUS33_RestoredAppSurvivesARestart(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, memoryKeystore)
	data, _ := f.backupBytes()
	e := newTarget(t, f)
	c := e.newClient()
	wantStatus(t, c.restore(c.uploadOK(data).RestoreID, epochEntry(f.Year.ID, f.YearKeys.EpochKey)), http.StatusNoContent)
	c.login(f.P, "/")
	e.Restart()
	c.session()
	c.login(f.P, "/")
	wantYearKeys(t, c, f.UserPriv, f.First)
	if v := c.verifyAudit(); v.Status != "ok" {
		t.Errorf("audit verify after a restart = %+v", v)
	}
}

func TestUS33_BackupStateStartsEmptyAfterRestore(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir, desktopMode)
	wantStatus(t, f.C.Put(backupFolderPath, map[string]any{"folder": f.Dir}), http.StatusOK)
	f.C.backup()
	f.E.Advance(time.Minute)
	data, _ := f.backupBytes() // its database knows the folder and the first backup
	e := newTarget(t, f, desktopMode)
	c := e.newClient()
	wantStatus(t, c.restore(c.uploadOK(data).RestoreID, epochEntry(f.Year.ID, f.YearKeys.EpochKey)), http.StatusNoContent)
	c.login(f.P, "/")
	if s := c.backupStatus(); s.Folder != nil || s.LastBackup != nil || s.LastError != nil || !s.Reminder {
		t.Errorf("status = %+v, want no folder and no backup", s)
	}
}

// The restored installation makes backups that can be restored in turn.
func TestUS33_BackupOfARestoredInstallation(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	data, _ := f.backupBytes()
	dir := t.TempDir()
	e := newTarget(t, f, func(c *config.Config) { c.BackupDir = dir })
	c := e.newClient()
	wantStatus(t, c.restore(c.uploadOK(data).RestoreID, epochEntry(f.Year.ID, f.YearKeys.EpochKey)), http.StatusNoContent)
	c.login(f.P, "/")
	again, p := readBackup(t, filepath.Join(dir, c.backup().FileName))
	if !p.signatureOK(t) || p.Header.SigningPublicKey != parseBackup(t, data).Header.SigningPublicKey {
		t.Error("the new backup is not signed with the restored key")
	}
	e2 := newTarget(t, f)
	e2.SetTime(e.Now().Add(time.Minute))
	c2 := e2.newClient()
	wantStatus(t, c2.restore(c2.uploadOK(again).RestoreID, epochEntry(f.Year.ID, f.YearKeys.EpochKey)), http.StatusNoContent)
	c2.login(f.P, "/")
}

func TestUS33_WrongEpochKeyChangesNothingAndCanBeRetried(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	data, _ := f.backupBytes()
	e := newTarget(t, f)
	c := e.newClient()
	id := c.uploadOK(data).RestoreID
	dump, ks := e.stateDump(), dirSnapshot(t, e.keystoreDir())

	err := wantError(t, c.restore(id, epochEntry(f.Year.ID, randBytes(t, 32))), http.StatusUnprocessableEntity, "epoch_key_mismatch")
	if _, ok := err.Error.Fields["epoch_keys[0].epoch_key"]; !ok {
		t.Errorf("fields = %v, want epoch_keys[0].epoch_key", err.Error.Fields)
	}
	wantFieldError(t, c.restore(id), "epoch_keys")
	wantFieldPrefix(t, c.restore(id, epochEntry(f.Year.ID, randBytes(t, 31))), "epoch_keys")
	e.wantUnchanged("refused restore", dump)
	wantSameDir(t, e.keystoreDir(), ks)
	if getSetupStatus(t, c).Configured {
		t.Fatal("configured after refused restores")
	}

	wantStatus(t, c.restore(id, epochEntry(f.Year.ID, f.YearKeys.EpochKey)), http.StatusNoContent)
	c.login(f.P, "/")
}

func TestUS33_EveryOpenYearNeedsItsEpochKey(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	second := f.openSecond()
	data, _ := f.backupBytes()
	e := newTarget(t, f)
	c := e.newClient()
	cand := c.uploadOK(data)
	if len(cand.SchoolYears) != 2 {
		t.Fatalf("years = %+v, want 2", cand.SchoolYears)
	}
	one, two := epochEntry(f.Year.ID, f.YearKeys.EpochKey), epochEntry(second.Year.ID, second.Keys.EpochKey)
	wantFieldError(t, c.restore(cand.RestoreID, one), "epoch_keys")
	// Keys of the wrong year; the index is the one in the request.
	err := wantError(t, c.restore(cand.RestoreID, one, epochEntry(second.Year.ID, f.YearKeys.EpochKey)),
		http.StatusUnprocessableEntity, "epoch_key_mismatch")
	if _, ok := err.Error.Fields["epoch_keys[1].epoch_key"]; !ok || len(err.Error.Fields) != 1 {
		t.Errorf("fields = %v, want only epoch_keys[1].epoch_key", err.Error.Fields)
	}
	wantStatus(t, c.restore(cand.RestoreID, two, one), http.StatusNoContent)
	c.login(f.P, "/")
	wantYearKeys(t, c, f.UserPriv, f.First, second)
}

func TestUS33_DamagedFilesAreRefused(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	data, _ := f.backupBytes()
	p := parseBackup(t, data)
	flip := func(i int) []byte {
		b := bytes.Clone(data)
		b[i] ^= 0x01
		return b
	}
	dbStart := 20 + len(p.RawHeader)
	e := newTarget(t, f)
	c := e.newClient()
	for name, bad := range map[string][]byte{
		"empty":                  {},
		"not a backup":           bytes.Repeat([]byte("synthetic "), 100),
		"plain database":         p.DB,
		"header only":            data[:dbStart],
		"half":                   data[:len(data)/2],
		"last byte missing":      data[:len(data)-1],
		"extra byte":             append(bytes.Clone(data), 0),
		"magic modified":         flip(0),
		"header length modified": flip(16),
		"school name modified":   flip(20 + bytes.Index(p.RawHeader, []byte(schoolName))),
		"database modified":      flip(dbStart + len(p.DB)/2),
		"signature modified":     flip(len(data) - 1),
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, c.uploadBackup(bad), http.StatusUnprocessableEntity, "backup_invalid")
		})
	}
	wantStillEmpty(t, e)
}

// A file altered and signed again with another key looks intact; the private
// key inside app_keys_enc unmasks it.
func TestUS33_FileSignedAgainByAnotherKeyIsRefused(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	data, _ := f.backupBytes()
	key := ed25519.NewKeyFromSeed(randBytes(t, 32))
	forged := parseBackup(t, data).forge(t, key, func(h map[string]any) {
		h["school_name"] = "Scuola Alterata"
		h["signing_public_key"] = b64(key.Public().(ed25519.PublicKey))
	})
	e := newTarget(t, f)
	c := e.newClient()
	id := c.uploadOK(forged).RestoreID
	wantError(t, c.restore(id, epochEntry(f.Year.ID, f.YearKeys.EpochKey)), http.StatusUnprocessableEntity, "backup_invalid")
	wantStillEmpty(t, e)
}

func TestUS33_NewerFilesAreRefused(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	data, _ := f.backupBytes()
	p := parseBackup(t, data)
	key := signingKey(t, p.appKeys(t, 0, f.YearKeys.EpochKey)["audit/signing"])
	c := newTarget(t, f).newClient()
	for field, value := range map[string]any{"version": 2, "schema_version": p.Header.SchemaVersion + 1000} {
		t.Run(field, func(t *testing.T) {
			newer := p.forge(t, key, func(h map[string]any) { h[field] = value })
			wantError(t, c.uploadBackup(newer), http.StatusUnprocessableEntity, "backup_too_new")
		})
	}
	// The same forging without edits is accepted: the refusals above are due
	// to the versions.
	c.uploadOK(p.forge(t, key, func(map[string]any) {}))
}

func TestUS33_OnlyOnAnEmptyInstallation(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	data, _ := f.backupBytes()
	wantError(t, f.C.uploadBackup(data), http.StatusConflict, "already_configured")
	wantError(t, f.E.newClient().uploadBackup(data), http.StatusConflict, "already_configured")

	// The school is created between the upload and the restore.
	e := newTarget(t, f)
	c := e.newClient()
	id := c.uploadOK(data).RestoreID
	c.doSetup()
	entry := epochEntry(f.Year.ID, f.YearKeys.EpochKey)
	dump := e.stateDump()
	wantError(t, c.restore(id, entry), http.StatusConflict, "already_configured")
	e.wantUnchanged("restore over a school", dump)

	// A second restore after a successful one.
	c2 := newTarget(t, f).newClient()
	id = c2.uploadOK(data).RestoreID
	wantStatus(t, c2.restore(id, entry), http.StatusNoContent)
	wantError(t, c2.restore(id, entry), http.StatusConflict, "already_configured")
}

func TestUS33_UploadExpiresAfterThirtyMinutes(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	data, _ := f.backupBytes()
	e := newTarget(t, f)
	c := e.newClient()
	entry := epochEntry(f.Year.ID, f.YearKeys.EpochKey)
	wantError(t, c.restore(b64(randBytes(t, 16)), entry), http.StatusNotFound, "not_found")
	wantError(t, c.restore(newUUID(t), entry), http.StatusNotFound, "not_found")

	id := c.uploadOK(data).RestoreID
	e.Advance(31 * time.Minute)
	wantError(t, c.restore(id, entry), http.StatusNotFound, "not_found")
	id = c.uploadOK(data).RestoreID
	e.Advance(29 * time.Minute)
	wantStatus(t, c.restore(id, entry), http.StatusNoContent)
}

func TestUS33_FailedRestoreLeavesTheEmptyInstallationUsable(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	data, _ := f.backupBytes()
	e := newTarget(t, f)
	c := e.newClient()
	id := c.uploadOK(data).RestoreID
	wantError(t, c.restore(id, epochEntry(f.Year.ID, randBytes(t, 32))), http.StatusUnprocessableEntity, "epoch_key_mismatch")
	e.Restart()
	wantStillEmpty(t, e)
}
