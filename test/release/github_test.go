package release_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// assets are the files to publish; the "+" must survive the query string.
var assets = map[string]string{
	windowsName: "windows installer", dmgName: "macos dmg", "release.json": "{}\n", "server+linux.tar.gz": "\x1f\x8b\x00binary\xff",
}

// newGitHubEnv is the release:github job: a detached checkout of the tag, with
// refs that must stay here. It returns the arguments of the command too.
func newGitHubEnv(t *testing.T, tag string) (*env, []string) {
	t.Helper()
	e := newCIEnv(t, tag)
	e.git("tag", "-a", "-m", tag, tag)
	e.git("tag", "-a", "-m", "internal", "v1.1.1-rc.1", e.base)
	e.git("branch", "lavoro")
	e.git("switch", "-q", "--detach")
	e.git("branch", "-q", "-D", "main")
	dir := t.TempDir()
	notes := filepath.Join(dir, "release-notes.md")
	e.must(os.WriteFile(notes, []byte(entries), 0o644))
	args := []string{"github", "-tag", tag, "-notes", notes}
	for i, name := range slices.Sorted(maps.Keys(assets)) {
		file := filepath.Join(dir, fmt.Sprint(i), name)
		e.must(os.Mkdir(filepath.Dir(file), 0o755))
		e.must(os.WriteFile(file, []byte(assets[name]), 0o644))
		args = append(args, file)
	}
	e.clearEvents()
	return e, args
}

// seedGitHub gives GitHub an earlier version: main and v1.1.0.
func (e *env) seedGitHub() {
	e.t.Helper()
	e.git("push", "-q", e.github, e.base+":refs/heads/main", e.base+":refs/tags/v1.1.0")
	e.gh.add(&ghRelease{tag: "v1.1.0", name: "v1.1.0"})
	e.clearEvents()
}

// checkGitHub wants main and the tag on GitHub, no refs but the older ones, and
// one complete, published release of the tag, which is returned.
func checkGitHub(t *testing.T, e *env, tag string, older ...string) *ghRelease {
	t.Helper()
	want := append([]string{
		"refs/heads/main " + e.git("rev-parse", "HEAD"),
		"refs/tags/" + tag + " " + e.git("rev-parse", "refs/tags/"+tag),
	}, older...)
	slices.Sort(want)
	if got := e.bareRefs(e.github); got != strings.Join(want, "\n") {
		t.Errorf("refs on GitHub:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}
	if p := e.calls("push"); len(p) > 0 {
		t.Errorf("pushed to origin: %v", p)
	}
	var found []*ghRelease
	for _, rel := range e.gh.releases {
		if rel.tag == tag {
			found = append(found, rel)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d releases of %s, want one: %q", len(found), tag, e.gh.snapshot())
	}
	rel := found[0]
	if rel.draft || rel.name != tag || rel.prerelease != strings.Contains(tag, "-") || strings.TrimSpace(rel.body) != strings.TrimSpace(entries) {
		t.Errorf("release = %+v", rel)
	}
	if !maps.Equal(rel.assets, assets) {
		t.Errorf("files = %q, want %q", rel.assets, assets)
	}
	return rel
}

// ghUntouched checks that GitHub received nothing.
func ghUntouched(t *testing.T, e *env, refs string) {
	t.Helper()
	if got := e.bareRefs(e.github); got != refs || len(e.calls("push-github")) > 0 {
		t.Errorf("pushed to GitHub: %v\n%s\nwant:\n%s", e.calls("push-github"), got, refs)
	}
	if w := e.gh.writes(); len(w) > 0 {
		t.Errorf("written to GitHub: %+v", w)
	}
}

func TestGitHubRelease(t *testing.T) {
	t.Parallel()
	for _, tag := range []string{"v1.2.0", "v1.2.0-rc.1"} {
		for _, seeded := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, earlier version %v", tag, seeded), func(t *testing.T) {
				t.Parallel()
				e, args := newGitHubEnv(t, tag)
				var older []string
				if seeded {
					e.seedGitHub()
					older = []string{"refs/tags/v1.1.0 " + e.base}
				}
				r := e.ok("", args...)
				checkGitHub(t, e, tag, older...)
				if !strings.Contains(r.output(), e.gh.page()+"/releases/tag/"+tag) {
					t.Errorf("no release address%v", r)
				}
				if p := e.calls("push-github"); len(p) != 1 {
					t.Errorf("pushes = %q, want one", p)
				}

				// Draft first, then every file, then the publication.
				var steps []string
				for _, w := range e.gh.writes() {
					steps = append(steps, w.host+" "+w.method)
				}
				want := append([]string{"api POST"}, slices.Repeat([]string{"up POST"}, len(assets))...)
				if want = append(want, "api PATCH"); !slices.Equal(steps, want) {
					t.Errorf("writes = %v, want %v", steps, want)
				}
				for _, req := range e.gh.seen(func(ghRequest) bool { return true }) {
					if req.auth != "Bearer "+githubToken || (req.host == "api" && req.accept != "application/vnd.github+json") {
						t.Errorf("headers of %+v", req)
					}
				}

				// It is already out: the same command has nothing left to do.
				before, writes := e.gh.snapshot(), len(e.gh.writes())
				e.clearEvents()
				e.ok("", args...)
				if n := len(e.gh.writes()); n != writes || !slices.Equal(e.gh.snapshot(), before) || len(e.calls("push-github")) > 0 {
					t.Errorf("a published release was written again: %q", e.events())
				}
			})
		}
	}
}

