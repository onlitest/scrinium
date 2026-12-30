package apitest

// Helpers for the slice 7 tests (docs/specs/fetta-7.md): the OpenTimestamps
// format, a fake calendar and a fake block explorer on 127.0.0.1, the typed
// responses of the new routes, and direct changes to the SQLite file.

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ripemd160"
)

const (
	consultationsExportPath = consultationsPath + "/export"
	auditPath               = "/api/v1/audit"
	verifyPath              = auditPath + "/verify"
	anchoringPath           = auditPath + "/anchoring"
	anchorsPath             = auditPath + "/anchors"
	integrityReportsPath    = auditPath + "/integrity-reports"
)

func auditKeyPath(yearID string) string    { return yearsPath + "/" + yearID + "/audit-key" }
func anchorProofPath(id string) string     { return anchorsPath + "/" + id + "/proof" }
func integrityReportPath(id string) string { return integrityReportsPath + "/" + id + "/pdf" }
func consultationsOf(yearID string) string { return consultationsPath + "?school_year_id=" + yearID }
func sha256Of(b []byte) []byte             { s := sha256.Sum256(b); return s[:] }
func doubleSHA256(b []byte) []byte         { return sha256Of(sha256Of(b)) }

// waitFor polls until cond holds.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// settle leaves a background job the time to do what it must not do.
func settle() { time.Sleep(300 * time.Millisecond) }

// ---------------------------------------------------------------------------
// OpenTimestamps format (spec §4.3)
// ---------------------------------------------------------------------------

const (
	otsBitcoin = "0588960d73d71901"
	otsPending = "83dfe30d2ef90c8e"
	otsOther   = "0102030405060708" // an attestation no client knows
)

var otsMagic = []byte("\x00OpenTimestamps\x00\x00Proof\x00\xbf\x89\xe2\xe8\x84\xe8\x92\x94")

// varBytes is a length-prefixed value; varuints are LEB128 (as in encoding/binary).
func varBytes(b []byte) []byte { return append(binary.AppendUvarint(nil, uint64(len(b))), b...) }

func otsAppend(b []byte) []byte  { return append([]byte{0xf0}, varBytes(b)...) }
func otsPrepend(b []byte) []byte { return append([]byte{0xf1}, varBytes(b)...) }

func otsAttest(tag string, payload []byte) []byte {
	raw, _ := hex.DecodeString(tag)
	return slices.Concat([]byte{0x00}, raw, varBytes(payload))
}

func otsPendingAt(uri string) []byte { return otsAttest(otsPending, varBytes([]byte(uri))) }

func otsBlock(height int64) []byte {
	return otsAttest(otsBitcoin, binary.AppendUvarint(nil, uint64(height)))
}

// otsBranches joins alternatives that start from the same message.
func otsBranches(list ...[]byte) []byte {
	var out []byte
	for _, b := range list[:len(list)-1] {
		out = append(append(out, 0xff), b...)
	}
	return append(out, list[len(list)-1]...)
}

type otsAttestation struct {
	Tag     string
	Payload []byte
	Message []byte // what the attestation is about
}

func (a otsAttestation) uri(t *testing.T) string {
	t.Helper()
	n, size := binary.Uvarint(a.Payload)
	if size <= 0 || int(n) != len(a.Payload)-size {
		t.Fatalf("pending attestation payload = %x", a.Payload)
	}
	return string(a.Payload[size:])
}

func (a otsAttestation) height(t *testing.T) int64 {
	t.Helper()
	n, size := binary.Uvarint(a.Payload)
	if size != len(a.Payload) {
		t.Fatalf("Bitcoin attestation payload = %x", a.Payload)
	}
	return int64(n)
}

// otsProof is a decoded .ots file.
type otsProof struct {
	Digest       []byte
	Attestations []otsAttestation
}

func (p otsProof) with(tag string) []otsAttestation {
	var out []otsAttestation
	for _, a := range p.Attestations {
		if a.Tag == tag {
			out = append(out, a)
		}
	}
	return out
}

// otsReader decodes a proof independently of the application.
type otsReader struct {
	t    *testing.T
	data []byte
	out  *otsProof
}

