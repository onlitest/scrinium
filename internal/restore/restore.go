package restore

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/backup"
	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/httpapi"
	"github.com/onlitest/scrinium/internal/keystore"
	"github.com/onlitest/scrinium/internal/school"
	"github.com/onlitest/scrinium/internal/store"
	"github.com/onlitest/scrinium/internal/store/sqlcdb"
)

const (
	// MaxFile is the largest backup accepted.
	MaxFile = 1 << 30
	// TTL is how long an uploaded file waits for its epoch keys.
	TTL = 30 * time.Minute
	// maxStaged limits the uploaded files kept at the same time.
	maxStaged = 3
)

// API errors of this module (spec §4).
var (
	ErrInvalid = httpapi.NewError(http.StatusUnprocessableEntity, "backup_invalid", "The file is not a valid Scrinium backup or it is damaged.")
	ErrTooNew  = httpapi.NewError(http.StatusUnprocessableEntity, "backup_too_new", "The backup was made by a newer version of Scrinium.")
)

func errEpochKey(i int) *httpapi.Error {
	e := httpapi.NewError(http.StatusUnprocessableEntity, "epoch_key_mismatch", "The epoch key does not open this backup.")
	e.Fields = map[string]string{"epoch_keys[" + strconv.Itoa(i) + "].epoch_key": "Does not open this backup."}
	return e
}

// Swap replaces the database being served with the prepared one and stores
// its keys (internal/app). It keeps the current state on error.
type Swap func(ctx context.Context, prepared string, keys map[string][]byte) error

// Deps are the dependencies of the service.
type Deps struct {
	Store *store.Store
	Clock clock.Clock
	// KeystoreKind is the keystore of this installation, which the restored
	// database is bound to.
	KeystoreKind string
	// Dir is a private folder for the uploaded files.
	Dir string
	// DBPath is the database file being served: the prepared one is written
	// beside it, so that it can take its place with a rename.
	DBPath string
	Swap   Swap
}

// staged is an uploaded and verified file.
type staged struct {
	path     string
	header   backup.Header
	offset   int64
	uploaded time.Time
}

// Service implements the restore use cases.
type Service struct {
	d  Deps
	mu sync.Mutex // guards files and lets one restore run at a time

	files map[string]staged
}

// New builds the service and clears the files left by a previous run.
func New(d Deps) (*Service, error) {
	if err := os.RemoveAll(d.Dir); err != nil {
		return nil, fmt.Errorf("restore: clean folder: %w", err)
	}
	return &Service{d: d, files: map[string]staged{}}, nil
}

// Close deletes the uploaded files.
func (s *Service) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files = map[string]staged{}
	os.RemoveAll(s.d.Dir)
}

func (s *Service) checkUnconfigured(ctx context.Context) error {
	n, err := s.d.Store.Queries.CountSchools(ctx)
	if err != nil {
		return fmt.Errorf("restore: schools: %w", err)
	}
	if n > 0 {
		return school.ErrAlreadyConfigured
	}
	return nil
}

// Candidate describes an uploaded backup before the restore.
type Candidate struct {
	RestoreID   string    `json:"restore_id"`
	CreatedAt   string    `json:"created_at"`
	SchoolCode  string    `json:"school_code"`
	SchoolName  string    `json:"school_name"`
	SchoolYears []YearRef `json:"school_years"`
}

// YearRef names a school year.
type YearRef struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// apiError maps the errors of a file to those of the API; other errors stay
// internal.
func apiError(err error) error {
	switch {
	case errors.Is(err, backup.ErrInvalidFile):
		return ErrInvalid
	case errors.Is(err, backup.ErrTooNew):
		return ErrTooNew
	}
	return err
}

// Upload stores and checks a backup file.
func (s *Service) Upload(ctx context.Context, body io.Reader) (Candidate, error) {
	if err := s.checkUnconfigured(ctx); err != nil {
		return Candidate{}, err
	}
	if err := os.MkdirAll(s.d.Dir, 0o700); err != nil {
		return Candidate{}, fmt.Errorf("restore: folder: %w", err)
	}
	f, err := os.CreateTemp(s.d.Dir, "upload-*")
	if err != nil {
		return Candidate{}, fmt.Errorf("restore: temporary file: %w", err)
	}
	keep := false
	defer func() {
		f.Close()
		if !keep {
			os.Remove(f.Name())
		}
	}()
	if _, err := io.Copy(f, body); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return Candidate{}, httpapi.NewError(http.StatusRequestEntityTooLarge, "invalid_request", "The file is too large.")
		}
		return Candidate{}, fmt.Errorf("restore: receive: %w", err)
	}
	h, offset, err := backup.Verify(f)
	if err != nil {
		return Candidate{}, apiError(err)
	}
	latest, err := store.LatestSchemaVersion()
	if err != nil {
		return Candidate{}, err
	}
	if h.SchemaVersion > latest {
		return Candidate{}, ErrTooNew
	}
	keep = true

	s.mu.Lock()
	defer s.mu.Unlock()
	s.evict()
	id := uuid.NewString()
	s.files[id] = staged{path: f.Name(), header: h, offset: offset, uploaded: s.d.Clock.Now()}
	out := Candidate{RestoreID: id, CreatedAt: h.CreatedAt, SchoolCode: h.SchoolCode, SchoolName: h.SchoolName, SchoolYears: []YearRef{}}
	for _, y := range h.SchoolYears {
		out.SchoolYears = append(out.SchoolYears, YearRef{ID: y.ID, Label: y.Label})
	}
	return out, nil
}

