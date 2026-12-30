package apitest

// US-31: the daily anchor with OpenTimestamps (fetta-7 §4.1–4.4). No request
// ever leaves 127.0.0.1: calendars and explorers are fake.

import (
	"bytes"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/onlitest/scrinium/internal/config"
)

var blockTime = time.Date(2026, 12, 20, 13, 45, 0, 0, time.UTC)

func TestUS31_AnchorIsSubmittedThenConfirmed(t *testing.T) {
	t.Parallel()
	f := newAnchorFixture(t)
	last := f.E.auditRows()[f.E.lastSeq()-1]
	f.E.Restart()
	f.E.waitStatuses("submitted")

	list := getPage[anchorItem](f.C, anchorsPath)
	if len(list.Items) != 1 || list.Total != 1 {
		t.Fatalf("anchors = %+v, want one", list)
	}
	a := list.Items[0]
	hash := hex.EncodeToString(last.Hash)
	if a.Day != "2026-12-20" || a.Seq != last.Seq || a.Hash != hash || a.Status != "submitted" || a.BlockHeight != nil ||
		a.SubmittedAt == nil || absDur(a.SubmittedAt.Sub(f.E.Now())) > time.Second {
		t.Errorf("anchor = %+v, want seq %d and hash %s, submitted now", a, last.Seq, hash)
	}
	if s := f.C.anchoring(); !s.Available || !s.Enabled || s.Queued != 0 || s.Submitted != 1 || s.Confirmed != 0 || s.LastErrorAt != nil {
		t.Errorf("anchoring = %+v", s)
	}

	// Only the digest of the statement goes out.
	sent := f.Cal.requests("POST")
	if len(sent) != 1 || sent[0].Path != "/digest" || !bytes.Equal(sent[0].Body, sha256Of([]byte(anchorStatement(a.Seq, a.Hash)))) {
		t.Fatalf("submissions = %+v, want the SHA-256 of the statement", sent)
	}
	if got := sent[0].Header.Get("Accept"); got != "application/vnd.opentimestamps.v1" {
		t.Errorf("Accept = %q", got)
	}
	p := f.C.downloadProof(a)
	pending := p.with(otsPending)
	if len(pending) != 1 || pending[0].uri(t) != f.Cal.srv.URL || len(p.with(otsBitcoin)) != 0 {
		t.Fatalf("attestations = %+v, want one pending at the calendar", p.Attestations)
	}

	f.Cal.mine(900001, blockTime)
	f.E.Restart()
	f.E.waitStatuses("confirmed")
	a = f.C.anchors()[0]
	if a.Status != "confirmed" || a.BlockHeight == nil || *a.BlockHeight != 900001 || a.SubmittedAt == nil || a.Hash != hash {
		t.Errorf("anchor = %+v, want confirmed in block 900001", a)
	}
	p = f.C.downloadProof(a)
	if btc := p.with(otsBitcoin); len(btc) != 1 || btc[0].height(t) != 900001 {
		t.Errorf("attestations = %+v, want one of block 900001", p.Attestations)
	}
	asked := f.Cal.requests("GET")
	want := "/timestamp/" + hex.EncodeToString(pending[0].Message)
	if len(asked) == 0 || slices.ContainsFunc(asked, func(r seenRequest) bool { return r.Path != want }) {
		t.Errorf("upgrades = %+v, want only %s", asked, want)
	}
	if s := f.C.anchoring(); s.Submitted != 0 || s.Confirmed != 1 {
		t.Errorf("anchoring = %+v, want one confirmed", s)
	}

	// Nothing is left to ask, and anchoring writes nothing in the audit log.
	n := len(f.Cal.requests(""))
	f.E.Restart()
	settle()
	if got := len(f.Cal.requests("")); got != n {
		t.Errorf("%d more requests for a confirmed anchor", got-n)
	}
	if got := f.E.lastSeq(); got != last.Seq {
		t.Errorf("anchoring wrote %d audit rows", got-last.Seq)
	}
	if n := len(f.Exp.requests("")); n != 0 {
		t.Errorf("the job made %d requests to the explorer", n)
	}
}

