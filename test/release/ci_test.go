package release_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	releaseDay = "2027-01-15"
	released   = changelogHead + unreleased + "\n## [1.2.0] - " + releaseDay + "\n\n" + entries + changelogTail
	publicNow  = "name: Demo\nsoftwareVersion: \"1.2.0\"\nreleaseDate: \"" + releaseDay + "\"\n"
)

// newCIEnv is a tag pipeline job: files as released, CI variables, no
// PRIVATE-TOKEN.
func newCIEnv(t *testing.T, tag string) *env {
	t.Helper()
	e := newEnv(t)
	if !strings.Contains(tag, "-") {
		e.write("CHANGELOG.md", released)
		e.write("publiccode.yml", publicNow)
		e.git("commit", "-q", "-am", "chore: rilascio "+tag)
	}
	delete(e.vars, "GITLAB_TOKEN")
	e.vars["RELEASE_GITLAB_API"] = "http://127.0.0.1:1"
	e.vars["CI_API_V4_URL"] = e.gl.api()
	e.vars["CI_PROJECT_ID"] = projectID
	e.vars["CI_COMMIT_SHA"] = e.git("rev-parse", "HEAD")
	e.vars["CI_JOB_TOKEN"] = jobToken
	e.gl.seedDMG(tag, e.vars["CI_COMMIT_SHA"])
	return e
}

