package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"

	"github.com/onlitest/scrinium/db"
)

// slice2Data is a slice-2 database with consultations and their children.
const slice2Data = `
INSERT INTO school (id, code, name, created_at) VALUES ('s', 'C', 'N', 1);
INSERT INTO app_user (id, school_id, role, status, first_name, last_name, created_at)
VALUES ('u1', 's', 'principal', 'active', 'A', 'B', 1), ('u2', 's', 'principal', 'locked', 'C', 'D', 2);
INSERT INTO school_year (id, school_id, label, starts_on, ends_on, status, recovery_public_key,
    recovery_check_hash, wrapped_year_key_recovery, wrapped_registry_key_recovery, created_at)
VALUES ('y', 's', '2026/2027', '2026-09-01', '2027-08-31', 'open', x'01', x'02', x'03', x'04', 1);
INSERT INTO initiative (id, school_id, school_year_id, name, ai_system, ai_partner, purpose, cohorts,
    requires_initial_password, id_format, activated_on, expires_on, status, key_id, wrapped_key_recovery,
    created_by, created_at, updated_at)
VALUES ('i', 's', 'y', 'n', 'a', 'p', 'p', 'c', 1, 'hex', '2026-10-01', '2027-06-30', 'active', x'05', x'06', 'u1', 1, 1);
INSERT INTO consultation (id, school_id, school_year_id, initiative_id, user_id, operation, reason, note_enc,
    outcome, credential_count, occurred_at)
VALUES ('c1', 's', 'y', 'i', 'u1', 'export', 'security', x'0708', 'allowed', 2, 10),
       ('c2', 's', 'y', 'i', 'u1', 'read', 'credential_delivery', NULL, 'allowed', 1, 11);
INSERT INTO consultation_credential (consultation_id, credential_hmac)
VALUES ('c1', x'AA'), ('c1', x'BB'), ('c2', x'AA');`

const consultationDump = `SELECT id || '|' || school_id || '|' || school_year_id || '|' || initiative_id || '|' ||
    user_id || '|' || operation || '|' || reason || '|' || COALESCE(hex(note_enc), '-') || '|' || outcome || '|' ||
    credential_count || '|' || occurred_at FROM consultation ORDER BY id`

const childDump = `SELECT consultation_id || '|' || hex(credential_hmac) FROM consultation_credential
    ORDER BY consultation_id, credential_hmac`

func column(t *testing.T, conn *sql.DB, query string) []string {
	t.Helper()
	rows, err := conn.Query(query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func mustExec(t *testing.T, conn *sql.DB, stmt string) {
	t.Helper()
	if _, err := conn.Exec(stmt); err != nil {
		t.Fatalf("%v\n%s", err, stmt)
	}
}

// checkConsultations verifies data, foreign keys and the names they point to.
func checkConsultations(t *testing.T, conn *sql.DB, rows, children []string) {
	t.Helper()
	if got := column(t, conn, consultationDump); !reflect.DeepEqual(got, rows) {
		t.Errorf("consultation = %q, want %q", got, rows)
	}
	if got := column(t, conn, childDump); !reflect.DeepEqual(got, children) {
		t.Errorf("consultation_credential = %q, want %q", got, children)
	}
	if bad := column(t, conn, `SELECT "table" FROM pragma_foreign_key_check`); len(bad) != 0 {
		t.Errorf("foreign_key_check: %q", bad)
	}
	if got := column(t, conn, `SELECT "table" FROM pragma_foreign_key_list('consultation_credential')`); !reflect.DeepEqual(got, []string{"consultation"}) {
		t.Errorf("consultation_credential references %q", got)
	}
	if got := column(t, conn, `SELECT name FROM sqlite_schema WHERE name = 'consultation_initiative' AND tbl_name = 'consultation'`); len(got) != 1 {
		t.Error("index consultation_initiative is missing")
	}
	if left := column(t, conn, `SELECT name FROM sqlite_schema WHERE name LIKE '%\_new' ESCAPE '\' OR name LIKE '%\_old' ESCAPE '\'`); len(left) != 0 {
		t.Errorf("temporary tables left: %q", left)
	}
	if _, err := conn.Exec(`INSERT INTO consultation_credential VALUES ('missing', x'01')`); err == nil {
		t.Error("orphan consultation_credential accepted")
	}
}

func TestTeachersMigrationKeepsConsultations(t *testing.T) {
	ctx := context.Background()
	conn, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "slice2.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	p, err := goose.NewProvider(goose.DialectSQLite3, conn, mustSub(db.Migrations, "migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 7); err != nil {
		t.Fatal(err)
	}
	mustExec(t, conn, slice2Data)
	rows, children := column(t, conn, consultationDump), column(t, conn, childDump)
	if len(rows) != 2 || len(children) != 3 {
		t.Fatalf("slice-2 data: %d consultations, %d children", len(rows), len(children))
	}

	if _, err := p.UpTo(ctx, 8); err != nil {
		t.Fatal(err)
	}
	checkConsultations(t, conn, rows, children)
	if got := column(t, conn, `SELECT id || ':' || COALESCE(locked_until, 'null') FROM app_user ORDER BY id`); !reflect.DeepEqual(got, []string{"u1:null", "u2:0"}) {
		t.Errorf("locked_until = %q", got)
	}
	// Optional columns only for the outcomes that return no data.
	mustExec(t, conn, `INSERT INTO consultation (id, school_id, school_year_id, user_id, operation, outcome,
		credential_count, occurred_at, denial_cause)
		VALUES ('c3', 's', 'y', 'u1', 'reidentify', 'denied', 0, 12, 'not_authorized')`)
	if _, err := conn.Exec(`INSERT INTO consultation (id, school_id, school_year_id, user_id, operation, outcome,
		credential_count, occurred_at) VALUES ('c4', 's', 'y', 'u1', 'read', 'allowed', 1, 13)`); err == nil ||
		!strings.Contains(err.Error(), "CHECK") {
		t.Errorf("allowed consultation without initiative and reason: err = %v", err)
	}

	if _, err := p.DownTo(ctx, 7); err != nil {
		t.Fatal(err)
	}
	checkConsultations(t, conn, rows, children)
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
	checkConsultations(t, conn, rows, children)
}
