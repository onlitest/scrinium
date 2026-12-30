// Spec: docs/specs/fetta-7.md §4.1 (statement), §4.2 (limits of the requests), §4.3 (format
// of the proof) and §5 (block headers). The tests build and read the proofs with their own
// encoder and decoder, and talk only to servers on 127.0.0.1 or to a fake transport.
package ots_test

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ripemd160"

	"github.com/onlitest/scrinium/internal/ots"
)

// ---------- independent encoder ----------

var (
	magic      = mustHex("004f70656e54696d657374616d7073000050726f6f6600bf89e2e884e89294")
	bitcoinTag = mustHex("0588960d73d71901")
	pendingTag = mustHex("83dfe30d2ef90c8e")
	// Not a tag of the spec: another chain, or a future one.
	unknownTag = mustHex("0102030405060708")
)

const (
	opAppend    = 0xf0
	opPrepend   = 0xf1
	opSHA1      = 0x02
	opRIPEMD160 = 0x03
	opSHA256    = 0x08
	forkMark    = 0xff
)

func mustHex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

func cat(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

func op(b byte) []byte { return []byte{b} }

func varuint(n uint64) []byte { return binary.AppendUvarint(nil, n) }

func varbytes(b []byte) []byte { return cat(varuint(uint64(len(b))), b) }

func appendOp(b []byte) []byte { return cat(op(opAppend), varbytes(b)) }

func prependOp(b []byte) []byte { return cat(op(opPrepend), varbytes(b)) }

func attestation(tag, payload []byte) []byte { return cat([]byte{0}, tag, varbytes(payload)) }

func pending(uri string) []byte { return attestation(pendingTag, varbytes([]byte(uri))) }

func bitcoin(height uint64) []byte { return attestation(bitcoinTag, varuint(height)) }

// fork joins the branches of one message: 0xff precedes every branch except the last.
func fork(branches ...[]byte) []byte {
	var out []byte
	for i, b := range branches {
		if i < len(branches)-1 {
			out = append(out, forkMark)
		}
		out = append(out, b...)
	}
	return out
}

// file is a detached .ots file.
func file(digest [32]byte, tree []byte) []byte {
	return cat(magic, []byte{0x01, opSHA256}, digest[:], tree)
}

func sum(b ...[]byte) []byte {
	h := sha256.Sum256(cat(b...))
	return h[:]
}

func to32(t *testing.T, b []byte) (out [32]byte) {
	t.Helper()
	if len(b) != 32 {
		t.Fatalf("%d bytes, want 32", len(b))
	}
	copy(out[:], b)
	return out
}

// ---------- independent decoder ----------

type leaf struct{ message, tag, payload string }

type reader struct {
	t *testing.T
	b []byte
}

func (r *reader) take(n int) []byte {
	r.t.Helper()
	if n < 0 || n > len(r.b) {
		r.t.Fatalf("proof ends too early: %d bytes wanted, %d left", n, len(r.b))
	}
	out := r.b[:n]
	r.b = r.b[n:]
	return out
}

func (r *reader) varuint() int {
	r.t.Helper()
	n, size := binary.Uvarint(r.b)
	if size <= 0 || n > math.MaxInt32 {
		r.t.Fatal("bad varuint in the proof")
	}
	r.b = r.b[size:]
	return int(n)
}

func (r *reader) tree(message []byte) []leaf {
	r.t.Helper()
	var out []leaf
	for {
		tag := r.take(1)[0]
		last := tag != forkMark
		if !last {
			tag = r.take(1)[0]
		}
		out = append(out, r.branch(tag, message)...)
		if last {
			return out
		}
	}
}

func (r *reader) branch(tag byte, message []byte) []leaf {
	r.t.Helper()
	switch tag {
	case 0x00:
		name := r.take(8)
		payload := r.take(r.varuint())
		return []leaf{{hex.EncodeToString(message), hex.EncodeToString(name), hex.EncodeToString(payload)}}
	case opAppend:
		return r.tree(cat(message, r.take(r.varuint())))
	case opPrepend:
		return r.tree(cat(r.take(r.varuint()), message))
	case opSHA256:
		return r.tree(sum(message))
	case opSHA1:
		h := sha1.Sum(message)
		return r.tree(h[:])
	case opRIPEMD160:
		h := ripemd160.New()
		h.Write(message)
		return r.tree(h.Sum(nil))
	default:
		r.t.Fatalf("operation %#x in the proof", tag)
		return nil
	}
}

// leaves reads a .ots file: its digest and its attestations, each with the message it is about.
func leaves(t *testing.T, b []byte) ([32]byte, []leaf) {
	t.Helper()
	r := &reader{t: t, b: b}
	if !bytes.Equal(r.take(len(magic)), magic) {
		t.Fatal("wrong magic")
	}
	if v := r.take(2); v[0] != 0x01 || v[1] != opSHA256 {
		t.Fatalf("version and operation = %x, want 0108", v)
	}
	digest := to32(t, r.take(32))
	out := r.tree(digest[:])
	if len(r.b) != 0 {
		t.Fatalf("%d bytes after the proof", len(r.b))
	}
	slices.SortFunc(out, func(a, b leaf) int {
		return strings.Compare(a.message+a.tag+a.payload, b.message+b.tag+b.payload)
	})
	return digest, out
}

func leafOf(message, tag, payload []byte) leaf {
	return leaf{hex.EncodeToString(message), hex.EncodeToString(tag), hex.EncodeToString(payload)}
}

func hasLeaf(all []leaf, want leaf) bool { return slices.Contains(all, want) }

func parse(t *testing.T, b []byte) *ots.Proof {
	t.Helper()
	p, err := ots.Parse(b)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if p == nil {
		t.Fatal("Parse gave no proof and no error")
	}
	return p
}

var digest = sha256.Sum256([]byte("Scrinium synthetic digest"))

// ---------- statement ----------

func TestStatement(t *testing.T) {
	hash := make([]byte, 32)
	for i := range hash {
		hash[i] = byte(0xe0 + i)
	}
	want := "Scrinium audit log anchor v1\n" +
		"seq: 1234567\n" +
		"sha256: e0e1e2e3e4e5e6e7e8e9eaebecedeeeff0f1f2f3f4f5f6f7f8f9fafbfcfdfeff\n"
	if got := string(ots.Statement(1234567, hash)); got != want {
		t.Errorf("Statement:\n%q\nwant\n%q", got, want)
	}
	if got := string(ots.Statement(1, make([]byte, 32))); got !=
		"Scrinium audit log anchor v1\nseq: 1\nsha256: "+strings.Repeat("0", 64)+"\n" {
		t.Errorf("Statement of row 1: %q", got)
	}
}

// ---------- format of the proof ----------

func TestParsePending(t *testing.T) {
	nonce := []byte("0123456789abcdef")
	in := file(digest, cat(appendOp(nonce), op(opSHA256), pending("https://calendar.example.org")))
	p := parse(t, in)
	if p.Digest != digest {
		t.Errorf("Digest = %x, want %x", p.Digest, digest)
	}
	if got := p.Bitcoin(); len(got) != 0 {
		t.Errorf("Bitcoin() = %v, want none", got)
	}
	// One branch only: there is a single way to write it.
	if got := p.Marshal(); !bytes.Equal(got, in) {
		t.Errorf("Marshal:\n%x\nwant\n%x", got, in)
	}
}

func TestParseOperations(t *testing.T) {
	h1 := sha1.Sum(cat([]byte("before"), digest[:], []byte("after")))
	r := ripemd160.New()
	r.Write(h1[:])
	root := sum(sum(r.Sum(nil)))

	in := file(digest, cat(
		appendOp([]byte("after")), prependOp([]byte("before")),
		op(opSHA1), op(opRIPEMD160), op(opSHA256), op(opSHA256),
		bitcoin(840_000),
	))
	p := parse(t, in)
	want := []ots.BitcoinAttestation{{Height: 840_000, MerkleRoot: to32(t, root)}}
	if got := p.Bitcoin(); !slices.Equal(got, want) {
		t.Errorf("Bitcoin() = %+v, want %+v", got, want)
	}
	if got := p.Marshal(); !bytes.Equal(got, in) {
		t.Errorf("Marshal:\n%x\nwant\n%x", got, in)
	}
}

func TestParseForks(t *testing.T) {
	// Forks at the digest and further down; one attestation of an unknown kind.
	inner := fork(pending("https://a.example.org"), cat(op(opSHA256), bitcoin(900)))
	in := file(digest, fork(
		cat(appendOp([]byte{1}), op(opSHA256), inner),
		cat(prependOp([]byte{2}), op(opSHA256), bitcoin(300)),
		cat(appendOp([]byte{3}), op(opSHA256), attestation(unknownTag, []byte("kept as it is"))),
	))
	p := parse(t, in)
	want := []ots.BitcoinAttestation{
		{Height: 300, MerkleRoot: to32(t, sum([]byte{2}, digest[:]))},
		{Height: 900, MerkleRoot: to32(t, sum(sum(digest[:], []byte{1})))},
	}
	if got := p.Bitcoin(); !slices.Equal(got, want) {
		t.Errorf("Bitcoin() = %+v, want the lowest height first: %+v", got, want)
	}

	out := p.Marshal()
	gotDigest, got := leaves(t, out)
	_, all := leaves(t, in)
	if gotDigest != digest || !slices.Equal(got, all) {
		t.Errorf("round trip changed the proof:\n%+v\nwant\n%+v", got, all)
	}
	if !hasLeaf(got, leafOf(sum(digest[:], []byte{3}), unknownTag, []byte("kept as it is"))) {
		t.Error("the unknown attestation was not preserved")
	}
	if again := parse(t, out).Marshal(); !bytes.Equal(again, out) {
		t.Error("Marshal is not stable")
	}
}

func TestParseHeights(t *testing.T) {
	for _, height := range []uint64{0, 127, 128, 16_384, math.MaxUint32 + 1} {
		p := parse(t, file(digest, bitcoin(height)))
		want := []ots.BitcoinAttestation{{Height: height, MerkleRoot: digest}}
		if got := p.Bitcoin(); !slices.Equal(got, want) {
			t.Errorf("height %d: Bitcoin() = %+v", height, got)
		}
	}
}

func TestParseRealisticDepth(t *testing.T) {
	// Aggregation, calendar and block trees add up to several dozen operations.
	var tree, message = []byte{}, digest[:]
	for i := range 40 {
		tree = append(tree, cat(appendOp([]byte{byte(i)}), op(opSHA256))...)
		message = sum(message, []byte{byte(i)})
	}
	got := parse(t, file(digest, append(tree, bitcoin(5)...))).Bitcoin()
	if len(got) != 1 || !bytes.Equal(got[0].MerkleRoot[:], message) {
		t.Errorf("Bitcoin() = %+v, want root %x", got, message)
	}
}

func TestParseMalformed(t *testing.T) {
	good := cat(appendOp([]byte("nonce")), op(opSHA256), pending("https://calendar.example.org"))
	replace := func(at int, b byte) []byte {
		f := file(digest, good)
		f[at] = b
		return f
	}
	overflow := bytes.Repeat([]byte{0xff}, 11)
	cases := map[string][]byte{
		"empty":                       {},
		"wrong magic":                 replace(1, 'X'),
		"wrong end of the magic":      replace(len(magic)-1, 0),
		"version 2":                   replace(len(magic), 2),
		"digest that is not SHA-256":  replace(len(magic)+1, opSHA1),
		"trailing byte":               file(digest, cat(good, []byte{0})),
		"trailing second proof":       file(digest, cat(good, good)),
		"unknown operation":           file(digest, cat(op(0x77), pending("https://a.example.org"))),
		"two fork marks":              file(digest, cat([]byte{forkMark, forkMark}, good, good, good)),
		"fork without a last branch":  file(digest, cat([]byte{forkMark}, good)),
		"operation without a result":  file(digest, op(opSHA256)),
		"huge append":                 file(digest, cat(op(opAppend), varuint(1<<40), []byte("x"))),
		"huge prepend":                file(digest, cat(op(opPrepend), varuint(math.MaxUint64), []byte("x"))),
		"huge attestation":            file(digest, cat([]byte{0}, unknownTag, varuint(1<<62), []byte("x"))),
		"attestation of 2^63 bytes":   file(digest, cat([]byte{0}, unknownTag, varuint(1<<63), []byte("x"))),
		"length that overflows":       file(digest, cat(op(opAppend), overflow, []byte("x"))),
		"attestation length overflow": file(digest, cat([]byte{0}, unknownTag, overflow, []byte("x"))),
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			if p, err := ots.Parse(in); err == nil {
				t.Errorf("Parse accepted it: %+v", p)
			}
		})
	}
}