func readOTS(t *testing.T, file []byte) otsProof {
	t.Helper()
	head := append(slices.Clone(otsMagic), 0x01, 0x08)
	if !bytes.HasPrefix(file, head) || len(file) < len(head)+32 {
		t.Fatalf("not a detached SHA-256 .ots file: %x", file)
	}
	r := &otsReader{t: t, data: file[len(head):], out: &otsProof{}}
	r.out.Digest = r.take(32)
	r.node(r.out.Digest)
	if len(r.data) != 0 {
		t.Fatalf("%d bytes after the end of the proof", len(r.data))
	}
	return *r.out
}

func (r *otsReader) take(n int) []byte {
	r.t.Helper()
	if n < 0 || n > len(r.data) {
		r.t.Fatal("truncated .ots proof")
	}
	b := r.data[:n]
	r.data = r.data[n:]
	return b
}

func (r *otsReader) varBytes() []byte {
	r.t.Helper()
	n, size := binary.Uvarint(r.data)
	if size <= 0 || n > 1<<20 {
		r.t.Fatal("bad varuint in the .ots proof")
	}
	r.take(size)
	return r.take(int(n))
}

func (r *otsReader) node(msg []byte) {
	r.t.Helper()
	tag := r.take(1)[0]
	for tag == 0xff {
		r.branch(r.take(1)[0], msg)
		tag = r.take(1)[0]
	}
	r.branch(tag, msg)
}

func (r *otsReader) branch(tag byte, msg []byte) {
	r.t.Helper()
	switch tag {
	case 0x00:
		a := otsAttestation{Tag: hex.EncodeToString(r.take(8)), Message: msg}
		a.Payload = r.varBytes()
		r.out.Attestations = append(r.out.Attestations, a)
	case 0xf0:
		r.node(slices.Concat(msg, r.varBytes()))
	case 0xf1:
		r.node(slices.Concat(r.varBytes(), msg))
	case 0x08:
		r.node(sha256Of(msg))
	case 0x02:
		s := sha1.Sum(msg)
		r.node(s[:])
	case 0x03:
		h := ripemd160.New()
		h.Write(msg)
		r.node(h.Sum(nil))
	default:
		r.t.Fatalf("unknown tag %#x in the .ots proof", tag)
	}
}

// ---------------------------------------------------------------------------
// Fake servers
// ---------------------------------------------------------------------------

type seenRequest struct {
	Method, Path string
	Header       http.Header
	Body         []byte
}

// fakeServer records every request it receives.
type fakeServer struct {
	t   *testing.T
	srv *httptest.Server

	mu   sync.Mutex
	mode string // "" works; see the servers for the other modes
	seen []seenRequest
}

func (s *fakeServer) start(t *testing.T, answer func(w http.ResponseWriter, r seenRequest)) {
	s.t = t
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		req := seenRequest{Method: r.Method, Path: r.URL.RequestURI(), Header: r.Header.Clone(), Body: body}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.seen = append(s.seen, req)
		answer(w, req)
	}))
	t.Cleanup(s.srv.Close)
}

// set changes the mode.
func (s *fakeServer) set(mode string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mode = mode
}

// requests returns what was received with this method; "" means everything.
func (s *fakeServer) requests(method string) []seenRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []seenRequest
	for _, r := range s.seen {
		if method == "" || r.Method == method {
			out = append(out, r)
		}
	}
	return out
}

// fakeCalendar is an OpenTimestamps calendar. Modes: "offline" answers 503.
type fakeCalendar struct {
	fakeServer
	// submit and upgrade replace the normal answers when set.
	submit  func(digest []byte) []byte
	upgrade func(commitment []byte) []byte

	pending [][]byte          // commitments waiting for a block, oldest first
	proofs  map[string][]byte // by hexadecimal commitment
}

