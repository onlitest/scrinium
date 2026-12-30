package restore

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/onlitest/scrinium/internal/keystore"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// An interrupted restore (docs/specs/fetta-4.md §4): an error changes neither
// the database nor the keystore; a crash is completed at the next start or
// leaves the empty, usable installation.

const (
	testKind    = "memory"
	testPending = "restore/pending"
)

var (
	testEpoch = keystore.EpochKey("year-1")

	// The empty installation has its own app keys and no epoch key.
	oldKeys = map[string][]byte{
		keystore.AuditSigning:   []byte("old-audit"),
		keystore.TOTPEncryption: []byte("old-totp"),
	}
	// The restore replaces those keys and adds an epoch key.
	newKeys = map[string][]byte{
		keystore.AuditSigning:   []byte("new-audit"),
		keystore.TOTPEncryption: []byte("new-totp"),
		testEpoch:               []byte("new-epoch"),
	}

	errInjected = errors.New("injected failure")
)

// crash is the panic value that stands for the death of the process.
type crash struct{}

// faultyKeystore runs a fault around the Nth write. It outlives the "process",
// like a real keystore, and remembers every name it was asked to store.
type faultyKeystore struct {
	*keystore.Memory
	names  map[string]bool
	before func(op string) error // called before a Put or Delete takes effect
	after  func(op string)       // called once it took effect
}

func (k *faultyKeystore) Put(name string, value []byte) error {
	return k.write("put", func() error {
		k.names[name] = true
		return k.Memory.Put(name, value)
	})
}

func (k *faultyKeystore) Delete(name string) error {
	return k.write("delete", func() error { return k.Memory.Delete(name) })
}

func (k *faultyKeystore) write(op string, do func() error) error {
	if k.before != nil {
		if err := k.before(op); err != nil {
			return err
		}
	}
	if err := do(); err != nil {
		return err
	}
	if k.after != nil {
		k.after(op)
	}
	return nil
}

// crashAt makes the process die at the nth write, just before or just after it
// takes effect. The returned flag tells whether that write was reached.
func (k *faultyKeystore) crashAt(n int, afterEffect bool) *bool {
	fired, count := new(bool), 0
	hit := func() {
		if count++; count == n {
			*fired = true
			panic(crash{})
		}
	}
	if afterEffect {
		k.after = func(string) { hit() }
	} else {
		k.before = func(string) error { hit(); return nil }
	}
	return fired
}

// failPutAt makes only the nth Put return an error.
func (k *faultyKeystore) failPutAt(n int) *bool {
	fired, count := new(bool), 0
	k.before = func(op string) error {
		if op != "put" {
			return nil
		}
		if count++; count == n {
			*fired = true
			return errInjected
		}
		return nil
	}
	return fired
}

func (k *faultyKeystore) heal() { k.before, k.after = nil, nil }

// images holds the bytes of the empty and of the restored database.
type images struct{ empty, restored []byte }

func newImages(t *testing.T) images {
	t.Helper()
	return images{empty: databaseImage(t, false), restored: databaseImage(t, true)}
}