// evict drops the expired files and, if needed, the oldest one to make room.
func (s *Service) evict() {
	oldest := ""
	for id, f := range s.files {
		if s.expired(f) {
			s.drop(id)
			continue
		}
		if oldest == "" || f.uploaded.Before(s.files[oldest].uploaded) {
			oldest = id
		}
	}
	if len(s.files) >= maxStaged {
		s.drop(oldest)
	}
}

func (s *Service) expired(f staged) bool { return s.d.Clock.Now().Sub(f.uploaded) >= TTL }

func (s *Service) drop(id string) {
	os.Remove(s.files[id].path)
	delete(s.files, id)
}

// EpochKeyInput is an epoch key typed from a recovery sheet.
type EpochKeyInput struct {
	SchoolYearID *string `json:"school_year_id"`
	EpochKey     *string `json:"epoch_key"`
}

// Input is the body of POST /restore/{restore_id}.
type Input struct {
	EpochKeys []EpochKeyInput `json:"epoch_keys"`
}

// Restore installs an uploaded backup. After an error the file stays, so
// that the keys can be typed again.
func (s *Service) Restore(ctx context.Context, id string, in Input) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkUnconfigured(ctx); err != nil {
		return err
	}
	f, ok := s.files[id]
	if !ok || s.expired(f) {
		if ok {
			s.drop(id)
		}
		return httpapi.ErrNotFound
	}
	keys, err := openKeys(f.header, in)
	if err != nil {
		return err
	}
	prepared, err := s.prepare(ctx, f, keys)
	if err != nil {
		return apiError(err)
	}
	defer os.Remove(prepared) // no effect once installed
	if err := s.d.Swap(ctx, prepared, keys); err != nil {
		return err
	}
	slog.InfoContext(ctx, "backup restored", "created_at", f.header.CreatedAt)
	return nil
}

// openKeys checks that the request has the epoch key of every year of the
// backup and returns all the keys to store: application and epoch keys.
func openKeys(h backup.Header, in Input) (map[string][]byte, error) {
	fields := httpapi.Fields{}
	years := map[string]backup.HeaderYear{}
	for _, y := range h.SchoolYears {
		years[y.ID] = y
	}
	epochs := map[string][]byte{}
	for i, k := range in.EpochKeys {
		prefix := "epoch_keys[" + strconv.Itoa(i) + "]."
		if k.SchoolYearID == nil {
			fields.Add(prefix+"school_year_id", "Required.")
			continue
		}
		if _, ok := years[*k.SchoolYearID]; !ok || epochs[*k.SchoolYearID] != nil {
			fields.Add("epoch_keys", "Must hold one key for every school year of the backup.")
			continue
		}
		if k.EpochKey == nil {
			fields.Add(prefix+"epoch_key", "Required.")
			continue
		}
		b, err := base64.RawURLEncoding.DecodeString(*k.EpochKey)
		if err != nil || len(b) != 32 {
			fields.Add(prefix+"epoch_key", "Must be 32 bytes in base64url.")
			continue
		}
		epochs[*k.SchoolYearID] = b
	}
	if len(fields) == 0 && len(epochs) != len(years) {
		fields.Add("epoch_keys", "Must hold one key for every school year of the backup.")
	}
	if err := fields.Err(); err != nil {
		return nil, err
	}

	out := map[string][]byte{}
	for i, k := range in.EpochKeys {
		id := *k.SchoolYearID
		app, err := backup.OpenAppKeys(epochs[id], years[id])
		if errors.Is(err, backup.ErrEpochKey) {
			return nil, errEpochKey(i)
		}
		if err != nil {
			return nil, apiError(err)
		}
		// Only who holds an epoch key can seal application keys: a file signed
		// by someone else does not match them.
		if !h.SignedBy(app[keystore.AuditSigning]) {
			return nil, ErrInvalid
		}
		for n, v := range app {
			out[n] = v
		}
		out[keystore.EpochKey(id)] = epochs[id]
	}
	return out, nil
}

