package main

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// version is X.Y.Z, or X.Y.Z-rc.N when rc is not zero.
type version struct{ major, minor, patch, rc int }

var versionPattern = regexp.MustCompile(`^v?(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-rc\.([1-9]\d*))?$`)

func parseVersion(s string) (version, error) {
	m := versionPattern.FindStringSubmatch(s)
	if m == nil {
		return version{}, fmt.Errorf("%q is not a version: use X.Y.Z, or X.Y.Z-rc.N for a trial", s)
	}
	var n [4]int
	for i, digits := range m[1:] {
		if digits == "" {
			continue
		}
		var err error
		if n[i], err = strconv.Atoi(digits); err != nil {
			return version{}, fmt.Errorf("%q is not a version: %w", s, err)
		}
	}
	return version{n[0], n[1], n[2], n[3]}, nil
}

func parseTag(s string) (version, error) {
	if !strings.HasPrefix(s, "v") {
		return version{}, fmt.Errorf("%q is not a version tag", s)
	}
	return parseVersion(s)
}

func (v version) trial() bool { return v.rc != 0 }

func (v version) String() string {
	s := fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.patch)
	if v.trial() {
		s += fmt.Sprintf("-rc.%d", v.rc)
	}
	return s
}

func (v version) tag() string { return "v" + v.String() }

// compare follows SemVer: a trial comes before its final version.
func (v version) compare(w version) int {
	last := func(v version) int {
		if v.trial() {
			return v.rc
		}
		return math.MaxInt
	}
	return cmp.Or(cmp.Compare(v.major, w.major), cmp.Compare(v.minor, w.minor),
		cmp.Compare(v.patch, w.patch), cmp.Compare(last(v), last(w)))
}
