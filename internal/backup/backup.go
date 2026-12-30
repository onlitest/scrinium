package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/identity"
	"github.com/onlitest/scrinium/internal/keystore"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

// ReminderAfter is how old the last backup may be before the reminder.
const ReminderAfter = 7 * 24 * time.Hour

// API errors of this module (spec §3.3).
var (
	ErrFolderMissing     = httpapi.NewError(http.StatusConflict, "backup_folder_missing", "No backup folder is configured.")
	ErrFolderUnavailable = httpapi.NewError(http.StatusConflict, "backup_folder_unavailable", "The backup folder is not reachable or not writable.")
	ErrFolderManaged     = httpapi.NewError(http.StatusConflict, "backup_folder_managed", "The backup folder is set by the installation.")
	ErrNoOpenYear        = httpapi.NewError(http.StatusConflict, "no_open_year", "No school year is open: there is no epoch key to protect the backup with.")
	ErrMissing           = httpapi.NewError(http.StatusConflict, "backup_missing", "There is no valid backup.")
	ErrFailed            = httpapi.NewError(http.StatusServiceUnavailable, "backup_failed", "The backup could not be written or verified.")
)

// Deps are the dependencies of the service.
type Deps struct {
	Store    *store.Store
	Audit    *audit.Logger
	Clock    clock.Clock
	Keystore keystore.Keystore
	// Folder is the configured folder; empty means the one in the database.
	Folder string
	// Managed: the interface cannot change the folder.
	Managed bool
	// WorkDir is a private folder for the temporary copy of the database.
	WorkDir    string
	AppVersion string
}

// Service writes the backups and keeps the folder tidy.
type Service struct {
	d Deps
	// mu lets one backup or cleanup run at a time.
	mu sync.Mutex
}

// New builds the service.
func New(d Deps) *Service { return &Service{d: d} }

// File describes a written backup.
type File struct {
	FileName  string `json:"file_name"`
	CreatedAt string `json:"created_at"`
	Size      int64  `json:"size"`
}

// Created is the answer of a backup.
type Created struct {
	File
	Deleted int `json:"deleted"`
}

// LastError is the last failure after the last successful backup.
type LastError struct {
	Code       string `json:"code"`
	OccurredAt string `json:"occurred_at"`
}

// Status is the answer of GET /backups.
type Status struct {
	Folder          *string    `json:"folder"`
	FolderManaged   bool       `json:"folder_managed"`
	FolderAvailable bool       `json:"folder_available"`
	LastBackup      *File      `json:"last_backup"`
	LastError       *LastError `json:"last_error"`
	Reminder        bool       `json:"reminder"`
	BackupCount     int        `json:"backup_count"`
}

func (s *Service) state(ctx context.Context) (sqlcdb.BackupState, string, error) {
	st, err := s.d.Store.Queries.GetBackupState(ctx)
	if err != nil {
		return st, "", fmt.Errorf("backup: state: %w", err)
	}
	if s.d.Folder != "" || s.d.Managed {
		return st, s.d.Folder, nil
	}
	return st, st.Folder.String, nil
}

// Status returns folder, last backup and reminder.
func (s *Service) Status(ctx context.Context, schoolID string) (Status, error) {
	st, folder, err := s.state(ctx)
	if err != nil {
		return Status{}, err
	}
	open, err := s.d.Store.Queries.CountOpenSchoolYears(ctx)
	if err != nil {
		return Status{}, fmt.Errorf("backup: open years: %w", err)
	}
	out := Status{FolderManaged: s.d.Managed}
	if folder != "" {
		out.Folder = &folder
		out.FolderAvailable = writable(folder) == nil
	}
	if out.FolderAvailable {
		files, err := list(folder, schoolID)
		if err != nil {
			slog.WarnContext(ctx, "backup folder not readable", "err", err)
			out.FolderAvailable = false
		}
		out.BackupCount = len(files)
	}
	if st.LastCreatedAt.Valid {
		out.LastBackup = &File{FileName: st.LastFileName.String, CreatedAt: httpapi.FormatTime(st.LastCreatedAt.Int64), Size: st.LastSize.Int64}
	}
	if st.LastErrorCode.Valid {
		out.LastError = &LastError{Code: st.LastErrorCode.String, OccurredAt: httpapi.FormatTime(st.LastErrorAt.Int64)}
	}
	age := s.d.Clock.Now().Sub(time.UnixMilli(st.LastCreatedAt.Int64))
	out.Reminder = open > 0 && (!st.LastCreatedAt.Valid || age > ReminderAfter)
	return out, nil
}