// prepare extracts the database and makes it ready to be served by this
// installation. It returns the path of the closed file.
func (s *Service) prepare(ctx context.Context, f staged, keys map[string][]byte) (path string, err error) {
	path = s.d.DBPath + ".prepared"
	removeAll := func() {
		os.Remove(path)
		removeSidecars(path)
	}
	removeAll()
	defer func() {
		if err != nil {
			removeAll()
		}
	}()
	if err := extract(f, path); err != nil {
		return "", err
	}
	// Checks on the file as it is, before the migrations touch it.
	if err := checkContent(ctx, path, f.header); err != nil {
		return "", err
	}
	st, err := store.Open(ctx, "sqlite", path)
	if err != nil {
		return "", err
	}
	defer st.Close()
	if err := s.adopt(ctx, st, f.header, keys); err != nil {
		return "", err
	}
	// Closing folds the write-ahead log into the file.
	if err := st.Close(); err != nil {
		return "", fmt.Errorf("restore: close: %w", err)
	}
	return path, nil
}

func extract(f staged, path string) error {
	src, err := os.Open(f.path)
	if err != nil {
		return fmt.Errorf("restore: open: %w", err)
	}
	defer src.Close()
	dst, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("restore: create database: %w", err)
	}
	if err := backup.CopyDatabase(dst, src, f.header, f.offset); err != nil {
		dst.Close()
		return err
	}
	if err := dst.Sync(); err != nil {
		dst.Close()
		return fmt.Errorf("restore: sync: %w", err)
	}
	if err := dst.Close(); err != nil {
		return fmt.Errorf("restore: close: %w", err)
	}
	return nil
}

// checkContent compares the database with its header.
func checkContent(ctx context.Context, path string, h backup.Header) error {
	invalid := func(err error) error {
		slog.WarnContext(ctx, "backup content refused", "err", err)
		return backup.ErrInvalidFile
	}
	st, err := store.OpenCopy(ctx, path)
	if err != nil {
		return invalid(err)
	}
	defer st.Close()
	if err := st.QuickCheck(ctx); err != nil {
		return invalid(err)
	}
	v, err := st.SchemaVersion(ctx)
	if err != nil {
		return invalid(err)
	}
	if v != h.SchemaVersion {
		return invalid(errors.New("schema version differs from the header"))
	}
	sch, err := st.Queries.GetOnlySchool(ctx)
	if err != nil {
		return invalid(err)
	}
	open, err := st.Queries.ListAllOpenSchoolYearIDs(ctx)
	if err != nil {
		return invalid(err)
	}
	listed := map[string]bool{}
	for _, y := range h.SchoolYears {
		listed[y.ID] = true
	}
	for _, id := range open {
		if !listed[id] {
			return invalid(errors.New("an open year is not in the header"))
		}
	}
	if sch.ID != h.SchoolID || len(open) != len(listed) {
		return invalid(errors.New("content differs from the header"))
	}
	return nil
}

// adopt binds the restored database to this installation: keystore kind, no
// sessions, no backup folder of the old PC. It also checks that the keys are
// the ones the database was created with and writes the audit row.
func (s *Service) adopt(ctx context.Context, st *store.Store, h backup.Header, keys map[string][]byte) error {
	recorded, err := st.Queries.ListKeystoreKeys(ctx)
	if err != nil {
		return fmt.Errorf("restore: recorded keys: %w", err)
	}
	for _, r := range recorded {
		if v, ok := keys[r.Name]; ok && !keystore.MatchesFingerprint(v, r.Fingerprint) {
			slog.WarnContext(ctx, "backup keys refused", "name", r.Name)
			return backup.ErrInvalidFile
		}
	}
	mem := keystore.NewMemory()
	for n, v := range keys {
		if err := mem.Put(n, v); err != nil {
			return err
		}
	}
	log, err := audit.New(mem, s.d.Clock)
	if err != nil {
		return err
	}
	return st.Tx(ctx, func(q *sqlcdb.Queries) error {
		if err := q.SetKeystoreKind(ctx, s.d.KeystoreKind); err != nil {
			return fmt.Errorf("restore: binding: %w", err)
		}
		if err := q.ResetBackupState(ctx); err != nil {
			return fmt.Errorf("restore: backup state: %w", err)
		}
		if err := q.DeleteSchoolSessions(ctx, sqlcdb.DeleteSchoolSessionsParams{SchoolID: h.SchoolID}); err != nil {
			return fmt.Errorf("restore: sessions: %w", err)
		}
		return log.Append(ctx, q, audit.Event{
			SchoolID: h.SchoolID, Entity: "backup", Action: "restored",
			After: map[string]string{"backup_created_at": h.CreatedAt},
		})
	})
}