func newFakeCalendar(t *testing.T) *fakeCalendar {
	c := &fakeCalendar{proofs: map[string][]byte{}}
	c.start(t, func(w http.ResponseWriter, r seenRequest) {
		commitment, isUpgrade := strings.CutPrefix(r.Path, "/timestamp/")
		switch {
		case c.mode == "offline":
			http.Error(w, "offline", http.StatusServiceUnavailable)
		case r.Method == http.MethodPost && r.Path == "/digest":
			if c.submit != nil {
				w.Write(c.submit(r.Body))
				return
			}
			w.Write(c.accept(r.Body))
		case r.Method == http.MethodGet && isUpgrade:
			raw, err := hex.DecodeString(commitment)
			proof := c.proofs[commitment]
			if err == nil && c.upgrade != nil {
				proof = c.upgrade(raw)
			}
			if proof == nil {
				http.NotFound(w, nil)
				return
			}
			w.Write(proof)
		default:
			http.NotFound(w, nil)
		}
	})
	return c
}

// accept takes a digest and answers as public calendars do: a nonce, a hash,
// then a time and a keyed value around it.
func (c *fakeCalendar) accept(digest []byte) []byte {
	nonce, when, mac := randBytes(c.t, 16), randBytes(c.t, 4), randBytes(c.t, 8)
	commitment := slices.Concat(when, sha256Of(slices.Concat(digest, nonce)), mac)
	c.pending = append(c.pending, commitment)
	return slices.Concat(otsAppend(nonce), []byte{0x08}, otsPrepend(when), otsAppend(mac), otsPendingAt(c.srv.URL))
}

// mine confirms every waiting commitment, oldest first, in one block each
// from height on, and gives the blocks to the explorers.
func (c *fakeCalendar) mine(height int64, at time.Time, explorers ...*fakeExplorer) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.pending) == 0 {
		c.t.Fatal("nothing to mine")
	}
	for _, m := range c.pending {
		left, right := randBytes(c.t, 32), randBytes(c.t, 32)
		root := doubleSHA256(slices.Concat(left, m, right))
		c.proofs[hex.EncodeToString(m)] = slices.Concat(otsPrepend(left), otsAppend(right), []byte{0x08, 0x08}, otsBlock(height))
		header := blockHeader(c.t, root, at)
		for _, e := range explorers {
			e.add(height, header)
		}
		height++
	}
	c.pending = nil
}

// blockHeader builds the 80 bytes of a Bitcoin block header.
func blockHeader(t *testing.T, root []byte, at time.Time) []byte {
	h := slices.Concat([]byte{0, 0, 0, 0x20}, randBytes(t, 32), root)
	h = binary.LittleEndian.AppendUint32(h, uint32(at.Unix()))
	return append(h, randBytes(t, 8)...)
}

// blockHash is the hash of a header as explorers write it: byte-reversed.
func blockHash(header []byte) string {
	h := doubleSHA256(header)
	slices.Reverse(h)
	return hex.EncodeToString(h)
}

// fakeExplorer serves block headers under /api. Modes: "offline" answers 503;
// "liar" gives a header that does not match the hash.
type fakeExplorer struct {
	fakeServer
	hashes  map[string]string // by height
	headers map[string][]byte // by hash
}

func newFakeExplorer(t *testing.T) *fakeExplorer {
	e := &fakeExplorer{hashes: map[string]string{}, headers: map[string][]byte{}}
	e.start(t, func(w http.ResponseWriter, r seenRequest) {
		height, isHeight := strings.CutPrefix(r.Path, "/api/block-height/")
		block, isBlock := strings.CutPrefix(r.Path, "/api/block/")
		hash, isHeader := strings.CutSuffix(block, "/header")
		switch {
		case e.mode == "offline":
			http.Error(w, "offline", http.StatusServiceUnavailable)
		case isHeight && e.hashes[height] != "":
			io.WriteString(w, e.hashes[height])
		case isBlock && isHeader && e.headers[hash] != nil:
			h := e.headers[hash]
			if e.mode == "liar" {
				h = slices.Clone(h)
				h[79] ^= 1
			}
			io.WriteString(w, hex.EncodeToString(h))
		default:
			http.NotFound(w, nil)
		}
	})
	return e
}

func (e *fakeExplorer) url() string { return e.srv.URL + "/api" }

func (e *fakeExplorer) add(height int64, header []byte) {
	e.mu.Lock()
	defer e.mu.Unlock()
	hash := blockHash(header)
	e.hashes[itoa(height)], e.headers[hash] = hash, header
}

// ---------------------------------------------------------------------------
// Anchors
// ---------------------------------------------------------------------------