func TestParseTruncated(t *testing.T) {
	in := file(digest, fork(
		cat(appendOp([]byte("nonce")), op(opSHA256), pending("https://calendar.example.org")),
		cat(prependOp([]byte("x")), op(opSHA1), op(opSHA256), bitcoin(840_000)),
	))
	parse(t, in)
	for n := range in {
		if _, err := ots.Parse(in[:n]); err == nil {
			t.Errorf("the first %d bytes of %d were accepted", n, len(in))
		}
	}
}

func TestParseVeryDeep(t *testing.T) {
	const depth = 200_000
	chains := map[string][]byte{
		"hashes":  bytes.Repeat(op(opSHA256), depth),
		"appends": bytes.Repeat(appendOp([]byte{1}), depth),
		"forks":   bytes.Repeat(cat([]byte{forkMark}, bitcoin(1), op(opSHA256)), depth),
	}
	for name, chain := range chains {
		t.Run(name, func(t *testing.T) {
			done := make(chan error, 1)
			go func() {
				_, err := ots.Parse(file(digest, cat(chain, bitcoin(1))))
				done <- err
			}()
			select {
			case err := <-done:
				if err == nil {
					t.Errorf("a proof with %d levels was accepted", depth)
				}
			case <-time.After(20 * time.Second):
				t.Fatal("Parse is still working after 20 seconds")
			}
		})
	}
}

