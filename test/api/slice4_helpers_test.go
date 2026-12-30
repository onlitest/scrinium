package apitest

// Helpers for the slice 4 tests (docs/specs/fetta-4.md): a fixture whose
// registry, year and initiative keys are real, so that the tests can do what
// the browser does; the backup file format; the calls of the new routes.

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/onlitest/scrinium/internal/config"
)

const (
	backupsPath       = "/api/v1/backups"
	backupFolderPath  = backupsPath + "/folder"
	backupCleanupPath = backupsPath + "/cleanup"
	restorePath       = "/api/v1/restore"
	recoveriesPath    = "/api/v1/recovery"
	keysPath          = "/api/v1/keys"
	registryKeyPath   = keysPath + "/registry"
)

func initiativeKeyPath(iniID string) string { return keysPath + "/initiatives/" + iniID }

// sheetPath is the route that replaces the recovery sheet of a year.
func sheetPath(yearID string) string { return "/api/v1/school-years/" + yearID + "/recovery" }

// ---------------------------------------------------------------------------
// Fixture with real keys
// ---------------------------------------------------------------------------

// RealYear is an open year whose keys the test knows.
type RealYear struct {
	Year    SchoolYear
	Keys    *YearKeys
	Priv    *ecdh.PrivateKey // recovery private key, as printed on the sheet
	YearKey []byte
}

// KeyFixture is a Fixture in which every wrapped key really opens.
type KeyFixture struct {
	*Fixture
	Dir      string // backup folder
	Registry []byte
	First    *RealYear
}

// RealStudent is a student whose profile is sealed with the registry key.
type RealStudent struct {
	Student
	Profile  []byte // plain JSON
	External string // "" without external_id
}

// newKeyFixture builds a server-mode app with a managed backup folder. The
// app starts without an open year, so no automatic backup runs until a test
// restarts it: counts of files are exact until then.
func newKeyFixture(t *testing.T, tweaks ...func(*config.Config)) *KeyFixture {
	t.Helper()
	dir := t.TempDir()
	e := newEnvWith(t, func(c *config.Config) {
		c.BackupDir = dir
		for _, tw := range tweaks {
			tw(c)
		}
	})
	c := e.newClient()
	p, priv := c.activateReal(c.doSetup())
	c.login(p, "/")
	f := &KeyFixture{
		Fixture:  &Fixture{t: t, E: e, C: c, P: p, UserPriv: priv},
		Dir:      dir,
		Registry: randBytes(t, 32),
	}
	f.First = f.openReal("2026/2027", true)
	f.Year, f.YearKeys, f.RecoveryPriv = f.First.Year, f.First.Keys, f.First.Priv
	f.AuditKey = auditKeyOf(t, f.YearKeys.EpochKey)
	f.UserID = c.session().User.ID
	return f
}

func noBackupDir(c *config.Config) { c.BackupDir = "" }

func desktopMode(c *config.Config) { c.Mode = config.ModeDesktop }

func (f *KeyFixture) openReal(label string, first bool) *RealYear {
	f.t.Helper()
	body, k := openYearBody(f.t, label, first)
	y := &RealYear{Keys: k, Priv: genP256(f.t), YearKey: randBytes(f.t, 32)}
	k.RecoveryPublicKey = y.Priv.PublicKey().Bytes()
	k.WrappedYearKeyUser = wrapKey(f.t, y.YearKey, f.P.PublicKey)
	k.WrappedYearKeyRecovery = wrapKey(f.t, y.YearKey, k.RecoveryPublicKey)
	k.WrappedRegistryRecov = wrapKey(f.t, f.Registry, k.RecoveryPublicKey)
	body["recovery_public_key"] = b64(k.RecoveryPublicKey)
	body["wrapped_year_key_for_user"] = b64(k.WrappedYearKeyUser)
	body["wrapped_year_key_for_recovery"] = b64(k.WrappedYearKeyRecovery)
	body["wrapped_registry_key_for_recovery"] = b64(k.WrappedRegistryRecov)
	if first {
		k.WrappedRegistryUser = wrapKey(f.t, f.Registry, f.P.PublicKey)
		body["wrapped_registry_key_for_user"] = b64(k.WrappedRegistryUser)
	}
	r := f.C.Post("/api/v1/school-years", body)
	wantStatus(f.t, r, http.StatusCreated)
	r.JSON(f.t, &y.Year)
	return y
}

