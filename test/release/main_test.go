// Package release_test exercises the release command (tools/release) from the
// outside, following docs/specs/rilascio.md. Git is real; GitLab, GitHub, the
// site and the macOS tools are fakes, so it runs on any Unix and never leaves the machine.
package release_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var (
	releaseBin string // the command under test
	scriptsDir string // stub and hook scripts, shared through symlinks
	realGit    string
)

// stubScript stands in for git, make, security, xcrun and spctl: it is reached
// through a symlink in <env>/bin and keeps its state in <env>/state. Every call
// is appended to state/events (fields split by US, records ended by RS).
const stubScript = `#!/bin/sh
name=${0##*/}
state=${0%/*}/../state
{ printf '%s' "$name"; for a in "$@"; do printf '\037%s' "$a"; done; printf '\036'; } >> "$state/events"
case "$name" in
git) exec 'REAL_GIT' "$@" ;;
make)
	if [ -e "$state/fail-make" ]; then echo 'make: *** [dmg] Error 1' >&2; exit 2; fi
	version=
	for a in "$@"; do case "$a" in VERSION=*) version=${a#VERSION=} ;; esac; done
	n=$(cat "$state/builds" 2>/dev/null || echo 0)
	n=$((n + 1))
	echo "$n" > "$state/builds"
	mkdir -p desktop/build/bin
	printf 'dmg %s, build %s\n' "$version" "$n" > "desktop/build/bin/Scrinium-$version-universal.dmg"
	;;
security)
	case "$1" in
	find-generic-password)
		if [ ! -e "$state/keychain" ]; then echo 'security: item not found in the keychain' >&2; exit 44; fi
		cat "$state/keychain" ;;
	find-identity) cat "$state/identities" ;;
	*) exit 1 ;;
	esac ;;
xcrun)
	if [ -e "$state/fail-$1" ]; then echo "$1: failed" >&2; exit 65; fi ;;
spctl)
	if [ -e "$state/fail-spctl" ]; then echo 'rejected' >&2; exit 3; fi ;;
*) exit 127 ;;
esac
`

// preReceiveHook logs each push as one event: "push" on origin, "push-github" on GitHub.
const preReceiveHook = `#!/bin/sh
case "$(pwd)" in */github.git) name=push-github ;; *) name=push ;; esac
{ printf '%s' "$name"; while read -r old new ref; do printf '\037%s' "$ref"; done; printf '\036'; } >> events
`

// updateHook refuses the refs listed in the "reject" file of the bare repository.
const updateHook = `#!/bin/sh
if [ -e reject ] && [ "$(cat reject)" = "$1" ]; then echo "refused $1" >&2; exit 1; fi
exit 0
`

func TestMain(m *testing.M) {
	if runtime.GOOS == "windows" {
		fmt.Println("release tests need a Unix shell: skipped")
		os.Exit(0)
	}
	os.Exit(runAll(m))
}

func runAll(m *testing.M) int {
	fail := func(err error) int {
		fmt.Fprintln(os.Stderr, "release tests setup:", err)
		return 1
	}
	dir, err := os.MkdirTemp("", "release-test-")
	if err != nil {
		return fail(err)
	}
	defer os.RemoveAll(dir)

	if realGit, err = exec.LookPath("git"); err != nil {
		return fail(err)
	}
	// Written once, before any fork: writing an executable while other
	// goroutines fork can end in ETXTBSY on Linux.
	scriptsDir = filepath.Join(dir, "scripts")
	if err := os.Mkdir(scriptsDir, 0o755); err != nil {
		return fail(err)
	}
	for name, body := range map[string]string{
		"stub":        strings.Replace(stubScript, "REAL_GIT", realGit, 1),
		"pre-receive": preReceiveHook,
		"update":      updateHook,
	} {
		if err := os.WriteFile(filepath.Join(scriptsDir, name), []byte(body), 0o755); err != nil {
			return fail(err)
		}
	}

	releaseBin = filepath.Join(dir, "release")
	build := exec.Command("go", "build", "-o", releaseBin, "./tools/release")
	build.Dir = filepath.Join("..", "..")
	if out, err := build.CombinedOutput(); err != nil {
		return fail(fmt.Errorf("go build ./tools/release: %w\n%s", err, out))
	}
	return m.Run()
}
