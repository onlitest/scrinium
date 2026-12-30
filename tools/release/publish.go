package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

type publisher struct {
	v             version
	yes           bool
	gitlab        gitlab
	github        github
	site          string
	poll, timeout time.Duration
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func newPublisher(v version, yes bool) (*publisher, error) {
	p := &publisher{v: v, yes: yes, github: publicGitHub(), site: env("RELEASE_SITE", "https://scrinium.onlitest.it/scarica/")}
	p.gitlab = gitlab{
		api:     strings.TrimRight(env("RELEASE_GITLAB_API", "https://gitlab.com/api/v4"), "/"),
		project: url.PathEscape(env("RELEASE_PROJECT", "onlitest/scrinium/scrinium")),
		header:  "PRIVATE-TOKEN",
	}
	var err error
	if p.poll, err = time.ParseDuration(env("RELEASE_POLL", "30s")); err != nil {
		return nil, fmt.Errorf("RELEASE_POLL: %w", err)
	}
	if p.timeout, err = time.ParseDuration(env("RELEASE_TIMEOUT", "2h")); err != nil {
		return nil, fmt.Errorf("RELEASE_TIMEOUT: %w", err)
	}
	return p, nil
}

func say(format string, args ...any) { fmt.Printf(format+"\n", args...) }

// publish can be repeated after an interruption: each step first looks at what
// is already done, on this computer and on GitLab.
func publish(ctx context.Context, v version, yes bool) error {
	p, err := newPublisher(v, yes)
	if err != nil {
		return err
	}
	tags, err := remoteTags(ctx)
	if err != nil {
		return err
	}
	commit, pushed := tags[v]
	if pushed {
		say("%s is already on GitLab: waiting for its release", v.tag())
		if err := p.authenticate(ctx); err != nil {
			return err
		}
	} else if commit, err = p.pushTag(ctx, tags); err != nil {
		return err
	}
	if err := p.waitPipeline(ctx, commit); err != nil {
		return err
	}
	return p.verify(ctx)
}

// pushTag does everything that happens on this computer. Nothing is public
// until its last step.
func (p *publisher) pushTag(ctx context.Context, tags map[version]string) (string, error) {
	prepared, sign, err := p.preflight(ctx, tags)
	if err != nil {
		return "", err
	}
	if prepared {
		say("Resuming the release of %s", p.v.tag())
	} else if err := p.prepare(ctx); err != nil {
		return "", err
	}
	commit, err := git(ctx, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}

	done, err := uploadedCommit(ctx, p.gitlab, p.v)
	if err != nil {
		return "", err
	}
	if done == commit {
		say("The macOS app of this commit is already on GitLab")
	} else {
		say("Building the macOS app")
		dmg, err := buildDMG(ctx, p.v, sign)
		if err != nil {
			return "", err
		}
		say("Uploading the macOS app")
		if err := uploadDMG(ctx, p.gitlab, p.v, dmg, commit); err != nil {
			return "", err
		}
	}

	if err := p.tag(ctx, commit); err != nil {
		return "", err
	}
	say("Pushing %s", p.v.tag())
	if _, err := git(ctx, "push", "--atomic", "origin", "refs/heads/main", "refs/tags/"+p.v.tag()); err != nil {
		return "", fmt.Errorf("nothing was published: %w", err)
	}
	return commit, nil
}

// remoteTags returns the version tags of origin with their commits.
func remoteTags(ctx context.Context) (map[version]string, error) {
	list, err := git(ctx, "ls-remote", "--tags", "origin")
	if err != nil {
		return nil, err
	}
	tags := map[version]string{}
	for line := range strings.Lines(list) {
		commit, ref, _ := strings.Cut(strings.TrimSpace(line), "\t")
		// An annotated tag is followed by its commit, marked with ^{}.
		name, peeled := strings.CutSuffix(strings.TrimPrefix(ref, "refs/tags/"), "^{}")
		v, err := parseTag(name)
		if err != nil {
			continue
		}
		if _, seen := tags[v]; !seen || peeled {
			tags[v] = commit
		}
	}
	return tags, nil
}

func (p *publisher) releaseSubject() string { return "chore: rilascio " + p.v.tag() }

// preflight finds whatever can stop the release, before changing anything. It
// reports whether the release commit is already there.
func (p *publisher) preflight(ctx context.Context, tags map[version]string) (prepared bool, sign signing, err error) {
	fail := func(err error) (bool, signing, error) { return false, signing{}, err }

	branch, err := git(ctx, "branch", "--show-current")
	if err != nil {
		return fail(err)
	}
	if branch != "main" {
		return fail(fmt.Errorf("the current branch is %q, not main", branch))
	}
	changes, err := git(ctx, "status", "--porcelain")
	if err != nil {
		return fail(err)
	}
	if changes != "" {
		return fail(fmt.Errorf("there are uncommitted changes:\n%s", changes))
	}
	for v := range tags {
		if p.v.compare(v) <= 0 {
			return fail(fmt.Errorf("%s does not come after %s, which is already published", p.v, v))
		}
	}
	if _, err := git(ctx, "fetch", "--quiet", "origin", "main"); err != nil {
		return fail(err)
	}
	base, err := git(ctx, "rev-parse", "refs/remotes/origin/main")
	if err != nil {
		return fail(err)
	}
	files, err := readReleaseFiles()
	if err != nil {
		return fail(err)
	}
	if prepared, err = p.position(ctx, base, files); err != nil {
		return fail(err)
	}
	if !prepared {
		if _, err := notes(files.changelog, unreleased); err != nil {
			return fail(err)
		}
	}

	if err := p.authenticate(ctx); err != nil {
		return fail(err)
	}
	if !p.v.trial() {
		public, err := p.github.public(ctx)
		if err != nil {
			return fail(err)
		}
		if !public {
			return fail(fmt.Errorf("%s is not public: schools could not download the files", p.github.page))
		}
	}
	last, err := p.gitlab.lastPipeline(ctx, "main", base)
	if err != nil {
		return fail(err)
	}
	if last == nil {
		return fail(errors.New("main has no pipeline on its last commit"))
	}
	if last.Status != "success" {
		return fail(fmt.Errorf("the pipeline of main is %q: %s", last.Status, last.WebURL))
	}
	if sign, err = findSigning(ctx); err != nil {
		return fail(err)
	}
	return prepared, sign, nil
}

// position compares HEAD with origin/main: the same commit, or only the
// release commit of this version ahead of it.
func (p *publisher) position(ctx context.Context, base string, files releaseFiles) (prepared bool, err error) {
	ahead, err := git(ctx, "rev-list", "--count", base+"..HEAD")
	if err != nil {
		return false, err
	}
	behind, err := git(ctx, "rev-list", "--count", "HEAD.."+base)
	if err != nil {
		return false, err
	}
	if ahead == "0" && behind == "0" {
		return false, nil
	}
	if ahead == "1" && behind == "0" && !p.v.trial() {
		subject, err := git(ctx, "log", "-1", "--format=%s")
		if err != nil {
			return false, err
		}
		changed, err := git(ctx, "diff", "--name-only", base, "HEAD")
		if err != nil {
			return false, err
		}
		if subject == p.releaseSubject() && changed == changelogFile+"\n"+publiccodeFile {
			return true, files.verify(p.v)
		}
	}
	return false, fmt.Errorf("main is not aligned with origin/main: %s commits ahead, %s behind", ahead, behind)
}

// authenticate finds the token and the number of the project.
func (p *publisher) authenticate(ctx context.Context) error {
	p.gitlab.token = os.Getenv("GITLAB_TOKEN")
	if p.gitlab.token == "" {
		found, err := output(ctx, "security", "find-generic-password", "-s", "scrinium-gitlab-release", "-w")
		if p.gitlab.token = strings.TrimSpace(found); err != nil || p.gitlab.token == "" {
			return errors.New("no GitLab token: save it with `security add-generic-password -U -a \"$USER\" -s scrinium-gitlab-release -w`")
		}
	}
	var project struct {
		ID int `json:"id"`
	}
	if err := p.gitlab.readJSON(ctx, p.gitlab.projectURL(), &project); err != nil {
		return fmt.Errorf("GitLab does not accept the token, or the project is not there: %w", err)
	}
	p.gitlab.project = fmt.Sprint(project.ID)
	return nil
}

// prepare shows what is about to be published, asks, and commits the files of
// a final version. The files change only after the answer.
func (p *publisher) prepare(ctx context.Context) error {
	before, err := readReleaseFiles()
	if err != nil {
		return err
	}
	text, err := notes(before.changelog, unreleased)
	if err != nil {
		return err
	}
	say("New in %s:\n\n%s\n", p.v, text)
	if p.v.trial() {
		return p.confirm()
	}
	after, err := before.released(p.v, today())
	if err != nil {
		return err
	}
	if err := showChanges(ctx, before, after); err != nil {
		return err
	}
	if err := p.confirm(); err != nil {
		return err
	}
	err = after.write()
	if err == nil {
		_, err = git(ctx, "commit", "--quiet", "-m", p.releaseSubject(), "--", changelogFile, publiccodeFile)
	}
	if err != nil {
		return errors.Join(err, before.write())
	}
	return nil
}

func (p *publisher) confirm() error {
	if p.yes {
		return nil
	}
	fmt.Printf("Publish %s? [y/N] ", p.v.tag())
	answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	fmt.Println()
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return nil
	}
	return errors.New("not published")
}