// A wrong payload may be refused or kept, but never becomes a Bitcoin attestation.
func TestParseBadBitcoinAttestations(t *testing.T) {
	cases := map[string][]byte{
		"no height":            attestation(bitcoinTag, nil),
		"unfinished height":    attestation(bitcoinTag, []byte{0x80}),
		"height that overflow": attestation(bitcoinTag, bytes.Repeat([]byte{0xff}, 11)),
		"message of 20 bytes":  cat(op(opSHA1), bitcoin(7)),
		"message of 33 bytes":  cat(appendOp([]byte{1}), bitcoin(7)),
	}
	for name, tree := range cases {
		t.Run(name, func(t *testing.T) {
			p, err := ots.Parse(file(digest, tree))
			if err != nil {
				return
			}
			if got := p.Bitcoin(); len(got) != 0 {
				t.Errorf("Bitcoin() = %+v, want none", got)
			}
		})
	}
}

// ---------- fake servers ----------

// recorder is a server on 127.0.0.1 that remembers the requests it gets.
type recorder struct {
	*httptest.Server
	mu   sync.Mutex
	hits []string
}

func serve(t *testing.T, handler http.HandlerFunc) *recorder {
	t.Helper()
	r := &recorder{}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		r.hits = append(r.hits, req.Method+" "+req.URL.Path)
		r.mu.Unlock()
		handler(w, req)
	}))
	t.Cleanup(r.Close)
	return r
}