func TestGitHubRefusals(t *testing.T) {
	t.Parallel()
	const tag = "v1.2.0"
	for _, tc := range []struct {
		name  string
		setup func(e *env, args []string) []string
	}{
		{"no token", func(e *env, args []string) []string { delete(e.vars, "GITHUB_TOKEN"); return args }},
		{"empty token", func(e *env, args []string) []string { e.vars["GITHUB_TOKEN"] = ""; return args }},
		{"HEAD after the tag", func(e *env, args []string) []string { e.commit("feat: altro"); return args }},
		{"HEAD before the tag", func(e *env, args []string) []string { e.git("switch", "-q", "--detach", e.base); return args }},
		{"unknown tag", func(e *env, args []string) []string { e.git("tag", "-d", tag); return args }},
		{"no files", func(_ *env, args []string) []string { return args[:5] }},
		{"no notes option", func(_ *env, args []string) []string { return slices.Delete(args, 3, 5) }},
		{"notes missing", func(e *env, args []string) []string { e.must(os.Remove(args[4])); return args }},
		{"last file missing", func(e *env, args []string) []string { e.must(os.Remove(args[len(args)-1])); return args }},
		{"two files with the same name", func(e *env, args []string) []string {
			twin := filepath.Join(e.root, filepath.Base(args[5]))
			e.must(os.WriteFile(twin, []byte("twin"), 0o644))
			return append(args, twin)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e, args := newGitHubEnv(t, tag)
			args = tc.setup(e, args)
			e.fails("", args...)
			ghUntouched(t, e, "")
		})
	}
	t.Run("invalid tags", func(t *testing.T) {
		t.Parallel()
		e, args := newGitHubEnv(t, tag)
		for _, v := range invalidVersions {
			_, _ = e.gitTry("tag", "v"+v) // on HEAD where Git allows the name: only its form is wrong
			args[2] = "v" + v
			if r := e.run("", args...); r.code == 0 {
				t.Errorf("tag %q accepted%v", args[2], r)
			}
		}
		ghUntouched(t, e, "")
	})
}

// Never forced and atomic: if one ref cannot move, neither does.
func TestGitHubPushRefused(t *testing.T) {
	t.Parallel()
	const tag = "v1.2.0"
	other := func(e *env, ref string) {
		sha := e.git("commit-tree", "-p", e.base, "-m", "elsewhere", "HEAD^{tree}")
		e.git("push", "-q", "-f", e.github, sha+":"+ref)
		e.clearEvents()
	}
	for name, setup := range map[string]func(*env){
		"diverged main": func(e *env) { other(e, "refs/heads/main") },
		"main ahead": func(e *env) {
			sha := e.git("commit-tree", "-p", "HEAD", "-m", "later", "HEAD^{tree}")
			e.git("push", "-q", e.github, sha+":refs/heads/main")
		},
		"tag elsewhere": func(e *env) { other(e, "refs/tags/"+tag) },
		"main refused":  func(e *env) { e.reject(e.github, "refs/heads/main") },
		"tag refused":   func(e *env) { e.reject(e.github, "refs/tags/"+tag) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e, args := newGitHubEnv(t, tag)
			e.seedGitHub()
			setup(e)
			refs := e.bareRefs(e.github)
			e.fails("", args...)
			if got := e.bareRefs(e.github); got != refs {
				t.Errorf("refs on GitHub:\n%s\nwant:\n%s", got, refs)
			}
			if w := e.gh.writes(); len(w) > 0 {
				t.Errorf("written to GitHub: %+v", w)
			}
		})
	}
}

