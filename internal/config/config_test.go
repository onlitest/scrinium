package config

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestLoadDefaultsSQLiteInDataDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SCRINIUM_DATA_DIR", dir)
	t.Setenv("SCRINIUM_DB_DRIVER", "")
	t.Setenv("SCRINIUM_DB_DSN", "")

	c, err := Load(ModeServer)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "scrinium.db"); c.DBDSN != want {
		t.Fatalf("DSN = %q, want %q", c.DBDSN, want)
	}
}

func TestLoadPostgresRequiresDSN(t *testing.T) {
	t.Setenv("SCRINIUM_DATA_DIR", t.TempDir())
	t.Setenv("SCRINIUM_DB_DRIVER", "postgres")
	t.Setenv("SCRINIUM_DB_DSN", "")
	if _, err := Load(ModeServer); err == nil {
		t.Fatal("expected an error without a postgres DSN")
	}
}

func TestLoadNewFieldDefaults(t *testing.T) {
	t.Setenv("SCRINIUM_DATA_DIR", t.TempDir())
	t.Setenv("SCRINIUM_ADDR", "127.0.0.1:9999")
	for _, k := range []string{"SCRINIUM_PUBLIC_URL", "SCRINIUM_KEYSTORE", "SCRINIUM_ARGON2_MEMORY_KIB",
		"SCRINIUM_ARGON2_ITERATIONS", "SCRINIUM_ARGON2_PARALLELISM", "SCRINIUM_DB_DRIVER", "SCRINIUM_DB_DSN"} {
		t.Setenv(k, "")
	}
	c, err := Load(ModeServer)
	if err != nil {
		t.Fatal(err)
	}
	// The keystore is decided by app.New from the database: Load leaves it
	// unset, and DefaultKeystore gives the default for a new database.
	if c.PublicURL != "http://127.0.0.1:9999" || c.Keystore != "" || DefaultKeystore(ModeServer) != KeystoreFile {
		t.Fatalf("PublicURL %q, Keystore %q", c.PublicURL, c.Keystore)
	}
	if c.Argon2MemoryKiB != 65536 || c.Argon2Iterations != 3 || c.Argon2Parallelism != 1 {
		t.Fatalf("argon2 = %d/%d/%d", c.Argon2MemoryKiB, c.Argon2Iterations, c.Argon2Parallelism)
	}
	if c.Clock == nil {
		t.Fatal("clock missing or cookies secure over http")
	}
	d, err := Load(ModeDesktop)
	if err != nil {
		t.Fatal(err)
	}
	if d.Keystore != "" || DefaultKeystore(ModeDesktop) != KeystoreOS {
		t.Fatalf("desktop keystore = %q (default %q), want unset (default os)", d.Keystore, DefaultKeystore(ModeDesktop))
	}
}

func TestLoadRejectsLowArgon2Memory(t *testing.T) {
	t.Setenv("SCRINIUM_DATA_DIR", t.TempDir())
	t.Setenv("SCRINIUM_ARGON2_MEMORY_KIB", "1024")
	if _, err := Load(ModeServer); err == nil {
		t.Fatal("expected an error with memory below the minimum")
	}
}

func TestLoadTrustedProxies(t *testing.T) {
	t.Setenv("SCRINIUM_DATA_DIR", t.TempDir())
	for _, c := range []struct {
		value string
		want  []string
	}{
		{"", nil},
		{"192.0.2.1", []string{"192.0.2.1/32"}},
		{"2001:db8::1", []string{"2001:db8::1/128"}},
		{"::ffff:192.0.2.1", []string{"192.0.2.1/32"}},
		{"192.0.2.0/24", []string{"192.0.2.0/24"}},
		{"2001:db8::/32", []string{"2001:db8::/32"}},
		{" 192.0.2.1 , 198.51.100.0/24,\t2001:db8::1 ", []string{"192.0.2.1/32", "198.51.100.0/24", "2001:db8::1/128"}},
	} {
		t.Setenv("SCRINIUM_TRUSTED_PROXIES", c.value)
		cfg, err := Load(ModeServer)
		if err != nil {
			t.Errorf("%q: %v", c.value, err)
			continue
		}
		var got []string
		for _, p := range cfg.TrustedProxies {
			got = append(got, p.String())
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q: proxies = %v, want %v", c.value, got, c.want)
		}
	}
}

func TestLoadRejectsInvalidTrustedProxies(t *testing.T) {
	t.Setenv("SCRINIUM_DATA_DIR", t.TempDir())
	for _, v := range []string{
		"proxy.example", "*", "192.0.2", "192.0.2.256", "192.0.2.1:8080", "192.0.2.0/33", "192.0.2.0/", "2001:db8::/129",
		"192.0.2.1 198.51.100.1", "192.0.2.1;198.51.100.1", "192.0.2.1,proxy.example",
		// Mapped networks would never match.
		"::ffff:192.0.2.0/120", "::ffff:0:0/96",
		// Every address: anyone could forge theirs.
		"0.0.0.0/0", "::/0", "192.0.2.1/0", "192.0.2.1, 0.0.0.0/0",
	} {
		t.Setenv("SCRINIUM_TRUSTED_PROXIES", v)
		if cfg, err := Load(ModeServer); err == nil {
			t.Errorf("%q: accepted as %v", v, cfg.TrustedProxies)
		}
	}
}
