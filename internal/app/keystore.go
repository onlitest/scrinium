package app

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/onlitest/scrinium/internal/config"
	"github.com/onlitest/scrinium/internal/idp"
	"github.com/onlitest/scrinium/internal/keystore"
	"github.com/onlitest/scrinium/internal/restore"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// appKey is a keystore key every database has, with its generator.
type appKey struct {
	name     string
	generate func() ([]byte, error)
}

func randomKey(n int) func() ([]byte, error) {
	return func() ([]byte, error) {
		b := make([]byte, n)
		if _, err := rand.Read(b); err != nil {
			return nil, fmt.Errorf("keystore: random: %w", err)
		}
		return b, nil
	}
}

// appKeys are created with a new database, whatever the OIDC configuration,
// so that switching to the embedded provider later finds its keys.
var appKeys = []appKey{
	{keystore.TOTPEncryption, randomKey(32)},
	{keystore.AuditSigning, randomKey(ed25519.SeedSize)},
	{keystore.OIDCSigning, idp.NewSigningKey},
	{keystore.FakeSalt, randomKey(32)},
}

// legacyRequiredKeys are the keys that protect data of a database created
// before the binding existed: they cannot be created again.
var legacyRequiredKeys = []string{keystore.TOTPEncryption, keystore.AuditSigning}

// openKeystore decides the keystore of the database and checks its keys
// (spec §3.1 «Database legato al keystore»):
//
//  1. a new database (no binding recorded) uses cfg.Keystore or the mode's
//     default; missing keys are created and the kind and key fingerprints are
//     recorded;
//  2. an existing database uses the recorded kind when cfg.Keystore is empty,
//     and refuses a different explicit kind;
//  3. on an existing database no recorded key is created again: a missing or
//     foreign key (or the epoch key of an open year) stops the start.
//
// Every check runs before any write, so a failed start changes neither the
// database nor the keystore. On success cfg.Keystore is the kind in use.
func openKeystore(ctx context.Context, cfg *config.Config, st *store.Store, open restore.OpenKeystore) (keystore.Keystore, error) {
	kind, err := st.Queries.GetKeystoreBinding(ctx)
	switch {
	case err == nil:
		if cfg.Keystore != "" && cfg.Keystore != kind {
			return nil, fmt.Errorf("keystore: this database is bound to the %q keystore but SCRINIUM_KEYSTORE is %q: leave it empty or set it to %q",
				kind, cfg.Keystore, kind)
		}
		ks, err := open(kind)
		if err != nil {
			return nil, err
		}
		if err := verifyBinding(ctx, cfg, st, ks, kind); err != nil {
			return nil, err
		}
		cfg.Keystore = kind
		return ks, nil
	case store.IsNotFound(err):
		kind = cfg.Keystore
		if kind == "" {
			kind = config.DefaultKeystore(cfg.Mode)
		}
		ks, err := open(kind)
		if err != nil {
			return nil, err
		}
		if err := createBinding(ctx, cfg, st, ks, kind); err != nil {
			return nil, err
		}
		cfg.Keystore = kind
		return ks, nil
	default:
		return nil, fmt.Errorf("keystore: read binding: %w", err)
	}
}

// boundKeyNames returns the keys an existing database needs: the application
// keys and the epoch key of every open school year.
func boundKeyNames(ctx context.Context, q *sqlcdb.Queries) (names []string, epochs map[string]bool, err error) {
	years, err := q.ListAllOpenSchoolYearIDs(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("keystore: open school years: %w", err)
	}
	for _, k := range appKeys {
		names = append(names, k.name)
	}
	epochs = map[string]bool{}
	for _, id := range years {
		n := keystore.EpochKey(id)
		names = append(names, n)
		epochs[n] = true
	}
	return names, epochs, nil
}

// errMissingKey names a missing key, never its value.
func errMissingKey(kind, name string) error {
	return fmt.Errorf("keystore: key %q is missing from the %q keystore of this database: restore that keystore (a new key would not open the existing data)",
		name, kind)
}