func readOne(t *testing.T, dir, pattern string) string {
	t.Helper()
	names, _ := filepath.Glob(filepath.Join(dir, pattern))
	if len(names) != 1 {
		t.Fatalf("%s in the output directory: %v, want one", pattern, names)
	}
	b, err := os.ReadFile(names[0])
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCheck(t *testing.T) {
	t.Parallel()
	for _, tag := range []string{"v1.2.0", "v1.2.0-rc.1"} {
		t.Run(tag, func(t *testing.T) {
			t.Parallel()
			e := newCIEnv(t, tag)
			out := t.TempDir()
			e.ok("", "check", "-tag", tag, "-out", out)
			dmg, _ := e.gl.file(tag + "/" + dmgName)
			if got := readOne(t, out, "*.dmg"); got != string(dmg) {
				t.Errorf("DMG = %q", got)
			}
			if got := readOne(t, out, "*.dmg.sha256"); strings.TrimSpace(got) != sum(dmg)+"  "+dmgName {
				t.Errorf("checksum file = %q", got)
			}
			if bad := e.gl.seen(func(r request) bool { return r.job != jobToken || r.private != "" || r.method != "GET" }); len(bad) > 0 {
				t.Errorf("requests without JOB-TOKEN, or not GET: %+v", bad)
			}
		})
	}
}

func TestCheckFailures(t *testing.T) {
	t.Parallel()
	const final, candidate = "v1.2.0", "v1.2.0-rc.1"
	replace := func(file, old, new string) func(*env) {
		return func(e *env) {
			before := e.read(file)
			if !strings.Contains(before, old) {
				e.t.Fatalf("%q not in %s", old, file)
			}
			e.write(file, strings.Replace(before, old, new, 1))
		}
	}
	drop := func(tag, suffix string) func(*env) {
		return func(e *env) { delete(e.gl.files, tag+"/"+dmgName+suffix) }
	}
	for _, tc := range []struct {
		name, tag string
		setup     func(*env)
	}{
		{"other softwareVersion", final, replace("publiccode.yml", `"1.2.0"`, `"1.1.0"`)},
		{"no softwareVersion", final, replace("publiccode.yml", "softwareVersion: \"1.2.0\"\n", "")},
		{"other releaseDate", final, replace("publiccode.yml", releaseDay, "2027-01-16")},
		{"no releaseDate", final, replace("publiccode.yml", "releaseDate: \""+releaseDay+"\"\n", "")},
		{"no changelog section", final, replace("CHANGELOG.md", "## [1.2.0] - "+releaseDay+"\n\n", "")},
		{"empty changelog section", final, replace("CHANGELOG.md", entries, "")},
		{"no entries, candidate", candidate, replace("CHANGELOG.md", entries, "")},
		{"no DMG", final, drop(final, "")},
		{"no checksum", final, drop(final, ".sha256")},
		{"no commit marker", final, drop(final, ".commit")},
		{"no DMG, candidate", candidate, drop(candidate, "")},
		{"no commit marker, candidate", candidate, drop(candidate, ".commit")},
		{"DMG of another commit", final, func(e *env) { e.gl.seedDMG(final, strings.Repeat("1", 40)) }},
		{"DMG of another commit, candidate", candidate, func(e *env) { e.gl.seedDMG(candidate, strings.Repeat("1", 40)) }},
		{"wrong checksum", final, func(e *env) { e.gl.files[final+"/"+dmgName] = []byte("tampered") }},
		{"wrong checksum, candidate", candidate, func(e *env) { e.gl.files[candidate+"/"+dmgName] = []byte("tampered") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newCIEnv(t, tc.tag)
			tc.setup(e)
			e.fails("", "check", "-tag", tc.tag, "-out", t.TempDir())
		})
	}
}

func TestCheckRejectsInvalidTags(t *testing.T) {
	t.Parallel()
	e := newCIEnv(t, "v1.2.0")
	for _, v := range invalidVersions {
		if r := e.run("", "check", "-tag=v"+v, "-out", t.TempDir()); r.code == 0 {
			t.Errorf("tag %q accepted%v", "v"+v, r)
		}
	}
}

func TestBundle(t *testing.T) {
	t.Parallel()
	const url = "https://github.invalid/acme/demo/releases/download/vX"
	for _, tc := range []struct{ tag, version, date string }{
		{"v1.2.0", "1.2.0", releaseDay},
		{"v1.2.0-rc.1", "1.2.0-rc.1", ""},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			t.Parallel()
			e := newCIEnv(t, tc.tag)
			in, out := t.TempDir(), t.TempDir()
			windows, macos := filepath.Join(in, "Setup-prova.exe"), filepath.Join(in, "Demo.dmg")
			e.must(os.WriteFile(windows, []byte("windows"), 0o644))
			e.must(os.WriteFile(macos, []byte("macos dmg"), 0o644))
			day := today()
			e.ok("", "bundle", "-tag", tc.tag, "-windows", windows, "-macos", macos, "-package-url", url, "-out", out)

			if got := readOne(t, out, "release-notes.md"); strings.TrimSpace(got) != strings.TrimSpace(entries) {
				t.Errorf("notes:\n%s\nwant:\n%s", got, entries)
			}
			var got map[string]any
			if err := json.Unmarshal([]byte(readOne(t, out, "release.json")), &got); err != nil {
				t.Fatal(err)
			}
			if tc.date == "" { // today, even if midnight went by
				tc.date = day
				if got["date"] == today() {
					tc.date = today()
				}
			}
			want := map[string]any{
				"version": tc.version, "date": tc.date,
				"packages": map[string]any{
					"windows": map[string]any{"url": url + "/Setup-prova.exe", "size": 7.0, "sha256": sum([]byte("windows"))},
					"macos":   map[string]any{"url": url + "/Demo.dmg", "size": 9.0, "sha256": sum([]byte("macos dmg"))},
					"server":  map[string]any{"url": nil, "size": nil, "sha256": nil},
				},
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("release.json = %v\nwant %v", got, want)
			}
		})
	}
}

func TestBundleFailures(t *testing.T) {
	t.Parallel()
	e := newCIEnv(t, "v1.2.0")
	file := filepath.Join(t.TempDir(), "file")
	e.must(os.WriteFile(file, []byte("x"), 0o644))
	missing := file + "-missing"
	for name, args := range map[string][]string{
		"invalid tag": {"-tag", "v1.2", "-windows", file, "-macos", file},
		"no windows":  {"-tag", "v1.2.0", "-windows", missing, "-macos", file},
		"no macos":    {"-tag", "v1.2.0", "-windows", file, "-macos", missing},
	} {
		t.Run(name, func(t *testing.T) {
			e.t = t
			e.fails("", append([]string{"bundle", "-package-url", "https://x.invalid", "-out", t.TempDir()}, args...)...)
		})
	}
}

func TestUnknownSubcommand(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	before := e.snapshot()
	e.fails("", "pubblica")
	e.fails("")
	e.untouched(before)
}
