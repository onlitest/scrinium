package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/pressly/goose/v3"

	"github.com/onlitest/scrinium/db"
)

// Accounts of the embedded provider lose the URL they were activated from;
// invited accounts and those of an external provider are left alone.
func TestIdentityMigrationUnbindsEmbeddedAccounts(t *testing.T) {
	ctx := context.Background()
	conn, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "old.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	p, err := goose.NewProvider(goose.DialectSQLite3, conn, mustSub(db.Migrations, "migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 8); err != nil {
		t.Fatal(err)
	}
	mustExec(t, conn, `
INSERT INTO school (id, code, name, created_at) VALUES ('s', 'C', 'N', 1);
INSERT INTO app_user (id, school_id, role, status, first_name, last_name, oidc_issuer, oidc_subject, created_at)
VALUES ('u1', 's', 'principal', 'active', 'A', 'B', 'http://127.0.0.1:4200/oidc', 'u1', 1),
       ('u2', 's', 'teacher', 'revoked', 'C', 'D', 'http://wails.localhost/oidc', 'u2', 2),
       ('u3', 's', 'teacher', 'active', 'E', 'F', 'https://idp.example.org', 'abc', 3),
       ('u4', 's', 'teacher', 'invited', 'G', 'H', NULL, NULL, 4);`)
	if _, err := p.UpTo(ctx, 9); err != nil {
		t.Fatal(err)
	}
	got := column(t, conn, `SELECT id || ' ' || COALESCE(oidc_issuer, '-') FROM app_user ORDER BY id`)
	want := []string{"u1 scrinium:embedded", "u2 scrinium:embedded", "u3 https://idp.example.org", "u4 -"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("issuers = %q, want %q", got, want)
	}
}