type anchoringState struct {
	Available   bool       `json:"available"`
	Enabled     bool       `json:"enabled"`
	Queued      int        `json:"queued"`
	Submitted   int        `json:"submitted"`
	Confirmed   int        `json:"confirmed"`
	LastErrorAt *time.Time `json:"last_error_at"`
}

type anchorItem struct {
	ID          string     `json:"id"`
	Day         string     `json:"day"`
	Seq         int64      `json:"seq"`
	Hash        string     `json:"hash"`
	Status      string     `json:"status"`
	SubmittedAt *time.Time `json:"submitted_at"`
	BlockHeight *int64     `json:"block_height"`
}

// page is a paged list.
type page[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total"`
}

func getPage[T any](c *Client, path string) page[T] {
	c.t.Helper()
	r := c.Get(path)
	wantStatus(c.t, r, http.StatusOK)
	var out page[T]
	r.JSON(c.t, &out)
	if out.Items == nil {
		c.t.Fatalf("%s: items is not an array: %s", path, r.Body)
	}
	return out
}

func decodeAnchoring(t *testing.T, r *Response) anchoringState {
	t.Helper()
	wantStatus(t, r, http.StatusOK)
	var out anchoringState
	r.JSON(t, &out)
	return out
}

func (c *Client) anchoring() anchoringState {
	c.t.Helper()
	return decodeAnchoring(c.t, c.Get(anchoringPath))
}

func (c *Client) setAnchoring(on bool) anchoringState {
	c.t.Helper()
	return decodeAnchoring(c.t, c.Put(anchoringPath, map[string]any{"enabled": on}))
}

func (c *Client) anchors() []anchorItem {
	c.t.Helper()
	return getPage[anchorItem](c, anchorsPath).Items
}

// anchorFixture is a school whose app talks to fake servers from its next
// start: until then no job can run, so tests choose when the first one does.
type anchorFixture struct {
	*KeyFixture
	Cal *fakeCalendar
	Exp *fakeExplorer
}

func newAnchorFixture(t *testing.T) *anchorFixture {
	t.Helper()
	f := &anchorFixture{KeyFixture: newKeyFixture(t), Cal: newFakeCalendar(t), Exp: newFakeExplorer(t)}
	f.E.Cfg.BackupDir = "" // no automatic backup, which would write audit rows
	f.E.Cfg.OTSCalendars = []string{f.Cal.srv.URL}
	f.E.Cfg.BitcoinExplorers = []string{f.Exp.url()}
	return f
}

// nextDay moves the clock by a day, with a new audit row (the login).
func (f *anchorFixture) nextDay() {
	f.t.Helper()
	f.relogin(f.E.Now().Add(24 * time.Hour))
}

// statuses returns the state of the anchors, oldest first.
func (e *Env) statuses() []string {
	e.t.Helper()
	out := []string{}
	for _, r := range e.query("SELECT status FROM audit_anchor ORDER BY seq") {
		out = append(out, asText(r[0]))
	}
	return out
}

func (e *Env) waitStatuses(want ...string) {
	e.t.Helper()
	waitFor(e.t, fmt.Sprintf("anchors %v", want), func() bool { return slices.Equal(e.statuses(), want) })
}

// confirmed runs the job twice, with a block in between.
func (f *anchorFixture) confirmed(height int64, at time.Time) {
	f.t.Helper()
	f.E.Restart()
	f.E.waitStatuses("submitted")
	f.Cal.mine(height, at, f.Exp)
	f.E.Restart()
	f.E.waitStatuses("confirmed")
}