// openSecond moves to July 2027, when two years can be open, and opens
// 2027/2028.
func (f *KeyFixture) openSecond() *RealYear {
	f.t.Helper()
	f.relogin(time.Date(2027, 7, 10, 9, 0, 0, 0, time.UTC))
	return f.openReal("2027/2028", false)
}

// initiativeIn creates an initiative in y.
func (f *KeyFixture) initiativeIn(y *RealYear, name, expiresOn string) (Initiative, *InitKeys) {
	f.t.Helper()
	k := f.newInitKeys(y.Keys.RecoveryPublicKey)
	body := initiativeBody(y.Year.ID, k)
	body["name"], body["expires_on"] = name, expiresOn
	r := f.C.Post(initiativesPath, body)
	wantStatus(f.t, r, http.StatusCreated)
	return decodeInitiative(f.t, r), k
}

// lookupOf computes the blind index of an external_id (fetta-1 §5).
func lookupOf(t *testing.T, registry []byte, external string) []byte {
	t.Helper()
	if external == "" {
		return nil
	}
	m := hmac.New(sha256.New, hkdf32(t, registry, nil, "scrinium/lookup"))
	m.Write([]byte(strings.ToLower("ext:" + external)))
	return m.Sum(nil)
}

// addStudent creates a student in class 3A.
func (f *KeyFixture) addStudent(lastName, external string) *RealStudent {
	f.t.Helper()
	if f.class == nil {
		cl := f.C.createClass(f.Year.ID, 3, "A", "")
		f.class = &cl
	}
	profile := map[string]string{"first_name": "Sintetico", "last_name": lastName}
	if external != "" {
		profile["external_id"] = external
	}
	s := &RealStudent{Profile: mustJSON(f.t, profile), External: external}
	r := f.C.Post("/api/v1/students", studentBody(f.Year.ID, sealEnv(f.t, f.Registry, s.Profile),
		lookupOf(f.t, f.Registry, external), f.class.ID))
	wantStatus(f.t, r, http.StatusCreated)
	r.JSON(f.t, &s.Student)
	return s
}

// handOver gives u the real registry key and the key of the first year.
func (f *KeyFixture) handOver(u *Teacher) {
	f.t.Helper()
	wantStatus(f.t, f.C.Put(accessKeysPath(u.ID), map[string]any{
		"public_key":           b64(u.P.PublicKey),
		"wrapped_registry_key": b64(wrapKey(f.t, f.Registry, u.P.PublicKey)),
		"school_year_id":       f.Year.ID,
		"wrapped_year_key":     b64(wrapKey(f.t, f.First.YearKey, u.P.PublicKey)),
		"key_attestation":      b64(attestPublicKey(f.t, f.Registry, u.ID, u.P.PublicKey)),
	}), http.StatusNoContent)
}

// holder is a logged-in user with the real keys of the first year.
func (f *KeyFixture) holder(first, last, role string) *Teacher {
	f.t.Helper()
	u := f.newUser(first, last, role)
	f.handOver(u)
	return u
}

// wantRegistryKey checks that the registry key c receives opens to want.
func wantRegistryKey(t *testing.T, c *Client, priv *ecdh.PrivateKey, want []byte) {
	t.Helper()
	k := c.myKeys()
	if k.RegistryKey == nil {
		t.Fatal("me/keys without registry key")
	}
	if !bytes.Equal(unwrapKey(t, unb64(t, *k.RegistryKey), priv), want) {
		t.Error("the registry key does not open to the expected key")
	}
}

