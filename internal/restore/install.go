// Package restore puts a backup in place of an empty database
// (docs/specs/fetta-4.md §4; US-33): it receives and checks the file, opens
// its application keys with the epoch keys typed from the recovery sheets
// and prepares a database ready to be served. internal/app does the swap.
package restore

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/onlitest/scrinium/internal/keystore"
	"github.com/onlitest/scrinium/internal/store"
)

// The installation is journaled, because it changes both the keystore and the
// database file:
//
//  1. the prepared database is moved beside the current one (readySuffix);
//  2. its keys are written in a single keystore entry, the journal: from here
//     on the restore goes forward;
//  3. the current database is copied aside (previousSuffix), the keys take
//     their names, the prepared file takes the place of the database;
//  4. the journal is deleted, then the files beside the database.
//
// To go back after an error the journal is first replaced with the previous
// keys and the opposite direction. The files beside the database are always
// the last thing deleted: while one exists, Resume looks for a journal at the
// next start and follows its direction; without a journal the database is
// already consistent and only the files are left to delete.
const (
	readySuffix    = ".restore"
	previousSuffix = ".previous"
	journalKey     = "restore/pending"
)

// journal is the content of the keystore entry.
type journal struct {
	// Back is true when the previous database is being put back.
	Back bool `json:"back"`
	// Keys are the values to store, in base64url; nil means to delete.
	Keys map[string]*string `json:"keys"`
}

// OpenKeystore returns the keystore of the given kind.
type OpenKeystore func(kind string) (keystore.Keystore, error)

// Install replaces the database at dbPath, which must be closed, with the
// prepared one and stores its keys. verify is called on the new state: if it
// or any step fails, the previous database and keys come back.
func Install(ks keystore.Keystore, dbPath, prepared string, keys map[string][]byte, verify func() error) error {
	forward, back, err := journals(ks, keys)
	if err != nil {
		return err
	}
	if err := os.Rename(prepared, dbPath+readySuffix); err != nil {
		return fmt.Errorf("restore: place database: %w", err)
	}
	if err := forward.save(ks); err != nil {
		// Nothing changed yet.
		return errors.Join(err, conclude(ks, dbPath))
	}
	err = forward.follow(ks, dbPath)
	if err == nil {
		err = verify()
	}
	if err != nil {
		if e := back.save(ks); e != nil {
			// The journal still goes forward: undoing now could leave a mix.
			// The next start completes the restore.
			return errors.Join(err, e)
		}
		return errors.Join(err, back.follow(ks, dbPath), conclude(ks, dbPath))
	}
	// The restore is done. If the journal cannot be deleted now, the files
	// left aside make Resume do it at the next start.
	if err := conclude(ks, dbPath); err != nil {
		slog.Warn("restore: journal not deleted", "err", err)
	}
	return nil
}

// journals returns the journal that stores keys and the one that brings the
// current values back.
func journals(ks keystore.Keystore, keys map[string][]byte) (forward, back journal, err error) {
	forward = journal{Keys: map[string]*string{}}
	back = journal{Back: true, Keys: map[string]*string{}}
	encode := func(v []byte) *string {
		s := base64.RawURLEncoding.EncodeToString(v)
		return &s
	}
	for n, v := range keys {
		forward.Keys[n] = encode(v)
		old, err := ks.Get(n)
		switch {
		case err == nil:
			back.Keys[n] = encode(old)
		case errors.Is(err, keystore.ErrNotFound):
			back.Keys[n] = nil
		default:
			return forward, back, fmt.Errorf("restore: read key %q: %w", n, err)
		}
	}
	return forward, back, nil
}

func (j journal) save(ks keystore.Keystore) error {
	b, err := json.Marshal(j)
	if err != nil {
		return fmt.Errorf("restore: journal: %w", err)
	}
	if err := ks.Put(journalKey, b); err != nil {
		return fmt.Errorf("restore: journal: %w", err)
	}
	return nil
}