func (r *recorder) requests() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.hits)
}

func answer(status int, body []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}
}

// calendar answers to POST /digest with a pending attestation after `nonce`, and to
// GET /timestamp/<commitment> with 404, or with `upgrade` once it is set.
type calendar struct {
	*recorder
	nonce   []byte
	mu      sync.Mutex
	upgrade []byte
}

func newCalendar(t *testing.T, nonce string) *calendar {
	t.Helper()
	c := &calendar{nonce: []byte(nonce)}
	c.recorder = serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/digest" {
			_, _ = w.Write(cat(appendOp(c.nonce), op(opSHA256), pending(c.URL)))
			return
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.upgrade == nil || r.Method != http.MethodGet ||
			r.URL.Path != "/timestamp/"+hex.EncodeToString(c.commitment()) {
			http.Error(w, "Pending confirmation in Bitcoin blockchain", http.StatusNotFound)
			return
		}
		_, _ = w.Write(c.upgrade)
	})
	return c
}

func (c *calendar) commitment() []byte { return sum(digest[:], c.nonce) }

func (c *calendar) leaf() leaf {
	return leafOf(c.commitment(), pendingTag, varbytes([]byte(c.URL)))
}

// confirm makes the calendar give a Bitcoin attestation; returns what it proves.
func (c *calendar) confirm(t *testing.T, height uint64) ots.BitcoinAttestation {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	side := []byte("the other half of the tree")
	c.upgrade = cat(prependOp(side), op(opSHA256), op(opSHA256), bitcoin(height))
	return ots.BitcoinAttestation{Height: height, MerkleRoot: to32(t, sum(sum(side, c.commitment())))}
}

func (c *calendar) proof(t *testing.T) *ots.Proof {
	t.Helper()
	return parse(t, file(digest, cat(appendOp(c.nonce), op(opSHA256), pending(c.URL))))
}

func client(calendars, explorers []string) *ots.Client {
	return ots.NewClient(calendars, explorers, &http.Client{Timeout: 10 * time.Second})
}

// transport answers without any connection and remembers the addresses.
type transport struct {
	mu     sync.Mutex
	urls   []string
	answer func(*http.Request) (int, []byte)
}

func (f *transport) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	f.urls = append(f.urls, r.URL.String())
	f.mu.Unlock()
	status, body := http.StatusNotFound, []byte("not found")
	if f.answer != nil {
		status, body = f.answer(r)
	}
	return &http.Response{
		StatusCode: status, Status: http.StatusText(status), Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: http.Header{}, ContentLength: int64(len(body)), Body: io.NopCloser(bytes.NewReader(body)), Request: r,
	}, nil
}

// ---------- Stamp ----------

func TestStampRequest(t *testing.T) {
	type request struct {
		method, path, accept string
		body                 []byte
	}
	got := make(chan request, 4)
	srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got <- request{r.Method, r.URL.Path, r.Header.Get("Accept"), body}
		_, _ = w.Write(pending("https://calendar.example.org"))
	})
	p, err := client([]string{srv.URL}, nil).Stamp(t.Context(), digest)
	if err != nil {
		t.Fatalf("Stamp: %v", err)
	}
	r := <-got
	if r.method != http.MethodPost || r.path != "/digest" || r.accept != "application/vnd.opentimestamps.v1" {
		t.Errorf("request = %s %s, Accept %q", r.method, r.path, r.accept)
	}
	if !bytes.Equal(r.body, digest[:]) {
		t.Errorf("body = %x, want only the 32 bytes of the digest", r.body)
	}
	if n := len(srv.requests()); n != 1 {
		t.Errorf("%d requests, want 1", n)
	}
	if p.Digest != digest {
		t.Errorf("Digest = %x", p.Digest)
	}
}

func TestStampMergesCalendars(t *testing.T) {
	a, b := newCalendar(t, "nonce of a"), newCalendar(t, "nonce of b")
	p, err := client([]string{a.URL, b.URL}, nil).Stamp(t.Context(), digest)
	if err != nil {
		t.Fatalf("Stamp: %v", err)
	}
	gotDigest, got := leaves(t, p.Marshal())
	if gotDigest != digest || len(got) != 2 || !hasLeaf(got, a.leaf()) || !hasLeaf(got, b.leaf()) {
		t.Errorf("proof = %+v, want one pending attestation per calendar", got)
	}
	if back := parse(t, p.Marshal()); back.Digest != digest {
		t.Errorf("digest read back = %x", back.Digest)
	}
}

