package release_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	identity     = "Developer ID Application: Acme Srl (AB12CD34EF)"
	identityHash = "0123456789ABCDEF0123456789ABCDEF01234567"
	oneIdentity  = "  1) FEDCBA9876543210FEDCBA9876543210FEDCBA98 \"Apple Development: Someone (ZZ99ZZ99ZZ)\"\n" +
		"  2) " + identityHash + " \"" + identity + "\"\n     2 valid identities found\n"
	secondIdentity = "Developer ID Application: Other Srl (GH56IJ78KL)"
	twoIdentities  = "  1) " + identityHash + " \"" + identity + "\"\n" +
		"  2) 89ABCDEF0123456789ABCDEF0123456789ABCDEF \"" + secondIdentity + "\"\n     2 valid identities found\n"

	changelogHead = "# Changelog\n\nFormato: [Keep a Changelog](https://keepachangelog.com/it/1.1.0/).\n\n"
	unreleased    = "## [Non rilasciato]\n"
	entries       = "### Aggiunto\n- Stampa dei tagliandi (SCR-1),\n  su più righe.\n- Accesso con passkey.\n\n### Corretto\n- Un errore con `## [titolo]` nel testo.\n"
	changelogTail = "\n## [1.1.0] - 2026-10-01\n\n### Aggiunto\n- Voce vecchia con spazi finali.  \n\n\n- Altra voce vecchia.\n"

	// No version keys at the top level, only decoys.
	publiccodeWithout = "# Metadati, con un commento.\npubliccodeYmlVersion: \"0\"\n\nname: Demo   # nome\nplatforms:\n  - mac\n\n" +
		"extra:\n  softwareVersion: \"9.9.9\"\n  releaseDate: \"2001-01-01\"\ndescription:\n  it:\n    longDescription: >-\n" +
		"      Testo che cita\n      softwareVersion: \"8.8.8\"\n\n\n      e finisce qui.\n"
)

// env is one isolated world: repository, bare origin, bare GitHub, stubs, fake servers.
type env struct {
	t                         *testing.T
	root, repo, origin, state string
	github                    string            // bare repository behind RELEASE_GITHUB_GIT
	vars                      map[string]string // environment of the command
	gl                        *fakeGitLab
	gh                        *fakeGitHub
	base                      string // first commit, on main and on origin
}

func today() string { return time.Now().UTC().Format(time.DateOnly) }

func newEnv(t *testing.T) *env {
	t.Helper()
	root := t.TempDir()
	e := &env{
		t: t, root: root,
		repo: filepath.Join(root, "repo"), origin: filepath.Join(root, "origin.git"), state: filepath.Join(root, "state"),
		github: filepath.Join(root, "github.git"),
	}
	bin, home, tmp := filepath.Join(root, "bin"), filepath.Join(root, "home"), filepath.Join(root, "tmp")
	for _, d := range []string{e.repo, e.state, bin, home, tmp} {
		e.must(os.Mkdir(d, 0o755))
	}
	for _, name := range []string{"git", "make", "security", "xcrun", "spctl"} {
		e.must(os.Symlink(filepath.Join(scriptsDir, "stub"), filepath.Join(bin, name)))
	}
	e.set("identities", oneIdentity)
	e.set("events", "")

	// Built from scratch: nothing of the user's environment gets in, and a
	// dead proxy stops any request that is not for this machine.
	e.vars = map[string]string{
		"PATH": bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME": home, "TMPDIR": tmp, "TZ": "UTC", "LC_ALL": "C",
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_TERMINAL_PROMPT": "0", "GIT_EDITOR": "false",
		"HTTP_PROXY": "http://127.0.0.1:1", "HTTPS_PROXY": "http://127.0.0.1:1",
	}

	e.git("init", "-q", "-b", "main")
	for _, kv := range [][2]string{
		{"user.name", "Release Test"}, {"user.email", "release@example.invalid"},
		{"commit.gpgsign", "false"}, {"tag.gpgsign", "false"},
	} {
		e.git("config", kv[0], kv[1])
	}
	e.write("CHANGELOG.md", changelogHead+unreleased+"\n"+entries+changelogTail)
	e.write("publiccode.yml", publiccodeWithout)
	e.write("README.md", "demo\n")
	e.write(".gitignore", "/desktop/build/bin/\n")
	e.git("add", ".")
	e.git("commit", "-q", "-m", "feat: inizio")
	for _, bare := range []string{e.origin, e.github} {
		e.git("init", "-q", "--bare", "-b", "main", bare)
		for _, hook := range []string{"pre-receive", "update"} {
			dst := filepath.Join(bare, "hooks", hook)
			e.must(os.MkdirAll(filepath.Dir(dst), 0o755))
			e.must(os.Symlink(filepath.Join(scriptsDir, hook), dst))
		}
		e.must(os.Symlink(filepath.Join(e.state, "events"), filepath.Join(bare, "events")))
	}
	e.git("remote", "add", "origin", e.origin)
	e.git("push", "-q", "-u", "origin", "main")
	e.remoteTag("v1.1.0")
	e.base = e.git("rev-parse", "HEAD")

	e.gl, e.gh = newFakeGitLab(t, e), newFakeGitHub(t, e)
	e.gl.mainPipelines = []pipeline{{"main", e.base, "success", pipelineURL + "1"}}
	for k, v := range map[string]string{
		"RELEASE_GITLAB_API": e.gl.api(), "RELEASE_PROJECT": projectPath, "RELEASE_SITE": e.gl.site(),
		"RELEASE_POLL": "10ms", "RELEASE_TIMEOUT": "30s", "GITLAB_TOKEN": privateToken,
		"RELEASE_GITHUB": e.gh.page(), "RELEASE_GITHUB_API": e.gh.api(), "RELEASE_GITHUB_GIT": e.github, "GITHUB_TOKEN": githubToken,
	} {
		e.vars[k] = v
	}
	e.clearEvents()
	return e
}

