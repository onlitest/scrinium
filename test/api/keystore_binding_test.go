package apitest

// Tests for spec §3.1 «Database legato al keystore» and «Challenge».
//
// The keystore folder DataDir/keystore is treated as opaque: one file per
// key, names and contents unknown. The tests only snapshot, empty, swap or
// restore it. Keystore "os" is never used.

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/onlitest/scrinium/internal/app"
	"github.com/onlitest/scrinium/internal/config"
)

// keyNames are the keystore keys named by the spec (epoch keys are
// "epoch/<id>").
var keyNames = []string{"users/totp", "audit/signing", "oidc/signing", "oidc/fake-salt", "epoch/"}

// keystoreDir is the folder of the file keystore.
func (e *Env) keystoreDir() string { return filepath.Join(e.DataDir, "keystore") }

// startErr runs app.New on the current config while the app is stopped and
// returns its error. If app.New unexpectedly succeeds the app is closed and
// nil is returned.
func (e *Env) startErr() error {
	e.t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.app != nil {
		e.t.Fatal("app already running")
	}
	a, err := app.New(context.Background(), e.Cfg)
	if err != nil {
		return err
	}
	a.Close()
	return nil
}

// dirSnapshot returns relative path → contents of every regular file under
// dir (empty map if dir does not exist).
func dirSnapshot(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) && p == dir {
				return filepath.SkipDir
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		out[rel] = b
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", dir, err)
	}
	return out
}

