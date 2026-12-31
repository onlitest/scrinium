package updates

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"
)

var (
	// released matches the final versions, the only ones the site announces.
	released = regexp.MustCompile(`^(0|[1-9]\d{0,8})\.(0|[1-9]\d{0,8})\.(0|[1-9]\d{0,8})$`)
	// inUse also matches release candidates, the leading v of the tags and what
	// `git describe` adds to the builds made after one.
	inUse = regexp.MustCompile(`^v?((?:0|[1-9]\d{0,8})(?:\.(?:0|[1-9]\d{0,8})){2})(?:-rc\.(0|[1-9]\d{0,8}))?(?:-\d+-g[0-9a-f]+)?(?:-dirty)?$`)
)

// version is a point in the order of the releases; the zero value comes
// before all of them.
type version struct {
	number [3]int
	// candidate is the number of an -rc, final for a final version.
	candidate int
}

// final sorts a version after its release candidates.
const final = int(^uint(0) >> 1)

func (v version) compare(w version) int {
	for i := range v.number {
		if c := cmp.Compare(v.number[i], w.number[i]); c != 0 {
			return c
		}
	}
	return cmp.Compare(v.candidate, w.candidate)
}

// parseReleased reads a final version, X.Y.Z.
func parseReleased(s string) (version, bool) {
	if !released.MatchString(s) {
		return version{}, false
	}
	v := version{candidate: final}
	for i, part := range strings.Split(s, ".") {
		v.number[i], _ = strconv.Atoi(part) // the expression allows only short numbers
	}
	return v, true
}

// parseBound reads an end of the range of a notice: a final version or a
// release candidate.
func parseBound(s string) (version, bool) {
	v, name := parseInUse(s)
	return v, v.candidate >= 0 && name == s
}

// parseInUse reads the version of the build and returns it with its short
// name. What it does not recognise, such as "dev", keeps its name and precedes
// every release.
func parseInUse(s string) (version, string) {
	m := inUse.FindStringSubmatch(s)
	if m == nil {
		return version{candidate: -1}, s
	}
	v, _ := parseReleased(m[1])
	if m[2] == "" {
		return v, m[1]
	}
	v.candidate, _ = strconv.Atoi(m[2])
	return v, m[1] + "-rc." + m[2]
}
