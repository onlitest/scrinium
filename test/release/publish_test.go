package release_test

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func uploadsOf(tag string) []string {
	return []string{tag + "/" + dmgName, tag + "/" + dmgName + ".sha256", tag + "/" + dmgName + ".commit"}
}

// checkUploads verifies order and content of the three DMG files.
func checkUploads(t *testing.T, e *env, tag string) {
	t.Helper()
	if got, want := e.gl.uploads(), uploadsOf(tag); !slices.Equal(got, want) {
		t.Fatalf("uploads = %v, want %v", got, want)
	}
	built, err := os.ReadFile(filepath.Join(e.repo, "desktop/build/bin/Scrinium-"+tag+"-universal.dmg"))
	e.must(err)
	for suffix, want := range map[string]string{
		"": strings.TrimSpace(string(built)), ".sha256": sum(built) + "  " + dmgName, ".commit": e.git("rev-parse", "HEAD"),
	} {
		got, _ := e.gl.file(tag + "/" + dmgName + suffix)
		if strings.TrimSpace(string(got)) != want {
			t.Errorf("%s = %q, want %q", dmgName+suffix, got, want)
		}
	}
}

// checkTag verifies the annotated tag and main on origin, both on HEAD.
func checkTag(t *testing.T, e *env, tag string) {
	t.Helper()
	head := e.git("rev-parse", "HEAD")
	for _, ref := range []string{"refs/tags/" + tag, "refs/heads/main"} {
		if got := e.originRef(ref); got != head {
			t.Errorf("origin %s = %q, want HEAD %s", ref, got, head)
		}
	}
	if kind := e.git("--git-dir="+e.origin, "cat-file", "-t", "refs/tags/"+tag); kind != "tag" {
		t.Errorf("tag object is a %q, want an annotated tag", kind)
	}
	if s := e.git("status", "--porcelain"); s != "" {
		t.Errorf("working tree not clean:\n%s", s)
	}
}

// checkOrder wants one event per step, each after the previous one.
func checkOrder(t *testing.T, e *env, tag string) {
	t.Helper()
	pkg := "packages/generic/scrinium/" + tag + "/" + dmgName
	steps := [][]string{
		{"make", "dmg"}, {"xcrun", "stapler", "validate"},
		{"http", "PUT", pkg}, {"http", "PUT", pkg + ".sha256"}, {"http", "PUT", pkg + ".commit"},
		{"push"},
	}
	events, last := e.events(), -1
	index := func(step []string) int {
		return slices.IndexFunc(events, func(ev []string) bool {
			return len(ev) >= len(step) && slices.Equal(ev[:len(step)], step)
		})
	}
	for _, step := range steps {
		i := index(step)
		if i <= last {
			t.Errorf("%v is at %d, want after %d", step, i, last)
		}
		last = i
	}
	if i := index([]string{"spctl"}); i < 0 || i > index(steps[2]) || !slices.Contains(events[i], "--assess") {
		t.Errorf("spctl --assess not run before the upload (event %d)", i)
	}
}

func checkMake(t *testing.T, e *env, tag, profile string, identities ...string) {
	t.Helper()
	calls := e.calls("make")
	if len(calls) != 1 {
		t.Fatalf("make calls = %q, want one", calls)
	}
	args := calls[0][1:]
	signed := slices.ContainsFunc(identities, func(id string) bool { return slices.Contains(args, "SIGN_IDENTITY="+id) })
	if args[0] != "dmg" || !slices.Contains(args, "VERSION="+tag) || !slices.Contains(args, "NOTARY_PROFILE="+profile) || !signed {
		t.Errorf("make arguments = %q", args)
	}
}

func TestPublishFinal(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r := e.ok("y\n", "publish", "-version", "1.2.0")

	if !strings.Contains(r.output(), "Publish v1.2.0? [y/N]") {
		t.Errorf("no question%v", r)
	}
	if !strings.Contains(r.output(), "Accesso con passkey.") {
		t.Errorf("the news are not shown%v", r)
	}
	if got := e.git("rev-parse", "HEAD^"); got != e.base {
		t.Errorf("parent of the release commit = %s, want %s", got, e.base)
	}
	if got := e.git("log", "-1", "--format=%s"); got != "chore: rilascio v1.2.0" {
		t.Errorf("commit subject = %q", got)
	}
	if got := e.git("show", "--name-only", "--format=", "HEAD"); got != "CHANGELOG.md\npubliccode.yml" {
		t.Errorf("files in the release commit:\n%s", got)
	}
	checkUploads(t, e, "v1.2.0")
	checkOrder(t, e, "v1.2.0")
	checkTag(t, e, "v1.2.0")
	checkMake(t, e, "v1.2.0", "scrinium", identity, identityHash)

	pushes := e.calls("push")
	if len(pushes) != 1 || !slices.Contains(pushes[0], "refs/heads/main") || !slices.Contains(pushes[0], "refs/tags/v1.2.0") {
		t.Errorf("pushes = %q, want main and tag together", pushes)
	}
	if len(e.calls("security", "find-generic-password")) > 0 {
		t.Error("keychain read although GITLAB_TOKEN is set")
	}
	if h := e.calls("xcrun", "notarytool", "history", "--keychain-profile", "scrinium"); len(h) == 0 {
		t.Error("notarization profile not checked")
	}
	if len(e.gl.siteRequests()) == 0 {
		t.Error("download page not checked")
	}
}

