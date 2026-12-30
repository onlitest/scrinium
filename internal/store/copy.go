package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"

	"github.com/pressly/goose/v3"

	"github.com/onlitest/scrinium/db"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// ErrNotSQLite is returned by the operations on the database file.
var ErrNotSQLite = errors.New("store: only SQLite databases can be copied")

// CopyTo writes a consistent copy of the database to a new file, while the
// application is running.
func (s *Store) CopyTo(ctx context.Context, path string) error {
	if s.driver != "sqlite" {
		return ErrNotSQLite
	}
	if _, err := s.DB.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		return fmt.Errorf("store: copy database: %w", err)
	}
	return nil
}

// OpenCopy opens an existing SQLite file as it is, without applying the
// migrations and without a write-ahead log beside it.
func OpenCopy(ctx context.Context, path string) (*Store, error) {
	dsn := sqliteURI(path) + "?mode=rw&_pragma=journal_mode(DELETE)&_pragma=busy_timeout(5000)"
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("store: open copy: %w", err)
	}
	conn.SetMaxOpenConns(1)
	if err := conn.PingContext(ctx); err != nil {
		conn.Close()
		return nil, fmt.Errorf("store: open copy: %w", err)
	}
	return &Store{DB: conn, Queries: sqlcdb.New(conn), driver: "sqlite"}, nil
}

// QuickCheck runs SQLite's structural check.
func (s *Store) QuickCheck(ctx context.Context) error {
	var res string
	if err := s.DB.QueryRowContext(ctx, "PRAGMA quick_check(1)").Scan(&res); err != nil {
		return fmt.Errorf("store: quick check: %w", err)
	}
	if res != "ok" {
		return errors.New("store: the database file is damaged")
	}
	return nil
}

// SchemaVersion returns the version of the last migration applied.
func (s *Store) SchemaVersion(ctx context.Context) (int64, error) {
	var v int64
	if err := s.DB.QueryRowContext(ctx, "SELECT MAX(version_id) FROM goose_db_version WHERE is_applied").Scan(&v); err != nil {
		return 0, fmt.Errorf("store: schema version: %w", err)
	}
	return v, nil
}

// LatestSchemaVersion returns the version this build migrates to.
func LatestSchemaVersion() (int64, error) {
	names, err := fs.Glob(db.Migrations, "migrations/*.sql")
	if err != nil {
		return 0, fmt.Errorf("store: migrations: %w", err)
	}
	var latest int64
	for _, n := range names {
		v, err := goose.NumericComponent(n)
		if err != nil {
			return 0, fmt.Errorf("store: migrations: %w", err)
		}
		latest = max(latest, v)
	}
	return latest, nil
}
