// Package store opens the database (SQLite or PostgreSQL), applies the goose
// migrations and runs transactions over the sqlc-generated queries.
//
// The server only keeps data encrypted by the client, HMAC-indexed
// pseudonyms and logs: it never sees identities in clear text
// (docs/03-modello-crittografico.md).
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	_ "github.com/jackc/pgx/v5/stdlib" // driver "pgx"
	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite" // driver "sqlite", pure Go

	"github.com/onlitest/scrinium/db"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// Store wraps the connection and the sqlc-generated queries.
type Store struct {
	DB      *sql.DB
	Queries *sqlcdb.Queries
	driver  string
}

// Open opens the given database and migrates it to the latest version.
func Open(ctx context.Context, driver, dsn string) (*Store, error) {
	var (
		sqlDriver string
		dialect   goose.Dialect
	)
	switch driver {
	case "sqlite":
		if err := os.MkdirAll(filepath.Dir(dsn), 0o700); err != nil {
			return nil, fmt.Errorf("store: database folder: %w", err)
		}
		sqlDriver, dialect = "sqlite", goose.DialectSQLite3
		dsn = sqliteURI(dsn) + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=secure_delete(1)&_pragma=busy_timeout(5000)"
	case "postgres":
		sqlDriver, dialect = "pgx", goose.DialectPostgres
	default:
		return nil, fmt.Errorf("store: unsupported driver %q", driver)
	}

	conn, err := sql.Open(sqlDriver, dsn)
	if err != nil {
		return nil, fmt.Errorf("store: open: %w", err)
	}
	if driver == "sqlite" {
		// A single writer: simple and safe on the school PC. It also
		// serializes transactions, which the audit hash chain relies on.
		conn.SetMaxOpenConns(1)
	}
	if err := conn.PingContext(ctx); err != nil {
		conn.Close()
		return nil, fmt.Errorf("store: ping: %w", err)
	}
	if err := migrate(ctx, conn, dialect); err != nil {
		conn.Close()
		return nil, err
	}
	return &Store{DB: conn, Queries: sqlcdb.New(conn), driver: driver}, nil
}

// sqliteURI is the URI of a database file. The path is escaped: a folder name
// may contain '?', '#' or '%', which mean something else in a URI.
func sqliteURI(path string) string {
	return "file:" + (&url.URL{Path: path}).EscapedPath()
}

func migrate(ctx context.Context, conn *sql.DB, dialect goose.Dialect) error {
	p, err := goose.NewProvider(dialect, conn, mustSub(db.Migrations, "migrations"))
	if err != nil {
		return fmt.Errorf("store: migration provider: %w", err)
	}
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("store: migrations: %w", err)
	}
	return nil
}

// Tx runs fn in a transaction: it commits when fn returns nil and rolls back
// otherwise. fn must use only the queries it receives: with SQLite there is a
// single connection, so using s.Queries inside fn would deadlock.
func (s *Store) Tx(ctx context.Context, fn func(q *sqlcdb.Queries) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin: %w", err)
	}
	if err := fn(s.Queries.WithTx(tx)); err != nil {
		if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
			return errors.Join(err, fmt.Errorf("store: rollback: %w", rbErr))
		}
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit: %w", err)
	}
	return nil
}

// Truncate moves the write-ahead log into the database file and empties it, so
// that deleted rows do not stay readable there. It must run outside a
// transaction.
func (s *Store) Truncate(ctx context.Context) error {
	if s.driver != "sqlite" {
		return nil
	}
	var busy, frames, done int
	if err := s.DB.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &frames, &done); err != nil {
		return fmt.Errorf("store: checkpoint: %w", err)
	}
	if busy != 0 {
		return errors.New("store: checkpoint: the database is busy")
	}
	return nil
}

// Scrub removes every trace of deleted rows from the database files.
// secure_delete overwrites the rows themselves; the rebuild also drops the
// copies SQLite leaves in the unused part of a page when it splits one.
func (s *Store) Scrub(ctx context.Context) error {
	if s.driver != "sqlite" {
		return nil
	}
	if _, err := s.DB.ExecContext(ctx, "VACUUM"); err != nil {
		return fmt.Errorf("store: rebuild: %w", err)
	}
	return s.Truncate(ctx)
}

// IsNotFound reports whether err means "no rows".
func IsNotFound(err error) bool { return errors.Is(err, sql.ErrNoRows) }

// Ping checks that the database answers.
func (s *Store) Ping(ctx context.Context) error { return s.DB.PingContext(ctx) }

// Close closes the connection.
func (s *Store) Close() error { return s.DB.Close() }