func TestStampMergesCommonOperations(t *testing.T) {
	// Same operations, two attestations: both survive, whatever the shape of the tree.
	same := func(uri string) http.HandlerFunc {
		return answer(http.StatusOK, cat(appendOp([]byte("same")), op(opSHA256), pending(uri)))
	}
	a, b := serve(t, same("https://a.example.org")), serve(t, same("https://b.example.org"))
	p, err := client([]string{a.URL, b.URL}, nil).Stamp(t.Context(), digest)
	if err != nil {
		t.Fatalf("Stamp: %v", err)
	}
	_, got := leaves(t, p.Marshal())
	commitment := sum(digest[:], []byte("same"))
	for _, uri := range []string{"https://a.example.org", "https://b.example.org"} {
		if !hasLeaf(got, leafOf(commitment, pendingTag, varbytes([]byte(uri)))) {
			t.Errorf("the attestation of %s is missing: %+v", uri, got)
		}
	}
}

func TestStampAsksInParallel(t *testing.T) {
	// Each calendar answers only once the other one has been asked too.
	var asked, alone atomic.Int32
	both := make(chan struct{})
	handler := func(w http.ResponseWriter, _ *http.Request) {
		if asked.Add(1) == 2 {
			close(both)
		}
		select {
		case <-both:
			_, _ = w.Write(pending("https://calendar.example.org"))
		case <-time.After(5 * time.Second):
			alone.Add(1)
			http.Error(w, "alone", http.StatusServiceUnavailable)
		}
	}
	a, b := serve(t, handler), serve(t, handler)
	if _, err := client([]string{a.URL, b.URL}, nil).Stamp(t.Context(), digest); err != nil {
		t.Errorf("Stamp: %v", err)
	}
	if alone.Load() != 0 {
		t.Error("the calendars are asked one after the other")
	}
}

// badAnswers are answers that count as no answer at all (§4.2).
func badAnswers() map[string]http.HandlerFunc {
	return map[string]http.HandlerFunc{
		"error 500":  answer(http.StatusInternalServerError, pending("https://a.example.org")),
		"empty body": answer(http.StatusOK, nil),
		"not a tree": answer(http.StatusOK, []byte("<html>captive portal</html>")),
		"trailing bytes": answer(http.StatusOK,
			cat(pending("https://a.example.org"), []byte("tail"))),
		"more than 64 KiB": answer(http.StatusOK,
			fork(pending("https://a.example.org"), attestation(unknownTag, make([]byte, 70<<10)))),
		"closed connection": func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
	}
}

func TestStampBadAnswers(t *testing.T) {
	for name, handler := range badAnswers() {
		t.Run(name, func(t *testing.T) {
			bad := serve(t, handler)
			if p, err := client([]string{bad.URL}, nil).Stamp(t.Context(), digest); err == nil {
				t.Errorf("Stamp accepted it: %+v", p)
			}
			// One valid answer is enough.
			good := newCalendar(t, "nonce")
			p, err := client([]string{bad.URL, good.URL}, nil).Stamp(t.Context(), digest)
			if err != nil {
				t.Fatalf("Stamp with a second calendar: %v", err)
			}
			if _, got := leaves(t, p.Marshal()); !slices.Equal(got, []leaf{good.leaf()}) {
				t.Errorf("proof = %+v, want only the good calendar", got)
			}
		})
	}
}

func TestStampWithoutCalendars(t *testing.T) {
	if p, err := client(nil, nil).Stamp(t.Context(), digest); err == nil {
		t.Errorf("Stamp without calendars gave %+v", p)
	}
}

func TestStampCancelled(t *testing.T) {
	release := make(chan struct{})
	srv := serve(t, func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	defer close(release)
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := client([]string{srv.URL}, nil).Stamp(ctx, digest); err == nil {
		t.Error("Stamp succeeded without an answer")
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("Stamp went on for %v after the end of its context", took)
	}
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	block := genesis(t)
	target := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/block-height/"):
			_, _ = io.WriteString(w, block.hash)
		case strings.HasSuffix(r.URL.Path, "/header"):
			_, _ = io.WriteString(w, block.header)
		default:
			_, _ = w.Write(bitcoin(1))
		}
	})
	for _, status := range []int{301, 302, 303, 307, 308} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			before := len(target.requests())
			srv := serve(t, func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, target.URL+r.URL.Path, status)
			})
			c := client([]string{srv.URL}, []string{srv.URL})
			if _, err := c.Stamp(t.Context(), digest); err == nil {
				t.Error("Stamp took the answer of a redirect")
			}
			p := parse(t, file(digest, pending(srv.URL)))
			if changed, _ := c.Upgrade(t.Context(), p); changed || len(p.Bitcoin()) != 0 {
				t.Error("Upgrade took the answer of a redirect")
			}
			if _, err := c.CheckBlock(t.Context(), block.attestation); !errors.Is(err, ots.ErrUnavailable) {
				t.Errorf("CheckBlock = %v, want ErrUnavailable", err)
			}
			if len(srv.requests()) < 3 {
				t.Errorf("requests = %v, want one for each call", srv.requests())
			}
			if after := len(target.requests()); after != before {
				t.Errorf("%d redirects were followed", after-before)
			}
		})
	}
}

