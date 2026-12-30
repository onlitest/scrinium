package backup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Extension of the backup files.
const Extension = ".scrinium-backup"

// partialSuffix marks a file still being written.
const partialSuffix = ".partial"

// Retention: a file is deleted only when it is not among the most recent
// KeepLast and is also older than KeepFor.
const (
	KeepLast = 10
	KeepFor  = 30 * 24 * time.Hour
)

var nameRe = regexp.MustCompile(`^scrinium-[A-Z0-9]+-[0-9]{8}-[0-9]{6}(-[0-9]+)?\.scrinium-backup$`)

// file is a backup of the school found in the folder.
type file struct {
	path      string
	createdAt time.Time
	seq       int // order among the files of the same instant
}

// writable checks that dir is an existing folder where a file can be created.
func writable(dir string) error {
	st, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("backup: folder: %w", err)
	}
	if !st.IsDir() {
		return errors.New("backup: not a folder")
	}
	probe, err := os.CreateTemp(dir, ".scrinium-probe-*")
	if err != nil {
		return fmt.Errorf("backup: folder not writable: %w", err)
	}
	probe.Close()
	if err := os.Remove(probe.Name()); err != nil {
		return fmt.Errorf("backup: folder not writable: %w", err)
	}
	return nil
}

// list returns the backups of the school in dir, newest first.
func list(dir, schoolID string) ([]file, error) {
	return find(dir, schoolID, "")
}

// interrupted returns the partial files of the school in dir: a crash left
// them there, because only one backup is written at a time.
func interrupted(dir, schoolID string) ([]file, error) {
	return find(dir, schoolID, partialSuffix)
}

// find returns the files of the school in dir named as a backup plus suffix,
// newest first. Files with another name, an unreadable header or another
// school are ignored: Scrinium never touches them.
func find(dir, schoolID, suffix string) ([]file, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("backup: list folder: %w", err)
	}
	var out []file
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), suffix)
		if !ok || !e.Type().IsRegular() || !nameRe.MatchString(name) {
			continue
		}
		p := filepath.Join(dir, e.Name())
		h, err := headerOf(p)
		if err != nil || h.SchoolID != schoolID {
			continue
		}
		t, err := time.Parse(time.RFC3339, h.CreatedAt)
		if err != nil {
			continue
		}
		out = append(out, file{path: p, createdAt: t, seq: sequence(name)})
	}
	slices.SortFunc(out, func(a, b file) int {
		if c := b.createdAt.Compare(a.createdAt); c != 0 {
			return c
		}
		return b.seq - a.seq
	})
	return out, nil
}

func headerOf(path string) (Header, error) {
	f, err := os.Open(path)
	if err != nil {
		return Header{}, err
	}
	defer f.Close()
	h, _, err := readHeader(f)
	return h, err
}

// sequence is the N of a "-N" name suffix, 1 without it.
func sequence(name string) int {
	parts := strings.Split(strings.TrimSuffix(name, Extension), "-")
	n := 1
	if len(parts) == 5 {
		fmt.Sscanf(parts[4], "%d", &n)
	}
	return n
}

// freeName returns the name of a new backup, not used yet in dir.
func freeName(dir, schoolCode string, at time.Time) (string, error) {
	base := fmt.Sprintf("scrinium-%s-%s", schoolCode, at.UTC().Format("20060102-150405"))
	name := base + Extension
	for i := 2; ; i++ {
		_, err := os.Lstat(filepath.Join(dir, name))
		if errors.Is(err, os.ErrNotExist) {
			return name, nil
		}
		if err != nil {
			return "", fmt.Errorf("backup: name: %w", err)
		}
		name = fmt.Sprintf("%s-%d%s", base, i, Extension)
	}
}

// expired returns the files the retention rule deletes; files is newest first.
func expired(files []file, now time.Time) []file {
	var out []file
	for i, f := range files {
		if i >= KeepLast && now.Sub(f.createdAt) > KeepFor {
			out = append(out, f)
		}
	}
	return out
}