// SetFolder chooses the backup folder.
func (s *Service) SetFolder(ctx context.Context, by identity.Actor, folder *string) (Status, error) {
	if s.d.Managed {
		return Status{}, ErrFolderManaged
	}
	switch {
	case folder == nil || *folder == "":
		return Status{}, httpapi.InvalidField("folder", "Required.")
	case !filepath.IsAbs(*folder):
		return Status{}, httpapi.InvalidField("folder", "Must be an absolute path.")
	}
	dir := filepath.Clean(*folder)
	if err := writable(dir); err != nil {
		return Status{}, httpapi.InvalidField("folder", "Must be an existing, writable folder.")
	}
	err := s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		if err := q.SetBackupFolder(ctx, sql.NullString{String: dir, Valid: true}); err != nil {
			return fmt.Errorf("backup: set folder: %w", err)
		}
		return s.audit(ctx, q, by, "folder_changed", nil)
	})
	if err != nil {
		return Status{}, err
	}
	return s.Status(ctx, by.SchoolID)
}

func (s *Service) audit(ctx context.Context, q *sqlcdb.Queries, by identity.Actor, action string, after any) error {
	return s.d.Audit.Append(ctx, q, audit.Event{
		SchoolID: by.SchoolID, ActorID: by.UserID, ActorRole: by.Role, Entity: "backup", Action: action, After: after,
	})
}

// Create writes a verified backup, deletes the expired ones and records the
// outcome. by has only the school for an automatic backup.
func (s *Service) Create(ctx context.Context, by identity.Actor) (Created, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.create(ctx, by)
}

func (s *Service) create(ctx context.Context, by identity.Actor) (Created, error) {
	_, folder, err := s.state(ctx)
	if err != nil {
		return Created{}, err
	}
	if folder == "" {
		return Created{}, ErrFolderMissing
	}
	open, err := s.d.Store.Queries.CountOpenSchoolYears(ctx)
	if err != nil {
		return Created{}, fmt.Errorf("backup: open years: %w", err)
	}
	if open == 0 {
		return Created{}, ErrNoOpenYear
	}
	if err := writable(folder); err != nil {
		return Created{}, s.failed(ctx, ErrFolderUnavailable, err)
	}
	removeInterrupted(ctx, folder, by.SchoolID)
	now := s.d.Clock.Now()
	f, err := s.write(ctx, folder, now)
	if err != nil {
		return Created{}, s.failed(ctx, ErrFailed, err)
	}
	out := Created{File: f, Deleted: s.prune(ctx, folder, by.SchoolID, now)}
	err = s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		if err := q.SetBackupDone(ctx, sqlcdb.SetBackupDoneParams{
			LastFileName:  sql.NullString{String: f.FileName, Valid: true},
			LastCreatedAt: sql.NullInt64{Int64: now.UnixMilli(), Valid: true},
			LastSize:      sql.NullInt64{Int64: f.Size, Valid: true},
		}); err != nil {
			return fmt.Errorf("backup: record: %w", err)
		}
		return s.audit(ctx, q, by, "created", map[string]any{
			"file_name": f.FileName, "size": f.Size, "deleted": out.Deleted, "automatic": by.UserID == "",
		})
	})
	return out, err
}