// ---------- Upgrade ----------

func TestUpgradePending(t *testing.T) {
	cal := newCalendar(t, "nonce")
	p := cal.proof(t)
	before := p.Marshal()
	changed, err := client([]string{cal.URL}, nil).Upgrade(t.Context(), p)
	if changed || err != nil {
		t.Errorf("Upgrade = %v, %v; a 404 only means not yet", changed, err)
	}
	if want := []string{"GET /timestamp/" + hex.EncodeToString(cal.commitment())}; !slices.Equal(cal.requests(), want) {
		t.Errorf("requests = %v, want %v", cal.requests(), want)
	}
	if !bytes.Equal(p.Marshal(), before) {
		t.Error("the proof changed")
	}
}

func TestUpgradeConfirmed(t *testing.T) {
	cal := newCalendar(t, "nonce")
	want := []ots.BitcoinAttestation{cal.confirm(t, 840_001)}
	p := cal.proof(t)
	changed, err := client([]string{cal.URL}, nil).Upgrade(t.Context(), p)
	if err != nil || !changed {
		t.Fatalf("Upgrade = %v, %v", changed, err)
	}
	if got := p.Bitcoin(); !slices.Equal(got, want) {
		t.Errorf("Bitcoin() = %+v, want %+v", got, want)
	}
	out := p.Marshal()
	if got := parse(t, out).Bitcoin(); !slices.Equal(got, want) {
		t.Errorf("after a round trip Bitcoin() = %+v, want %+v", got, want)
	}
	leaves(t, out) // well formed for another reader too
}

func TestUpgradeTwoCalendars(t *testing.T) {
	a, b := newCalendar(t, "nonce of a"), newCalendar(t, "nonce of b")
	c := client([]string{a.URL, b.URL}, nil)
	p, err := c.Stamp(t.Context(), digest)
	if err != nil {
		t.Fatalf("Stamp: %v", err)
	}
	// Only the second one is ready; the other keeps its pending attestation.
	second := b.confirm(t, 700)
	if changed, err := c.Upgrade(t.Context(), p); !changed || err != nil {
		t.Fatalf("Upgrade = %v, %v", changed, err)
	}
	if got := p.Bitcoin(); !slices.Equal(got, []ots.BitcoinAttestation{second}) {
		t.Errorf("Bitcoin() = %+v, want %+v", got, second)
	}
	if _, got := leaves(t, p.Marshal()); !hasLeaf(got, a.leaf()) {
		t.Errorf("the pending attestation of the other calendar is gone: %+v", got)
	}
}

func TestUpgradeBothCalendars(t *testing.T) {
	a, b := newCalendar(t, "nonce of a"), newCalendar(t, "nonce of b")
	c := client([]string{a.URL, b.URL}, nil)
	p, err := c.Stamp(t.Context(), digest)
	if err != nil {
		t.Fatalf("Stamp: %v", err)
	}
	high, low := a.confirm(t, 702), b.confirm(t, 701)
	if changed, err := c.Upgrade(t.Context(), p); !changed || err != nil {
		t.Fatalf("Upgrade = %v, %v", changed, err)
	}
	if got := p.Bitcoin(); !slices.Equal(got, []ots.BitcoinAttestation{low, high}) {
		t.Errorf("Bitcoin() = %+v, want the lowest height first", got)
	}
}

func TestUpgradeBadAnswers(t *testing.T) {
	answers := badAnswers()
	answers["still pending"] = answer(http.StatusOK, pending("https://a.example.org"))
	answers["Bitcoin and more than 64 KiB"] = answer(http.StatusOK,
		fork(attestation(unknownTag, make([]byte, 70<<10)), bitcoin(1)))
	for name, handler := range answers {
		t.Run(name, func(t *testing.T) {
			bad, good := serve(t, handler), newCalendar(t, "nonce")
			want := good.confirm(t, 12)
			c := client([]string{bad.URL, good.URL}, nil)

			alone := parse(t, file(digest, pending(bad.URL)))
			if changed, _ := c.Upgrade(t.Context(), alone); changed || len(alone.Bitcoin()) != 0 {
				t.Errorf("Upgrade took it: changed %v, %+v", changed, alone.Bitcoin())
			}
			if len(bad.requests()) == 0 {
				t.Error("the calendar was not asked")
			}
			// It does not stop the other calendar.
			both := parse(t, file(digest, fork(
				pending(bad.URL),
				cat(appendOp(good.nonce), op(opSHA256), pending(good.URL)),
			)))
			if changed, _ := c.Upgrade(t.Context(), both); !changed {
				t.Error("the answer of the good calendar was lost")
			}
			if got := both.Bitcoin(); !slices.Equal(got, []ots.BitcoinAttestation{want}) {
				t.Errorf("Bitcoin() = %+v, want %+v", got, want)
			}
		})
	}
}

