package apitest

// US-30: the verification of the chain, the consultations and the proofs
// (fetta-7 §5). The tests change the SQLite file directly, as someone with
// full access to the computer could.

import (
	"crypto/ed25519"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// wantVerified checks a verification without alterations.
func (f *KeyFixture) wantVerified(confirmed, verified int) fullVerification {
	f.t.Helper()
	v := f.C.verifyAll()
	if v.Status != "ok" || v.FirstBrokenSeq != nil || v.Consultations.Mismatches != 0 || v.Anchors.FirstBrokenSeq != nil {
		f.t.Errorf("verification = %s, consultations %+v, want no alteration", v, v.Consultations)
	}
	if v.Anchors.Confirmed != confirmed || v.Anchors.Verified != verified {
		f.t.Errorf("anchors = %+v, want %d confirmed and %d verified", v.Anchors, confirmed, verified)
	}
	return v
}

func TestUS30_VerifyChainConsultationsAndProofs(t *testing.T) {
	t.Parallel()
	s := newRegisterScene(t)
	cal, exp := newFakeCalendar(t), newFakeExplorer(t)
	s.E.Cfg.OTSCalendars, s.E.Cfg.BitcoinExplorers = []string{cal.srv.URL}, []string{exp.url()}
	f := &anchorFixture{KeyFixture: s.KeyFixture, Cal: cal, Exp: exp}

	v := f.wantVerified(0, 0)
	if v.RowsChecked != len(s.E.auditRows()) || v.Consultations.RowsChecked != len(s.Rows) || v.Anchors.Checked != 0 || v.Anchors.Latest != nil {
		t.Errorf("verification = %s, consultations %+v", v, v.Consultations)
	}
	seq := f.E.lastSeq()
	f.E.Restart()
	f.E.waitStatuses("submitted")
	if v := f.wantVerified(0, 0); v.Anchors.Checked != 1 || v.Anchors.Latest != nil {
		t.Errorf("anchors = %+v, want one still waiting", v.Anchors)
	}
	f.confirmedAfter(900001)
	v = f.wantVerified(1, 1)
	l := v.Anchors.Latest
	if l == nil || l.Seq != seq || l.BlockHeight != 900001 || l.BlockTime == nil || !l.BlockTime.Equal(blockTime) {
		t.Errorf("latest = %+v, want seq %d in block 900001 at %s", l, seq, blockTime)
	}
	for _, r := range exp.requests("") {
		if r.Method != http.MethodGet || len(r.Body) != 0 {
			t.Errorf("request to the explorer = %+v, want a plain GET", r)
		}
	}
	if f.E.lastSeq() != seq {
		t.Error("the verification wrote in the audit log")
	}
}

// confirmedAfter mines the submitted anchors and waits for the last one.
func (f *anchorFixture) confirmedAfter(height int64) {
	f.t.Helper()
	f.Cal.mine(height, blockTime, f.Exp)
	f.E.Restart()
	waitFor(f.t, "every confirmation", func() bool {
		return !slices.ContainsFunc(f.E.statuses(), func(s string) bool { return s != "confirmed" })
	})
}

// Without an answer the proof stays confirmed: it is not an alteration.
func TestUS30_ExplorersThatDoNotHelp(t *testing.T) {
	t.Parallel()
	f := newAnchorFixture(t)
	f.confirmed(900001, blockTime)
	wantUnchecked := func(when string) {
		t.Helper()
		v := f.wantVerified(1, 0)
		if l := v.Anchors.Latest; l == nil || l.BlockHeight != 900001 || l.BlockTime != nil {
			t.Errorf("%s: latest = %+v, want block 900001 without a time", when, l)
		}
	}
	for _, mode := range []string{"offline", "liar"} {
		f.Exp.set(mode)
		wantUnchecked(mode)
	}
	empty, page := newFakeExplorer(t), httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("<html>Accesso alla rete</html>"))
	}))
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	t.Cleanup(page.Close)
	for name, url := range map[string]string{"unknown block": empty.url(), "web page": page.URL, "closed": closed.URL} {
		f.E.Cfg.BitcoinExplorers = []string{url}
		f.E.Restart()
		wantUnchecked(name)
	}

	// The next explorer is asked when one does not answer or is incoherent.
	good := newFakeExplorer(t)
	good.hashes, good.headers = f.Exp.hashes, f.Exp.headers
	f.Exp.set("liar")
	f.E.Cfg.BitcoinExplorers = []string{closed.URL, empty.url(), f.Exp.url(), good.url()}
	f.E.Restart()
	f.wantVerified(1, 1)
}