// verifyBinding checks every key of an existing database against the
// recorded fingerprints. It creates no key. An epoch key of an open year
// without a recorded fingerprint (an inconsistent database) is recorded only
// after every check passed.
func verifyBinding(ctx context.Context, cfg *config.Config, st *store.Store, ks keystore.Keystore, kind string) error {
	q := st.Queries
	rows, err := q.ListKeystoreKeys(ctx)
	if err != nil {
		return fmt.Errorf("keystore: recorded keys: %w", err)
	}
	recorded := make(map[string][]byte, len(rows))
	for _, r := range rows {
		recorded[r.Name] = r.Fingerprint
	}
	names, epochs, err := boundKeyNames(ctx, q)
	if err != nil {
		return err
	}
	var unrecorded []sqlcdb.CreateKeystoreKeyParams
	for _, name := range names {
		v, err := ks.Get(name)
		if errors.Is(err, keystore.ErrNotFound) {
			return errMissingKey(kind, name)
		}
		if err != nil {
			return fmt.Errorf("keystore: key %q: %w", name, err)
		}
		fp, ok := recorded[name]
		if !ok {
			if !epochs[name] {
				return fmt.Errorf("keystore: key %q is not recorded in this database", name)
			}
			unrecorded = append(unrecorded, sqlcdb.CreateKeystoreKeyParams{
				Name: name, Fingerprint: keystore.Fingerprint(v), CreatedAt: cfg.Clock.Now().UnixMilli(),
			})
			continue
		}
		if !keystore.MatchesFingerprint(v, fp) {
			return fmt.Errorf("keystore: key %q in the %q keystore belongs to another database: restore the keystore of this database",
				name, kind)
		}
	}
	if len(unrecorded) == 0 {
		return nil
	}
	return st.Tx(ctx, func(q *sqlcdb.Queries) error {
		for _, k := range unrecorded {
			if err := q.CreateKeystoreKey(ctx, k); err != nil {
				return fmt.Errorf("keystore: record key %q: %w", k.Name, err)
			}
		}
		return nil
	})
}

// createBinding binds a database without a recorded binding to ks: it
// creates the missing application keys and records the kind and the
// fingerprints. A database that already holds data (created before the
// binding existed) must find the keys that protect it and the epoch keys of
// its open years: these are never created.
func createBinding(ctx context.Context, cfg *config.Config, st *store.Store, ks keystore.Keystore, kind string) error {
	q := st.Queries
	schools, err := q.CountSchools(ctx)
	if err != nil {
		return fmt.Errorf("keystore: schools: %w", err)
	}
	names, epochs, err := boundKeyNames(ctx, q)
	if err != nil {
		return err
	}
	mustExist := map[string]bool{}
	for n := range epochs {
		mustExist[n] = true
	}
	if schools > 0 {
		for _, n := range legacyRequiredKeys {
			mustExist[n] = true
		}
	}

	// Checks first: nothing is written if a required key is missing.
	values := map[string][]byte{}
	for _, name := range names {
		v, err := ks.Get(name)
		switch {
		case err == nil:
			values[name] = v
		case !errors.Is(err, keystore.ErrNotFound):
			return fmt.Errorf("keystore: key %q: %w", name, err)
		case mustExist[name]:
			return fmt.Errorf("keystore: key %q is missing from the %q keystore and this database already holds data: set SCRINIUM_KEYSTORE to the keystore it was created with",
				name, kind)
		}
	}

	for _, k := range appKeys {
		if values[k.name] != nil {
			continue
		}
		v, err := k.generate()
		if err != nil {
			return err
		}
		if err := ks.Put(k.name, v); err != nil {
			return fmt.Errorf("keystore: store key %q: %w", k.name, err)
		}
		values[k.name] = v
	}

	now := cfg.Clock.Now().UnixMilli()
	return st.Tx(ctx, func(q *sqlcdb.Queries) error {
		if err := q.CreateKeystoreBinding(ctx, sqlcdb.CreateKeystoreBindingParams{Kind: kind, CreatedAt: now}); err != nil {
			return fmt.Errorf("keystore: record binding: %w", err)
		}
		for _, name := range names {
			if err := q.CreateKeystoreKey(ctx, sqlcdb.CreateKeystoreKeyParams{
				Name: name, Fingerprint: keystore.Fingerprint(values[name]), CreatedAt: now,
			}); err != nil {
				return fmt.Errorf("keystore: record key %q: %w", name, err)
			}
		}
		return nil
	})
}