func TestUpgradeIgnoresOtherServers(t *testing.T) {
	// Everything the proof asks for is on this server, which is not configured.
	other := serve(t, answer(http.StatusOK, bitcoin(1)))
	cal := newCalendar(t, "nonce")
	host := strings.TrimPrefix(cal.URL, "http://")
	uris := map[string]string{
		"another address":           other.URL,
		"calendar as the user name": "http://" + host + "@" + strings.TrimPrefix(other.URL, "http://"),
	}
	for name, uri := range uris {
		t.Run(name, func(t *testing.T) {
			p := parse(t, file(digest, pending(uri)))
			changed, err := client([]string{cal.URL}, nil).Upgrade(t.Context(), p)
			if changed || err != nil || len(p.Bitcoin()) != 0 {
				t.Errorf("Upgrade = %v, %v, %+v; want nothing", changed, err, p.Bitcoin())
			}
		})
	}
	if got := other.requests(); len(got) != 0 {
		t.Errorf("a server that is not a calendar was contacted: %v", got)
	}
}

// The hosts of the public calendars, without any connection: a transport answers.
func TestUpgradeAllowedHosts(t *testing.T) {
	cases := []struct {
		uri     string
		allowed bool
	}{
		{"https://calendar.example.org", true}, // configured
		{"https://alice.btc.calendar.opentimestamps.org", true},
		{"https://finney.calendar.eternitywall.com", true},
		{"https://btc.calendar.catallaxy.com", true},
		{"http://alice.btc.calendar.opentimestamps.org", false},
		{"https://notcalendar.opentimestamps.org", false},
		{"https://alice.btc.calendar.opentimestamps.org.example.net", false},
		{"https://example.net/alice.btc.calendar.opentimestamps.org", false},
		{"https://alice.btc.calendar.opentimestamps.org@example.net", false},
		{"https://example.net#.calendar.opentimestamps.org", false},
		{"https://example.net?.calendar.opentimestamps.org", false},
		{"https://127.0.0.1", false},
		{"file:///etc/hosts", false},
		{"not an address", false},
		{"", false},
	}
	for _, tc := range cases {
		t.Run(tc.uri, func(t *testing.T) {
			fake := &transport{answer: func(*http.Request) (int, []byte) { return http.StatusOK, bitcoin(3) }}
			c := ots.NewClient([]string{"https://calendar.example.org"}, nil, &http.Client{Transport: fake})
			p := parse(t, file(digest, pending(tc.uri)))
			changed, err := c.Upgrade(t.Context(), p)
			if err != nil {
				t.Errorf("Upgrade: %v", err)
			}
			if changed != tc.allowed {
				t.Errorf("changed = %v, want %v", changed, tc.allowed)
			}
			want := []string(nil)
			if tc.allowed {
				want = []string{tc.uri + "/timestamp/" + hex.EncodeToString(digest[:])}
			}
			if !slices.Equal(fake.urls, want) {
				t.Errorf("contacted %q, want %q", fake.urls, want)
			}
		})
	}
}

// ---------- CheckBlock ----------

type block struct {
	height       uint64
	hash, header string
	time         time.Time
	attestation  ots.BitcoinAttestation
}

// newBlock builds a consistent header around a Merkle root.
func newBlock(height uint64, root [32]byte, at time.Time) block {
	header := cat(
		binary.LittleEndian.AppendUint32(nil, 4), // version
		bytes.Repeat([]byte{0x11}, 32),           // previous block
		root[:],
		binary.LittleEndian.AppendUint32(nil, uint32(at.Unix())),
		mustHex("ffff001d"), mustHex("01020304"),
	)
	hash := sum(sum(header))
	slices.Reverse(hash)
	return block{
		height: height, hash: hex.EncodeToString(hash), header: hex.EncodeToString(header), time: at,
		attestation: ots.BitcoinAttestation{Height: height, MerkleRoot: root},
	}
}

// genesis is the first block of Bitcoin: real data, so the byte orders are the real ones.
func genesis(t *testing.T) block {
	t.Helper()
	root := to32(t, mustHex("3ba3edfd7a7b12b27ac72c3e67768f617fc81bc3888a51323a9fb8aa4b1e5e4a"))
	return block{
		height: 0,
		hash:   "000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f",
		header: "01000000" + strings.Repeat("00", 32) + hex.EncodeToString(root[:]) + "29ab5f49" + "ffff001d" + "1dac2b7c",
		time:   time.Date(2009, time.January, 3, 18, 15, 5, 0, time.UTC),

		attestation: ots.BitcoinAttestation{Height: 0, MerkleRoot: root},
	}
}

