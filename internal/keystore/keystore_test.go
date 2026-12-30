package keystore

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func exercise(t *testing.T, ks Keystore) {
	t.Helper()
	if _, err := ks.Get("epoch/x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get missing: %v", err)
	}
	if err := ks.Put("epoch/x", []byte{1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	v, err := ks.Get("epoch/x")
	if err != nil || !bytes.Equal(v, []byte{1, 2, 3}) {
		t.Fatalf("Get = %v, %v", v, err)
	}
	if err := ks.Delete("epoch/x"); err != nil {
		t.Fatal(err)
	}
	if err := ks.Delete("epoch/x"); err != nil {
		t.Fatal(err)
	}
	if _, err := ks.Get("epoch/x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after delete: %v", err)
	}
}

func TestMemory(t *testing.T) { exercise(t, NewMemory()) }

func TestFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ks")
	ks, err := NewFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	exercise(t, ks)
	if err := ks.Put("audit/signing", []byte("s")); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		return // no Unix permission bits there
	}
	st, err := os.Stat(ks.path("audit/signing"))
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("file mode = %v, want 0600", st.Mode().Perm())
	}
	ds, _ := os.Stat(dir)
	if ds.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode = %v, want 0700", ds.Mode().Perm())
	}
}

func TestFingerprint(t *testing.T) {
	a, b := Fingerprint([]byte("k1")), Fingerprint([]byte("k2"))
	if len(a) != 32 || bytes.Equal(a, b) {
		t.Fatalf("fingerprints %x, %x", a, b)
	}
	if !MatchesFingerprint([]byte("k1"), a) || MatchesFingerprint([]byte("k2"), a) {
		t.Fatal("MatchesFingerprint")
	}
}
