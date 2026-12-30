package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The disk image travels through the Package Registry from the Mac to the tag
// pipeline. The commit file is uploaded last: it says that the other two are
// complete, and of which commit they are.
const (
	dmgFile       = "scrinium-macos-universal.dmg"
	dmgSumFile    = dmgFile + ".sha256"
	dmgCommitFile = dmgFile + ".commit"
)

// uploadedCommit returns the commit of the disk image already on GitLab, if any.
func uploadedCommit(ctx context.Context, g gitlab, v version) (string, error) {
	data, err := g.read(ctx, g.packageURL(v.tag(), dmgCommitFile))
	if notFound(err) {
		return "", nil
	}
	return strings.TrimSpace(string(data)), err
}

func uploadDMG(ctx context.Context, g gitlab, v version, path, commit string) error {
	sum, _, err := measure(path)
	if err != nil {
		return err
	}
	if err := g.uploadFile(ctx, v.tag(), dmgFile, path); err != nil {
		return err
	}
	for _, f := range []struct{ name, text string }{
		{dmgSumFile, sum + "  " + dmgFile + "\n"},
		{dmgCommitFile, commit + "\n"},
	} {
		if err := g.upload(ctx, v.tag(), f.name, strings.NewReader(f.text), int64(len(f.text))); err != nil {
			return err
		}
	}
	return nil
}

// fetchDMG downloads the disk image into dir, after checking that it is the
// one of this commit.
func fetchDMG(ctx context.Context, g gitlab, v version, commit, dir string) error {
	found, err := uploadedCommit(ctx, g, v)
	if err != nil {
		return err
	}
	if found == "" {
		return fmt.Errorf("the macOS app of %s is not on GitLab: publish versions with `make release`", v.tag())
	}
	if found != commit {
		return fmt.Errorf("the macOS app on GitLab is of commit %s, not %s", found, commit)
	}
	line, err := g.read(ctx, g.packageURL(v.tag(), dmgSumFile))
	if err != nil {
		return err
	}
	want, _, _ := strings.Cut(string(bytes.TrimSpace(line)), " ")
	var dmg bytes.Buffer
	got, err := g.download(ctx, g.packageURL(v.tag(), dmgFile), &dmg)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("%s has SHA-256 %s, not %s", dmgFile, got, want)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return errors.Join(
		os.WriteFile(filepath.Join(dir, dmgFile), dmg.Bytes(), 0o644),
		os.WriteFile(filepath.Join(dir, dmgSumFile), line, 0o644),
	)
}

// signing is what `make dmg` needs from the keychain.
type signing struct{ identity, notaryProfile string }

func findSigning(ctx context.Context) (signing, error) {
	s := signing{os.Getenv("SIGN_IDENTITY"), os.Getenv("NOTARY_PROFILE")}
	if s.notaryProfile == "" {
		s.notaryProfile = "scrinium"
	}
	if s.identity == "" || s.identity == "-" { // "-" is the Makefile's ad hoc signature
		list, err := output(ctx, "security", "find-identity", "-v", "-p", "codesigning")
		if err != nil {
			return s, err
		}
		found := map[string]bool{}
		for line := range strings.Lines(list) {
			if _, name, ok := strings.Cut(line, `"Developer ID Application: `); ok {
				name, _, _ = strings.Cut(name, `"`)
				s.identity = "Developer ID Application: " + name
				found[s.identity] = true
			}
		}
		switch {
		case len(found) == 0:
			return s, errors.New("no Developer ID Application certificate in the keychain")
		case len(found) > 1:
			return s, errors.New("several certificates in the keychain: choose one with SIGN_IDENTITY")
		}
	}
	if _, err := output(ctx, "xcrun", "notarytool", "history", "--keychain-profile", s.notaryProfile); err != nil {
		return s, fmt.Errorf("the notarisation profile %q does not work, save it with `xcrun notarytool store-credentials`: %w", s.notaryProfile, err)
	}
	return s, nil
}

// buildDMG returns the path of a signed and notarised disk image.
func buildDMG(ctx context.Context, v version, s signing) (string, error) {
	if err := stream(ctx, "make", "dmg", "VERSION="+v.tag(),
		"SIGN_IDENTITY="+s.identity, "NOTARY_PROFILE="+s.notaryProfile); err != nil {
		return "", err
	}
	path := filepath.Join("desktop", "build", "bin", "Scrinium-"+v.tag()+"-universal.dmg")
	if _, err := output(ctx, "xcrun", "stapler", "validate", path); err != nil {
		return "", err
	}
	if _, err := output(ctx, "spctl", "--assess", "--type", "open", "--context", "context:primary-signature", path); err != nil {
		return "", err
	}
	return path, nil
}

// measure returns the SHA-256 and the size of a file.
func measure(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	return sum(f)
}