func (e *env) must(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) environ() []string {
	var out []string
	for k, v := range e.vars {
		out = append(out, k+"="+v)
	}
	return out
}

func (e *env) gitTry(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = e.repo, e.environ()
	out, err := cmd.CombinedOutput()
	return strings.TrimRight(string(out), "\n"), err
}

func (e *env) git(args ...string) string {
	e.t.Helper()
	out, err := e.gitTry(args...)
	if err != nil {
		e.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

// originRef resolves a ref of the bare origin to its commit, or "".
func (e *env) originRef(ref string) string { return bareRef(e.origin, ref) }

func bareRef(repo, ref string) string {
	out, err := exec.Command("git", "--git-dir="+repo, "rev-parse", "-q", "--verify", ref+"^{commit}").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// bareRefs lists the refs of a bare repository with their objects.
func (e *env) bareRefs(repo string) string {
	e.t.Helper()
	out, err := exec.Command("git", "--git-dir="+repo, "for-each-ref", "--format=%(refname) %(objectname)").Output()
	e.must(err)
	return strings.TrimSpace(string(out))
}

// remoteTag creates an annotated tag on HEAD that exists only on origin.
func (e *env) remoteTag(name string) {
	e.t.Helper()
	e.git("tag", "-a", "-m", name, name)
	e.git("push", "-q", "origin", "refs/tags/"+name)
	e.git("tag", "-d", name)
}

// commit records an empty commit on the current branch.
func (e *env) commit(subject string) string {
	e.t.Helper()
	e.git("commit", "-q", "--allow-empty", "-m", subject)
	return e.git("rev-parse", "HEAD")
}

func (e *env) write(name, content string) {
	e.t.Helper()
	e.must(os.WriteFile(filepath.Join(e.repo, name), []byte(content), 0o644))
}

func (e *env) read(name string) string {
	e.t.Helper()
	b, err := os.ReadFile(filepath.Join(e.repo, name))
	e.must(err)
	return string(b)
}

// commitPushed replaces a file on main, pushed and with a green pipeline.
func (e *env) commitPushed(name, content string) {
	e.t.Helper()
	e.write(name, content)
	e.git("commit", "-q", "-am", "docs: "+name)
	e.git("push", "-q", "origin", "main")
	e.base = e.git("rev-parse", "HEAD")
	e.gl.mainPipelines = []pipeline{{"main", e.base, "success", pipelineURL + "1"}}
	e.clearEvents()
}

// set and unset change the stubs' state files.
func (e *env) set(name, content string) {
	e.t.Helper()
	e.must(os.WriteFile(filepath.Join(e.state, name), []byte(content), 0o644))
}

func (e *env) unset(name string) {
	e.t.Helper()
	e.must(os.Remove(filepath.Join(e.state, name)))
}

// reject makes a bare repository refuse updates of one ref ("" accepts all again).
func (e *env) reject(repo, ref string) {
	e.t.Helper()
	e.must(os.WriteFile(filepath.Join(repo, "reject"), []byte(ref), 0o644))
}

// events are the calls to the stubs, the HTTP requests and the pushes, in order.
func (e *env) events() [][]string {
	e.t.Helper()
	b, err := os.ReadFile(filepath.Join(e.state, "events"))
	e.must(err)
	var out [][]string
	for _, rec := range strings.Split(string(b), "\x1e") {
		if rec != "" {
			out = append(out, strings.Split(rec, "\x1f"))
		}
	}
	return out
}

func (e *env) clearEvents() { e.t.Helper(); e.set("events", "") }

func (e *env) logEvent(fields ...string) {
	f, err := os.OpenFile(filepath.Join(e.state, "events"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		e.t.Error(err)
		return
	}
	defer f.Close()
	if _, err := f.WriteString(strings.Join(fields, "\x1f") + "\x1e"); err != nil {
		e.t.Error(err)
	}
}

// calls returns the events that start with the given fields.
func (e *env) calls(prefix ...string) [][]string {
	e.t.Helper()
	var out [][]string
	for _, ev := range e.events() {
		if len(ev) >= len(prefix) && slices.Equal(ev[:len(prefix)], prefix) {
			out = append(out, ev)
		}
	}
	return out
}

type result struct {
	code           int
	stdout, stderr string
	elapsed        time.Duration
}

func (r result) output() string { return r.stdout + r.stderr }

func (r result) String() string {
	return "\n--- stdout\n" + r.stdout + "\n--- stderr\n" + r.stderr
}

// run executes the command in the repository; an empty stdin is an immediate EOF.
// On every run it checks that the tokens did not leak.
func (e *env) run(stdin string, args ...string) result {
	e.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, releaseBin, args...)
	cmd.Dir, cmd.Env = e.repo, e.environ()
	cmd.WaitDelay = time.Second
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	e.gl.sync()
	e.gh.sync()
	start := time.Now()
	err := cmd.Run()
	e.gl.sync()
	e.gh.sync()
	r := result{stdout: stdout.String(), stderr: stderr.String(), elapsed: time.Since(start)}
	if ctx.Err() != nil {
		e.t.Fatalf("release %v did not finish%v", args, r)
	}
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
		r.code = exit.ExitCode()
	} else if err != nil {
		e.t.Fatal(err)
	}
	for _, token := range []string{privateToken, jobToken, githubToken, githubBasic} {
		if strings.Contains(r.output(), token) {
			e.t.Errorf("the output contains the token%v", r)
		}
		for _, ev := range e.events() {
			if strings.Contains(strings.Join(ev, " "), token) {
				e.t.Errorf("a process got the token as an argument: %q", ev)
			}
		}
	}
	return r
}

func (e *env) ok(stdin string, args ...string) result {
	e.t.Helper()
	r := e.run(stdin, args...)
	if r.code != 0 {
		e.t.Fatalf("release %v: exit code %d%v", args, r.code, r)
	}
	return r
}

// fails runs the command and wants an error, reported as section 3 says.
func (e *env) fails(stdin string, args ...string) result {
	e.t.Helper()
	r := e.run(stdin, args...)
	if r.code == 0 {
		e.t.Fatalf("release %v succeeded, want an error%v", args, r)
	}
	if !strings.Contains(r.stderr, "release: ") {
		e.t.Errorf("stderr has no \"release: \" message%v", r)
	}
	e.t.Logf("refused with: %s", strings.TrimSpace(r.stderr)) // the reason, with -v
	return r
}

// snapshot captures what a refused release must leave alone. Remote-tracking
// refs and tags are out: the command may fetch.
func (e *env) snapshot() string {
	e.t.Helper()
	head, _ := e.gitTry("symbolic-ref", "-q", "HEAD")
	return strings.Join([]string{
		head, e.git("rev-parse", "HEAD"), e.git("for-each-ref", "refs/heads"), e.git("status", "--porcelain"),
		e.git("diff", "HEAD"), e.read("CHANGELOG.md"), e.read("publiccode.yml"), e.bareRefs(e.origin), e.bareRefs(e.github),
	}, "\n====\n")
}

// untouched checks that nothing was changed, built, uploaded or pushed.
func (e *env) untouched(before string) {
	e.t.Helper()
	if after := e.snapshot(); after != before {
		e.t.Errorf("repository or origin changed\n--- before\n%s\n--- after\n%s", before, after)
	}
	if up := e.gl.uploads(); len(up) > 0 {
		e.t.Errorf("files uploaded: %v", up)
	}
	if n := len(e.calls("make")); n > 0 {
		e.t.Errorf("make was run %d times", n)
	}
	if p := append(e.calls("push"), e.calls("push-github")...); len(p) > 0 {
		e.t.Errorf("pushed: %v", p)
	}
	if w := e.gh.writes(); len(w) > 0 {
		e.t.Errorf("written to GitHub: %+v", w)
	}
}

// notReleased checks that neither the tag nor main moved on origin.
func (e *env) notReleased(tag string) {
	e.t.Helper()
	if e.originRef("refs/tags/"+tag) != "" {
		e.t.Errorf("tag %s is on origin", tag)
	}
	if got := e.originRef("refs/heads/main"); got != e.base {
		e.t.Errorf("origin main moved from %s to %s", e.base, got)
	}
}

const question = "[y/N]"

func asked(r result) bool { return strings.Contains(r.output(), question) }