// follow brings keys and database to the state of the journal. Repeating it
// is harmless.
func (j journal) follow(ks keystore.Keystore, dbPath string) error {
	if !j.Back {
		if err := setAside(dbPath); err != nil {
			return err
		}
	}
	for n, v := range j.Keys {
		if v == nil {
			if err := ks.Delete(n); err != nil {
				return fmt.Errorf("restore: delete key %q: %w", n, err)
			}
			continue
		}
		b, err := base64.RawURLEncoding.DecodeString(*v)
		if err != nil {
			return fmt.Errorf("restore: journal: %w", err)
		}
		if err := ks.Put(n, b); err != nil {
			return fmt.Errorf("restore: store key %q: %w", n, err)
		}
	}
	if j.Back {
		return putBack(dbPath)
	}
	return putReady(dbPath)
}

// conclude deletes the journal and only then the files beside the database.
func conclude(ks keystore.Keystore, dbPath string) error {
	if err := ks.Delete(journalKey); err != nil {
		return fmt.Errorf("restore: delete journal: %w", err)
	}
	os.Remove(dbPath + readySuffix)
	os.Remove(dbPath + previousSuffix)
	return nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// setAside copies the current database, unless it was already replaced.
func setAside(dbPath string) error {
	if !exists(dbPath+readySuffix) || !exists(dbPath) {
		return nil
	}
	return copyFile(dbPath, dbPath+previousSuffix)
}

// putReady gives the prepared database its place, unless it is already there.
func putReady(dbPath string) error {
	if !exists(dbPath + readySuffix) {
		return nil
	}
	removeSidecars(dbPath)
	if err := os.Rename(dbPath+readySuffix, dbPath); err != nil {
		return fmt.Errorf("restore: replace database: %w", err)
	}
	return nil
}

// putBack copies the previous database back; the copy aside stays until
// conclude.
func putBack(dbPath string) error {
	if !exists(dbPath + previousSuffix) {
		return nil // never replaced
	}
	removeSidecars(dbPath)
	return copyFile(dbPath+previousSuffix, dbPath)
}

// removeSidecars deletes the write-ahead log of the replaced database, which
// must not be applied to the new one.
func removeSidecars(dbPath string) {
	os.Remove(dbPath + "-wal")
	os.Remove(dbPath + "-shm")
}

// copyFile copies an empty database (a few hundred KiB); the destination
// appears complete or not at all.
func copyFile(from, to string) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return fmt.Errorf("restore: copy: %w", err)
	}
	tmp := to + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return fmt.Errorf("restore: copy: %w", err)
	}
	if err := os.Rename(tmp, to); err != nil {
		return fmt.Errorf("restore: copy: %w", err)
	}
	return nil
}

// Resume runs before the database is opened. It finishes an installation (or
// its undoing) interrupted by a crash; otherwise it only looks for two files.
func Resume(ctx context.Context, open OpenKeystore, dbPath string) error {
	marker := ""
	for _, suffix := range []string{readySuffix, previousSuffix} {
		if exists(dbPath + suffix) {
			marker = dbPath + suffix
			break
		}
	}
	if marker == "" {
		return nil
	}
	// Both files are bound to the keystore of this installation.
	kind, err := kindOf(ctx, marker)
	if err != nil {
		return err
	}
	ks, err := open(kind)
	if err != nil {
		return err
	}
	b, err := ks.Get(journalKey)
	if errors.Is(err, keystore.ErrNotFound) {
		return conclude(ks, dbPath)
	}
	if err != nil {
		return fmt.Errorf("restore: journal: %w", err)
	}
	var j journal
	if err := json.Unmarshal(b, &j); err != nil {
		return fmt.Errorf("restore: journal: %w", err)
	}
	if err := j.follow(ks, dbPath); err != nil {
		return err
	}
	return conclude(ks, dbPath)
}

func kindOf(ctx context.Context, path string) (string, error) {
	st, err := store.OpenCopy(ctx, path)
	if err != nil {
		return "", err
	}
	defer st.Close()
	kind, err := st.Queries.GetKeystoreBinding(ctx)
	if err != nil {
		return "", fmt.Errorf("restore: keystore binding: %w", err)
	}
	return kind, nil
}