// wantYearKeys checks that c holds the keys of exactly these years.
func wantYearKeys(t *testing.T, c *Client, priv *ecdh.PrivateKey, years ...*RealYear) {
	t.Helper()
	k := c.myKeys()
	if len(k.SchoolYears) != len(years) {
		t.Fatalf("me/keys years = %d, want %d", len(k.SchoolYears), len(years))
	}
	got := map[string]string{}
	for _, y := range k.SchoolYears {
		got[y.SchoolYearID] = y.WrappedYearKey
	}
	for _, y := range years {
		if got[y.Year.ID] == "" {
			t.Fatalf("me/keys lacks year %s", y.Year.Label)
		}
		if !bytes.Equal(unwrapKey(t, unb64(t, got[y.Year.ID]), priv), y.YearKey) {
			t.Errorf("the key of year %s does not open to the expected key", y.Year.Label)
		}
	}
}

// wantInitiativeKeys checks that c holds exactly these initiative keys.
func wantInitiativeKeys(t *testing.T, c *Client, priv *ecdh.PrivateKey, want map[string][]byte) {
	t.Helper()
	got := c.meKeysInitiatives()
	if len(got) != len(want) {
		t.Fatalf("me/keys initiatives = %d, want %d", len(got), len(want))
	}
	for id, key := range want {
		if got[id] == "" {
			t.Fatalf("me/keys lacks initiative %s", id)
		}
		if !bytes.Equal(unwrapKey(t, unb64(t, got[id]), priv), key) {
			t.Errorf("the key of initiative %s does not open to the expected key", id)
		}
	}
}

// wantSessionClosed checks that the client's session no longer exists.
func wantSessionClosed(t *testing.T, who string, c *Client) {
	t.Helper()
	if r := c.Get("/auth/session"); r.Status != http.StatusUnauthorized {
		t.Errorf("session of %s = %d, want 401: it had to be closed", who, r.Status)
	}
}

// stateDump dumps the database without the tables that may legitimately
// change when an operation is refused.
func (e *Env) stateDump() string {
	e.t.Helper()
	skip := map[string]bool{"audit_log": true, "backup_state": true, "user_session": true}
	var out []string
	for _, section := range strings.Split("\n"+e.dbDump(), "\n== ") {
		if name, _, _ := strings.Cut(section, " "); !skip[name] {
			out = append(out, section)
		}
	}
	return strings.Join(out, "\n== ")
}

func (e *Env) wantUnchanged(when, before string) {
	e.t.Helper()
	if e.stateDump() != before {
		e.t.Errorf("%s: the database changed", when)
	}
}

// ---------------------------------------------------------------------------
// Backups
// ---------------------------------------------------------------------------

type backupFile struct {
	FileName  string    `json:"file_name"`
	CreatedAt time.Time `json:"created_at"`
	Size      int64     `json:"size"`
}

type backupStatus struct {
	Folder          *string     `json:"folder"`
	FolderManaged   bool        `json:"folder_managed"`
	FolderAvailable bool        `json:"folder_available"`
	LastBackup      *backupFile `json:"last_backup"`
	LastError       *struct {
		Code       string    `json:"code"`
		OccurredAt time.Time `json:"occurred_at"`
	} `json:"last_error"`
	Reminder    bool `json:"reminder"`
	BackupCount int  `json:"backup_count"`
}

type backupCreated struct {
	backupFile
	Deleted int `json:"deleted"`
}

func (c *Client) backupStatus() backupStatus {
	c.t.Helper()
	r := c.Get(backupsPath)
	wantStatus(c.t, r, http.StatusOK)
	var s backupStatus
	r.JSON(c.t, &s)
	return s
}

func (c *Client) backup() backupCreated {
	c.t.Helper()
	r := c.Post(backupsPath, nil)
	wantStatus(c.t, r, http.StatusCreated)
	var b backupCreated
	r.JSON(c.t, &b)
	return b
}

const backupSuffix = ".scrinium-backup"

var backupNameRE = regexp.MustCompile(`^scrinium-` + schoolCode + `-(\d{8}-\d{6})(-[2-9]|-[1-9]\d+)?\.scrinium-backup$`)