// A candidate does not need a public GitHub repository, but checks it if it is.
func TestPublishCandidate(t *testing.T) {
	t.Parallel()
	const tag = "v1.2.0-rc.1"
	for name, private := range map[string]bool{"private GitHub": true, "public GitHub": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			e.gh.private = private
			r := e.ok("yes\n", "publish", "-version", "1.2.0-rc.1")

			if !strings.Contains(r.output(), "Publish v1.2.0-rc.1? [y/N]") || !strings.Contains(r.output(), "Accesso con passkey.") {
				t.Errorf("news or question missing%v", r)
			}
			if got := e.git("rev-parse", "HEAD"); got != e.base {
				t.Errorf("a candidate created a commit: %s", e.git("log", "-1", "--oneline"))
			}
			checkUploads(t, e, tag)
			checkOrder(t, e, tag)
			checkTag(t, e, tag)
			if n := len(e.gl.siteRequests()); n > 0 {
				t.Errorf("site requested %d times", n)
			}
			for _, file := range []string{"release.json", dmgName, windowsName} {
				if len(e.gl.seen(func(r request) bool {
					return r.path == "packages/generic/scrinium/"+tag+"/"+file && r.method == "GET" && r.afterSuccess && r.private == privateToken
				})) == 0 {
					t.Errorf("%s of the candidate not read with the token", file)
				}
			}
			downloads := e.gh.downloads()
			if slices.ContainsFunc(downloads, func(p string) bool { return strings.HasPrefix(p, "latest/") }) {
				t.Errorf("latest release requested: %v", downloads)
			}
			for _, file := range []string{dmgName, windowsName} {
				if !private && !slices.Contains(downloads, "download/"+tag+"/"+file) {
					t.Errorf("public %s not verified (read: %v)", file, downloads)
				}
			}
			said := slices.ContainsFunc(strings.Split(r.output(), "\n"), func(line string) bool {
				return (strings.Contains(line, "GitHub") || strings.Contains(line, e.gh.page())) && strings.Contains(line, "private")
			})
			if said != private {
				t.Errorf("says that GitHub is private: %v, want %v%v", said, private, r)
			}
		})
	}
}

func TestChangelogResult(t *testing.T) {
	t.Parallel()
	for name, tail := range map[string]string{"older versions": changelogTail, "first version": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			if tail == "" {
				e.commitPushed("CHANGELOG.md", changelogHead+unreleased+"\n"+entries)
			}
			before := today()
			e.ok("", "publish", "-yes", "-version", "1.2.0")
			got := e.read("CHANGELOG.md")
			// Blank lines around the new title are not specified; the rest is.
			middle, okHead := strings.CutPrefix(got, changelogHead+unreleased)
			middle, okTail := strings.CutSuffix(middle, entries+tail)
			title := strings.TrimSpace(middle)
			if !okHead || !okTail || (title != "## [1.2.0] - "+before && title != "## [1.2.0] - "+today()) {
				t.Errorf("CHANGELOG.md:\n%s", got)
			}
		})
	}
}

