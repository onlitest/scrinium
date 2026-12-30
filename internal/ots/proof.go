// Package ots reads, writes and obtains OpenTimestamps proofs
// (docs/specs/fetta-7.md §4; US-31). It knows nothing of the audit log or of
// the database: a proof shows that a SHA-256 digest existed before a Bitcoin
// block.
//
// A detached proof (.ots file) is a header, the digest of a file and a tree:
// every edge is an operation on the message of its parent, every leaf an
// attestation about the message it hangs from.
package ots

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"

	"golang.org/x/crypto/ripemd160" //nolint:staticcheck // part of the proof format
)

// magic starts every detached proof; the version and the digest follow.
var magic = []byte("\x00OpenTimestamps\x00\x00Proof\x00\xbf\x89\xe2\xe8\x84\xe8\x92\x94")

const formatVersion = 1

// Operations. Those with an argument are followed by its length and bytes.
const (
	opSHA1      = 0x02
	opRIPEMD160 = 0x03
	opSHA256    = 0x08
	opAppend    = 0xf0
	opPrepend   = 0xf1
)

const (
	attestationMark = 0x00
	forkMark        = 0xff
)

var (
	tagBitcoin = [8]byte{0x05, 0x88, 0x96, 0x0d, 0x73, 0xd7, 0x19, 0x01}
	tagPending = [8]byte{0x83, 0xdf, 0xe3, 0x0d, 0x2e, 0xf9, 0x0c, 0x8e}
)

// Limits on what is read from outside.
const (
	maxMessage     = 4096 // of an operand and of its result
	maxAttestation = 8192
	maxDepth       = 256
	maxNodes       = 10000
)

// ErrMalformed is returned for a proof that cannot be read.
var ErrMalformed = errors.New("ots: malformed proof")

// Statement is the text whose SHA-256 is anchored (docs/specs/fetta-7.md
// §4.1): saved as a file, any OpenTimestamps client can check it.
func Statement(seq int64, rowHash []byte) []byte {
	return fmt.Appendf(nil, "Scrinium audit log anchor v1\nseq: %d\nsha256: %x\n", seq, rowHash)
}

type attestation struct {
	tag     [8]byte
	payload []byte
}

type edge struct {
	op  byte
	arg []byte
	to  *node
}

// node is a message with what is known about it.
type node struct {
	msg          []byte
	attestations []attestation
	edges        []edge
}

// Proof is a detached timestamp proof.
type Proof struct {
	// Digest is the SHA-256 the proof is about.
	Digest [32]byte
	root   *node
}

// BitcoinAttestation says that MerkleRoot is the Merkle root in the header of
// the block at Height, in the byte order of the header.
type BitcoinAttestation struct {
	Height     uint64
	MerkleRoot [32]byte
}

// Bitcoin returns the Bitcoin attestations of the proof, lowest block first.
func (p *Proof) Bitcoin() []BitcoinAttestation {
	var out []BitcoinAttestation
	p.root.walk(func(n *node) {
		for _, a := range n.attestations {
			if h, ok := a.bitcoinHeight(); ok && len(n.msg) == 32 {
				out = append(out, BitcoinAttestation{Height: h, MerkleRoot: [32]byte(n.msg)})
			}
		}
	})
	slices.SortStableFunc(out, func(a, b BitcoinAttestation) int {
		switch {
		case a.Height < b.Height:
			return -1
		case a.Height > b.Height:
			return 1
		}
		return 0
	})
	return out
}

func (a attestation) bitcoinHeight() (uint64, bool) {
	if a.tag != tagBitcoin {
		return 0, false
	}
	h, n := binary.Uvarint(a.payload)
	return h, n > 0 && n == len(a.payload)
}

// pendingURI is the calendar that will complete the proof.
func (a attestation) pendingURI() (string, bool) {
	if a.tag != tagPending {
		return "", false
	}
	r := &reader{b: a.payload}
	uri := r.bytes(maxMessage)
	return string(uri), r.err == nil && len(r.b) == 0
}

func (n *node) walk(visit func(*node)) {
	visit(n)
	for _, e := range n.edges {
		e.to.walk(visit)
	}
}

// merge adds to n what other knows about the same message.
func (n *node) merge(other *node) {
	for _, a := range other.attestations {
		if !slices.ContainsFunc(n.attestations, func(b attestation) bool {
			return a.tag == b.tag && bytes.Equal(a.payload, b.payload)
		}) {
			n.attestations = append(n.attestations, a)
		}
	}
	for _, e := range other.edges {
		i := slices.IndexFunc(n.edges, func(f edge) bool { return f.op == e.op && bytes.Equal(f.arg, e.arg) })
		if i < 0 {
			n.edges = append(n.edges, e)
		} else {
			n.edges[i].to.merge(e.to)
		}
	}
}