// failed logs the cause, records the API error and returns it.
func (s *Service) failed(ctx context.Context, e *httpapi.Error, cause error) error {
	if ctx.Err() != nil {
		return e // interrupted by the caller or by the shutdown
	}
	slog.ErrorContext(ctx, "backup failed", "code", e.Code, "err", cause)
	if err := s.d.Store.Queries.SetBackupError(ctx, sqlcdb.SetBackupErrorParams{
		LastErrorCode: sql.NullString{String: e.Code, Valid: true},
		LastErrorAt:   sql.NullInt64{Int64: s.d.Clock.Now().UnixMilli(), Valid: true},
	}); err != nil {
		slog.ErrorContext(ctx, "backup error not recorded", "err", err)
	}
	return e
}

// write copies the database, writes the file with a temporary name, reads it
// back and gives it its final name.
func (s *Service) write(ctx context.Context, folder string, now time.Time) (File, error) {
	snap, err := takeSnapshot(ctx, s.d.Store, s.d.WorkDir)
	if err != nil {
		return File{}, err
	}
	defer snap.remove()

	keys, epochs, err := s.keys(snap.years)
	if err != nil {
		return File{}, err
	}
	h := Header{
		Version: formatVersion, CreatedAt: httpapi.FormatTime(now.UnixMilli()), AppVersion: s.d.AppVersion,
		SchemaVersion: snap.schemaVersion, SchoolID: snap.school.ID, SchoolCode: snap.school.Code,
		SchoolName: snap.school.Name, DBSize: snap.size, SigningPublicKey: publicKey(keys[keystore.AuditSigning]),
	}
	for _, y := range snap.years {
		sealed, err := sealAppKeys(epochs[y.ID], y.ID, keys)
		if err != nil {
			return File{}, err
		}
		h.SchoolYears = append(h.SchoolYears, HeaderYear{ID: y.ID, Label: y.Label, AppKeysEnc: sealed})
	}

	name, err := freeName(folder, snap.school.Code, now)
	if err != nil {
		return File{}, err
	}
	partial := filepath.Join(folder, name+partialSuffix)
	defer os.Remove(partial) // no effect once renamed
	if err := writeFile(partial, h, snap.path, keys[keystore.AuditSigning]); err != nil {
		return File{}, err
	}
	if err := checkFile(partial, epochs); err != nil {
		return File{}, err
	}
	st, err := os.Stat(partial)
	if err != nil {
		return File{}, fmt.Errorf("backup: stat: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return File{}, err
	}
	if err := os.Rename(partial, filepath.Join(folder, name)); err != nil {
		return File{}, fmt.Errorf("backup: rename: %w", err)
	}
	return File{FileName: name, CreatedAt: h.CreatedAt, Size: st.Size()}, nil
}

// keys reads the application keys and the epoch keys of the years.
func (s *Service) keys(years []sqlcdb.SchoolYear) (app, epochs map[string][]byte, err error) {
	app, epochs = map[string][]byte{}, map[string][]byte{}
	for _, n := range keystore.AppKeys {
		if app[n], err = keystore.Require(s.d.Keystore, n); err != nil {
			return nil, nil, err
		}
	}
	for _, y := range years {
		if epochs[y.ID], err = keystore.Require(s.d.Keystore, keystore.EpochKey(y.ID)); err != nil {
			return nil, nil, err
		}
	}
	return app, epochs, nil
}

func writeFile(path string, h Header, dbPath string, seed []byte) error {
	db, err := os.Open(dbPath)
	if err != nil {
		return fmt.Errorf("backup: open copy: %w", err)
	}
	defer db.Close()
	out, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("backup: create file: %w", err)
	}
	if err := write(out, h, db, seed); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return fmt.Errorf("backup: sync: %w", err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("backup: close: %w", err)
	}
	return nil
}

// checkFile verifies a file as a restore would: signature, sizes and the
// application keys of every year whose epoch key is still here.
func checkFile(path string, epochs map[string][]byte) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("backup: open: %w", err)
	}
	defer f.Close()
	h, _, err := Verify(f)
	if err != nil {
		return err
	}
	for _, y := range h.SchoolYears {
		epoch := epochs[y.ID]
		if epoch == nil {
			continue
		}
		keys, err := OpenAppKeys(epoch, y)
		if err != nil {
			return err
		}
		if !h.SignedBy(keys[keystore.AuditSigning]) {
			return ErrInvalidFile
		}
	}
	return nil
}