func TestPubliccodeResult(t *testing.T) {
	t.Parallel()
	const with = "# softwareVersion: \"0.0.1\" in un commento\nname: Demo\nsoftwareVersion: \"1.1.0\"   # versione\nreleaseDate: \"2026-10-01\"\n"
	for _, tc := range []struct{ name, before, want string }{
		{"values replaced", with + publiccodeWithout[strings.Index(publiccodeWithout, "platforms:"):],
			strings.NewReplacer(`"1.1.0"`, `"1.2.0"`, `"2026-10-01"`, `"DATE"`).Replace(with) + publiccodeWithout[strings.Index(publiccodeWithout, "platforms:"):]},
		{"unquoted values", "name: Demo\nreleaseDate: 2026-10-01\nurl: x\nsoftwareVersion: 1.1.0\n",
			"name: Demo\nreleaseDate: \"DATE\"\nurl: x\nsoftwareVersion: \"1.2.0\"\n"},
		{"keys added", publiccodeWithout, ""},
		{"one key added", "name: Demo # nome\nsoftwareVersion: \"1.1.0\"\nurl: x\n", ""},
		{"keys added without final newline", "name: Demo\nurl: x", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			if tc.before != publiccodeWithout {
				e.commitPushed("publiccode.yml", tc.before)
			}
			date := today()
			e.ok("", "publish", "-yes", "-version", "1.2.0")
			got := e.read("publiccode.yml")

			var doc map[string]any
			if err := yaml.Unmarshal([]byte(got), &doc); err != nil {
				t.Fatalf("not YAML: %v\n%s", err, got)
			}
			if d := doc["releaseDate"]; d != date && d != today() {
				t.Errorf("releaseDate = %v", d)
			} else {
				date = d.(string)
			}
			if doc["softwareVersion"] != "1.2.0" {
				t.Errorf("softwareVersion = %v", doc["softwareVersion"])
			}
			if tc.want != "" {
				if want := strings.ReplaceAll(tc.want, "DATE", date); got != want {
					t.Errorf("publiccode.yml:\n%s\nwant:\n%s", got, want)
				}
				return
			}
			// Where the keys go is not specified: without them, the file is the same.
			strip := func(s string) string {
				var rest []string
				for _, line := range strings.SplitAfter(s, "\n") {
					if !strings.HasPrefix(line, "softwareVersion:") && !strings.HasPrefix(line, "releaseDate:") {
						rest = append(rest, line)
					}
				}
				return strings.Join(rest, "")
			}
			g, w := strip(got), strip(tc.before)
			if !strings.HasSuffix(tc.before, "\n") {
				g = strings.TrimSuffix(g, "\n")
			}
			if g != w {
				t.Errorf("the rest of publiccode.yml changed:\n%s", got)
			}
			for _, line := range []string{`softwareVersion: "1.2.0"`, `releaseDate: "` + date + `"`} {
				if !strings.Contains("\n"+got, "\n"+line) {
					t.Errorf("missing %s in:\n%s", line, got)
				}
			}
		})
	}
}

func TestPreflightRefusals(t *testing.T) {
	t.Parallel()
	const final, candidate = "1.2.0", "1.2.0-rc.1"
	pipelines := func(list ...pipeline) func(*env) {
		return func(e *env) {
			for i := range list {
				if list[i].sha == "" {
					list[i].sha = e.base
				}
			}
			e.gl.mainPipelines = list
		}
	}
	other := strings.Repeat("1", 40)
	empty := changelogHead + unreleased + changelogTail
	for _, tc := range []struct {
		name, version string
		setup         func(*env)
	}{
		{"other branch", final, func(e *env) { e.git("switch", "-q", "-c", "lavoro") }},
		{"other branch, candidate", candidate, func(e *env) { e.git("switch", "-q", "-c", "lavoro") }},
		{"detached HEAD", final, func(e *env) { e.git("switch", "-q", "--detach") }},
		{"modified file", final, func(e *env) { e.write("README.md", "changed\n") }},
		{"modified file, candidate", candidate, func(e *env) { e.write("README.md", "changed\n") }},
		{"staged file", final, func(e *env) { e.write("README.md", "changed\n"); e.git("add", ".") }},
		{"new file", final, func(e *env) { e.write("nuovo.txt", "x\n") }},
		{"modified changelog", final, func(e *env) { e.write("CHANGELOG.md", e.read("CHANGELOG.md")+"\n") }},
		{"unpushed commit", final, func(e *env) { e.commit("feat: altro") }},
		{"unpushed commit, candidate", candidate, func(e *env) { e.commit("feat: altro") }},
		{"release commit of another version", final, func(e *env) { e.commit("chore: rilascio v1.1.9") }},
		{"two commits ahead", final, func(e *env) { e.commit("feat: altro"); e.commit("chore: rilascio v1.2.0") }},
		{"behind origin", final, func(e *env) {
			sha := e.commit("feat: altro")
			e.git("push", "-q", "origin", "main")
			e.git("reset", "-q", "--hard", "HEAD^")
			e.gl.mainPipelines = append(e.gl.mainPipelines, pipeline{"main", sha, "success", pipelineURL + "2"})
			e.clearEvents()
		}},
		{"no changelog entries", final, func(e *env) { e.commitPushed("CHANGELOG.md", empty) }},
		{"no changelog entries, candidate", candidate, func(e *env) { e.commitPushed("CHANGELOG.md", empty) }},
		{"only subtitles in the changelog", final, func(e *env) {
			e.commitPushed("CHANGELOG.md", changelogHead+unreleased+"\n### Aggiunto\n"+changelogTail)
		}},
		{"no token", final, func(e *env) { delete(e.vars, "GITLAB_TOKEN") }},
		{"invalid token", final, func(e *env) { e.vars["GITLAB_TOKEN"] = "expired" }},
		{"invalid token, candidate", candidate, func(e *env) { e.vars["GITLAB_TOKEN"] = "expired" }},
		{"unknown project", final, func(e *env) { e.vars["RELEASE_PROJECT"] = "acme/other" }},
		{"GitHub repository private or missing", final, func(e *env) { e.gh.private = true }},
		{"GitHub repository declared private", final, func(e *env) { e.gh.repoStatus = http.StatusOK }},
		{"GitHub not working", final, func(e *env) { e.gh.repoStatus = http.StatusInternalServerError }},
		{"no pipeline", final, pipelines()},
		{"failed pipeline", final, pipelines(pipeline{"main", "", "failed", pipelineURL + "1"})},
		{"failed pipeline, candidate", candidate, pipelines(pipeline{"main", "", "failed", pipelineURL + "1"})},
		{"running pipeline", final, pipelines(pipeline{"main", "", "running", pipelineURL + "1"})},
		{"last pipeline failed", final, pipelines(
			pipeline{"main", "", "failed", pipelineURL + "2"}, pipeline{"main", "", "success", pipelineURL + "1"})},
		{"pipeline of another commit", final, pipelines(pipeline{"main", other, "success", pipelineURL + "1"})},
		{"pipeline of another branch", final, pipelines(pipeline{"lavoro", "", "success", pipelineURL + "1"})},
		{"no certificate", final, func(e *env) {
			e.set("identities", "  1) "+other+" \"Apple Development: Someone (ZZ99ZZ99ZZ)\"\n     1 valid identities found\n")
		}},
		{"no certificate, candidate", candidate, func(e *env) { e.set("identities", "     0 valid identities found\n") }},
		{"two certificates", final, func(e *env) { e.set("identities", twoIdentities) }},
		{"notarization profile", final, func(e *env) { e.set("fail-notarytool", "") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			tc.setup(e)
			before := e.snapshot()
			r := e.fails("", "publish", "-yes", "-version", tc.version)
			e.untouched(before)
			if asked(r) {
				t.Errorf("asked before the checks%v", r)
			}
		})
	}
}