// showChanges prints the differences without touching the repository.
func showChanges(ctx context.Context, before, after releaseFiles) error {
	dir, err := os.MkdirTemp("", "scrinium-release-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	for side, files := range map[string]releaseFiles{"before": before, "after": after} {
		if err := errors.Join(
			os.Mkdir(filepath.Join(dir, side), 0o755),
			os.WriteFile(filepath.Join(dir, side, changelogFile), []byte(files.changelog), 0o644),
			os.WriteFile(filepath.Join(dir, side, publiccodeFile), []byte(files.publiccode), 0o644),
		); err != nil {
			return err
		}
	}
	cmd := command(ctx, "git", "diff", "--no-index", "--no-prefix", "before", "after")
	cmd.Dir = dir
	diff, err := cmd.Output()
	// It exits with 1 when there are differences, and there always are.
	if len(diff) == 0 {
		return fmt.Errorf("git diff: %w", err)
	}
	say("%s", diff)
	return nil
}

func (p *publisher) tag(ctx context.Context, commit string) error {
	name := p.v.tag()
	list, err := git(ctx, "tag", "--list", name)
	if err != nil {
		return err
	}
	if list == "" {
		_, err := git(ctx, "tag", "--annotate", "-m", "Scrinium "+name, name, commit)
		return err
	}
	existing, err := git(ctx, "rev-parse", "refs/tags/"+name+"^{commit}")
	if err != nil {
		return err
	}
	if existing != commit {
		return fmt.Errorf("the local tag %s is on another commit, %s: delete it with `git tag -d %s`", name, existing, name)
	}
	return nil
}

