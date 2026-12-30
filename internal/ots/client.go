package ots

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	requestTimeout = 15 * time.Second
	maxResponse    = 64 << 10
	mediaType      = "application/vnd.opentimestamps.v1"
	headerSize     = 80
	userAgent      = "Scrinium"
)

// knownCalendars are the domains of the public calendars: the pools answer
// with proofs that name one of their subdomains.
var knownCalendars = []string{
	"calendar.opentimestamps.org", "calendar.eternitywall.com", "calendar.catallaxy.com",
}

var (
	// ErrUnavailable is returned when no server gives a usable answer.
	ErrUnavailable = errors.New("ots: no server available")
	// ErrMismatch is returned when a block does not contain what a proof says.
	ErrMismatch = errors.New("ots: the block does not match the proof")
)

// errNotFound is the answer of a calendar whose block is not mined yet.
var errNotFound = errors.New("ots: not found")

// Client talks to the calendars, which receive a digest and return its proof,
// and to the block explorers, which receive a block number and return its
// header. Nothing else leaves the computer.
type Client struct {
	calendars []string
	explorers []string
	http      *http.Client
}

// NewClient builds a client on the base URLs of the servers. Of h only the
// transport is used.
func NewClient(calendars, explorers []string, h *http.Client) *Client {
	c := &http.Client{
		Timeout:       requestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	if h != nil {
		c.Transport = h.Transport
	}
	return &Client{calendars: calendars, explorers: explorers, http: c}
}

// Stamp sends the digest to every calendar and merges their answers; one is
// enough.
func (c *Client) Stamp(ctx context.Context, digest [32]byte) (*Proof, error) {
	answers := make([]*node, len(c.calendars))
	failures := make([]error, len(c.calendars))
	var wg sync.WaitGroup
	for i, base := range c.calendars {
		wg.Go(func() {
			answers[i], failures[i] = c.timestamp(ctx, http.MethodPost, join(base, "digest"), digest[:], digest[:])
		})
	}
	wg.Wait()
	root := &node{msg: digest[:]}
	for _, a := range answers {
		if a != nil {
			root.merge(a)
		}
	}
	if len(root.attestations)+len(root.edges) == 0 {
		return nil, errors.Join(append([]error{ErrUnavailable}, failures...)...)
	}
	return &Proof{Digest: digest, root: root}, nil
}

// Upgrade asks the calendars named in the proof for their Bitcoin attestation
// and adds it. changed tells whether the proof got one. A calendar that has
// none yet is not an error; err is set when some calendar did not answer.
func (c *Client) Upgrade(ctx context.Context, p *Proof) (changed bool, err error) {
	type request struct {
		at  *node
		uri string
	}
	var pending []request
	p.root.walk(func(n *node) {
		for _, a := range n.attestations {
			if uri, ok := a.pendingURI(); ok && c.allowed(uri) {
				pending = append(pending, request{n, uri})
			}
		}
	})
	var failures []error
	for _, r := range pending {
		answer, err := c.timestamp(ctx, http.MethodGet, join(r.uri, "timestamp/"+hex.EncodeToString(r.at.msg)), nil, r.at.msg)
		if errors.Is(err, errNotFound) {
			continue
		}
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if len((&Proof{root: answer}).Bitcoin()) == 0 {
			continue
		}
		r.at.merge(answer)
		changed = true
	}
	return changed, errors.Join(failures...)
}

// allowed limits the calendars that a proof can make us contact.
func (c *Client) allowed(uri string) bool {
	u, err := url.Parse(uri)
	if err != nil || u.User != nil || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	for _, base := range c.calendars {
		if b, err := url.Parse(base); err == nil && b.Scheme == u.Scheme && strings.EqualFold(b.Host, u.Host) {
			return true
		}
	}
	return u.Scheme == "https" && u.Port() == "" && slices.ContainsFunc(knownCalendars, func(d string) bool {
		return strings.HasSuffix(strings.ToLower(u.Hostname()), "."+d)
	})
}

// timestamp makes a request to a calendar and reads the proof of msg.
func (c *Client) timestamp(ctx context.Context, method, target string, body, msg []byte) (*node, error) {
	b, err := c.do(ctx, method, target, mediaType, body)
	if err != nil {
		return nil, err
	}
	return parseTree(&reader{b: b}, bytes.Clone(msg))
}

// CheckBlock compares an attestation with the header of its block and returns
// the time of the block. Explorers are tried in order until one gives a header
// that hashes to the block it announced.
func (c *Client) CheckBlock(ctx context.Context, a BitcoinAttestation) (time.Time, error) {
	failures := []error{ErrUnavailable}
	for _, base := range c.explorers {
		header, err := c.header(ctx, base, a.Height)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if !bytes.Equal(header[36:68], a.MerkleRoot[:]) {
			return time.Time{}, ErrMismatch
		}
		return time.Unix(int64(binary.LittleEndian.Uint32(header[68:72])), 0).UTC(), nil
	}
	return time.Time{}, errors.Join(failures...)
}

func (c *Client) header(ctx context.Context, base string, height uint64) ([]byte, error) {
	b, err := c.do(ctx, http.MethodGet, join(base, "block-height/"+strconv.FormatUint(height, 10)), "text/plain", nil)
	if err != nil {
		return nil, err
	}
	hash, err := hex.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(hash) != sha256.Size {
		return nil, fmt.Errorf("ots: explorer: invalid block hash")
	}
	b, err = c.do(ctx, http.MethodGet, join(base, "block/"+hex.EncodeToString(hash)+"/header"), "text/plain", nil)
	if err != nil {
		return nil, err
	}
	header, err := hex.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(header) != headerSize {
		return nil, fmt.Errorf("ots: explorer: invalid header")
	}
	once := sha256.Sum256(header)
	twice := sha256.Sum256(once[:])
	slices.Reverse(twice[:]) // block hashes are written backwards
	if !bytes.Equal(twice[:], hash) {
		return nil, fmt.Errorf("ots: explorer: the header is not that of the block")
	}
	return header, nil
}

func (c *Client) do(ctx context.Context, method, target, accept string, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("ots: request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Header.Set("Accept", accept)
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ots: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, errNotFound
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ots: status %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err != nil {
		return nil, fmt.Errorf("ots: response: %w", err)
	}
	if len(b) > maxResponse {
		return nil, fmt.Errorf("ots: response too large")
	}
	return b, nil
}

func join(base, path string) string { return strings.TrimRight(base, "/") + "/" + path }