func explorer(t *testing.T, b block) *recorder {
	t.Helper()
	return serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case fmt.Sprintf("GET /api/block-height/%d", b.height):
			_, _ = io.WriteString(w, b.hash)
		case "GET /api/block/" + b.hash + "/header":
			_, _ = io.WriteString(w, b.header)
		default:
			http.NotFound(w, r)
		}
	})
}

func urls(servers ...*recorder) []string {
	var out []string
	for _, s := range servers {
		out = append(out, s.URL+"/api")
	}
	return out
}

func expectBlock(t *testing.T, explorers []string, b block) {
	t.Helper()
	at, err := client(nil, explorers).CheckBlock(t.Context(), b.attestation)
	if err != nil {
		t.Fatalf("CheckBlock: %v", err)
	}
	if !at.Equal(b.time) {
		t.Errorf("time of the block = %v, want %v", at, b.time)
	}
}

func TestCheckBlock(t *testing.T) {
	synthetic := newBlock(840_123, digest, time.Date(2026, time.December, 1, 10, 30, 0, 0, time.UTC))
	for name, b := range map[string]block{"genesis": genesis(t), "synthetic": synthetic} {
		t.Run(name, func(t *testing.T) {
			first, second := explorer(t, b), explorer(t, b)
			expectBlock(t, urls(first, second), b)
			want := []string{
				fmt.Sprintf("GET /api/block-height/%d", b.height),
				"GET /api/block/" + b.hash + "/header",
			}
			if got := first.requests(); !slices.Equal(got, want) {
				t.Errorf("requests = %v, want %v", got, want)
			}
			if got := second.requests(); len(got) != 0 {
				t.Errorf("the second explorer was asked for nothing: %v", got)
			}
		})
	}
}

func TestCheckBlockMismatch(t *testing.T) {
	b := genesis(t)
	srv := explorer(t, b)
	reversed := b.attestation
	slices.Reverse(reversed.MerkleRoot[:]) // the order shown by the explorers is not the header's
	for name, a := range map[string]ots.BitcoinAttestation{
		"another root":  {Height: b.height, MerkleRoot: digest},
		"reversed root": reversed,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := client(nil, urls(srv)).CheckBlock(t.Context(), a)
			if !errors.Is(err, ots.ErrMismatch) {
				t.Errorf("CheckBlock = %v, want ErrMismatch", err)
			}
			if errors.Is(err, ots.ErrUnavailable) {
				t.Error("a different root is not an unavailable explorer")
			}
		})
	}
}

// badExplorers give no consistent answer for the block: the next one has to be asked.
func badExplorers(b block) map[string]http.HandlerFunc {
	other := newBlock(b.height, sha256.Sum256([]byte("another block")), b.time)
	pair := func(hash, header string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if strings.Contains(r.URL.Path, "/block-height/") {
				_, _ = io.WriteString(w, hash)
			} else {
				_, _ = io.WriteString(w, header)
			}
		}
	}
	return map[string]http.HandlerFunc{
		"error 500":             answer(http.StatusInternalServerError, []byte(b.hash)),
		"block not found":       answer(http.StatusNotFound, []byte("Block not found")),
		"closed connection":     func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
		"header of another one": pair(b.hash, other.header),
		"hash of another one":   pair(other.hash, b.header),
		"short header":          pair(b.hash, b.header[:158]),
		"long header":           pair(b.hash, b.header+"00"),
		"header not in hex":     pair(b.hash, strings.Repeat("zz", 80)),
		"hash that is a path":   pair("../../secret", b.header),
		"web page":              answer(http.StatusOK, []byte("<html>captive portal</html>")),
		"endless header":        pair(b.hash, strings.Repeat(b.header, 1000)),
	}
}

func TestCheckBlockUnavailable(t *testing.T) {
	b := genesis(t)
	for name, handler := range badExplorers(b) {
		t.Run(name, func(t *testing.T) {
			bad := serve(t, handler)
			_, err := client(nil, urls(bad)).CheckBlock(t.Context(), b.attestation)
			if !errors.Is(err, ots.ErrUnavailable) {
				t.Errorf("CheckBlock = %v, want ErrUnavailable", err)
			}
			if errors.Is(err, ots.ErrMismatch) {
				t.Error("an unreliable explorer is not a mismatch")
			}
			for _, r := range bad.requests() {
				if strings.Contains(r, "secret") {
					t.Errorf("the answer of the explorer became a request: %s", r)
				}
			}
			// The next explorer answers.
			good := explorer(t, b)
			expectBlock(t, urls(bad, good), b)
		})
	}
	t.Run("no explorers", func(t *testing.T) {
		if _, err := client(nil, nil).CheckBlock(t.Context(), b.attestation); !errors.Is(err, ots.ErrUnavailable) {
			t.Errorf("CheckBlock = %v, want ErrUnavailable", err)
		}
	})
	t.Run("server off", func(t *testing.T) {
		off := httptest.NewServer(http.NotFoundHandler())
		off.Close()
		expectBlock(t, append([]string{off.URL}, urls(explorer(t, b))...), b)
	})
}
