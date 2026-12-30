package main

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	changelogFile  = "CHANGELOG.md"
	publiccodeFile = "publiccode.yml"
	unreleased     = "Non rilasciato"
)

// section is one "## [name] - date" part of the changelog. start is where its
// heading begins, body and end delimit the text below the heading.
type section struct {
	date             string
	start, body, end int
}

var headingPattern = regexp.MustCompile(`(?m)^## .*$`)
var versionHeading = regexp.MustCompile(`^## \[([^\]]+)\](?: - (\S+))?\s*$`)

func findSection(changelog, name string) (section, bool) {
	headings := headingPattern.FindAllStringIndex(changelog, -1)
	for i, h := range headings {
		m := versionHeading.FindStringSubmatch(changelog[h[0]:h[1]])
		if m == nil || m[1] != name {
			continue
		}
		end := len(changelog)
		if i+1 < len(headings) {
			end = headings[i+1][0]
		}
		return section{date: m[2], start: h[0], body: h[1], end: end}, true
	}
	return section{}, false
}

var entryPattern = regexp.MustCompile(`(?m)^- `)

// notes returns the entries of a section, and an error when it has none.
func notes(changelog, name string) (string, error) {
	s, ok := findSection(changelog, name)
	if !ok {
		return "", fmt.Errorf("%s has no section [%s]", changelogFile, name)
	}
	text := strings.TrimSpace(changelog[s.body:s.end])
	if !entryPattern.MatchString(text) {
		return "", fmt.Errorf("%s has no entries under [%s]", changelogFile, name)
	}
	return text, nil
}

// notesOf returns what is new in v: a trial has no section of its own.
func notesOf(v version, changelog string) (string, error) {
	if v.trial() {
		return notes(changelog, unreleased)
	}
	return notes(changelog, v.String())
}

// releaseChangelog moves the unreleased entries under the new version.
func releaseChangelog(changelog string, v version, date string) (string, error) {
	if _, err := notes(changelog, unreleased); err != nil {
		return "", err
	}
	if _, exists := findSection(changelog, v.String()); exists {
		return "", fmt.Errorf("%s already has a section [%s]", changelogFile, v)
	}
	s, _ := findSection(changelog, unreleased)
	return changelog[:s.body] + fmt.Sprintf("\n\n## [%s] - %s", v, date) + changelog[s.body:], nil
}

// releasePubliccode edits the text, not the YAML tree, to keep the comments
// and the layout of the file.
func releasePubliccode(publiccode string, v version, date string) string {
	publiccode = setKey(publiccode, "releaseDate", date)
	return setKey(publiccode, "softwareVersion", v.String())
}

func setKey(text, key, value string) string {
	line := fmt.Sprintf("%s: %q", key, value)
	existing := regexp.MustCompile(`(?m)^` + key + `:[ \t]*(?:"[^"\n]*"|'[^'\n]*'|[^#\n]*?)([ \t]*(?:#.*)?)$`)
	if m := existing.FindStringSubmatchIndex(text); m != nil {
		return text[:m[0]] + line + text[m[2]:]
	}
	if at := regexp.MustCompile(`(?m)^platforms:`).FindStringIndex(text); at != nil {
		return text[:at[0]] + line + "\n" + text[at[0]:]
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return text + line + "\n"
}

// releaseFiles are the two files that name the released version.
type releaseFiles struct{ changelog, publiccode string }

func readReleaseFiles() (releaseFiles, error) {
	changelog, err := os.ReadFile(changelogFile)
	if err != nil {
		return releaseFiles{}, err
	}
	publiccode, err := os.ReadFile(publiccodeFile)
	if err != nil {
		return releaseFiles{}, err
	}
	return releaseFiles{string(changelog), string(publiccode)}, nil
}

func (f releaseFiles) write() error {
	return errors.Join(
		os.WriteFile(changelogFile, []byte(f.changelog), 0o644),
		os.WriteFile(publiccodeFile, []byte(f.publiccode), 0o644),
	)
}

func (f releaseFiles) released(v version, date string) (releaseFiles, error) {
	changelog, err := releaseChangelog(f.changelog, v, date)
	if err != nil {
		return releaseFiles{}, err
	}
	return releaseFiles{changelog, releasePubliccode(f.publiccode, v, date)}, nil
}

// published returns the version and the date in publiccode.yml.
func (f releaseFiles) published() (number, date string, err error) {
	var p struct {
		Version string `yaml:"softwareVersion"`
		Date    string `yaml:"releaseDate"`
	}
	if err := yaml.Unmarshal([]byte(f.publiccode), &p); err != nil {
		return "", "", fmt.Errorf("%s: %w", publiccodeFile, err)
	}
	return p.Version, p.Date, nil
}

// verify checks that the files describe v, as the tag says.
func (f releaseFiles) verify(v version) error {
	if _, err := notesOf(v, f.changelog); err != nil || v.trial() {
		return err
	}
	number, date, err := f.published()
	if err != nil {
		return err
	}
	if number != v.String() {
		return fmt.Errorf("%s: softwareVersion is %q, not %q", publiccodeFile, number, v)
	}
	s, _ := findSection(f.changelog, v.String())
	if date == "" || date != s.date {
		return fmt.Errorf("releaseDate in %s is %q, the date in %s is %q", publiccodeFile, date, changelogFile, s.date)
	}
	return nil
}