// queueAnchors inserts n queued anchors for the audit rows 1…n, one per day
// from 1 October 2026.
func (f *KeyFixture) queueAnchors(n int) {
	f.t.Helper()
	school, rows := f.C.session().School.ID, f.E.auditRows()
	f.E.exec(func(db *sql.Tx) error {
		for i := range n {
			day := time.Date(2026, 10, 1+i, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
			if _, err := db.Exec(`INSERT INTO audit_anchor (id, school_id, day, seq, row_hash, status, created_at)
				VALUES (?, ?, ?, ?, ?, 'queued', 0)`, newUUID(f.t), school, day, rows[i].Seq, rows[i].Hash); err != nil {
				return err
			}
		}
		return nil
	})
}

// anchorStatement is the text whose SHA-256 is sent (spec §4.1).
func anchorStatement(seq int64, hash string) string {
	return fmt.Sprintf("Scrinium audit log anchor v1\nseq: %d\nsha256: %s\n", seq, hash)
}

// downloadProof checks the archive of an anchor and returns the proof, which
// must start from the digest of the statement.
func (c *Client) downloadProof(a anchorItem) otsProof {
	c.t.Helper()
	r := c.Get(anchorProofPath(a.ID))
	wantStatus(c.t, r, http.StatusOK)
	if ct := r.Header.Get("Content-Type"); ct != "application/zip" {
		c.t.Errorf("Content-Type = %q, want application/zip", ct)
	}
	base := "registro-" + itoa(a.Seq) + ".txt"
	wantAttachment(c.t, r, "ancora-registro-"+itoa(a.Seq)+".zip")
	z, err := zip.NewReader(bytes.NewReader(r.Body), int64(len(r.Body)))
	if err != nil {
		c.t.Fatalf("not a zip: %v", err)
	}
	files := map[string][]byte{}
	for _, f := range z.File {
		rc, err := f.Open()
		if err != nil {
			c.t.Fatal(err)
		}
		files[f.Name], err = io.ReadAll(rc)
		rc.Close()
		if err != nil {
			c.t.Fatal(err)
		}
	}
	if len(files) != 2 || files[base] == nil || files[base+".ots"] == nil {
		c.t.Fatalf("archive with %d files, want %s and its .ots", len(files), base)
	}
	if want := anchorStatement(a.Seq, a.Hash); string(files[base]) != want {
		c.t.Errorf("%s = %q, want %q", base, files[base], want)
	}
	p := readOTS(c.t, files[base+".ots"])
	if !bytes.Equal(p.Digest, sha256Of(files[base])) {
		c.t.Error("the proof does not start from the SHA-256 of the statement")
	}
	return p
}

func wantAttachment(t *testing.T, r *Response, name string) {
	t.Helper()
	disp, params, err := mime.ParseMediaType(r.Header.Get("Content-Disposition"))
	if err != nil || disp != "attachment" || params["filename"] != name {
		t.Errorf("Content-Disposition = %q, want an attachment named %s", r.Header.Get("Content-Disposition"), name)
	}
}

// ---------------------------------------------------------------------------
// Verification
// ---------------------------------------------------------------------------

type fullVerification struct {
	verifyResult
	Consultations struct {
		RowsChecked int `json:"rows_checked"`
		Mismatches  int `json:"mismatches"`
	} `json:"consultations"`
	Anchors struct {
		Checked        int    `json:"checked"`
		FirstBrokenSeq *int64 `json:"first_broken_seq"`
		Confirmed      int    `json:"confirmed"`
		Verified       int    `json:"verified"`
		Latest         *struct {
			Seq         int64      `json:"seq"`
			BlockHeight int64      `json:"block_height"`
			BlockTime   *time.Time `json:"block_time"`
		} `json:"latest"`
	} `json:"anchors"`
}

func (v fullVerification) String() string {
	return fmt.Sprintf("%+v (chain %+v)", v.Anchors, v.verifyResult)
}

func (c *Client) verifyAll() fullVerification {
	c.t.Helper()
	r := c.Post(verifyPath, nil)
	wantStatus(c.t, r, http.StatusOK)
	var v fullVerification
	r.JSON(c.t, &v)
	return v
}

// ---------------------------------------------------------------------------
// Changes to the SQLite file
// ---------------------------------------------------------------------------

// exec runs fn in a transaction on the SQLite file.
func (e *Env) exec(fn func(db *sql.Tx) error) {
	e.t.Helper()
	db := e.openDB()
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		e.t.Fatal(err)
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		e.t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		e.t.Fatal(err)
	}
}

// dropTriggers removes the append-only triggers of a table, as whoever has
// full access to the file can.
func (e *Env) dropTriggers(table string) {
	e.t.Helper()
	names := e.query("SELECT name FROM sqlite_master WHERE type = 'trigger' AND tbl_name = ?", table)
	e.exec(func(db *sql.Tx) error {
		for _, n := range names {
			if _, err := db.Exec(`DROP TRIGGER "` + asText(n[0]) + `"`); err != nil {
				return err
			}
		}
		return nil
	})
}