func databaseImage(t *testing.T, withSchool bool) []byte {
	t.Helper()
	ctx, path := t.Context(), filepath.Join(t.TempDir(), "image.db")
	st, err := store.Open(ctx, "sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	err = st.Queries.CreateKeystoreBinding(ctx, sqlcdb.CreateKeystoreBindingParams{Kind: testKind, CreatedAt: 1})
	if err == nil && withSchool {
		err = st.Queries.CreateSchool(ctx, sqlcdb.CreateSchoolParams{
			ID: "school-1", Code: "XXIS000000", Name: "Istituto di prova", CreatedAt: 1,
		})
	}
	if err = errors.Join(err, st.Close()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// installation is an empty installation with a prepared database to restore.
type installation struct {
	ks       *faultyKeystore
	dir      string // holds only the database
	db       string
	prepared string
}

func newInstallation(t *testing.T, img images) *installation {
	t.Helper()
	in := &installation{
		ks:       &faultyKeystore{Memory: keystore.NewMemory(), names: map[string]bool{}},
		dir:      t.TempDir(),
		prepared: filepath.Join(t.TempDir(), "prepared.db"),
	}
	in.db = filepath.Join(in.dir, "scrinium.db")
	writeFile(t, in.db, img.empty)
	writeFile(t, in.prepared, img.restored)
	for name, value := range oldKeys {
		if err := in.ks.Put(name, value); err != nil {
			t.Fatal(err)
		}
	}
	return in
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func verifyOK() error { return nil }

func (in *installation) install(verify func() error) error {
	return Install(in.ks, in.db, in.prepared, newKeys, verify)
}

func (in *installation) resume(ctx context.Context) error {
	open := func(kind string) (keystore.Keystore, error) {
		if kind != testKind {
			return nil, fmt.Errorf("unexpected keystore kind %q", kind)
		}
		return in.ks, nil
	}
	return Resume(ctx, open, in.db)
}

// crashes runs fn and reports whether the simulated process died in it.
func crashes(fn func() error) (died bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(crash); !ok {
				panic(r)
			}
			died = true
		}
	}()
	return false, fn()
}

// restart is the next start of the app: Resume succeeds, and a further Resume
// changes nothing.
func (in *installation) restart(t *testing.T) {
	t.Helper()
	in.ks.heal()
	if err := in.resume(t.Context()); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	files, keys := in.files(t), in.keys(t)
	if err := in.resume(t.Context()); err != nil {
		t.Fatalf("second Resume: %v", err)
	}
	if !equalMaps(files, in.files(t)) || !equalMaps(keys, in.keys(t)) {
		t.Error("a second Resume changed the installation")
	}
}

func equalMaps(a, b map[string][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for name, value := range a {
		other, ok := b[name]
		if !ok || !bytes.Equal(value, other) {
			return false
		}
	}
	return true
}

func (in *installation) files(t *testing.T) map[string][]byte {
	t.Helper()
	entries, err := os.ReadDir(in.dir)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(in.dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[e.Name()] = data
	}
	return files
}

// keys returns every entry of the keystore.
func (in *installation) keys(t *testing.T) map[string][]byte {
	t.Helper()
	keys := map[string][]byte{}
	for name := range in.ks.names {
		value, err := in.ks.Get(name)
		if errors.Is(err, keystore.ErrNotFound) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		keys[name] = value
	}
	return keys
}

// isRestored reports whether the database in place is the restored one. The
// database must open.
func (in *installation) isRestored(t *testing.T) bool {
	t.Helper()
	st, err := store.Open(t.Context(), "sqlite", in.db)
	if err != nil {
		t.Fatalf("the database does not open: %v", err)
	}
	defer st.Close()
	n, err := st.Queries.CountSchools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return n == 1
}

// check verifies that database and keys are all old or all new, with no
// leftover file or keystore entry.
func (in *installation) check(t *testing.T, wantRestored bool) {
	t.Helper()
	for name := range in.files(t) {
		if name != filepath.Base(in.db) {
			t.Errorf("leftover file %s", name)
		}
	}
	if got := in.isRestored(t); got != wantRestored {
		t.Errorf("restored database in place = %v, want %v", got, wantRestored)
	}
	want := oldKeys
	if wantRestored {
		want = newKeys
	}
	if got := in.keys(t); !equalMaps(got, want) {
		t.Errorf("keystore = %q, want %q", got, want)
	}
}

func TestInstallReplacesDatabaseAndKeys(t *testing.T) {
	in := newInstallation(t, newImages(t))
	// Files of the old database that must not be applied to the new one.
	writeFile(t, in.db+"-wal", nil)
	writeFile(t, in.db+"-shm", nil)

	verified := false
	err := in.install(func() error {
		verified = true
		if !in.isRestored(t) {
			t.Error("verify ran before the new database was in place")
		}
		for name, want := range newKeys {
			if got, err := in.ks.Get(name); err != nil || !bytes.Equal(got, want) {
				t.Errorf("in verify, key %s = %q, %v", name, got, err)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !verified {
		t.Error("verify was not called")
	}
	in.check(t, true)
	in.restart(t)
	in.check(t, true)
}

func TestInstallVerifyErrorRestoresPreviousState(t *testing.T) {
	in := newInstallation(t, newImages(t))
	if err := in.install(func() error { return errInjected }); !errors.Is(err, errInjected) {
		t.Fatalf("err = %v, want the error of verify", err)
	}
	in.check(t, false)
	in.restart(t)
	in.check(t, false)
}

func TestInstallMissingPreparedFileChangesNothing(t *testing.T) {
	in := newInstallation(t, newImages(t))
	in.prepared += ".missing"
	if err := in.install(verifyOK); err == nil {
		t.Fatal("Install succeeded without a prepared database")
	}
	in.check(t, false)
}

func TestInstallFailingPutRestoresPreviousState(t *testing.T) {
	img := newImages(t)
	everyWrite(t, 1+len(newKeys), func(t *testing.T, n int) bool {
		in := newInstallation(t, img)
		fired := in.ks.failPutAt(n)
		err := in.install(verifyOK)
		if !*fired {
			return false
		}
		if !errors.Is(err, errInjected) {
			t.Fatalf("err = %v, want the injected failure", err)
		}
		in.ks.heal()
		in.check(t, false)
		in.restart(t)
		in.check(t, false)
		return true
	})
}

// After an error the user may try again.
func TestInstallSucceedsAfterAFailure(t *testing.T) {
	img := newImages(t)
	in := newInstallation(t, img)
	if err := in.install(func() error { return errInjected }); err == nil {
		t.Fatal("Install ignored the error of verify")
	}
	writeFile(t, in.prepared, img.restored)
	if err := in.install(verifyOK); err != nil {
		t.Fatal(err)
	}
	in.check(t, true)
}

func TestResumeAfterCrashAtEveryWrite(t *testing.T) {
	img := newImages(t)
	for _, afterEffect := range []bool{false, true} {
		t.Run(moment(afterEffect), func(t *testing.T) {
			// The pending entry, each key, and the removal of the entry.
			everyWrite(t, 2+len(newKeys), func(t *testing.T, n int) bool {
				in := newInstallation(t, img)
				fired := in.ks.crashAt(n, afterEffect)
				died, err := crashes(func() error { return in.install(verifyOK) })
				if !*fired {
					return false
				}
				if !died {
					t.Fatalf("Install survived the crash: %v", err)
				}
				// Once the pending entry is written, it only goes forward.
				wantRestored := in.ks.names[testPending]
				in.restart(t)
				in.check(t, wantRestored)
				return true
			})
		})
	}
}

func TestResumeAfterCrashInVerify(t *testing.T) {
	in := newInstallation(t, newImages(t))
	died, err := crashes(func() error {
		return in.install(func() error { panic(crash{}) })
	})
	if !died {
		t.Fatalf("Install survived the crash: %v", err)
	}
	in.restart(t)
	in.check(t, true)
}

// The process dies while Install is putting the previous state back: either
// outcome is fine, a mixture is not.
func TestResumeAfterCrashDuringRollback(t *testing.T) {
	img := newImages(t)
	for _, afterEffect := range []bool{false, true} {
		t.Run(moment(afterEffect), func(t *testing.T) {
			// Each key is put back and the pending entry removed.
			everyWrite(t, 1+len(newKeys), func(t *testing.T, n int) bool {
				in := newInstallation(t, img)
				var fired *bool
				died, err := crashes(func() error {
					return in.install(func() error {
						fired = in.ks.crashAt(n, afterEffect)
						return errInjected
					})
				})
				if fired == nil {
					t.Fatalf("verify was not called: %v", err)
				}
				if !*fired {
					return false
				}
				if !died {
					t.Fatalf("Install survived the crash: %v", err)
				}
				in.restart(t)
				in.check(t, in.isRestored(t))
				return true
			})
		})
	}
}

// The process dies between moving the old database aside and putting the new
// one in place, so no file has the name of the database.
func TestResumeWithoutDatabaseInPlace(t *testing.T) {
	in := newInstallation(t, newImages(t))
	in.ks.crashAt(1+len(newKeys), true) // the last key was just stored
	if died, err := crashes(func() error { return in.install(verifyOK) }); !died {
		t.Fatalf("Install survived the crash: %v", err)
	}
	if _, err := os.Stat(in.db + ".restore"); err != nil {
		t.Fatalf("the new database should still be waiting: %v", err)
	}
	if err := os.Rename(in.db, in.db+".previous"); err != nil {
		t.Fatal(err)
	}
	in.restart(t)
	in.check(t, true)
}

func TestResumeSurvivesItsOwnCrash(t *testing.T) {
	img := newImages(t)
	for _, afterEffect := range []bool{false, true} {
		t.Run(moment(afterEffect), func(t *testing.T) {
			everyWrite(t, 1, func(t *testing.T, n int) bool {
				in := newInstallation(t, img)
				in.ks.crashAt(1, true) // only the pending entry was written
				if died, err := crashes(func() error { return in.install(verifyOK) }); !died {
					t.Fatalf("Install survived the crash: %v", err)
				}
				in.ks.heal()
				fired := in.ks.crashAt(n, afterEffect)
				died, err := crashes(func() error { return in.resume(t.Context()) })
				if !*fired {
					return false
				}
				if !died {
					t.Fatalf("Resume survived the crash: %v", err)
				}
				in.restart(t)
				in.check(t, true)
				return true
			})
		})
	}
}

func TestResumeWithNothingToDo(t *testing.T) {
	t.Run("ordinary start", func(t *testing.T) {
		in := newInstallation(t, newImages(t))
		before := in.files(t)
		in.restart(t)
		if !equalMaps(before, in.files(t)) {
			t.Error("Resume touched the files")
		}
		in.check(t, false)
	})
	t.Run("first start, no database yet", func(t *testing.T) {
		in := newInstallation(t, images{})
		if err := os.Remove(in.db); err != nil {
			t.Fatal(err)
		}
		in.restart(t)
		if files := in.files(t); len(files) != 0 {
			t.Errorf("Resume created %d files", len(files))
		}
	})
}

func moment(afterEffect bool) string {
	if afterEffect {
		return "after the write"
	}
	return "before the write"
}

// everyWrite calls fn with n = 1, 2, … until fn returns false because the nth
// write does not exist. At least atLeast writes must exist.
func everyWrite(t *testing.T, atLeast int, fn func(t *testing.T, n int) bool) {
	t.Helper()
	for n, more := 1, true; more; n++ {
		if n > 100 {
			t.Fatal("too many writes")
		}
		t.Run(fmt.Sprintf("write %d", n), func(t *testing.T) {
			reached := fn(t, n) // a Fatal in fn leaves more true: go on with the next
			if !reached && n <= atLeast {
				t.Errorf("write %d not reached, want at least %d", n, atLeast)
			}
			more = reached
		})
	}
}