// An error leaves at most a draft; the same command then finishes the work.
func TestGitHubFailureAndRepeat(t *testing.T) {
	t.Parallel()
	const tag = "v1.2.0"
	names := slices.Sorted(maps.Keys(assets))
	for name, setup := range map[string]func(*fakeGitHub){
		"list":         func(g *fakeGitHub) { g.failOn = "api GET" },
		"draft":        func(g *fakeGitHub) { g.failOn = "api POST" },
		"first upload": func(g *fakeGitHub) { g.failUpload = names[0] },
		"last upload":  func(g *fakeGitHub) { g.failUpload = names[len(names)-1] },
		"publication":  func(g *fakeGitHub) { g.failOn = "api PATCH" },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e, args := newGitHubEnv(t, tag)
			setup(e.gh)
			e.fails("", args...)
			for _, rel := range e.gh.releases {
				if !rel.draft {
					t.Errorf("published after an error: %+v", rel)
				}
			}
			if e.gh.failUpload != "" && slices.ContainsFunc(e.gh.writes(), func(r ghRequest) bool { return r.method == "PATCH" }) {
				t.Error("publication requested after a failed upload")
			}
			e.gh.failOn, e.gh.failUpload = "", ""
			e.ok("", args...)
			checkGitHub(t, e, tag)
		})
	}
}

// The leftover is past the first 30 releases, GitHub's default page.
func TestGitHubLeftoverDraft(t *testing.T) {
	t.Parallel()
	const tag = "v1.2.0"
	e, args := newGitHubEnv(t, tag)
	leftover := e.gh.add(&ghRelease{tag: tag, name: tag, draft: true, assets: map[string]string{dmgName: "partial"}})
	for i := range 40 {
		e.gh.add(&ghRelease{tag: fmt.Sprintf("v1.0.%d", i), draft: i%2 == 0})
	}
	e.gh.add(&ghRelease{tag: "v1.2.0-rc.1", draft: true})
	others := slices.DeleteFunc(e.gh.snapshot(), func(s string) bool { return strings.Contains(s, "tag:"+tag+" ") })

	e.ok("", args...)
	if rel := checkGitHub(t, e, tag); rel.id == leftover.id {
		t.Error("the leftover draft was reused")
	}
	if got := e.gh.snapshot()[1:]; !slices.Equal(got, others) {
		t.Errorf("other releases changed:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(others, "\n"))
	}
}

// Another host may be reached or not, but never with the token: the fake checks.
func TestGitHubTokenAfterRedirect(t *testing.T) {
	t.Parallel()
	for _, step := range []string{"api GET", "api DELETE", "api POST", "up POST", "api PATCH"} {
		t.Run(step, func(t *testing.T) {
			t.Parallel()
			e, args := newGitHubEnv(t, "v1.2.0")
			e.gh.add(&ghRelease{tag: "v1.2.0", draft: true})
			e.gh.redirect = step
			e.run("", args...)
			if len(e.gh.seen(func(r ghRequest) bool { return r.host+" "+r.method == step })) == 0 {
				t.Error("the redirected request was never made")
			}
		})
	}
}

// Over HTTP, as with the real GitHub, Git has to authenticate; the harness
// checks that the credentials are not in its arguments.
func TestGitHubPushCredentials(t *testing.T) {
	t.Parallel()
	const tag = "v1.2.0"
	e, args := newGitHubEnv(t, tag)
	e.vars["RELEASE_GITHUB_GIT"] = e.gh.page() + ".git"
	config := e.read(".git/config")
	e.ok("", args...)
	checkGitHub(t, e, tag)
	if got := e.read(".git/config"); got != config {
		t.Errorf("the Git configuration changed:\n%s", got)
	}
}