// tampered runs statements on the closed database, calls check on the
// restarted app and then puts the original file back. Sessions survive.
func (e *Env) tampered(tables []string, change func(db *sql.Tx) error, check func()) {
	e.t.Helper()
	e.Stop()
	original, err := os.ReadFile(e.DSN)
	if err != nil {
		e.t.Fatal(err)
	}
	if info, err := os.Stat(e.DSN + "-wal"); err == nil && info.Size() > 0 {
		e.t.Fatal("the closed app left a write-ahead log")
	}
	for _, table := range tables {
		e.dropTriggers(table)
	}
	e.exec(change)
	e.Start()
	check()
	e.Stop()
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.Remove(e.DSN + suffix); err != nil && !os.IsNotExist(err) {
			e.t.Fatal(err)
		}
	}
	if err := os.WriteFile(e.DSN, original, 0o600); err != nil {
		e.t.Fatal(err)
	}
	e.Start()
}

// sqlChange makes a change of tampered out of one statement, which must
// touch exactly one row.
func sqlChange(q string, args ...any) func(db *sql.Tx) error {
	return func(db *sql.Tx) error {
		res, err := db.Exec(q, args...)
		if err != nil {
			return fmt.Errorf("%s: %w", q, err)
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return fmt.Errorf("%s: %d rows, want 1", q, n)
		}
		return nil
	}
}

// ---------------------------------------------------------------------------
// Register of the consultations
// ---------------------------------------------------------------------------

