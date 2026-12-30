package backup

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"os"
	"path/filepath"

	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// snapshot is a consistent copy of the database in a private folder.
type snapshot struct {
	dir, path     string
	size          int64
	schemaVersion int64
	school        sqlcdb.School
	years         []sqlcdb.SchoolYear // open ones
}

func (s *snapshot) remove() { os.RemoveAll(s.dir) }

// takeSnapshot copies the database without its sessions and checks the copy.
// The header is read from the copy, so it always matches the content.
func takeSnapshot(ctx context.Context, st *store.Store, workDir string) (*snapshot, error) {
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		return nil, fmt.Errorf("backup: work folder: %w", err)
	}
	dir, err := os.MkdirTemp(workDir, "copy-*")
	if err != nil {
		return nil, fmt.Errorf("backup: work folder: %w", err)
	}
	s := &snapshot{dir: dir, path: filepath.Join(dir, "scrinium.db")}
	if err := s.fill(ctx, st); err != nil {
		s.remove()
		return nil, err
	}
	return s, nil
}

func (s *snapshot) fill(ctx context.Context, st *store.Store) error {
	if err := st.CopyTo(ctx, s.path); err != nil {
		return err
	}
	c, err := store.OpenCopy(ctx, s.path)
	if err != nil {
		return err
	}
	defer c.Close()
	// secure_delete overwrites the deleted rows instead of leaving them in
	// the free pages.
	for _, stmt := range []string{"PRAGMA secure_delete = ON", "DELETE FROM user_session"} {
		if _, err := c.DB.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("backup: clean copy: %w", err)
		}
	}
	if err := c.QuickCheck(ctx); err != nil {
		return err
	}
	if s.schemaVersion, err = c.SchemaVersion(ctx); err != nil {
		return err
	}
	if s.school, err = c.Queries.GetOnlySchool(ctx); err != nil {
		return fmt.Errorf("backup: school: %w", err)
	}
	if s.years, err = c.Queries.ListOpenSchoolYears(ctx, s.school.ID); err != nil {
		return fmt.Errorf("backup: open years: %w", err)
	}
	if err := c.Close(); err != nil {
		return fmt.Errorf("backup: close copy: %w", err)
	}
	info, err := os.Stat(s.path)
	if err != nil {
		return fmt.Errorf("backup: copy size: %w", err)
	}
	s.size = info.Size()
	return nil
}

func publicKey(seed []byte) string {
	return b64(ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey))
}
