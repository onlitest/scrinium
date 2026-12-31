// Package config reads the Scrinium configuration from environment variables.
//
// The same keys apply to every installation mode: desktop (Wails, single
// workstation) and school server (Docker or VM).
package config

import (
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/onlitest/scrinium/internal/clock"
)

// Mode is the installation mode.
type Mode string

const (
	// ModeDesktop is the Wails app on a single PC, with the SQLite database in
	// the user's data folder.
	ModeDesktop Mode = "desktop"
	// ModeServer is the school server reachable from the LAN over HTTPS.
	ModeServer Mode = "server"
)

// Keystore kinds.
const (
	KeystoreOS     = "os"
	KeystoreFile   = "file"
	KeystoreMemory = "memory"
)

// MinArgon2MemoryKiB is the smallest Argon2id memory cost accepted.
const MinArgon2MemoryKiB = 8192

// DefaultMFAAMR lists the default `amr` values accepted as multi-factor.
var DefaultMFAAMR = []string{"mfa", "hwk", "otp", "swk"}

// Public servers used unless the environment names others. Tests that build a
// Config by hand contact none.
var (
	DefaultOTSCalendars = []string{
		"https://a.pool.opentimestamps.org", "https://b.pool.opentimestamps.org", "https://a.pool.eternitywall.com",
	}
	DefaultBitcoinExplorers = []string{"https://blockstream.info/api", "https://mempool.space/api"}
)

// DefaultUpdatesURL is the list of the versions on the site of Scrinium.
const DefaultUpdatesURL = "https://scrinium.onlitest.it/updates.json"

// Config holds the startup parameters.
type Config struct {
	Mode Mode
	// Addr is the HTTP listen address (server mode only).
	Addr string
	// DBDriver is "sqlite" or "postgres".
	DBDriver string
	// DBDSN is the connection string; for SQLite it is the file path.
	DBDSN string
	// DataDir is the application data folder (never the program folder, US-01).
	DataDir string
	// BackupDir is the backup folder. When set, the interface cannot change
	// it; in server mode the interface never can (spec fetta-4 §3.3).
	BackupDir string

	// PublicURL is the public origin of the application, without trailing
	// slash. The embedded OpenID Provider's issuer is PublicURL + "/oidc" and
	// the OIDC redirect URI is PublicURL + "/auth/callback".
	PublicURL string
	// TrustedProxies are the reverse proxies whose X-Forwarded-For header is
	// believed (server mode only); empty means that the header is ignored.
	TrustedProxies []netip.Prefix
	// Keystore selects where application secrets are kept: "os", "file"
	// (DataDir/keystore) or "memory". Empty means "the keystore recorded in
	// the database", or DefaultKeystore(Mode) for a new database: app.New
	// decides, because only the database knows which keystore holds its keys.
	Keystore string
	// Argon2 parameters handed to the client for password derivation.
	Argon2MemoryKiB   int
	Argon2Iterations  int
	Argon2Parallelism int
	// Clock is the time source; nil means the real clock.
	Clock clock.Clock

	// OTSCalendars are the OpenTimestamps calendars that receive the daily digest
	// of the audit log; empty means that anchoring is not available.
	OTSCalendars []string
	// BitcoinExplorers give the block headers to verify the proofs with.
	BitcoinExplorers []string

	// UpdatesURL is the file with the versions of Scrinium; empty means that
	// the application never looks for a newer one.
	UpdatesURL string
	// Version in use; empty means the one of the build.
	Version string

	// OIDCIssuer is the issuer of an external OpenID Provider; empty means the
	// embedded provider.
	OIDCIssuer string
	// OIDCClientID and OIDCClientSecret identify Scrinium at the provider. With
	// the embedded provider an empty secret is generated at startup.
	OIDCClientID     string
	OIDCClientSecret string
	// OIDCMFAAMR lists the `amr` values accepted as proof of multi-factor
	// authentication; nil means DefaultMFAAMR.
	OIDCMFAAMR []string
}