// wait repeats try until it is done, it fails for good or the time is over.
// Trouble that may pass, as with the network, does not stop it.
func (p *publisher) wait(ctx context.Context, what string, try func() (done bool, err error)) error {
	deadline := time.Now().Add(p.timeout)
	for {
		done, err := try()
		if done || (err != nil && !temporary(err)) {
			return err
		}
		if time.Now().Add(p.poll).After(deadline) {
			return errors.Join(fmt.Errorf("%s: no result after %s; run the same command again to go on", what, p.timeout), err)
		}
		select {
		case <-ctx.Done():
			return errors.New("interrupted; run the same command again to go on")
		case <-time.After(p.poll):
		}
	}
}

func (p *publisher) waitPipeline(ctx context.Context, commit string) error {
	shown := ""
	return p.wait(ctx, "pipeline of "+p.v.tag(), func() (bool, error) {
		last, err := p.gitlab.lastPipeline(ctx, p.v.tag(), commit)
		if err != nil || last == nil {
			return false, err
		}
		if last.Status != shown {
			shown = last.Status
			say("Pipeline %s: %s", last.Status, last.WebURL)
		}
		switch last.Status {
		case "success":
			return true, nil
		case "failed", "canceled", "skipped":
			return true, fmt.Errorf("the pipeline is %s: %s\nRetry its jobs on GitLab and run the same command again; if the code must change, publish a later version",
				last.Status, last.WebURL)
		}
		return false, nil
	})
}

