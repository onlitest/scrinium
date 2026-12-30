package release_test

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPipelineEndsBadly(t *testing.T) {
	t.Parallel()
	for _, status := range []string{"failed", "canceled", "skipped"} {
		t.Run(status, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			e.gl.tagStatuses = []string{"", "running", status}
			r := e.fails("", "publish", "-yes", "-version", "1.2.0")
			if !strings.Contains(r.stderr, pipelineURL+"900") {
				t.Errorf("no pipeline address%v", r)
			}
			if r.elapsed >= 30*time.Second {
				t.Errorf("waited for the timeout: %v", r.elapsed)
			}

			// The job is retried from GitLab, then the same command is repeated.
			e.gl.tagStatuses = []string{"success"}
			e.ok("", "publish", "-version", "1.2.0")
		})
	}
}

func TestMostRecentTagPipelineCounts(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.gl.tagStatuses, e.gl.olderTag = []string{"running", "success"}, []string{"failed"}
	e.ok("", "publish", "-yes", "-version", "1.2.0-rc.1")

	e = newEnv(t)
	e.gl.tagStatuses, e.gl.olderTag = []string{"failed"}, []string{"success"}
	e.fails("", "publish", "-yes", "-version", "1.2.0-rc.1")
}

// The tag is already out, so a short timeout covers only the wait.
func TestPipelineTimeout(t *testing.T) {
	t.Parallel()
	for name, status := range map[string]string{"no pipeline": "", "running": "running", "pending": "pending"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			e.vars["RELEASE_TIMEOUT"] = "400ms"
			e.gl.tagStatuses = []string{status}
			r := e.fails("", "publish", "-yes", "-version", "1.2.0")
			if e.originRef("refs/tags/v1.2.0") == "" {
				t.Fatalf("the tag did not reach origin%v", r)
			}
			if r.elapsed < 400*time.Millisecond || e.gl.polls < 2 {
				t.Errorf("gave up after %v and %d polls", r.elapsed, e.gl.polls)
			}
		})
	}
}

// Pipeline and site have a full timeout each: together they take longer than one.
func TestTimeoutsAreSeparate(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("takes 5 s")
	}
	e := newEnv(t)
	e.vars["RELEASE_TIMEOUT"] = "4s"
	e.gl.tagStatuses = []string{"success"}
	e.gl.pipelineAfter, e.gl.siteAfter = 2500*time.Millisecond, 2500*time.Millisecond
	e.ok("", "publish", "-yes", "-version", "1.2.0")
}

func TestVerificationFailures(t *testing.T) {
	t.Parallel()
	const final, candidate = "1.2.0", "1.2.0-rc.1"
	for _, tc := range []struct {
		name, version string
		setup         func(*env)
	}{
		{"no release", final, func(e *env) { e.gl.noRelease = true }},
		{"no release, candidate", candidate, func(e *env) { e.gl.noRelease = true }},
		{"windows checksum", final, func(e *env) { e.gl.badSHA = "windows" }},
		{"macos checksum", final, func(e *env) { e.gl.badSHA = "macos" }},
		{"windows checksum, candidate", candidate, func(e *env) { e.gl.badSHA = "windows" }},
		{"macos checksum, candidate", candidate, func(e *env) { e.gl.badSHA = "macos" }},
		{"another version", final, func(e *env) { e.gl.badVersion = true }},
		{"another version, candidate", candidate, func(e *env) { e.gl.badVersion = true }},
		{"windows file missing", final, func(e *env) { e.gh.missing = windowsName }},
		{"macos file missing", final, func(e *env) { e.gh.missing = dmgName }},
		{"release.json missing", final, func(e *env) { e.gh.missing = "release.json" }},
		{"windows file missing, candidate", candidate, func(e *env) { e.gl.missingFile = windowsName }},
		{"public windows file missing, candidate", candidate, func(e *env) { e.gh.missing = windowsName }},
		{"public macos file altered, candidate", candidate, func(e *env) { e.gh.altered = dmgName }},
		{"release.json missing, candidate", candidate, func(e *env) { e.gl.missingFile = "release.json" }},
		{"public file altered", final, func(e *env) { e.gh.altered = windowsName }},
		{"site never updated", final, func(e *env) { e.gl.siteNever = true }},
		{"site with another windows checksum", final, func(e *env) { e.gl.siteBadSHA = "windows" }},
		{"site with another macos checksum", final, func(e *env) { e.gl.siteBadSHA = "macos" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			e.vars["RELEASE_TIMEOUT"] = "2s"
			e.gl.tagStatuses = []string{"success"}
			tc.setup(e)
			r := e.fails("", "publish", "-yes", "-version", tc.version)
			if e.gl.published.IsZero() {
				t.Errorf("stopped before the verification%v", r)
			}
		})
	}
}

func TestLateSite(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.gl.siteStale = 4
	e.ok("", "publish", "-yes", "-version", "1.2.0")
	if n := len(e.gl.siteRequests()); n != 5 {
		t.Errorf("page requested %d times, want 5", n)
	}
}

// What a school downloads must be readable by a school: no token. The fakes
// flag any token sent to the public pages.
func TestFinalFilesAreReadAnonymously(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.ok("", "publish", "-yes", "-version", "1.2.0")
	downloads := e.gh.downloads()
	for _, name := range []string{"latest/download/release.json", "download/v1.2.0/" + dmgName, "download/v1.2.0/" + windowsName} {
		if !slices.Contains(downloads, name) {
			t.Errorf("%s not verified (read: %v)", name, downloads)
		}
	}
	repo := e.gh.seen(func(r ghRequest) bool { return r.host == "api" })
	if len(repo) == 0 {
		t.Error("the GitHub repository was not checked")
	}
	for _, r := range repo {
		if r.method != "GET" || r.path != "" || r.auth != "" {
			t.Errorf("request to the GitHub API: %+v", r)
		}
	}
	for _, r := range e.gl.siteRequests() {
		if !r.anonymous() {
			t.Error("the token was sent to the site")
		}
	}
}
