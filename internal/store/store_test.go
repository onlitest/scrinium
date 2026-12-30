package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

func TestOpenSQLiteAppliesMigrations(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, "sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	n, err := s.Queries.CountSchools(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("schools = %d, want 0", n)
	}
}

func TestTxRollsBack(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, "sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	boom := errors.New("boom")
	err = s.Tx(ctx, func(q *sqlcdb.Queries) error {
		if err := q.CreateSchool(ctx, sqlcdb.CreateSchoolParams{ID: "x", Code: "C", Name: "N", CreatedAt: 1}); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if n, _ := s.Queries.CountSchools(ctx); n != 0 {
		t.Fatalf("schools = %d after rollback", n)
	}
}
