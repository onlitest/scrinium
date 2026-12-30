package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const manifestFile = "release.json"

// manifest is the data of the download page of the website.
type manifest struct {
	Version  string `json:"version"`
	Date     string `json:"date"`
	Packages struct {
		Windows download `json:"windows"`
		MacOS   download `json:"macos"`
		// The school server is installed with Docker: there is no file.
		Server download `json:"server"`
	} `json:"packages"`
}

type download struct {
	URL    *string `json:"url"`
	Size   *int64  `json:"size"`
	SHA256 *string `json:"sha256"`
}

func (m manifest) downloads() []download {
	return []download{m.Packages.Windows, m.Packages.MacOS}
}

func describe(path, packageURL string) (download, error) {
	digest, size, err := measure(path)
	if err != nil {
		return download{}, err
	}
	address := strings.TrimRight(packageURL, "/") + "/" + filepath.Base(path)
	return download{&address, &size, &digest}, nil
}

func sum(r io.Reader) (string, int64, error) {
	hash := sha256.New()
	size, err := io.Copy(hash, r)
	return hex.EncodeToString(hash.Sum(nil)), size, err
}

func today() string { return time.Now().Format(time.DateOnly) }

// ciGitLab reads the project and the token from the variables of a CI job.
func ciGitLab() (gitlab, error) {
	g := gitlab{
		api:     os.Getenv("CI_API_V4_URL"),
		project: os.Getenv("CI_PROJECT_ID"),
		header:  "JOB-TOKEN",
		token:   os.Getenv("CI_JOB_TOKEN"),
	}
	if g.api == "" || g.project == "" || g.token == "" || os.Getenv("CI_COMMIT_SHA") == "" {
		return g, errors.New("this command runs in a GitLab pipeline")
	}
	return g, nil
}

// check is the first job of the tag pipeline: it stops a release whose files
// disagree, or without the macOS app, before the long jobs.
func check(ctx context.Context, v version, out string) error {
	if out == "" {
		return errors.New("-out is missing")
	}
	files, err := readReleaseFiles()
	if err != nil {
		return err
	}
	if err := files.verify(v); err != nil {
		return err
	}
	g, err := ciGitLab()
	if err != nil {
		return err
	}
	return fetchDMG(ctx, g, v, os.Getenv("CI_COMMIT_SHA"), out)
}

type bundleInput struct{ windows, macos, packageURL, out string }

func bundle(v version, in bundleInput) error {
	if in.windows == "" || in.macos == "" || in.packageURL == "" || in.out == "" {
		return errors.New("bundle needs -windows, -macos, -package-url and -out")
	}
	files, err := readReleaseFiles()
	if err != nil {
		return err
	}
	text, err := notesOf(v, files.changelog)
	if err != nil {
		return err
	}
	m := manifest{Version: v.String(), Date: today()}
	if !v.trial() {
		if _, m.Date, err = files.published(); err != nil {
			return err
		}
	}
	if m.Packages.Windows, err = describe(in.windows, in.packageURL); err != nil {
		return err
	}
	if m.Packages.MacOS, err = describe(in.macos, in.packageURL); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(in.out, 0o755); err != nil {
		return err
	}
	return errors.Join(
		os.WriteFile(filepath.Join(in.out, manifestFile), append(data, '\n'), 0o644),
		os.WriteFile(filepath.Join(in.out, "release-notes.md"), []byte(text+"\n"), 0o644),
	)
}
