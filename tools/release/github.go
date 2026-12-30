package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// github is the public repository: its pages, its API and the address the code
// is pushed to. Without a token it reads what everybody can read.
type github struct {
	page, api, git string
	token          string
}

func publicGitHub() github {
	page := strings.TrimRight(env("RELEASE_GITHUB", "https://github.com/onlitest/scrinium"), "/")
	return github{
		page: page,
		api:  strings.TrimRight(env("RELEASE_GITHUB_API", "https://api.github.com/repos/onlitest/scrinium"), "/"),
		git:  env("RELEASE_GITHUB_GIT", page+".git"),
	}
}

// latestManifest is the fixed address the website reads. GitHub leaves trial
// versions out of it.
func (g github) latestManifest() string {
	return g.page + "/releases/latest/download/" + manifestFile
}

// public reports whether schools can download from the repository.
func (g github) public(ctx context.Context) (bool, error) {
	var repository struct {
		Private *bool `json:"private"`
	}
	g.token = ""
	err := g.call(ctx, http.MethodGet, "", nil, &repository)
	if notFound(err) {
		return false, nil
	}
	return err == nil && repository.Private != nil && !*repository.Private, err
}

func (g github) do(ctx context.Context, method, address, contentType string, body io.Reader, size int64) (*http.Response, error) {
	header := http.Header{"Accept": {"application/vnd.github+json"}}
	if body != nil {
		header.Set("Content-Type", contentType)
	}
	if g.token != "" {
		header.Set("Authorization", "Bearer "+g.token)
	}
	return request(ctx, method, address, header, body, size)
}

// call sends in, if any, to a path of the API and reads the answer into out.
func (g github) call(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	var size int64
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body, size = bytes.NewReader(data), int64(len(data))
	}
	res, err := g.do(ctx, method, g.api+path, "application/json", body, size)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return fmt.Errorf("%s%s: %w", g.api, path, err)
	}
	return nil
}

type githubRelease struct {
	ID        int64  `json:"id"`
	Tag       string `json:"tag_name"`
	Draft     bool   `json:"draft"`
	UploadURL string `json:"upload_url"`
	Page      string `json:"html_url"`
}

func (r githubRelease) path() string { return fmt.Sprintf("/releases/%d", r.ID) }

// upload attaches a file to a draft.
func (g github) upload(ctx context.Context, r githubRelease, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	name := filepath.Base(path)
	address, _, _ := strings.Cut(r.UploadURL, "{")
	res, err := g.do(ctx, http.MethodPost, address+"?"+url.Values{"name": {name}}.Encode(), "application/octet-stream", f, info.Size())
	if err != nil {
		return fmt.Errorf("upload of %s: %w", name, err)
	}
	return res.Body.Close()
}

// push sends a commit as main, with its tag, and nothing else. It never
// forces: a main with other commits is an error.
func (g github) push(ctx context.Context, commit, tag string) error {
	cmd := command(ctx, "git", "push", "--atomic", g.git, commit+":refs/heads/main", "refs/tags/"+tag)
	// Through the environment: arguments are visible to every process.
	cmd.Env = append(cmd.Env,
		"GIT_TERMINAL_PROMPT=0",
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=http."+g.git+".extraHeader",
		"GIT_CONFIG_VALUE_0=Authorization: Basic "+base64.StdEncoding.EncodeToString([]byte("x-access-token:"+g.token)),
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("push to GitHub: %w %s", err, bytes.TrimSpace(stderr.Bytes()))
	}
	return nil
}

// publishGitHub makes a version public: code, tag, and a release that nobody
// sees until it has all its files. It can be repeated after an error.
func publishGitHub(ctx context.Context, v version, notesPath string, files []string) error {
	g := publicGitHub()
	if g.token = os.Getenv("GITHUB_TOKEN"); g.token == "" {
		return errors.New("GITHUB_TOKEN is missing: it is a protected variable, so the tag must be protected too")
	}
	if err := checkAssets(files); err != nil {
		return err
	}
	text, err := os.ReadFile(notesPath)
	if err != nil {
		return err
	}
	commit, err := git(ctx, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	tagged, err := git(ctx, "rev-parse", "--verify", "refs/tags/"+v.tag()+"^{commit}")
	if err != nil {
		return err
	}
	if tagged != commit {
		return fmt.Errorf("HEAD is %s, but %s is %s", commit, v.tag(), tagged)
	}

	say("Pushing %s to GitHub", v.tag())
	if err := g.push(ctx, commit, v.tag()); err != nil {
		return err
	}
	var releases []githubRelease
	if err := g.call(ctx, http.MethodGet, "/releases?per_page=100", nil, &releases); err != nil {
		return err
	}
	for _, r := range releases {
		if r.Tag == v.tag() && !r.Draft {
			say("%s is already published: %s", v.tag(), r.Page)
			return nil
		}
	}
	for _, r := range releases {
		if r.Tag == v.tag() {
			say("Deleting the draft of an interrupted attempt")
			if err := g.call(ctx, http.MethodDelete, r.path(), nil, nil); err != nil {
				return err
			}
		}
	}

	var draft githubRelease
	if err := g.call(ctx, http.MethodPost, "/releases", map[string]any{
		"tag_name": v.tag(), "name": v.tag(), "body": string(text), "draft": true, "prerelease": v.trial(),
	}, &draft); err != nil {
		return err
	}
	for _, path := range files {
		say("Uploading %s", filepath.Base(path))
		if err := g.upload(ctx, draft, path); err != nil {
			return err
		}
	}
	var published githubRelease
	if err := g.call(ctx, http.MethodPatch, draft.path(), map[string]any{"draft": false}, &published); err != nil {
		return err
	}
	say("%s is published: %s", v.tag(), published.Page)
	return nil
}

// checkAssets stops before anything is public: in a release every file has its
// own name.
func checkAssets(files []string) error {
	if len(files) == 0 {
		return errors.New("no files to publish")
	}
	seen := map[string]string{}
	for _, path := range files {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a file", path)
		}
		name := filepath.Base(path)
		if other, ok := seen[name]; ok {
			return fmt.Errorf("%s and %s have the same name", other, path)
		}
		seen[name] = path
	}
	return nil
}