// Days without Internet: the queue grows, and leaves whole when it is back.
func TestUS31_QueueWithoutInternet(t *testing.T) {
	t.Parallel()
	f := newAnchorFixture(t)
	f.Cal.set("offline")
	lastError := func() string { return asText(f.E.query("SELECT last_error_at FROM anchoring_state")[0][0]) }
	var digests [][]byte
	var want []string
	for day := range 3 {
		if day > 0 {
			f.nextDay()
		}
		row := f.E.auditRows()[f.E.lastSeq()-1]
		digests = append(digests, sha256Of([]byte(anchorStatement(row.Seq, hex.EncodeToString(row.Hash)))))
		before, tries := lastError(), len(f.Cal.requests("POST"))
		f.E.Restart()
		waitFor(t, "the failed submission", func() bool { return lastError() != before })
		want = append(want, "queued")
		f.E.waitStatuses(want...)
		// After a failure the job does not try the rest of the queue.
		if got := len(f.Cal.requests("POST")) - tries; got != 1 {
			t.Errorf("day %d: %d submissions, want 1", day, got)
		}
		s := f.C.anchoring()
		if s.Queued != day+1 || s.Submitted != 0 || s.LastErrorAt == nil || absDur(s.LastErrorAt.Sub(f.E.Now())) > time.Second {
			t.Errorf("day %d: anchoring = %+v, want %d queued and an error now", day, s, day+1)
		}
	}
	queued := f.C.anchors()
	if len(queued) != 3 || queued[0].Day != "2026-12-22" || queued[1].Day != "2026-12-21" || queued[2].Day != "2026-12-20" {
		t.Fatalf("anchors = %+v, want one a day, newest first", queued)
	}
	if queued[0].SubmittedAt != nil {
		t.Error("submitted_at of a queued anchor is not null")
	}
	wantError(t, f.C.Get(anchorProofPath(queued[0].ID)), http.StatusConflict, "anchor_not_submitted")

	tries := len(f.Cal.requests("POST"))
	f.Cal.set("")
	f.E.Restart()
	f.E.waitStatuses("submitted", "submitted", "submitted")
	var got [][]byte
	for _, r := range f.Cal.requests("POST")[tries:] {
		got = append(got, r.Body)
	}
	if !slices.EqualFunc(got, digests, bytes.Equal) {
		t.Errorf("submitted digests = %x, want %x, oldest first", got, digests)
	}
	if s := f.C.anchoring(); s.Queued != 0 || s.Submitted != 3 || s.LastErrorAt != nil {
		t.Errorf("anchoring = %+v, want three submitted and no error", s)
	}
	for _, a := range f.C.anchors() {
		f.C.downloadProof(a)
	}
}

func TestUS31_OneAnchorPerRomeDayWithNewRows(t *testing.T) {
	t.Parallel()
	f := newAnchorFixture(t)
	f.relogin(time.Date(2026, 12, 20, 22, 30, 0, 0, time.UTC)) // 23:30 in Rome
	f.E.Restart()
	f.E.waitStatuses("submitted")
	// The question about the submitted anchor comes after the creation of a
	// new one: it tells that the job got that far.
	run := func() {
		t.Helper()
		f.E.Stop()
		n := len(f.Cal.requests("GET"))
		f.E.Start()
		waitFor(t, "a run of the job", func() bool { return len(f.Cal.requests("GET")) > n })
	}
	f.C.createClass(f.Year.ID, 1, "B", "")
	run()
	f.E.waitStatuses("submitted") // same day, new rows

	f.C.createClass(f.Year.ID, 1, "C", "")
	f.E.SetTime(time.Date(2026, 12, 20, 23, 30, 0, 0, time.UTC)) // tomorrow in Rome
	seq := f.E.lastSeq()
	run()
	f.E.waitStatuses("submitted", "submitted")
	f.E.SetTime(time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC))
	run()
	f.E.waitStatuses("submitted", "submitted") // another day without new rows
	f.C.login(f.P, "/")
	if a := f.C.anchors(); a[0].Day != "2026-12-21" || a[0].Seq != seq || a[1].Day != "2026-12-20" {
		t.Errorf("anchors = %+v, want 20 and 21 December", a)
	}
}