type consultationItem struct {
	ID         string    `json:"id"`
	OccurredAt time.Time `json:"occurred_at"`
	User       struct {
		ID        string `json:"id"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
		Role      string `json:"role"`
	} `json:"user"`
	Initiative *struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"initiative"`
	Operation       string  `json:"operation"`
	Reason          *string `json:"reason"`
	Outcome         string  `json:"outcome"`
	DenialCause     *string `json:"denial_cause"`
	CredentialCount int     `json:"credential_count"`
	Device          *string `json:"device"`
	HasNote         bool    `json:"has_note"`
	NoteEnc         *string `json:"note_enc"`
}

const (
	noteExport = "Prova sintetica del caricamento"
	noteLookup = "Richiesta di prova del consiglio"
)

// expectedRow is a consultation made by registerScene; "" means null.
type expectedRow struct {
	At                                             time.Time
	UserID, InitiativeID, Operation, Reason, Cause string
	Outcome, Note                                  string
	Count                                          int
}

// registerScene has one consultation of every kind, a minute apart.
type registerScene struct {
	*KeyFixture
	Students    []*RealStudent
	Math, Langs *IniData
	Teacher     *Teacher
	Rows        []expectedRow // oldest first
}

func newRegisterScene(t *testing.T) *registerScene {
	t.Helper()
	s := &registerScene{KeyFixture: newKeyFixture(t, noBackupDir)}
	s.Students = s.addStudents("Rossini", "Verdini")
	s.Math = s.inYear(s.First, "Tutor di matematica", "2027-06-30", s.Students)
	s.Langs = s.inYear(s.First, "Laboratorio di lingue", "2027-06-30", s.Students[:1])
	s.Teacher = s.holder("Adalgisa", "Bianchini", "teacher")
	s.grantAll(s.Math.Initiative, s.Math.K, s.Teacher)
	s.C.login(s.P, "/")

	math, langs, tc := s.Math, s.Langs, s.Teacher
	add := func(status int, r *Response, row expectedRow) {
		t.Helper()
		wantStatus(t, r, status)
		row.At = s.E.Now()
		s.Rows = append(s.Rows, row)
		s.E.Advance(time.Minute)
	}
	s.E.Advance(time.Minute)
	add(200, s.C.Post(exportPath(math.ID), map[string]any{"reason": "platform_provisioning", "note": noteExport}),
		expectedRow{UserID: s.UserID, InitiativeID: math.ID, Operation: "export", Reason: "platform_provisioning", Outcome: "allowed", Count: 2, Note: noteExport})
	add(200, s.C.Post(printPath(math.ID), map[string]any{"credential_ids": []string{math.Secrets[0].ID}}),
		expectedRow{UserID: s.UserID, InitiativeID: math.ID, Operation: "print", Reason: "credential_delivery", Outcome: "allowed", Count: 1})
	add(200, tc.C.lookup(withNote(pseudonymBody("teaching_support", lookupEntry(math.ID, math.Secrets[0].Index)), noteLookup)),
		expectedRow{UserID: tc.ID, InitiativeID: math.ID, Operation: "reidentify", Reason: "teaching_support", Outcome: "allowed", Count: 1, Note: noteLookup})
	add(404, tc.C.lookup(pseudonymBody("security", lookupEntry(math.ID, randBytes(t, 32)))),
		expectedRow{UserID: tc.ID, InitiativeID: math.ID, Operation: "reidentify", Reason: "security", Outcome: "not_found"})
	add(400, tc.C.deniedLookup(),
		expectedRow{UserID: tc.ID, Operation: "read", Cause: "missing_reason", Outcome: "denied"})
	add(404, tc.C.lookup(studentLookupBody("audit", langs.ID, s.Students[0].ID)),
		expectedRow{UserID: tc.ID, InitiativeID: langs.ID, Operation: "read", Reason: "audit", Cause: "not_authorized", Outcome: "denied"})
	add(200, s.C.Post(exportPath(langs.ID), map[string]any{"reason": "audit"}),
		expectedRow{UserID: s.UserID, InitiativeID: langs.ID, Operation: "export", Reason: "audit", Outcome: "allowed", Count: 1})
	return s
}

// copyConsultation inserts n copies of the newest consultation, one unit of
// time apart. They have no audit rows.
func (e *Env) copyConsultation(n int) {
	e.t.Helper()
	const columns = `school_id, school_year_id, initiative_id, user_id, operation, reason, note_enc, outcome,
		credential_count, denial_cause, device`
	id := asText(e.query("SELECT id FROM consultation ORDER BY occurred_at DESC, rowid DESC LIMIT 1")[0][0])
	e.exec(func(db *sql.Tx) error {
		st, err := db.Prepare(`INSERT INTO consultation (id, occurred_at, ` + columns + `)
			SELECT ?, occurred_at + ?, ` + columns + ` FROM consultation WHERE id = ?`)
		if err != nil {
			return err
		}
		defer st.Close()
		for i := range n {
			if _, err := st.Exec(newUUID(e.t), i+1, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// ---------------------------------------------------------------------------
// Access
// ---------------------------------------------------------------------------

type apiCall struct {
	method, path string
	body         any
}

// wantPrincipalOnly checks that a teacher and a client without a session are
// refused.
func (f *Fixture) wantPrincipalOnly(teacher *Teacher, calls ...apiCall) {
	f.t.Helper()
	for _, c := range calls {
		f.t.Run(c.method+" "+c.path, func(t *testing.T) {
			wantError(t, teacher.C.Do(c.method, c.path, c.body), http.StatusForbidden, "forbidden")
			wantError(t, f.E.newClient().Do(c.method, c.path, c.body), http.StatusUnauthorized, "unauthenticated")
		})
	}
}

// wantAfterFields checks some fields of after_data.
func (f *Fixture) wantAfterFields(row *AuditRow, want map[string]any) {
	f.t.Helper()
	var got map[string]any
	if err := json.Unmarshal([]byte(f.afterData(row)), &got); err != nil {
		f.t.Fatal(err)
	}
	for k, v := range want {
		if g, ok := got[k]; !ok || fmt.Sprint(g) != fmt.Sprint(v) {
			f.t.Errorf("seq %d %s/%s: after_data = %v, want %s = %v", row.Seq, row.Entity, row.Action, got, k, v)
		}
	}
}

// wantStepUp checks that call needs a recent authentication.
func (f *Fixture) wantStepUp(call func() *Response) {
	f.t.Helper()
	f.E.SetTime(f.C.session().AuthTime.Add(16 * time.Minute))
	wantError(f.t, call(), http.StatusUnauthorized, "step_up_required")
	f.C.stepUpLogin(f.P)
	wantStatus(f.t, call(), http.StatusOK)
}