// backupNames lists the backups in dir, sorted by name.
func backupNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), backupSuffix) {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// blockBackups makes the backups written at the current (fake) time fail:
// the names they would use for the ".partial" file are taken by non-empty
// folders. from is the first suffix blocked: 1 blocks every backup, 2 lets
// one succeed. The returned function removes the obstacle.
func (f *KeyFixture) blockBackups(from int) (unblock func()) {
	f.t.Helper()
	var dirs []string
	base := "scrinium-" + schoolCode + "-" + f.E.Now().UTC().Format("20060102-150405")
	for i := from; i <= 40; i++ {
		name := base
		if i > 1 {
			name = fmt.Sprintf("%s-%d", base, i)
		}
		d := filepath.Join(f.Dir, name+backupSuffix+".partial")
		if err := os.MkdirAll(filepath.Join(d, "obstacle"), 0o700); err != nil {
			f.t.Fatal(err)
		}
		dirs = append(dirs, d)
	}
	return func() {
		for _, d := range dirs {
			if err := os.RemoveAll(d); err != nil {
				f.t.Fatal(err)
			}
		}
	}
}

const backupMagic = "SCRINIUM-BACKUP\n"

// backupHeader is the JSON header of a backup file (spec §3.1).
type backupHeader struct {
	Version          int       `json:"version"`
	CreatedAt        time.Time `json:"created_at"`
	AppVersion       *string   `json:"app_version"`
	SchemaVersion    int64     `json:"schema_version"`
	SchoolID         string    `json:"school_id"`
	SchoolCode       string    `json:"school_code"`
	SchoolName       string    `json:"school_name"`
	DBSize           int64     `json:"db_size"`
	SigningPublicKey string    `json:"signing_public_key"`
	SchoolYears      []struct {
		ID         string `json:"id"`
		Label      string `json:"label"`
		AppKeysEnc string `json:"app_keys_enc"`
	} `json:"school_years"`
}

// parsedBackup is a backup file split into its parts.
type parsedBackup struct {
	Header    backupHeader
	RawHeader []byte
	DB        []byte
	Signature []byte
	Signed    []byte // everything before the signature
}

func parseBackup(t *testing.T, data []byte) parsedBackup {
	t.Helper()
	if len(data) < 20+64 || string(data[:16]) != backupMagic {
		t.Fatalf("not a backup file (%d bytes)", len(data))
	}
	n := int(binary.BigEndian.Uint32(data[16:20]))
	if 20+n+64 > len(data) {
		t.Fatalf("header of %d bytes in a file of %d", n, len(data))
	}
	p := parsedBackup{
		RawHeader: data[20 : 20+n],
		DB:        data[20+n : len(data)-64],
		Signature: data[len(data)-64:],
		Signed:    data[:len(data)-64],
	}
	if err := json.Unmarshal(p.RawHeader, &p.Header); err != nil {
		t.Fatalf("backup header: %v", err)
	}
	return p
}

func readBackup(t *testing.T, path string) ([]byte, parsedBackup) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data, parseBackup(t, data)
}

func (p parsedBackup) signatureOK(t *testing.T) bool {
	t.Helper()
	pub := unb64(t, p.Header.SigningPublicKey)
	if len(pub) != ed25519.PublicKeySize {
		t.Fatalf("signing_public_key is %d bytes", len(pub))
	}
	sum := sha256.Sum256(p.Signed)
	return ed25519.Verify(pub, sum[:], p.Signature)
}

// appKeys opens app_keys_enc of the i-th year with its epoch key.
func (p parsedBackup) appKeys(t *testing.T, i int, epochKey []byte) map[string][]byte {
	t.Helper()
	y := p.Header.SchoolYears[i]
	plain := openEpochLayer(t, hkdf32(t, epochKey, nil, "scrinium/backup"), y.ID, unb64(t, y.AppKeysEnc))
	var m map[string]string
	if err := json.Unmarshal(plain, &m); err != nil {
		t.Fatalf("app_keys_enc: %v", err)
	}
	out := map[string][]byte{}
	for k, v := range m {
		out[k] = unb64(t, v)
	}
	return out
}

// signingKey turns the stored audit/signing key (seed or full private key)
// into an Ed25519 private key.
func signingKey(t *testing.T, b []byte) ed25519.PrivateKey {
	t.Helper()
	switch len(b) {
	case ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(b)
	case ed25519.PrivateKeySize:
		return ed25519.PrivateKey(b)
	}
	t.Fatalf("audit/signing is %d bytes, want an Ed25519 seed or private key", len(b))
	return nil
}