func TestUS31_SeveralCalendars(t *testing.T) {
	t.Parallel()
	t.Run("one answer is enough", func(t *testing.T) {
		t.Parallel()
		f := newAnchorFixture(t)
		down := newFakeCalendar(t)
		down.set("offline")
		f.E.Cfg.OTSCalendars = []string{down.srv.URL, f.Cal.srv.URL}
		f.E.Restart()
		f.E.waitStatuses("submitted")
		waitFor(t, "both calendars", func() bool { return len(down.requests("POST")) == 1 })
		if s := f.C.anchoring(); s.LastErrorAt != nil {
			t.Errorf("last_error_at = %s after a submission", s.LastErrorAt)
		}
		if p := f.C.downloadProof(f.C.anchors()[0]); len(p.Attestations) != 1 {
			t.Errorf("attestations = %+v, want one", p.Attestations)
		}
	})
	t.Run("the answers are merged", func(t *testing.T) {
		t.Parallel()
		f := newAnchorFixture(t)
		other := newFakeCalendar(t)
		f.E.Cfg.OTSCalendars = append(f.E.Cfg.OTSCalendars, other.srv.URL)
		f.E.Restart()
		f.E.waitStatuses("submitted")
		var uris []string
		for _, a := range f.C.downloadProof(f.C.anchors()[0]).with(otsPending) {
			uris = append(uris, a.uri(t))
		}
		if len(uris) != 2 || !slices.Contains(uris, f.Cal.srv.URL) || !slices.Contains(uris, other.srv.URL) {
			t.Fatalf("pending at %v, want both calendars", uris)
		}
		f.Cal.mine(900005, blockTime)
		other.mine(900002, blockTime)
		f.E.Restart()
		f.E.waitStatuses("confirmed")
		a := f.C.anchors()[0]
		lowest := int64(1 << 62)
		for _, b := range f.C.downloadProof(a).with(otsBitcoin) {
			lowest = min(lowest, b.height(t))
		}
		if a.BlockHeight == nil {
			t.Error("block_height is null")
		} else if *a.BlockHeight != lowest {
			t.Errorf("block_height = %d, want the lowest of the proof, %d", *a.BlockHeight, lowest)
		}
	})
}

func TestUS31_LowestBlockOfTheProof(t *testing.T) {
	t.Parallel()
	f := newAnchorFixture(t)
	f.Cal.upgrade = func([]byte) []byte {
		// Each one follows a SHA-256: a Merkle root has 32 bytes.
		return otsBranches(
			append([]byte{0x08}, otsBlock(900009)...),
			append([]byte{0x08, 0x08}, otsBlock(900003)...),
			append(append(otsAppend([]byte("x")), 0x08), otsBlock(900006)...))
	}
	f.E.Restart()
	f.E.waitStatuses("confirmed") // submitted and asked in the same run
	a := f.C.anchors()[0]
	var heights []int64
	for _, b := range f.C.downloadProof(a).with(otsBitcoin) {
		heights = append(heights, b.height(t))
	}
	slices.Sort(heights)
	if !slices.Equal(heights, []int64{900003, 900006, 900009}) {
		t.Errorf("blocks in the proof = %v, want the three received", heights)
	}
	if a.BlockHeight == nil {
		t.Error("block_height is null")
	} else if *a.BlockHeight != 900003 {
		t.Errorf("block_height = %d, want 900003", *a.BlockHeight)
	}
}

