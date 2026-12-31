package updates

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// feedSchema is the only format of the file this version understands.
const feedSchema = 1

// Severities of a notice, the most urgent first.
const (
	SeverityCritical = "critical"
	SeverityWarning  = "warning"
	SeverityInfo     = "info"
)

var bySeverity = []string{SeverityCritical, SeverityWarning, SeverityInfo}

// feed is updates.json. Its texts are plain: the pages never read them as HTML.
type feed struct {
	Schema   int       `json:"schema"`
	Versions []Release `json:"versions"`
	Notices  []struct {
		Notice
		Affected struct {
			From   string `json:"from"`
			Before string `json:"before"`
		} `json:"affected"`
	} `json:"notices"`
}

// Release is a version with what changed in it.
type Release struct {
	Version string   `json:"version"`
	Date    string   `json:"date"`
	Changes []Change `json:"changes"`
}

// Change is a group of changes; the title may be empty.
type Change struct {
	Title string   `json:"title"`
	Items []string `json:"items"`
}

// Notice is a message about some versions, such as a security problem.
type Notice struct {
	ID       string `json:"id"`
	Severity string `json:"severity"`
	Title    string `json:"title"`
	Text     string `json:"text"`
}

// parseFeed reads and checks the file: one wrong value refuses all of it.
func parseFeed(data []byte) (*feed, error) {
	var f feed
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("updates: file: %w", err)
	}
	if f.Schema != feedSchema {
		return nil, fmt.Errorf("updates: unknown schema %d", f.Schema)
	}
	for _, r := range f.Versions {
		if _, ok := parseReleased(r.Version); !ok {
			return nil, fmt.Errorf("updates: invalid version %q", r.Version)
		}
		if _, err := time.Parse(time.DateOnly, r.Date); err != nil {
			return nil, fmt.Errorf("updates: invalid date of %s: %w", r.Version, err)
		}
	}
	for _, n := range f.Notices {
		if blank(n.ID) || blank(n.Title) || blank(n.Text) {
			return nil, errors.New("updates: notice without id, title or text")
		}
		for _, bound := range []string{n.Affected.From, n.Affected.Before} {
			if _, ok := parseBound(bound); bound != "" && !ok {
				return nil, fmt.Errorf("updates: notice %q: invalid version %q", n.ID, bound)
			}
		}
	}
	return &f, nil
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }

// newerThan returns the versions after v, newest first.
func (f *feed) newerThan(v version) []Release {
	order := func(r Release) version { w, _ := parseReleased(r.Version); return w }
	out := []Release{}
	for _, r := range f.Versions {
		if order(r).compare(v) <= 0 {
			continue
		}
		// The API promises lists, never null.
		r.Changes = append([]Change{}, r.Changes...)
		for i := range r.Changes {
			r.Changes[i].Items = append([]string{}, r.Changes[i].Items...)
		}
		out = append(out, r)
	}
	slices.SortStableFunc(out, func(a, b Release) int { return order(b).compare(order(a)) })
	return out
}

// about returns the notices for v, the most severe first.
func (f *feed) about(v version) []Notice {
	out := []Notice{}
	for _, n := range f.Notices {
		from, hasFrom := parseBound(n.Affected.From)
		before, hasBefore := parseBound(n.Affected.Before)
		if hasFrom && v.compare(from) < 0 || hasBefore && v.compare(before) >= 0 {
			continue
		}
		if !slices.Contains(bySeverity, n.Severity) {
			n.Severity = SeverityInfo
		}
		out = append(out, n.Notice)
	}
	slices.SortStableFunc(out, func(a, b Notice) int {
		return slices.Index(bySeverity, a.Severity) - slices.Index(bySeverity, b.Severity)
	})
	return out
}