// forge rebuilds the file with edited header fields and signs it with key,
// leaving signing_public_key as edit sets it.
func (p parsedBackup) forge(t *testing.T, key ed25519.PrivateKey, edit func(h map[string]any)) []byte {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(p.RawHeader))
	dec.UseNumber()
	var h map[string]any
	if err := dec.Decode(&h); err != nil {
		t.Fatal(err)
	}
	edit(h)
	raw := mustJSON(t, h)
	out := []byte(backupMagic)
	out = binary.BigEndian.AppendUint32(out, uint32(len(raw)))
	out = append(out, raw...)
	out = append(out, p.DB...)
	sum := sha256.Sum256(out)
	return append(out, ed25519.Sign(key, sum[:])...)
}

// openDB writes the database of the backup to a file and opens it.
func (p parsedBackup) openDB(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "copy.db")
	if err := os.WriteFile(path, p.DB, 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// queryBackup runs a SELECT on the database of the backup.
func (p parsedBackup) query(t *testing.T, q string, args ...any) [][]any {
	t.Helper()
	rows, err := p.openDB(t).Query(q, args...)
	if err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	defer rows.Close()
	return scanAll(t, rows)
}

// ---------------------------------------------------------------------------
// Restore
// ---------------------------------------------------------------------------

type restoreCandidate struct {
	RestoreID   string    `json:"restore_id"`
	CreatedAt   time.Time `json:"created_at"`
	SchoolCode  string    `json:"school_code"`
	SchoolName  string    `json:"school_name"`
	SchoolYears []struct {
		ID    string `json:"id"`
		Label string `json:"label"`
	} `json:"school_years"`
}

func (c *Client) uploadBackup(data []byte) *Response {
	c.t.Helper()
	return c.Raw(http.MethodPost, restorePath, data, map[string]string{"Content-Type": "application/octet-stream"})
}

func (c *Client) uploadOK(data []byte) restoreCandidate {
	c.t.Helper()
	r := c.uploadBackup(data)
	wantStatus(c.t, r, http.StatusCreated)
	var out restoreCandidate
	r.JSON(c.t, &out)
	if out.RestoreID == "" {
		c.t.Fatalf("empty restore_id: %s", r.Body)
	}
	return out
}

func epochEntry(yearID string, key []byte) map[string]any {
	return map[string]any{"school_year_id": yearID, "epoch_key": b64(key)}
}

func (c *Client) restore(id string, entries ...map[string]any) *Response {
	c.t.Helper()
	if entries == nil {
		entries = []map[string]any{}
	}
	return c.Post(restorePath+"/"+id, map[string]any{"epoch_keys": entries})
}

// ---------------------------------------------------------------------------
// Recovery
// ---------------------------------------------------------------------------

type namedWrappedKey struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	WrappedKey string `json:"wrapped_key"`
}

type recoveryStart struct {
	RecoveryID string `json:"recovery_id"`
	Challenges []struct {
		SchoolYearID string `json:"school_year_id"`
		Challenge    string `json:"challenge"`
	} `json:"challenges"`
}