// Every known operation is followed, and unknown attestations are kept.
func TestUS31_OperationsAndUnknownAttestations(t *testing.T) {
	t.Parallel()
	f := newAnchorFixture(t)
	secret := randBytes(t, 40)
	f.Cal.submit = func(digest []byte) []byte {
		return otsBranches(
			append([]byte{0x02}, otsAttest(otsOther, secret)...),
			append([]byte{0x03}, otsAttest(otsOther, []byte("ripemd"))...),
			f.Cal.accept(digest))
	}
	f.E.Restart()
	f.E.waitStatuses("submitted")
	p := f.C.downloadProof(f.C.anchors()[0])
	other := p.with(otsOther)
	if len(p.Attestations) != 3 || len(other) != 2 || len(p.with(otsPending)) != 1 {
		t.Fatalf("attestations = %+v, want the three received", p.Attestations)
	}
	for _, a := range other {
		if !bytes.Equal(a.Payload, secret) && string(a.Payload) != "ripemd" || len(a.Message) != 20 {
			t.Errorf("attestation = %+v, want it as received, after a 20-byte hash", a)
		}
	}
}

// An invalid answer counts as no answer.
func TestUS31_InvalidAnswersToASubmission(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string][]byte{
		"empty":           {},
		"a web page":      []byte("<!DOCTYPE html><title>Accesso alla rete</title>"),
		"truncated":       otsAppend(make([]byte, 16)),
		"unknown tag":     append([]byte{0x67}, otsPendingAt("http://127.0.0.1:1")...),
		"cut attestation": otsPendingAt("http://127.0.0.1:1")[:20],
		"over 64 KiB":     append(bytes.Repeat([]byte{0x08}, 64<<10+1), otsPendingAt("http://127.0.0.1:1")...),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newAnchorFixture(t)
			f.Cal.submit = func([]byte) []byte { return answer }
			f.wantFailedSubmission()
		})
	}
	t.Run("connection refused", func(t *testing.T) {
		t.Parallel()
		f := newAnchorFixture(t)
		f.Cal.srv.Close()
		f.wantFailedSubmission()
	})
	t.Run("redirect", func(t *testing.T) {
		t.Parallel()
		f := newAnchorFixture(t)
		srv := httptest.NewServer(http.RedirectHandler(f.Cal.srv.URL+"/digest", http.StatusTemporaryRedirect))
		t.Cleanup(srv.Close)
		f.E.Cfg.OTSCalendars = []string{srv.URL}
		f.wantFailedSubmission()
		if n := len(f.Cal.requests("")); n != 0 {
			t.Errorf("the redirect was followed %d times", n)
		}
	})
}

func (f *anchorFixture) wantFailedSubmission() {
	f.t.Helper()
	f.E.Restart()
	waitFor(f.t, "a failed submission", func() bool { return f.C.anchoring().LastErrorAt != nil })
	if s := f.C.anchoring(); s.Queued != 1 || s.Submitted != 0 {
		f.t.Errorf("anchoring = %+v, want one queued", s)
	}
}

func TestUS31_InvalidAnswersToAnUpgrade(t *testing.T) {
	t.Parallel()
	f := newAnchorFixture(t)
	f.E.Restart()
	f.E.waitStatuses("submitted")
	before := f.C.downloadProof(f.C.anchors()[0])
	for name, answer := range map[string][]byte{
		"garbage":         []byte("<html>"),
		"truncated":       append(otsAppend(make([]byte, 32)), 0x08),
		"still pending":   otsPendingAt(f.Cal.srv.URL),
		"over 64 KiB":     append(bytes.Repeat([]byte{0x08}, 64<<10+1), otsBlock(900001)...),
		"not yet (empty)": nil, // 404
	} {
		f.E.Stop()
		f.Cal.upgrade = func([]byte) []byte { return answer }
		n := len(f.Cal.requests("GET"))
		f.E.Start()
		waitFor(t, "the question to the calendar", func() bool { return len(f.Cal.requests("GET")) > n })
		settle()
		if got := f.E.statuses(); !slices.Equal(got, []string{"submitted"}) {
			t.Fatalf("%s: anchors = %v, want still submitted", name, got)
		}
		if p := f.C.downloadProof(f.C.anchors()[0]); len(p.with(otsBitcoin)) != 0 || !bytes.Equal(p.Digest, before.Digest) || len(p.with(otsPending)) == 0 {
			t.Errorf("%s: proof = %+v", name, p)
		}
	}
	f.E.Stop()
	f.Cal.upgrade = nil
	f.Cal.mine(900001, blockTime)
	f.E.Start()
	f.E.waitStatuses("confirmed")
}