// Load builds the configuration from the environment, with sensible defaults
// for the mode.
func Load(mode Mode) (Config, error) {
	c := Config{
		Mode:       mode,
		Addr:       env("SCRINIUM_ADDR", "127.0.0.1:8080"),
		DBDriver:   env("SCRINIUM_DB_DRIVER", "sqlite"),
		DBDSN:      os.Getenv("SCRINIUM_DB_DSN"),
		DataDir:    os.Getenv("SCRINIUM_DATA_DIR"),
		BackupDir:  os.Getenv("SCRINIUM_BACKUP_DIR"),
		PublicURL:  os.Getenv("SCRINIUM_PUBLIC_URL"),
		Keystore:   os.Getenv("SCRINIUM_KEYSTORE"),
		OIDCIssuer: os.Getenv("SCRINIUM_OIDC_ISSUER"),

		OTSCalendars:     envList("SCRINIUM_OTS_CALENDARS", DefaultOTSCalendars),
		BitcoinExplorers: envList("SCRINIUM_BITCOIN_EXPLORERS", DefaultBitcoinExplorers),

		UpdatesURL: env("SCRINIUM_UPDATES_URL", DefaultUpdatesURL),

		OIDCClientID:     env("SCRINIUM_OIDC_CLIENT_ID", "scrinium"),
		OIDCClientSecret: os.Getenv("SCRINIUM_OIDC_CLIENT_SECRET"),
	}
	if c.UpdatesURL == "off" {
		c.UpdatesURL = ""
	}
	var err error
	if c.Argon2MemoryKiB, err = envInt("SCRINIUM_ARGON2_MEMORY_KIB", 65536); err != nil {
		return c, err
	}
	if c.Argon2Iterations, err = envInt("SCRINIUM_ARGON2_ITERATIONS", 3); err != nil {
		return c, err
	}
	if c.Argon2Parallelism, err = envInt("SCRINIUM_ARGON2_PARALLELISM", 1); err != nil {
		return c, err
	}
	c.OIDCMFAAMR = envList("SCRINIUM_OIDC_MFA_AMR", nil)
	if c.TrustedProxies, err = envPrefixes("SCRINIUM_TRUSTED_PROXIES"); err != nil {
		return c, err
	}

	if c.DataDir == "" {
		dir, err := defaultDataDir()
		if err != nil {
			return c, err
		}
		c.DataDir = dir
	}

	switch c.DBDriver {
	case "sqlite":
		if c.DBDSN == "" {
			c.DBDSN = filepath.Join(c.DataDir, "scrinium.db")
		}
	case "postgres":
		if c.DBDSN == "" {
			return c, fmt.Errorf("config: SCRINIUM_DB_DSN is required with the postgres driver")
		}
	default:
		return c, fmt.Errorf("config: unsupported database driver %q", c.DBDriver)
	}
	return c, c.ApplyDefaults()
}

// ApplyDefaults fills the fields left empty with their defaults and checks
// the values. It is idempotent and is also called by app.New, so that a
// Config built by hand (tests) gets the same defaults as Load.
func (c *Config) ApplyDefaults() error {
	if c.PublicURL == "" {
		c.PublicURL = "http://" + c.Addr
	}
	c.PublicURL = strings.TrimRight(c.PublicURL, "/")
	if !isWebURL(c.PublicURL) {
		return fmt.Errorf("config: invalid SCRINIUM_PUBLIC_URL %q", c.PublicURL)
	}
	for _, servers := range [][]string{c.OTSCalendars, c.BitcoinExplorers} {
		for _, s := range servers {
			if !isWebURL(s) {
				return fmt.Errorf("config: invalid anchoring server %q", s)
			}
		}
	}
	if c.UpdatesURL != "" && !isWebURL(c.UpdatesURL) {
		return fmt.Errorf("config: invalid SCRINIUM_UPDATES_URL %q", c.UpdatesURL)
	}
	// An empty Keystore stays empty: see the field's comment.
	switch c.Keystore {
	case "", KeystoreOS, KeystoreFile, KeystoreMemory:
	default:
		return fmt.Errorf("config: unsupported keystore %q", c.Keystore)
	}
	if c.Argon2MemoryKiB == 0 {
		c.Argon2MemoryKiB = 65536
	}
	if c.Argon2Iterations == 0 {
		c.Argon2Iterations = 3
	}
	if c.Argon2Parallelism == 0 {
		c.Argon2Parallelism = 1
	}
	if c.Argon2MemoryKiB < MinArgon2MemoryKiB {
		return fmt.Errorf("config: Argon2 memory must be at least %d KiB", MinArgon2MemoryKiB)
	}
	if c.Argon2Iterations < 1 || c.Argon2Parallelism < 1 {
		return fmt.Errorf("config: Argon2 iterations and parallelism must be at least 1")
	}
	if c.Clock == nil {
		c.Clock = clock.Real()
	}
	if c.OIDCClientID == "" {
		c.OIDCClientID = "scrinium"
	}
	if len(c.OIDCMFAAMR) == 0 {
		c.OIDCMFAAMR = append([]string(nil), DefaultMFAAMR...)
	}
	return nil
}

func isWebURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// BackupFolderManaged reports whether the installation, not the interface,
// decides the backup folder.
func (c Config) BackupFolderManaged() bool { return c.Mode == ModeServer || c.BackupDir != "" }

// DefaultKeystore is the keystore of a new database when Keystore is empty:
// the operating system's credential store on the desktop, the private folder
// on the server.
func DefaultKeystore(m Mode) string {
	if m == ModeDesktop {
		return KeystoreOS
	}
	return KeystoreFile
}

func defaultDataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("config: user data folder: %w", err)
	}
	return filepath.Join(base, "Scrinium"), nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// envList reads values separated by commas; "off" is an empty list.
func envList(key string, def []string) []string {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	var out []string
	if v == "off" {
		return out
	}
	for _, s := range strings.Split(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// envPrefixes reads IP addresses and CIDR networks separated by commas. A
// network with every address is refused: anyone could then forge theirs.
func envPrefixes(key string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, s := range envList(key, nil) {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			a, err := netip.ParseAddr(s)
			if err != nil {
				return nil, fmt.Errorf("config: %s: %q is not an IP address or a CIDR network", key, s)
			}
			a = a.Unmap().WithZone("")
			p = netip.PrefixFrom(a, a.BitLen())
		}
		if p.Addr().Is4In6() {
			// It would never match: addresses are compared as plain IPv4.
			return nil, fmt.Errorf("config: %s: write %q as an IPv4 network", key, s)
		}
		if p.Bits() == 0 {
			return nil, fmt.Errorf("config: %s: %q would trust every address", key, s)
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

func envInt(key string, def int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("config: %s must be an integer: %w", key, err)
	}
	return n, nil
}
