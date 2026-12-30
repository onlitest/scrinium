package release_test

import (
	"strings"
	"testing"
)

var invalidVersions = []string{
	"", "1", "1.2", "1.2.3.4", "01.2.0", "1.02.0", "1.2.00", "1.2.x", "vv1.2.0", "V1.2.0", "-1.2.0",
	"1.2.0-rc", "1.2.0-rc1", "1.2.0-rc.0", "1.2.0-rc.01", "1.2.0-rc.1.2", "1.2.0-rc.x", "1.2.0-RC.1",
	"1.2.0-beta.1", "1.2.0-", "1.2.0+build", "1.2.0-rc.1+build", "1.2.0 ", "latest",
}

func TestPublishRejectsInvalidVersions(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	before := e.snapshot()
	for _, v := range invalidVersions {
		if r := e.run("", "publish", "-yes", "-version="+v); r.code == 0 {
			t.Errorf("version %q accepted%v", v, r)
		} else if !strings.Contains(r.stderr, "release: ") {
			t.Errorf("version %q: no \"release: \" message%v", v, r)
		}
	}
	e.untouched(before)
}

// The question shows that the version passed every check; "n" stops there.
func TestVersionOrderAccepted(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, existing, version, tag string }{
		{"leading v", "", "v1.2.0", "v1.2.0"},
		{"leading v, candidate", "", "v1.2.0-rc.1", "v1.2.0-rc.1"},
		{"candidate numbers are numeric", "v1.2.0-rc.2", "1.2.0-rc.10", "v1.2.0-rc.10"},
		{"final after candidate", "v1.2.0-rc.10", "1.2.0", "v1.2.0"},
		{"minor is numeric", "v1.9.0", "1.10.0", "v1.10.0"},
		{"patch is numeric", "v1.2.9", "1.2.10", "v1.2.10"},
		{"major first", "v1.99.99", "2.0.0", "v2.0.0"},
		{"candidate of the next version", "v1.2.0", "1.2.1-rc.1", "v1.2.1-rc.1"},
		{"tags without v do not count", "build-99.0.0", "1.2.0", "v1.2.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			if tc.existing != "" {
				e.remoteTag(tc.existing)
				e.clearEvents()
			}
			r := e.fails("n\n", "publish", "-version", tc.version)
			if !strings.Contains(r.output(), "Publish "+tc.tag+"? [y/N]") {
				t.Errorf("no question for %s%v", tc.tag, r)
			}
		})
	}
}

// The higher tag exists only on the remote: local tags are not enough.
func TestVersionOrderRefused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, existing, version string }{
		{"candidate numbers are numeric", "v1.2.0-rc.10", "1.2.0-rc.2"},
		{"candidate after final", "v1.2.0", "1.2.0-rc.1"},
		{"minor is numeric", "v1.10.0", "1.2.0"},
		{"lower major", "v2.0.0", "1.99.0"},
		{"lower than a candidate", "v1.3.0-rc.1", "1.2.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			e.remoteTag(tc.existing)
			e.clearEvents()
			before := e.snapshot()
			e.fails("", "publish", "-yes", "-version", tc.version)
			e.untouched(before)
		})
	}
}