func TestUS30_WrongMerkleRootIsAnAlteration(t *testing.T) {
	t.Parallel()
	f := newAnchorFixture(t)
	f.E.Restart()
	f.E.waitStatuses("submitted")
	f.Cal.mine(900001, blockTime) // the explorer has another block at that height
	f.Exp.add(900001, blockHeader(t, randBytes(t, 32), blockTime))
	f.E.Restart()
	f.E.waitStatuses("confirmed")
	v := f.C.verifyAll()
	if v.Status != "broken" || v.FirstBrokenSeq != nil || v.Consultations.Mismatches != 0 ||
		v.Anchors.FirstBrokenSeq == nil || *v.Anchors.FirstBrokenSeq != f.C.anchors()[0].Seq || v.Anchors.Verified != 0 {
		t.Errorf("verification = %s, want only the anchor broken", v)
	}
}

// With the anchoring off, or not available, nothing is asked.
func TestUS30_NoRequestsWithTheAnchoringOff(t *testing.T) {
	t.Parallel()
	f := newAnchorFixture(t)
	f.confirmed(900001, blockTime)
	f.wantVerified(1, 1)
	f.C.setAnchoring(false)
	n := len(f.Exp.requests("")) + len(f.Cal.requests(""))
	f.wantVerified(1, 0)
	f.C.setAnchoring(true)
	f.E.Cfg.OTSCalendars = nil
	f.E.Restart()
	f.wantVerified(1, 0)
	if got := len(f.Exp.requests("")) + len(f.Cal.requests("")); got != n {
		t.Errorf("%d requests, want none", got-n)
	}
}

// Only the 30 most recent confirmed proofs are compared with their block.
func TestUS30_ThirtyProofsAtMostAgainstTheBlocks(t *testing.T) {
	t.Parallel()
	f := newAnchorFixture(t)
	for i := range 30 {
		f.C.createClass(f.Year.ID, 1+i/10, string(rune('B'+i%10)), "")
	}
	f.queueAnchors(31)
	want := slices.Repeat([]string{"submitted"}, 32) // and the one of today
	f.E.Restart()
	f.E.waitStatuses(want...)
	f.confirmedAfter(900000)
	if v := f.wantVerified(32, 30); v.Anchors.Checked != 32 || v.Anchors.Latest == nil || v.Anchors.Latest.BlockHeight != 900031 {
		t.Errorf("anchors = %+v, want 32 checked, the latest in block 900031", v.Anchors)
	}
	asked := map[string]bool{}
	for _, r := range f.Exp.requests("") {
		if h, ok := strings.CutPrefix(r.Path, "/api/block-height/"); ok {
			asked[h] = true
		}
	}
	if len(asked) != 30 || asked["900000"] || asked["900001"] {
		t.Errorf("%d blocks asked, want the 30 most recent", len(asked))
	}
}

