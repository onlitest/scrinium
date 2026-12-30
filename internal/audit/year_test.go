package audit

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/envelope"
	"github.com/onlitest/scrinium/internal/keystore"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// A row protected with a year's audit key names that year, even when the
// event does not: otherwise nobody could tell which key opens it.
func TestAppendRecordsTheYearOfTheKey(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, "sqlite", filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ks := keystore.NewMemory()
	if err := ks.Put(keystore.AuditSigning, bytes.Repeat([]byte{7}, 32)); err != nil {
		t.Fatal(err)
	}
	l, err := New(ks, clock.NewFake(time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Queries.CreateSchool(ctx, sqlcdb.CreateSchoolParams{ID: "s", Code: "C", Name: "N", CreatedAt: 1}); err != nil {
		t.Fatal(err)
	}
	invited := Event{SchoolID: "s", Entity: "user", Action: "invited", RecordID: "u", After: map[string]string{"user_id": "u"}}
	add := func(ev Event) {
		t.Helper()
		if err := st.Tx(ctx, func(q *sqlcdb.Queries) error { return l.Append(ctx, q, ev) }); err != nil {
			t.Fatal(err)
		}
	}

	add(invited) // no open year yet
	for _, y := range []struct{ id, label, starts, ends string }{
		{"y1", "2025/2026", "2025-09-01", "2026-08-31"},
		{"y2", "2026/2027", "2026-09-01", "2027-08-31"},
	} {
		if err := ks.Put(keystore.EpochKey(y.id), bytes.Repeat([]byte(y.id), 16)); err != nil {
			t.Fatal(err)
		}
		if err := st.Queries.CreateSchoolYear(ctx, sqlcdb.CreateSchoolYearParams{
			ID: y.id, SchoolID: "s", Label: y.label, StartsOn: y.starts, EndsOn: y.ends, RecoveryPublicKey: []byte{1},
			RecoveryCheckHash: []byte{1}, WrappedYearKeyRecovery: []byte{1}, WrappedRegistryKeyRecovery: []byte{1}, CreatedAt: 1,
		}); err != nil {
			t.Fatal(err)
		}
	}
	add(invited) // the most recent open year
	explicit := invited
	explicit.SchoolYearID = "y1"
	add(explicit)

	rows, err := st.Queries.ListAuditEntries(ctx, sqlcdb.ListAuditEntriesParams{Seq: 0, Limit: 10})
	if err != nil || len(rows) != 3 {
		t.Fatalf("rows = %d, %v", len(rows), err)
	}
	if r := rows[0]; r.SchoolYearID.Valid || r.RecordHmac != nil || string(r.AfterData) != `{"user_id":"u"}` {
		t.Errorf("row without an open year = %+v", r)
	}
	for i, want := range []string{"y2", "y1"} {
		r := rows[i+1]
		if r.SchoolYearID.String != want || r.RecordHmac == nil {
			t.Errorf("seq %d: school_year_id = %q, want %q", r.Seq, r.SchoolYearID.String, want)
			continue
		}
		key, err := l.AuditKey(r.SchoolYearID.String)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := envelope.Open(key, envelope.KeyIDOf(key), r.AfterData); err != nil {
			t.Errorf("seq %d: the key of its year does not open it: %v", r.Seq, err)
		}
	}
	if rep, err := l.Verify(ctx, st.Queries); err != nil || !rep.OK {
		t.Errorf("verify = %+v, %v", rep, err)
	}
}