// Parse reads a detached proof. The whole input must be consumed.
func Parse(file []byte) (*Proof, error) {
	rest, ok := bytes.CutPrefix(file, magic)
	if !ok {
		return nil, fmt.Errorf("%w: not an OpenTimestamps file", ErrMalformed)
	}
	r := &reader{b: rest}
	if v := r.uvarint(); r.err == nil && v != formatVersion {
		return nil, fmt.Errorf("%w: version %d", ErrMalformed, v)
	}
	if op := r.byte(); r.err == nil && op != opSHA256 {
		return nil, fmt.Errorf("%w: digest operation %#x", ErrMalformed, op)
	}
	digest := r.take(sha256.Size)
	if r.err != nil {
		return nil, r.err
	}
	p := &Proof{Digest: [32]byte(digest)}
	var err error
	p.root, err = parseTree(r, p.Digest[:])
	return p, err
}

// parseTree reads the serialized timestamp of msg, to the end of the input.
func parseTree(r *reader, msg []byte) (*node, error) {
	n := r.node(msg, 0)
	if r.err == nil && len(r.b) > 0 {
		r.fail("trailing bytes")
	}
	if r.err != nil {
		return nil, r.err
	}
	return n, nil
}

// Marshal writes the detached proof.
func (p *Proof) Marshal() []byte {
	b := append(bytes.Clone(magic), formatVersion, opSHA256)
	b = append(b, p.Digest[:]...)
	return p.root.append(b)
}

func (n *node) append(b []byte) []byte {
	left := len(n.attestations) + len(n.edges)
	branch := func() {
		if left--; left > 0 {
			b = append(b, forkMark)
		}
	}
	for _, a := range n.attestations {
		branch()
		b = append(append(b, attestationMark), a.tag[:]...)
		b = appendBytes(b, a.payload)
	}
	for _, e := range n.edges {
		branch()
		b = append(b, e.op)
		if e.op == opAppend || e.op == opPrepend {
			b = appendBytes(b, e.arg)
		}
		b = e.to.append(b)
	}
	return b
}

func appendBytes(b, v []byte) []byte {
	return append(binary.AppendUvarint(b, uint64(len(v))), v...)
}

// reader decodes the format; after a failure err is set and every value is
// zero.
type reader struct {
	b     []byte
	nodes int
	err   error
}

func (r *reader) fail(what string) {
	if r.err == nil {
		r.err = fmt.Errorf("%w: %s", ErrMalformed, what)
	}
}

func (r *reader) take(n int) []byte {
	if r.err == nil && n > len(r.b) {
		r.fail("truncated")
	}
	if r.err != nil {
		return nil
	}
	v := r.b[:n:n]
	r.b = r.b[n:]
	return v
}

func (r *reader) byte() byte {
	if b := r.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (r *reader) uvarint() uint64 {
	if r.err != nil {
		return 0
	}
	v, n := binary.Uvarint(r.b)
	if n <= 0 {
		r.fail("number")
		return 0
	}
	r.b = r.b[n:]
	return v
}

func (r *reader) bytes(limit int) []byte {
	n := r.uvarint()
	if n > uint64(limit) {
		r.fail("length")
		return nil
	}
	return bytes.Clone(r.take(int(n)))
}

func (r *reader) node(msg []byte, depth int) *node {
	n := &node{msg: msg}
	if r.nodes++; r.nodes > maxNodes || depth > maxDepth {
		r.fail("too large")
	}
	for more := true; more && r.err == nil; {
		tag := r.byte()
		if more = tag == forkMark; more {
			tag = r.byte()
		}
		if r.err == nil {
			r.branch(n, tag, depth)
		}
	}
	return n
}

// branch reads one attestation or operation of n. Branches are merged, so
// that equal ones appear once.
func (r *reader) branch(n *node, tag byte, depth int) {
	if tag == attestationMark {
		var a attestation
		copy(a.tag[:], r.take(len(a.tag)))
		a.payload = r.bytes(maxAttestation)
		if r.err == nil {
			n.merge(&node{attestations: []attestation{a}})
		}
		return
	}
	var arg []byte
	if tag == opAppend || tag == opPrepend {
		if arg = r.bytes(maxMessage); r.err == nil && len(arg) == 0 {
			r.fail("empty operand")
		}
	}
	if r.err != nil {
		return
	}
	result, ok := apply(tag, n.msg, arg)
	if !ok {
		r.fail(fmt.Sprintf("operation %#x", tag))
		return
	}
	to := r.node(result, depth+1)
	if r.err == nil {
		n.merge(&node{edges: []edge{{op: tag, arg: arg, to: to}}})
	}
}

func apply(op byte, msg, arg []byte) ([]byte, bool) {
	var out []byte
	switch op {
	case opAppend:
		out = slices.Concat(msg, arg)
	case opPrepend:
		out = slices.Concat(arg, msg)
	case opSHA256:
		h := sha256.Sum256(msg)
		out = h[:]
	case opSHA1:
		h := sha1.Sum(msg)
		out = h[:]
	case opRIPEMD160:
		h := ripemd160.New()
		h.Write(msg)
		out = h.Sum(nil)
	}
	return out, out != nil && len(out) <= maxMessage
}