// Someone with the signing key can rewrite the whole log so that the chain
// holds: the anchor gives them away.
func TestUS30_AnchorsRevealARewrittenLog(t *testing.T) {
	t.Parallel()
	f := newAnchorFixture(t)
	f.E.Cfg.BackupDir = ""
	_, p := readBackup(t, filepath.Join(f.Dir, f.C.backup().FileName))
	key := signingKey(t, p.appKeys(t, 0, f.YearKeys.EpochKey)["audit/signing"])
	f.C.createClass(f.Year.ID, 1, "B", "")
	f.confirmed(900001, blockTime)
	f.wantVerified(1, 1)
	anchored := f.C.anchors()[0].Seq

	rows := f.E.auditRows()
	from := f.oneAudit("class", "created").Seq
	f.E.tampered([]string{"audit_log"}, func(db *sql.Tx) error {
		prev := rows[from-2].Hash
		for _, r := range rows[from-1:] {
			if r.Seq == from {
				r.OccurredAt = "2026-12-19T08:00:00.000Z"
			}
			r.PrevHash = prev
			prev = auditHash(r)
			if _, err := db.Exec("UPDATE audit_log SET occurred_at = ?, prev_hash = ?, hash = ?, signature = ? WHERE seq = ?",
				r.OccurredAt, r.PrevHash, prev, ed25519.Sign(key, prev), r.Seq); err != nil {
				return err
			}
		}
		return nil
	}, func() {
		v := f.C.verifyAll()
		if v.FirstBrokenSeq != nil {
			t.Fatalf("the rewritten chain does not hold: %s", v)
		}
		if v.Status != "broken" || v.Anchors.FirstBrokenSeq == nil || *v.Anchors.FirstBrokenSeq != anchored {
			t.Errorf("verification = %s, want the anchor of seq %d broken", v, anchored)
		}
	})
}

func TestUS30_AlteredAnchors(t *testing.T) {
	t.Parallel()
	f := newAnchorFixture(t)
	f.confirmed(900001, blockTime)
	f.nextDay()
	f.E.Restart()
	f.E.waitStatuses("confirmed", "submitted")
	f.wantVerified(1, 1)
	list := f.C.anchors()
	first, second := list[1], list[0]
	for name, c := range map[string]struct {
		change func(db *sql.Tx) error
		broken int64
	}{
		"another hash":     {sqlChange("UPDATE audit_anchor SET row_hash = zeroblob(32) WHERE id = ?", first.ID), first.Seq},
		"another row":      {sqlChange("UPDATE audit_anchor SET seq = seq - 1 WHERE id = ?", second.ID), second.Seq - 1},
		"a missing row":    {sqlChange("UPDATE audit_anchor SET seq = seq + 1000 WHERE id = ?", second.ID), second.Seq + 1000},
		"unreadable proof": {sqlChange("UPDATE audit_anchor SET proof = X'0102' WHERE id = ?", first.ID), first.Seq},
		"proof of another": {sqlChange("UPDATE audit_anchor SET proof = (SELECT proof FROM audit_anchor WHERE id = ?) WHERE id = ?", second.ID, first.ID), first.Seq},
		"both, first given": {func(db *sql.Tx) error {
			_, err := db.Exec("UPDATE audit_anchor SET row_hash = zeroblob(32)")
			return err
		}, first.Seq},
	} {
		f.E.tampered([]string{"audit_anchor"}, c.change, func() {
			v := f.C.verifyAll()
			if v.Status != "broken" || v.FirstBrokenSeq != nil || v.Consultations.Mismatches != 0 ||
				v.Anchors.FirstBrokenSeq == nil || *v.Anchors.FirstBrokenSeq != c.broken {
				t.Errorf("%s: verification = %s, want the anchor of seq %d broken", name, v, c.broken)
			}
		})
	}
	f.wantVerified(1, 1) // the original file is back
}