// A calendar cannot send the app to an address of its choice.
func TestUS31_ForeignAddressesInTheProofAreIgnored(t *testing.T) {
	t.Parallel()
	f := newAnchorFixture(t)
	stranger := newFakeCalendar(t)
	f.Cal.submit = func(digest []byte) []byte {
		return otsBranches(otsPendingAt(stranger.srv.URL), otsPendingAt(stranger.srv.URL+"/"+f.Cal.srv.URL), f.Cal.accept(digest))
	}
	f.E.Restart()
	f.E.waitStatuses("submitted")
	f.Cal.mine(900001, blockTime)
	f.E.Restart()
	f.E.waitStatuses("confirmed")
	if n := len(stranger.requests("")); n != 0 {
		t.Errorf("%d requests to an address that is not configured", n)
	}
}

func TestUS31_SwitchOffAndOn(t *testing.T) {
	t.Parallel()
	f := newAnchorFixture(t)
	f.Cal.set("offline")
	f.E.Restart()
	waitFor(t, "a failed submission", func() bool { return f.C.anchoring().LastErrorAt != nil })
	f.Cal.set("")
	n := len(f.Cal.requests(""))

	if s := f.C.setAnchoring(false); s.Enabled || !s.Available || s.Queued != 1 {
		t.Errorf("anchoring = %+v, want off, with the queue", s)
	}
	f.C.setAnchoring(false) // no change, no audit row
	row := f.oneAudit("anchoring", "disabled")
	wantActor(t, row, f.UserID, "principal")
	f.nextDay()
	f.E.Restart()
	settle()
	if s := f.C.anchoring(); s.Enabled || s.Queued != 1 || s.Submitted != 0 {
		t.Errorf("anchoring after a restart = %+v, want off and unchanged", s)
	}
	if got := len(f.Cal.requests("")); got != n {
		t.Errorf("%d requests while the anchoring is off", got-n)
	}

	// Turning it on starts the job at once.
	if s := f.C.setAnchoring(true); !s.Enabled {
		t.Errorf("anchoring = %+v, want on", s)
	}
	f.E.waitStatuses("submitted", "submitted")
	f.C.setAnchoring(true)
	wantActor(t, f.oneAudit("anchoring", "enabled"), f.UserID, "principal")
	for name, body := range map[string]any{"empty": map[string]any{}, "text": map[string]any{"enabled": "no"}, "not JSON": []byte("{")} {
		if r := f.C.Put(anchoringPath, body); r.Status != http.StatusBadRequest || r.Err().Error.Code != "invalid_request" {
			t.Errorf("%s: %d %s, want 400 invalid_request", name, r.Status, r.Body)
		}
	}
	f.wantAuditOK()
}

func TestUS31_NotAvailableWithoutCalendars(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	f.E.Restart()
	settle()
	if s := f.C.anchoring(); s.Available || s.Queued+s.Submitted+s.Confirmed != 0 || s.LastErrorAt != nil {
		t.Errorf("anchoring = %+v, want not available and empty", s)
	}
	for _, on := range []bool{true, false} {
		wantError(t, f.C.Put(anchoringPath, map[string]any{"enabled": on}), http.StatusConflict, "anchoring_unavailable")
	}
	if a := f.C.anchors(); len(a) != 0 {
		t.Errorf("anchors = %+v, want none", a)
	}
	if rows := f.E.auditRows(); countAudit(rows, "anchoring", "enabled")+countAudit(rows, "anchoring", "disabled") != 0 {
		t.Error("a refused change was audited")
	}
}

// The job starts after a restore, without waiting for the next start.
func TestUS31_JobAfterARestore(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	data, _ := f.backupBytes()
	cal := newFakeCalendar(t)
	e := newTarget(t, f, func(c *config.Config) { c.OTSCalendars = []string{cal.srv.URL} })
	c := e.newClient()
	wantStatus(t, c.restore(c.uploadOK(data).RestoreID, epochEntry(f.Year.ID, f.YearKeys.EpochKey)), http.StatusNoContent)
	e.waitStatuses("submitted")
	if n := len(cal.requests("POST")); n != 1 {
		t.Errorf("submissions = %d, want 1", n)
	}
}