// verify downloads what a school would download.
func (p *publisher) verify(ctx context.Context) error {
	say("Checking the release")
	if _, err := p.gitlab.read(ctx, p.gitlab.projectURL()+"/releases/"+p.v.tag()); err != nil {
		return fmt.Errorf("the release %s: %w", p.v.tag(), err)
	}
	if p.v.trial() {
		return p.verifyTrial(ctx)
	}
	// Without a token, as the website and a school do.
	m, err := p.manifest(ctx, gitlab{}, p.github.latestManifest())
	if err != nil {
		return err
	}
	expected := []string{m.Version}
	for _, d := range m.downloads() {
		if err := checkFile(ctx, gitlab{}, *d.URL, *d.SHA256); err != nil {
			return err
		}
		expected = append(expected, *d.SHA256)
	}
	if err := p.waitSite(ctx, expected); err != nil {
		return err
	}
	say("%s is published", p.v.tag())
	return nil
}

// verifyTrial reads the files from GitLab: a trial may come before the GitHub
// repository is public.
func (p *publisher) verifyTrial(ctx context.Context) error {
	m, err := p.manifest(ctx, p.gitlab, p.gitlab.packageURL(p.v.tag(), manifestFile))
	if err != nil {
		return err
	}
	public, err := p.github.public(ctx)
	if err != nil {
		return err
	}
	if !public {
		say("%s is private: its files are not checked", p.github.page)
	}
	for _, d := range m.downloads() {
		if err := checkFile(ctx, p.gitlab, p.gitlab.packageURL(p.v.tag(), path.Base(*d.URL)), *d.SHA256); err != nil {
			return err
		}
		if public {
			if err := checkFile(ctx, gitlab{}, *d.URL, *d.SHA256); err != nil {
				return err
			}
		}
	}
	say("%s is published", p.v.tag())
	return nil
}

// manifest reads the release.json of this version, complete.
func (p *publisher) manifest(ctx context.Context, from gitlab, address string) (manifest, error) {
	var m manifest
	if err := from.readJSON(ctx, address, &m); err != nil {
		return m, err
	}
	if m.Version != p.v.String() {
		return m, fmt.Errorf("%s is of version %q, not %q", address, m.Version, p.v)
	}
	for _, d := range m.downloads() {
		if d.URL == nil || d.SHA256 == nil {
			return m, fmt.Errorf("%s has no address or SHA-256 for a file", address)
		}
	}
	return m, nil
}

func checkFile(ctx context.Context, from gitlab, address, want string) error {
	got, err := from.download(ctx, address, io.Discard)
	if err == nil && got != want {
		err = fmt.Errorf("%s has SHA-256 %s, not %s", address, got, want)
	}
	return err
}

// waitSite waits for the download page: the cluster replaces it some time
// after the pipeline of the website has finished.
func (p *publisher) waitSite(ctx context.Context, expected []string) error {
	say("Waiting for %s", p.site)
	return p.wait(ctx, p.site+" does not show "+p.v.String(), func() (bool, error) {
		page, err := gitlab{}.read(ctx, p.site)
		if err != nil {
			return false, err
		}
		for _, text := range expected {
			if !strings.Contains(string(page), text) {
				return false, nil
			}
		}
		return true, nil
	})
}
