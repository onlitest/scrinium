package audit

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/keystore"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

func TestAppendAndVerify(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, "sqlite", filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	// The signing key is created by app.New with a new database.
	ks := keystore.NewMemory()
	if err := ks.Put(keystore.AuditSigning, bytes.Repeat([]byte{7}, 32)); err != nil {
		t.Fatal(err)
	}
	l, err := New(ks, clock.NewFake(time.Date(2026, 1, 2, 3, 4, 5, 6e6, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(keystore.NewMemory(), clock.Real()); err == nil {
		t.Fatal("New without a signing key succeeded, want error")
	}
	for i := 0; i < 3; i++ {
		err := st.Tx(ctx, func(q *sqlcdb.Queries) error {
			return l.Append(ctx, q, Event{Entity: "test", Action: "done", After: map[string]int{"i": i}})
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	rep, err := l.Verify(ctx, st.Queries)
	if err != nil || !rep.OK || rep.RowsChecked != 3 {
		t.Fatalf("report = %+v, %v", rep, err)
	}
	rows, _ := st.Queries.ListAuditEntries(ctx, sqlcdb.ListAuditEntriesParams{Seq: 0, Limit: 10})
	if rows[0].OccurredAt != "2026-01-02T03:04:05.006Z" {
		t.Fatalf("occurred_at = %q", rows[0].OccurredAt)
	}
}