func TestUS30_AlteredConsultations(t *testing.T) {
	t.Parallel()
	s := newRegisterScene(t)
	set := func(what string) func(db *sql.Tx) error {
		return sqlChange("UPDATE consultation SET " + what + " WHERE operation = 'print'")
	}
	for name, change := range map[string]func(db *sql.Tx) error{
		"user":       sqlChange("UPDATE consultation SET user_id = ? WHERE operation = 'print'", s.Teacher.ID),
		"operation":  set("operation = 'read'"),
		"reason":     set("reason = 'audit'"),
		"count":      set("credential_count = 0"),
		"device":     set("device = 'Firefox, Linux, 192.0.2.99'"),
		"no device":  set("device = NULL"),
		"outcome":    set("outcome = 'not_found'"),
		"denied":     set("outcome = 'denied', denial_cause = 'not_authorized'"),
		"allowed":    sqlChange("UPDATE consultation SET outcome = 'not_found', denial_cause = NULL WHERE denial_cause = 'not_authorized'"),
		"one row id": sqlChange("UPDATE consultation SET id = ? WHERE denial_cause = 'missing_reason'", newUUID(t)),
	} {
		s.E.tampered([]string{"consultation"}, change, func() { s.wantMismatches(name, len(s.Rows)) })
	}
	s.E.tampered([]string{"consultation"}, sqlChange("DELETE FROM consultation WHERE denial_cause = 'missing_reason'"),
		func() { s.wantMismatches("deleted row", -1) })
	s.E.tampered(nil, func(*sql.Tx) error { return nil }, func() {
		s.E.copyConsultation(1)
		s.wantMismatches("added row", len(s.Rows)+1)
	})
	s.wantVerified(0, 0)
}

// wantMismatches checks that only the consultations are broken; rows -1 means
// that the count is not checked.
func (s *registerScene) wantMismatches(name string, rows int) {
	s.t.Helper()
	v := s.C.verifyAll()
	if v.Status != "broken" || v.FirstBrokenSeq != nil || v.Anchors.FirstBrokenSeq != nil || v.Consultations.Mismatches < 1 {
		s.t.Errorf("%s: verification = %s, consultations %+v, want only consultations broken", name, v, v.Consultations)
	}
	if rows >= 0 && v.Consultations.RowsChecked != rows {
		s.t.Errorf("%s: consultations checked = %d, want %d", name, v.Consultations.RowsChecked, rows)
	}
}

// After the closing the audit data cannot be read any more: rows are counted
// by year and user, with the denied ones apart.
func TestUS30_VerifyAfterTheClosing(t *testing.T) {
	t.Parallel()
	s := newRegisterScene(t)
	second := s.openSecond()
	s.closeYear(s.First, second)
	if v := s.wantVerified(0, 0); v.Consultations.RowsChecked != len(s.Rows) || v.RowsChecked != len(s.E.auditRows()) {
		t.Errorf("verification = %s, consultations %+v", v, v.Consultations)
	}
	for name, change := range map[string]func(db *sql.Tx) error{
		"deleted row":     sqlChange("DELETE FROM consultation WHERE operation = 'print'"),
		"another user":    sqlChange("UPDATE consultation SET user_id = ? WHERE operation = 'print'", s.Teacher.ID),
		"denied, allowed": sqlChange("UPDATE consultation SET outcome = 'not_found', denial_cause = NULL WHERE denial_cause = 'not_authorized'"),
		"another year":    sqlChange("UPDATE consultation SET school_year_id = ? WHERE operation = 'print'", second.Year.ID),
	} {
		s.E.tampered([]string{"consultation"}, change, func() { s.wantMismatches(name, -1) })
	}
	target := s.oneAudit("school_year", "closed").Seq
	s.E.tampered([]string{"audit_log"}, sqlChange("UPDATE audit_log SET action = 'reopened' WHERE seq = ?", target), func() {
		if v := s.C.verifyAll(); v.Status != "broken" || v.FirstBrokenSeq == nil || *v.FirstBrokenSeq != target {
			t.Errorf("verification = %s, want the chain broken at %d", v, target)
		}
	})
}

func TestUS30_VerifyOnlyForPrincipals(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	f.wantPrincipalOnly(f.newTeacher("Adalgisa", "Bianchini"), apiCall{"POST", verifyPath, nil})
	f.E.SetTime(f.C.session().AuthTime.Add(16 * time.Minute))
	f.wantVerified(0, 0) // no step-up
}