// Someone else pushed and the remote-tracking branch does not know yet. When
// this is noticed is not specified, but nothing may be released.
func TestPublishWithStaleTrackingBranch(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	old := e.base
	e.base = e.commit("feat: di un'altra persona")
	e.git("push", "-q", "origin", "main")
	e.git("reset", "-q", "--hard", old)
	e.git("update-ref", "refs/remotes/origin/main", old)
	e.fails("", "publish", "-yes", "-version", "1.2.0")
	e.notReleased("v1.2.0")
}

func TestConfirmation(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]string{
		"n": "n\n", "no": "no\n", "empty": "\n", "end of input": "", "other word": "ok\n", "longer word": "yesterday\n",
	} {
		for _, version := range []string{"1.2.0", "1.2.0-rc.1"} {
			t.Run(name+" "+version, func(t *testing.T) {
				t.Parallel()
				e := newEnv(t)
				before := e.snapshot()
				if r := e.fails(answer, "publish", "-version", version); !strings.Contains(r.output(), "Publish v"+version+"? [y/N]") {
					t.Errorf("no question%v", r)
				}
				e.untouched(before)
			})
		}
	}
	t.Run("yes", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t)
		e.ok("yes\n", "publish", "-version", "1.2.0")
		checkTag(t, e, "v1.2.0")
	})
	t.Run("-yes", func(t *testing.T) {
		t.Parallel()
		for _, version := range []string{"1.2.0-rc.1", "1.2.0"} {
			e := newEnv(t)
			if r := e.ok("", "publish", "-version", version, "-yes"); asked(r) {
				t.Errorf("-yes still asks%v", r)
			}
			checkTag(t, e, "v"+version)
		}
	})
}

func TestCredentialsFromKeychain(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	delete(e.vars, "GITLAB_TOKEN")
	e.set("keychain", privateToken+"\n")
	e.ok("", "publish", "-yes", "-version", "1.2.0-rc.1")
	calls := e.calls("security", "find-generic-password")
	if len(calls) == 0 || !slices.Equal(calls[0][2:], []string{"-s", "scrinium-gitlab-release", "-w"}) {
		t.Errorf("keychain calls = %q", calls)
	}
	if len(e.calls("security", "find-identity", "-v", "-p", "codesigning")) == 0 {
		t.Error("certificates not listed")
	}
}

func TestChosenIdentityAndProfile(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.set("identities", twoIdentities)
	e.vars["SIGN_IDENTITY"] = secondIdentity
	e.vars["NOTARY_PROFILE"] = "altro"
	e.ok("", "publish", "-yes", "-version", "1.2.0-rc.1")
	checkMake(t, e, "v1.2.0-rc.1", "altro", secondIdentity)
	if len(e.calls("xcrun", "notarytool", "history", "--keychain-profile", "altro")) == 0 {
		t.Error("the chosen profile was not checked")
	}
}