func snapshotNames(s map[string][]byte) []string {
	var names []string
	for k := range s {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// wantSameDir fails unless dir has exactly the files and bytes of want.
func wantSameDir(t *testing.T, dir string, want map[string][]byte) {
	t.Helper()
	got := dirSnapshot(t, dir)
	if !equalStrings(snapshotNames(got), snapshotNames(want)) {
		t.Errorf("keystore files = %v, want %v", snapshotNames(got), snapshotNames(want))
		return
	}
	for k, v := range want {
		if !bytes.Equal(got[k], v) {
			t.Errorf("keystore file %s changed", k)
		}
	}
}

// replaceDir removes dir and recreates it with the files of snap (mode 0700
// for folders, 0600 for files).
func replaceDir(t *testing.T, dir string, snap map[string][]byte) {
	t.Helper()
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for rel, b := range snap {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// dbDump returns a canonical dump of every table of the SQLite file: a
// startup failure must not modify the database (logically).
func (e *Env) dbDump() string {
	e.t.Helper()
	db := e.openDB()
	defer db.Close()
	trows, err := db.Query(`SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name`)
	if err != nil {
		e.t.Fatalf("list tables: %v", err)
	}
	var tables []string
	for trows.Next() {
		var n string
		if err := trows.Scan(&n); err != nil {
			e.t.Fatal(err)
		}
		tables = append(tables, n)
	}
	trows.Close()
	var sb strings.Builder
	for _, tbl := range tables {
		rows, err := db.Query(`SELECT * FROM "` + strings.ReplaceAll(tbl, `"`, `""`) + `"`)
		if err != nil {
			e.t.Fatalf("dump %s: %v", tbl, err)
		}
		cols, _ := rows.Columns()
		var lines []string
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				e.t.Fatal(err)
			}
			var parts []string
			for _, v := range vals {
				b, null := asBytes(v)
				if null {
					parts = append(parts, "NULL")
				} else {
					parts = append(parts, hex.EncodeToString(b))
				}
			}
			lines = append(lines, strings.Join(parts, "|"))
		}
		rows.Close()
		sort.Strings(lines)
		fmt.Fprintf(&sb, "== %s (%s)\n%s\n", tbl, strings.Join(cols, ","), strings.Join(lines, "\n"))
	}
	return sb.String()
}

// wantErrorNamesKey fails unless err names one of the spec's keys and does
// not contain the bytes of any keystore file in any common encoding.
func wantErrorNamesKey(t *testing.T, err error, keyFiles ...map[string][]byte) {
	t.Helper()
	msg := err.Error()
	named := false
	for _, k := range keyNames {
		if strings.Contains(msg, k) {
			named = true
		}
	}
	if !named {
		t.Errorf("startup error %q names none of the keys %v", msg, keyNames)
	}
	for _, snap := range keyFiles {
		for name, b := range snap {
			if len(b) < 8 {
				continue
			}
			for enc, v := range encodings(b) {
				if strings.Contains(msg, string(v)) {
					t.Errorf("startup error shows keystore file %s (%s)", name, enc)
				}
			}
		}
	}
}

// stoppedWithYear bootstraps an env (file keystore), opens a year, stops the
// app and returns the env with snapshots of DB and keystore.
func stoppedWithYear(t *testing.T) (*Env, *Principal, string, map[string][]byte) {
	t.Helper()
	e, _, p, _ := bootstrapWithYear(t)
	e.Stop()
	ks := dirSnapshot(t, e.keystoreDir())
	if len(ks) == 0 {
		t.Fatalf("file keystore folder %s is empty after bootstrap", e.keystoreDir())
	}
	return e, p, e.dbDump(), ks
}

// assertUnchanged checks that a failed startup touched neither DB nor
// keystore.
func assertUnchanged(t *testing.T, e *Env, dump string, ks map[string][]byte) {
	t.Helper()
	if got := e.dbDump(); got != dump {
		t.Error("a failed startup modified the database")
	}
	wantSameDir(t, e.keystoreDir(), ks)
}

// Rule 2: on an existing database an empty Keystore means "the recorded one",
// whatever the mode. A database created by the server with the file keystore
// is opened by the desktop app with the same keys.
func TestKeystore_EmptyUsesRecordedKindInDesktopMode(t *testing.T) {
	t.Parallel()
	e, _, p, y := bootstrapWithYear(t)
	before := e.auditRows()
	e.Stop()
	ks := dirSnapshot(t, e.keystoreDir())

	e.Cfg.Mode = config.ModeDesktop
	e.Cfg.Keystore = ""
	e.Start()

	// No key was created or rewritten: the recorded file keystore is used.
	wantSameDir(t, e.keystoreDir(), ks)

	// Login works (TOTP secret decrypts with the same users/totp key).
	c2 := e.newClient()
	c2.login(p, "/")
	if s := c2.session(); s.User.Username != p.Username {
		t.Errorf("session user = %q, want %q", s.User.Username, p.Username)
	}
	// me/keys still returns the year (epoch key found).
	r := c2.Get("/api/v1/me/keys")
	wantStatus(t, r, http.StatusOK)
	var mk MyKeys
	r.JSON(t, &mk)
	found := false
	for _, sy := range mk.SchoolYears {
		if sy.SchoolYearID == y.ID {
			found = true
		}
	}
	if !found {
		t.Errorf("me/keys after desktop restart lacks year %s: %s", y.ID, r.Body)
	}
	// The audit chain written before and after the switch verifies.
	if v := c2.verifyAudit(); v.Status != "ok" || v.FirstBrokenSeq != nil {
		t.Fatalf("verify after desktop restart = %+v, want ok", v)
	}
	if n := len(e.auditRows()); n <= len(before) {
		t.Errorf("audit rows = %d, want more than %d after login", n, len(before))
	}
}

// Rule 2: an explicit keystore different from the recorded one fails with an
// error naming both kinds; nothing changes.
func TestKeystore_ExplicitDifferentKindFails(t *testing.T) {
	t.Parallel()
	e, _, dump, ks := stoppedWithYear(t)
	rowsBefore := len(e.auditRows())

	e.Cfg.Keystore = "memory"
	err := e.startErr()
	if err == nil {
		t.Fatal("app.New with keystore memory on a file-keystore database succeeded, want error")
	}
	if msg := err.Error(); !strings.Contains(msg, "file") || !strings.Contains(msg, "memory") {
		t.Errorf("startup error %q does not name both keystore kinds (file, memory)", msg)
	}
	assertUnchanged(t, e, dump, ks)
	if n := len(e.auditRows()); n != rowsBefore {
		t.Errorf("audit rows = %d after failed start, want %d", n, rowsBefore)
	}

	// Same in desktop mode.
	e.Cfg.Mode = config.ModeDesktop
	if err := e.startErr(); err == nil {
		t.Fatal("app.New (desktop, keystore memory) on a file-keystore database succeeded, want error")
	}
	assertUnchanged(t, e, dump, ks)

	// The recorded keystore still works afterwards.
	e.Cfg.Mode = config.ModeServer
	e.Cfg.Keystore = "file"
	e.Start()
}

// Rule 3: an emptied keystore folder is not refilled with new keys.
func TestKeystore_EmptiedFolderFails(t *testing.T) {
	t.Parallel()
	e, _, dump, ks := stoppedWithYear(t)
	replaceDir(t, e.keystoreDir(), nil)

	for _, kind := range []string{"file", ""} {
		e.Cfg.Keystore = kind
		err := e.startErr()
		if err == nil {
			t.Fatalf("app.New (Keystore %q) with an empty keystore folder succeeded, want error", kind)
		}
		wantErrorNamesKey(t, err, ks)
		assertUnchanged(t, e, dump, map[string][]byte{})
	}

	// Putting the original keys back makes the database usable again.
	replaceDir(t, e.keystoreDir(), ks)
	e.Cfg.Keystore = "file"
	e.Start()
}

// Rule 3: keys of another database (same names, other bytes) are rejected by
// fingerprint, and the foreign keys are left untouched.
func TestKeystore_ForeignKeysFail(t *testing.T) {
	t.Parallel()
	e, _, dump, ks := stoppedWithYear(t)
	_, _, _, otherKS := stoppedWithYear(t)
	replaceDir(t, e.keystoreDir(), otherKS)

	err := e.startErr()
	if err == nil {
		t.Fatal("app.New with another instance's keystore succeeded, want error")
	}
	wantErrorNamesKey(t, err, ks, otherKS)
	assertUnchanged(t, e, dump, otherKS)
}

// Rule 3: a single missing key file is not recreated.
func TestKeystore_OneMissingKeyFails(t *testing.T) {
	t.Parallel()
	e, _, dump, ks := stoppedWithYear(t)
	for _, name := range snapshotNames(ks) {
		t.Run(name, func(t *testing.T) {
			partial := map[string][]byte{}
			for k, v := range ks {
				if k != name {
					partial[k] = v
				}
			}
			replaceDir(t, e.keystoreDir(), partial)
			err := e.startErr()
			if err == nil {
				t.Fatalf("app.New without keystore file %s succeeded, want error", name)
			}
			wantErrorNamesKey(t, err, ks)
			assertUnchanged(t, e, dump, partial)
		})
	}
	replaceDir(t, e.keystoreDir(), ks)
	e.Start()
}

// Rules 3 and 4: the epoch key of an open year is recorded with the year;
// restoring the keystore as it was before the year was opened makes the
// start fail (the epoch key is missing) instead of recreating it.
func TestKeystore_MissingEpochKeyFails(t *testing.T) {
	t.Parallel()
	e, c, _ := bootstrap(t)
	e.Stop()
	beforeYear := dirSnapshot(t, e.keystoreDir())
	e.Start()
	c.openYear("2026/2027", true)
	e.Stop()
	dump := e.dbDump()
	full := dirSnapshot(t, e.keystoreDir())
	if len(full) <= len(beforeYear) {
		t.Fatalf("opening a year added no keystore file (%d before, %d after)", len(beforeYear), len(full))
	}

	replaceDir(t, e.keystoreDir(), beforeYear)
	err := e.startErr()
	if err == nil {
		t.Fatal("app.New without the epoch key of an open year succeeded, want error")
	}
	if !strings.Contains(err.Error(), "epoch") {
		t.Errorf("startup error %q does not name the epoch key", err)
	}
	wantErrorNamesKey(t, err, full)
	assertUnchanged(t, e, dump, beforeYear)

	replaceDir(t, e.keystoreDir(), full)
	e.Start()
}

// A database created with the memory keystore and reopened with Keystore ""
// uses the recorded kind (memory). The spec does not say how long memory keys
// live: either the keys are gone and the start fails naming a key without
// creating anything, or they are still there and everything keeps working.
// Silently new keys (login failing afterwards) are never acceptable.
func TestKeystore_MemoryDatabaseReopened(t *testing.T) {
	t.Parallel()
	e := newEnvWith(t, func(c *config.Config) { c.Keystore = "memory" })
	c := e.newClient()
	p := c.activate(c.doSetup())
	c.login(p, "/")
	e.Stop()
	dump := e.dbDump()

	e.Cfg.Keystore = ""
	if err := e.startErr(); err != nil {
		wantErrorNamesKey(t, err)
		if got := e.dbDump(); got != dump {
			t.Error("a failed startup modified the database")
		}
		if ks := dirSnapshot(t, e.keystoreDir()); len(ks) != 0 {
			t.Errorf("failed start created keystore files %v", snapshotNames(ks))
		}
		return
	}
	e.Start()
	c2 := e.newClient()
	c2.login(p, "/")
	if v := c2.verifyAudit(); v.Status != "ok" {
		t.Fatalf("verify after reopening memory database = %+v, want ok", v)
	}
	if ks := dirSnapshot(t, e.keystoreDir()); len(ks) != 0 {
		t.Errorf("memory database reopened with Keystore \"\" wrote keystore files %v", snapshotNames(ks))
	}
}

// Challenge: same response shape for known and unknown users, never 500, also
// after the database was reopened in desktop mode with the recorded keystore.
func TestKeystore_ChallengeSameShapeKnownUnknown(t *testing.T) {
	t.Parallel()
	e, _, p, _ := bootstrapWithYear(t)
	check := func(stage string) {
		t.Helper()
		c := e.newClient()
		id := c.startLogin("/")
		known := c.challenge(id, p.Username)
		unknown := c.challenge(id, "nessuno.qui")
		for _, r := range []*Response{known, unknown} {
			if r.Status >= 500 {
				t.Fatalf("%s: challenge returned %d: %s", stage, r.Status, r.Body)
			}
			wantStatus(t, r, http.StatusOK)
		}
		var a, b map[string]any
		known.JSON(t, &a)
		unknown.JSON(t, &b)
		if !sameShape(a, b) {
			t.Errorf("%s: challenge shape differs: known %s, unknown %s", stage, known.Body, unknown.Body)
		}
	}
	check("server")
	e.Stop()
	e.Cfg.Mode = config.ModeDesktop
	e.Cfg.Keystore = ""
	e.Start()
	check("desktop restart")
}

// sameShape reports whether two decoded JSON values have the same keys and
// value kinds, recursively.
func sameShape(a, b any) bool {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			w, ok := y[k]
			if !ok || !sameShape(v, w) {
				return false
			}
		}
		return true
	case []any:
		_, ok := b.([]any)
		return ok
	default:
		return fmt.Sprintf("%T", a) == fmt.Sprintf("%T", b)
	}
}

// newEnvWith is newEnv with a config tweak applied before the first start.
func newEnvWith(t *testing.T, tweak func(*config.Config)) *Env {
	t.Helper()
	e := newEnv(t)
	e.Stop()
	if err := os.RemoveAll(e.DataDir); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(e.DataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	tweak(&e.Cfg)
	e.Start()
	return e
}