func TestUS31_AnchorPagesAndErrors(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	for _, section := range []string{"B", "C", "D", "E", "F", "G", "H", "I", "L", "M"} {
		f.C.createClass(f.Year.ID, 1, section, "")
	}
	f.queueAnchors(12)
	first := getPage[anchorItem](f.C, anchorsPath+"?per_page=10")
	second := getPage[anchorItem](f.C, anchorsPath+"?per_page=10&page=2")
	if first.Total != 12 || second.Total != 12 || len(first.Items) != 10 || len(second.Items) != 2 {
		t.Fatalf("pages = %d and %d items of %d", len(first.Items), len(second.Items), first.Total)
	}
	for i, a := range append(first.Items, second.Items...) {
		if a.Seq != int64(12-i) || a.Status != "queued" {
			t.Errorf("item %d = %+v, want seq %d queued", i, a, 12-i)
		}
	}
	if got := f.C.anchoring().Queued; got != 12 {
		t.Errorf("queued = %d, want 12", got)
	}
	for q, field := range map[string]string{"page=0": "page", "per_page=9": "per_page", "per_page=201": "per_page", "page=x": "page"} {
		wantFieldError(t, f.C.Get(anchorsPath+"?"+q), field)
	}
	wantError(t, f.C.Get(anchorProofPath(first.Items[0].ID)), http.StatusConflict, "anchor_not_submitted")
	wantError(t, f.C.Get(anchorProofPath(newUUID(t))), http.StatusNotFound, "not_found")
}

func TestUS31_AnchorsCannotBeRewritten(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	f.queueAnchors(1)
	f.E.Stop()
	db := f.E.openDB()
	defer db.Close()
	for _, q := range []string{
		"DELETE FROM audit_anchor", "UPDATE audit_anchor SET id = 'x'", "UPDATE audit_anchor SET school_id = 'x'",
		"UPDATE audit_anchor SET day = '2020-01-01'", "UPDATE audit_anchor SET seq = seq + 1",
		"UPDATE audit_anchor SET row_hash = zeroblob(32)", "UPDATE audit_anchor SET created_at = created_at + 1",
	} {
		if _, err := db.Exec(q); err == nil {
			t.Errorf("%s succeeded, want a refusal", q)
		} else if strings.Contains(err.Error(), "no such") {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec("UPDATE audit_anchor SET status = 'submitted', submitted_at = 1"); err != nil {
		t.Errorf("the state of an anchor cannot move: %v", err)
	}
	// One anchor a day.
	if _, err := db.Exec(`INSERT INTO audit_anchor (id, school_id, day, seq, row_hash, status, created_at)
		SELECT 'y', school_id, day, seq + 1, row_hash, 'queued', 0 FROM audit_anchor`); err == nil {
		t.Error("two anchors on the same day")
	}
}

func TestUS31_OnlyForPrincipals(t *testing.T) {
	t.Parallel()
	f := newAnchorFixture(t)
	f.E.Restart()
	f.E.waitStatuses("submitted")
	proof := anchorProofPath(f.C.anchors()[0].ID)
	f.wantPrincipalOnly(f.newTeacher("Adalgisa", "Bianchini"),
		apiCall{"GET", anchoringPath, nil}, apiCall{"PUT", anchoringPath, map[string]any{"enabled": false}},
		apiCall{"GET", anchorsPath, nil}, apiCall{"GET", proof, nil})
	if !f.C.anchoring().Enabled {
		t.Error("a refused request turned the anchoring off")
	}
	// No step-up on these routes.
	f.E.SetTime(f.C.session().AuthTime.Add(16 * time.Minute))
	for _, path := range []string{anchoringPath, anchorsPath, proof} {
		wantStatus(t, f.C.Get(path), http.StatusOK)
	}
	f.C.setAnchoring(false)
}