type recoveryMaterial struct {
	Argon2     Argon2 `json:"argon2"`
	Principals []struct {
		ID        string `json:"id"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
		Username  string `json:"username"`
	} `json:"principals"`
	SchoolYears []struct {
		ID                 string            `json:"id"`
		Label              string            `json:"label"`
		WrappedYearKey     string            `json:"wrapped_year_key"`
		WrappedRegistryKey string            `json:"wrapped_registry_key"`
		Initiatives        []namedWrappedKey `json:"initiatives"`
	} `json:"school_years"`
	MissingYears []string `json:"missing_years"`
}

func recoveryStep(id, step string) string { return recoveriesPath + "/" + id + "/" + step }

func publicKeysBody(keys ...[]byte) map[string]any {
	list := []string{}
	for _, k := range keys {
		list = append(list, b64(k))
	}
	return map[string]any{"recovery_public_keys": list}
}

func (c *Client) startRecovery(years ...*RealYear) recoveryStart {
	c.t.Helper()
	var keys [][]byte
	for _, y := range years {
		keys = append(keys, y.Priv.PublicKey().Bytes())
	}
	r := c.Post(recoveriesPath, publicKeysBody(keys...))
	wantStatus(c.t, r, http.StatusCreated)
	var s recoveryStart
	r.JSON(c.t, &s)
	if s.RecoveryID == "" || len(s.Challenges) != len(years) {
		c.t.Fatalf("recovery start = %s, want an id and %d challenges", r.Body, len(years))
	}
	return s
}

// answers decrypts the challenges with the private keys of the sheets.
func (s recoveryStart) answers(t *testing.T, years ...*RealYear) map[string]any {
	t.Helper()
	list := []map[string]any{}
	for _, ch := range s.Challenges {
		for _, y := range years {
			if y.Year.ID == ch.SchoolYearID {
				list = append(list, map[string]any{
					"school_year_id": ch.SchoolYearID,
					"answer":         b64(unwrapKey(t, unb64(t, ch.Challenge), y.Priv)),
				})
			}
		}
	}
	return map[string]any{"answers": list}
}

// proveRecovery starts a recovery and proves the possession of the sheets.
func (c *Client) proveRecovery(years ...*RealYear) (string, recoveryMaterial) {
	c.t.Helper()
	s := c.startRecovery(years...)
	r := c.Post(recoveryStep(s.RecoveryID, "prove"), s.answers(c.t, years...))
	wantStatus(c.t, r, http.StatusOK)
	var m recoveryMaterial
	r.JSON(c.t, &m)
	return s.RecoveryID, m
}

// recovered is what the browser prepares to complete a recovery.
type recovered struct {
	P    *Principal
	Priv *ecdh.PrivateKey
	Body map[string]any
}

// prepareRecovery asks for a TOTP secret and rewraps the keys of m for a new
// key pair.
func (c *Client) prepareRecovery(id string, m recoveryMaterial, mode, userID, username string, years ...*RealYear) *recovered {
	c.t.Helper()
	r := c.Post(recoveryStep(id, "totp"), map[string]any{"username": username})
	wantStatus(c.t, r, http.StatusOK)
	var sec TOTPSecret
	r.JSON(c.t, &sec)
	if label := otpauthLabel(c.t, sec.OtpauthURI); label != "Scrinium:"+username {
		c.t.Errorf("otpauth label = %q, want Scrinium:%s", label, username)
	}
	priv := genP256(c.t)
	pub := priv.PublicKey().Bytes()
	rec := &recovered{Priv: priv, P: &Principal{
		Username:      username,
		AuthSecret:    newAuthSecret(c.t),
		TOTPSecret:    sec.Secret,
		PublicKey:     pub,
		EncPrivateKey: sealEnv(c.t, randBytes(c.t, 32), priv.Bytes()),
		Argon2:        m.Argon2,
	}}
	rewrap := func(wrapped string, y *RealYear) string {
		return b64(wrapKey(c.t, unwrapKey(c.t, unb64(c.t, wrapped), y.Priv), pub))
	}
	yearList, iniList, registry := []map[string]any{}, []map[string]any{}, ""
	for _, my := range m.SchoolYears {
		for _, y := range years {
			if y.Year.ID != my.ID {
				continue
			}
			registry = rewrap(my.WrappedRegistryKey, y)
			yearList = append(yearList, map[string]any{"id": my.ID, "wrapped_year_key": rewrap(my.WrappedYearKey, y)})
			for _, i := range my.Initiatives {
				iniList = append(iniList, map[string]any{"id": i.ID, "wrapped_key": rewrap(i.WrappedKey, y)})
			}
		}
	}
	rec.Body = map[string]any{
		"mode":                  mode,
		"user_id":               userID,
		"auth_secret":           b64(rec.P.AuthSecret),
		"public_key":            b64(pub),
		"encrypted_private_key": b64(rec.P.EncPrivateKey),
		"wrapped_registry_key":  registry,
		"school_years":          yearList,
		"initiatives":           iniList,
	}
	if mode == "takeover" {
		rec.P.FirstName, rec.P.LastName = "Ottavia", "Subentrini"
		rec.Body["first_name"], rec.Body["last_name"] = rec.P.FirstName, rec.P.LastName
		rec.Body["username"] = username
	}
	return rec
}

// completeRecovery sends the body with a current TOTP code.
func (c *Client) completeRecovery(id string, rec *recovered) *Response {
	c.t.Helper()
	rec.Body["totp_code"] = totpAt(c.t, rec.P.TOTPSecret, c.env.Now())
	r := c.Post(recoveryStep(id, "complete"), rec.Body)
	if r.Status == http.StatusNoContent {
		rec.P.lastStep = c.env.Now().Unix() / 30
	}
	return r
}

// recover runs a whole recovery and logs the recovered user in.
func (f *KeyFixture) recover(mode, userID, username string, years ...*RealYear) (*Client, *recovered) {
	f.t.Helper()
	c := f.E.newClient()
	id, m := c.proveRecovery(years...)
	rec := c.prepareRecovery(id, m, mode, userID, username, years...)
	wantStatus(f.t, c.completeRecovery(id, rec), http.StatusNoContent)
	c.login(rec.P, "/")
	return c, rec
}

// ---------------------------------------------------------------------------
// Rotation
// ---------------------------------------------------------------------------

type keyHolder struct {
	UserID         string  `json:"user_id"`
	FirstName      string  `json:"first_name"`
	LastName       string  `json:"last_name"`
	Role           string  `json:"role"`
	PublicKey      string  `json:"public_key"`
	KeyAttestation *string `json:"key_attestation"`
}

type registrySnapshot struct {
	Revision string `json:"revision"`
	Students []struct {
		ID               string `json:"id"`
		EncryptedProfile string `json:"encrypted_profile"`
	} `json:"students"`
	Holders     []keyHolder `json:"holders"`
	SchoolYears []struct {
		ID                string `json:"id"`
		Label             string `json:"label"`
		RecoveryPublicKey string `json:"recovery_public_key"`
	} `json:"school_years"`
}

type initiativeSnapshot struct {
	Revision    string `json:"revision"`
	KeyID       string `json:"key_id"`
	Credentials []struct {
		ID                 string  `json:"id"`
		AiIDEnc            string  `json:"ai_id_enc"`
		InitialPasswordEnc *string `json:"initial_password_enc"`
	} `json:"credentials"`
	Holders           []keyHolder `json:"holders"`
	RecoveryPublicKey string      `json:"recovery_public_key"`
}

type rotationResult struct {
	Records int         `json:"records"`
	Backup  *backupFile `json:"backup"`
}

type revokedHolder struct {
	FirstName string    `json:"first_name"`
	LastName  string    `json:"last_name"`
	RevokedAt time.Time `json:"revoked_at"`
}

type keyList struct {
	Registry struct {
		SuggestedBy []revokedHolder `json:"suggested_by"`
	} `json:"registry"`
	Initiatives []struct {
		ID          string          `json:"id"`
		Name        string          `json:"name"`
		Held        bool            `json:"held"`
		SuggestedBy []revokedHolder `json:"suggested_by"`
	} `json:"initiatives"`
}

func (c *Client) keyList() keyList {
	c.t.Helper()
	r := c.Get(keysPath)
	wantStatus(c.t, r, http.StatusOK)
	var k keyList
	r.JSON(c.t, &k)
	return k
}

func (c *Client) registrySnapshot() registrySnapshot {
	c.t.Helper()
	r := c.Post(registryKeyPath+"/snapshot", nil)
	wantStatus(c.t, r, http.StatusOK)
	var s registrySnapshot
	r.JSON(c.t, &s)
	return s
}

func (c *Client) initiativeSnapshot(iniID string) initiativeSnapshot {
	c.t.Helper()
	r := c.Post(initiativeKeyPath(iniID)+"/snapshot", nil)
	wantStatus(c.t, r, http.StatusOK)
	var s initiativeSnapshot
	r.JSON(c.t, &s)
	return s
}

// rotateRegistryBody re-encrypts a snapshot with newKey, as the browser does.
func (f *KeyFixture) rotateRegistryBody(s registrySnapshot, newKey []byte) map[string]any {
	f.t.Helper()
	students, holders, years := []map[string]any{}, []map[string]any{}, []map[string]any{}
	for _, st := range s.Students {
		plain := openEnv(f.t, f.Registry, unb64(f.t, st.EncryptedProfile))
		var profile struct {
			ExternalID string `json:"external_id"`
		}
		if err := json.Unmarshal(plain, &profile); err != nil {
			f.t.Fatal(err)
		}
		var lookup any
		if h := lookupOf(f.t, newKey, profile.ExternalID); h != nil {
			lookup = b64(h)
		}
		students = append(students, map[string]any{
			"id": st.ID, "encrypted_profile": b64(sealEnv(f.t, newKey, plain)), "lookup_hmac": lookup,
		})
	}
	for _, h := range s.Holders {
		pub := unb64(f.t, h.PublicKey)
		holders = append(holders, map[string]any{
			"user_id":         h.UserID,
			"wrapped_key":     b64(wrapKey(f.t, newKey, pub)),
			"key_attestation": b64(attestPublicKey(f.t, newKey, h.UserID, pub)),
		})
	}
	for _, y := range s.SchoolYears {
		years = append(years, map[string]any{
			"id": y.ID, "wrapped_registry_key": b64(wrapKey(f.t, newKey, unb64(f.t, y.RecoveryPublicKey))),
		})
	}
	return map[string]any{"revision": s.Revision, "students": students, "holders": holders, "school_years": years}
}

// rotateInitiativeBody re-encrypts a snapshot from old to newKey.
func (f *KeyFixture) rotateInitiativeBody(s initiativeSnapshot, old, newKey []byte) map[string]any {
	f.t.Helper()
	creds, holders := []map[string]any{}, []map[string]any{}
	for _, c := range s.Credentials {
		raw := openEnv(f.t, old, unb64(f.t, c.AiIDEnc))
		var pwd any
		if c.InitialPasswordEnc != nil {
			pwd = b64(sealEnv(f.t, newKey, openEnv(f.t, old, unb64(f.t, *c.InitialPasswordEnc))))
		}
		creds = append(creds, map[string]any{
			"id": c.ID, "ai_id_enc": b64(sealEnv(f.t, newKey, raw)),
			"ai_id_index": b64(aiIDIndex(f.t, newKey, raw)), "initial_password_enc": pwd,
		})
	}
	for _, h := range s.Holders {
		holders = append(holders, map[string]any{
			"user_id": h.UserID, "wrapped_key": b64(wrapKey(f.t, newKey, unb64(f.t, h.PublicKey))),
		})
	}
	return map[string]any{
		"revision": s.Revision, "key_id": b64(keyIDOf(newKey)), "credentials": creds, "holders": holders,
		"wrapped_key_recovery": b64(wrapKey(f.t, newKey, unb64(f.t, s.RecoveryPublicKey))),
	}
}

func decodeRotation(t *testing.T, r *Response) rotationResult {
	t.Helper()
	wantStatus(t, r, http.StatusOK)
	var out rotationResult
	r.JSON(t, &out)
	return out
}

// rotateRegistry runs a whole rotation; f.Registry becomes the new key.
func (f *KeyFixture) rotateRegistry() rotationResult {
	f.t.Helper()
	key := randBytes(f.t, 32)
	out := decodeRotation(f.t, f.C.Post(registryKeyPath+"/rotate", f.rotateRegistryBody(f.C.registrySnapshot(), key)))
	f.Registry = key
	return out
}

// rotateInitiative runs a whole rotation; k gets the new key.
func (f *KeyFixture) rotateInitiative(iniID string, k *InitKeys) rotationResult {
	f.t.Helper()
	key := randBytes(f.t, 32)
	body := f.rotateInitiativeBody(f.C.initiativeSnapshot(iniID), k.Key, key)
	out := decodeRotation(f.t, f.C.Post(initiativeKeyPath(iniID)+"/rotate", body))
	k.Key, k.KeyID = key, keyIDOf(key)
	return out
}

// entries returns a list of the body, to alter it in the tests.
func entries(body map[string]any, key string) []map[string]any {
	return body[key].([]map[string]any)
}
