package release_test

import (
	"slices"
	"testing"
)

// A failure before the push leaves nothing out; the same command, with no
// answer available, then finishes from the commit already made.
func TestDMGFailureAndResume(t *testing.T) {
	t.Parallel()
	for _, failure := range []string{"fail-make", "fail-stapler", "fail-spctl"} {
		t.Run(failure, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			e.set(failure, "")
			e.fails("y\n", "publish", "-version", "1.2.0")
			e.notReleased("v1.2.0")
			if up := e.gl.uploads(); len(up) > 0 {
				t.Errorf("uploaded a bad DMG: %v", up)
			}
			commit := e.git("rev-parse", "HEAD")
			if commit == e.base {
				t.Fatal("no release commit after the failure")
			}

			e.unset(failure)
			e.clearEvents()
			if r := e.ok("", "publish", "-version", "1.2.0"); asked(r) {
				t.Errorf("asked again%v", r)
			}
			if got := e.git("rev-parse", "HEAD"); got != commit {
				t.Errorf("HEAD = %s, want the first release commit %s", got, commit)
			}
			checkUploads(t, e, "v1.2.0")
			checkTag(t, e, "v1.2.0")
		})
	}
}

func TestDMGFailureCandidate(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.set("fail-make", "")
	before := e.snapshot()
	e.fails("y\n", "publish", "-version", "1.2.0-rc.1")
	if e.snapshot() != before {
		t.Error("a failed candidate changed the repository")
	}
	e.unset("fail-make")
	e.ok("y\n", "publish", "-version", "1.2.0-rc.1")
	checkTag(t, e, "v1.2.0-rc.1")
}

// An incomplete upload has no commit marker, so its DMG is not reused.
func TestUploadFailureAndResume(t *testing.T) {
	t.Parallel()
	for _, name := range []string{dmgName, dmgName + ".sha256", dmgName + ".commit"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			e.gl.failPut = name
			e.fails("", "publish", "-yes", "-version", "1.2.0")
			e.notReleased("v1.2.0")
			if _, ok := e.gl.file("v1.2.0/" + dmgName + ".commit"); ok {
				t.Error("incomplete upload marked as complete")
			}
			e.gl.failPut = ""
			e.clearEvents()
			e.ok("", "publish", "-version", "1.2.0")
			if n := len(e.calls("make")); n != 1 {
				t.Errorf("make run %d times, want 1", n)
			}
			checkTag(t, e, "v1.2.0")
		})
	}
}

// Whichever ref origin refuses, neither arrives; the uploaded DMG is reused.
func TestAtomicPushAndReuse(t *testing.T) {
	t.Parallel()
	for _, ref := range []string{"refs/tags/v1.2.0", "refs/heads/main"} {
		t.Run(ref, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			e.reject(e.origin, ref)
			e.fails("", "publish", "-yes", "-version", "1.2.0")
			e.notReleased("v1.2.0")
			checkUploads(t, e, "v1.2.0")

			e.reject(e.origin, "")
			e.clearEvents()
			if r := e.ok("", "publish", "-version", "1.2.0"); asked(r) {
				t.Errorf("asked again%v", r)
			}
			if n := len(e.calls("make")); n > 0 {
				t.Error("DMG rebuilt")
			}
			checkUploads(t, e, "v1.2.0") // still only the first three
			checkTag(t, e, "v1.2.0")
		})
	}
}

func TestReuseDependsOnCommit(t *testing.T) {
	t.Parallel()
	const tag = "v1.2.0-rc.1"
	t.Run("same commit", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t)
		e.gl.seedDMG(tag, e.base)
		e.ok("", "publish", "-yes", "-version", tag)
		if n := len(e.calls("make")); n > 0 || len(e.gl.uploads()) > 0 {
			t.Errorf("make run %d times, uploads %v", n, e.gl.uploads())
		}
		checkTag(t, e, tag)
	})
	t.Run("other commit", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t)
		e.gl.seedDMG(tag, "1111111111111111111111111111111111111111")
		e.ok("", "publish", "-yes", "-version", tag)
		checkUploads(t, e, tag)
		checkTag(t, e, tag)
	})
}

func TestLocalTag(t *testing.T) {
	t.Parallel()
	const tag = "v1.2.0-rc.1"
	t.Run("on HEAD", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t)
		e.git("tag", "-a", "-m", "already here", tag)
		object := e.git("rev-parse", "refs/tags/"+tag)
		e.ok("", "publish", "-yes", "-version", tag)
		checkTag(t, e, tag)
		if got := e.git("--git-dir="+e.origin, "rev-parse", "refs/tags/"+tag); got != object {
			t.Error("the existing tag was not reused")
		}
	})
	t.Run("elsewhere", func(t *testing.T) {
		t.Parallel()
		e := newEnv(t)
		e.git("tag", "-a", "-m", "old attempt", tag)
		e.commitPushed("README.md", "after the tag\n")
		e.fails("", "publish", "-yes", "-version", tag)
		e.notReleased(tag)
	})
}

// Once the tag is on origin only waiting and verification are left, whatever
// the state of the working copy.
func TestResumeAfterPush(t *testing.T) {
	t.Parallel()
	for _, version := range []string{"1.2.0", "1.2.0-rc.1"} {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			tag := "v" + version
			e.vars["RELEASE_TIMEOUT"] = "300ms"
			e.gl.tagStatuses = []string{"running"}
			e.fails("", "publish", "-yes", "-version", version)
			if e.originRef("refs/tags/"+tag) == "" {
				t.Fatal("the tag did not reach origin")
			}

			e.vars["RELEASE_TIMEOUT"] = "30s"
			e.gl.tagStatuses = []string{"running", "success"}
			e.gl.polls = 0
			e.gl.mainPipelines = nil
			e.git("tag", "-d", tag)
			e.git("switch", "-q", "-c", "lavoro")
			e.write("nuovo.txt", "x\n")
			e.set("identities", "     0 valid identities found\n")
			e.set("fail-make", "")
			e.set("fail-notarytool", "")
			e.clearEvents()
			uploads := e.gl.uploads()
			before := e.snapshot()
			if r := e.ok("", "publish", "-version", version); asked(r) {
				t.Errorf("asked again%v", r)
			}
			if e.snapshot() != before {
				t.Error("the repository changed")
			}
			if n := len(e.calls("make")) + len(e.calls("push")); n > 0 || !slices.Equal(e.gl.uploads(), uploads) {
				t.Errorf("work repeated: %q", e.events())
			}
			if e.gl.release != tag {
				t.Error("the command did not wait for the pipeline")
			}
		})
	}
}