// prune applies the retention rule. A file that cannot be deleted does not
// make the backup fail: it is retried after the next one.
func (s *Service) prune(ctx context.Context, folder, schoolID string, now time.Time) int {
	files, err := list(folder, schoolID)
	if err != nil {
		slog.WarnContext(ctx, "backup retention skipped", "err", err)
		return 0
	}
	return remove(ctx, expired(files, now))
}

// removeInterrupted deletes the partial files left by a crash. They hold a
// copy of the data, maybe under a key rotated since.
func removeInterrupted(ctx context.Context, folder, schoolID string) {
	files, err := interrupted(folder, schoolID)
	if err != nil {
		slog.WarnContext(ctx, "interrupted backups not deleted", "err", err)
		return
	}
	remove(ctx, files)
}

func remove(ctx context.Context, files []file) int {
	n := 0
	for _, f := range files {
		if err := os.Remove(f.path); err != nil {
			slog.WarnContext(ctx, "old backup not deleted", "err", err)
			continue
		}
		n++
	}
	return n
}

// CleanUp deletes the backups older than the last valid one, for example
// after a key rotation.
func (s *Service) CleanUp(ctx context.Context, by identity.Actor) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, folder, err := s.state(ctx)
	if err != nil {
		return 0, err
	}
	if folder == "" {
		return 0, ErrFolderMissing
	}
	if err := writable(folder); err != nil {
		return 0, ErrFolderUnavailable
	}
	files, err := list(folder, by.SchoolID)
	if err != nil {
		return 0, ErrFolderUnavailable
	}
	open, err := s.d.Store.Queries.ListOpenSchoolYears(ctx, by.SchoolID)
	if err != nil {
		return 0, fmt.Errorf("backup: open years: %w", err)
	}
	_, epochs, err := s.keys(open)
	if err != nil {
		return 0, err
	}
	last := -1
	for i, f := range files {
		if err := checkFile(f.path, epochs); err == nil {
			last = i
			break
		}
	}
	if last < 0 {
		return 0, ErrMissing
	}
	removeInterrupted(ctx, folder, by.SchoolID)
	deleted := remove(ctx, files[last+1:])
	return deleted, s.d.Store.Tx(ctx, func(q *sqlcdb.Queries) error {
		return s.audit(ctx, q, by, "cleaned", map[string]int{"deleted": deleted})
	})
}

// Run makes the automatic backups until ctx ends: at once and then every
// interval, at most one a day.
func (s *Service) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if err := s.daily(ctx); err != nil && ctx.Err() == nil {
			var api *httpapi.Error
			if !errors.As(err, &api) { // API errors are already logged and recorded
				slog.ErrorContext(ctx, "automatic backup", "err", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// daily makes a backup unless today (Europe/Rome) already has one.
func (s *Service) daily(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, folder, err := s.state(ctx)
	if err != nil || folder == "" {
		return err
	}
	if st.LastCreatedAt.Valid &&
		clock.RomeDate(time.UnixMilli(st.LastCreatedAt.Int64)) == clock.RomeDate(s.d.Clock.Now()) {
		return nil
	}
	school, err := s.d.Store.Queries.GetOnlySchool(ctx)
	if store.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("backup: school: %w", err)
	}
	_, err = s.create(ctx, identity.Actor{SchoolID: school.ID})
	return err
}

// CopyDatabase writes the database contained in a verified backup to w.
func CopyDatabase(w io.Writer, f *os.File, h Header, offset int64) error {
	if _, err := io.Copy(w, io.NewSectionReader(f, offset, h.DBSize)); err != nil {
		return fmt.Errorf("backup: extract database: %w", err)
	}
	return nil
}
