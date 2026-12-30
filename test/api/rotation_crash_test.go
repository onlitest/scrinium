package apitest

// US-11: a key rotation interrupted by the death of the process (fetta-4 §6,
// docs/03 "Revocare e ruotare": the operation is atomic and there is always a
// usable backup). The real server runs as a child process, is killed with
// SIGKILL at many moments of a rotation and is started again on the same data.

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ed25519"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/config"
)

const (
	crashRecords   = 2000 // students, each with a credential
	crashProcesses = 4    // scenarios running at the same time
)

// ---------------------------------------------------------------------------
// Seed: the prepared installation that every scenario copies
// ---------------------------------------------------------------------------

// keyring is the pair of data keys in force; a rotation replaces one of them.
type keyring struct{ registry, initiative []byte }

func (k keyring) equal(o keyring) bool {
	return bytes.Equal(k.registry, o.registry) && bytes.Equal(k.initiative, o.initiative)
}

type crashSeed struct {
	f        *KeyFixture
	ini      Initiative
	keys     keyring
	teacher  *Teacher              // holds both keys, with an open session
	students map[string][]byte     // id → plain profile
	creds    map[string]CredSecret // id → pseudonym and password
	backups  []string              // made before the rotation
}

func externalID(i int) string { return fmt.Sprintf("S%05d", i) }

// newCrashSeed prepares the installation in-process, where the clock can be
// moved to use several TOTP codes, then closes it. The dates are the real ones
// because the child processes use the real clock.
func newCrashSeed(t *testing.T) *crashSeed {
	t.Helper()
	f := newKeyFixture(t, func(c *config.Config) {
		c.Clock.(*clock.Fake).Set(time.Now().Add(-10 * time.Minute))
	})
	s := &crashSeed{f: f, students: map[string][]byte{}, creds: map[string]CredSecret{}}

	rows := make([]map[string]any, crashRecords)
	for i := range rows {
		profile := mustJSON(t, map[string]string{
			"first_name": "Sintetico", "last_name": fmt.Sprintf("Numero %d", i), "external_id": externalID(i),
		})
		rows[i] = importRow(sealEnv(t, f.Registry, profile), lookupOf(t, f.Registry, externalID(i)), classIn(3, "A", ""))
	}
	wantStatus(t, f.C.Post("/api/v1/students/import", importBody(f.Year.ID, rows...)), http.StatusOK)
	list := f.C.listStudents(f.Year.ID, nil)
	for _, st := range list {
		s.students[st.ID] = openEnv(t, f.Registry, unb64(t, st.EncryptedProfile))
	}

	ini, k := f.createInitiative(expiring(time.Now().AddDate(0, 1, 0).Format("2006-01-02")),
		withField("expiry_override_reason", "Prova"))
	s.ini, s.keys = ini, keyring{f.Registry, k.Key}
	for _, sec := range f.generate(ini, k, list...) {
		s.creds[sec.ID] = *sec
	}

	s.teacher = f.holder("Adalgisa", "Bianchini", "teacher")
	f.grantAll(ini, k, s.teacher)
	// A revoked holder leaves a notice on both keys.
	gone := f.holder("Bruno", "Abatelli", "teacher")
	f.grantAll(ini, k, gone)
	wantStatus(t, f.C.Post(revokeUserPath(gone.ID), reasonBody("Prova")), http.StatusNoContent)

	// Today's backup: the servers will not start an automatic one.
	f.relogin(time.Now().Add(-time.Minute))
	f.E.SetTime(time.Now())
	f.C.backup()
	s.backups = backupNames(t, f.Dir)
	f.E.Stop()
	return s
}

func clonePrincipal(p *Principal) *Principal {
	c := *p
	return &c
}

// fixtureOn returns a copy of the seed's fixture that talks to e. Users are
// cloned, because every installation has its own used TOTP codes.
func (s *crashSeed) fixtureOn(t *testing.T, e *Env, c *Client, dir string, k keyring) *KeyFixture {
	base := *s.f.Fixture
	base.t, base.E, base.C, base.P = t, e, c, clonePrincipal(s.f.P)
	return &KeyFixture{Fixture: &base, Dir: dir, Registry: k.registry, First: s.f.First}
}

// ---------------------------------------------------------------------------
// The server as a child process
// ---------------------------------------------------------------------------

func buildServer(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "scrinium-server")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", bin, "github.com/onlitest/scrinium/cmd/scrinium-server")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// install is a data directory with the process that serves it.
type install struct {
	t      *testing.T
	bin    string
	root   string
	env    *Env // no in-process app: data paths, public URL and clock
	cmd    *exec.Cmd
	exited chan struct{}
	output *bytes.Buffer // read only after exited is closed
}

// newInstall prepares an empty installation, without a backup folder.
func newInstall(t *testing.T, bin string) *install {
	t.Helper()
	root := t.TempDir()
	data := filepath.Join(root, "data")
	for _, d := range []string{data, filepath.Join(root, "tmp")} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	in := &install{t: t, bin: bin, root: root, env: &Env{
		t: t, Clock: clock.NewFake(time.Now()), DataDir: data, DSN: filepath.Join(data, "scrinium.db"),
	}}
	t.Cleanup(in.kill)
	return in
}

// copyTree copies the files of a folder, with their modes and times, into
// another one, which may already exist.
func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		st, err := d.Info()
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, st.Mode().Perm())
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.WriteFile(dst, b, st.Mode().Perm()); err != nil {
			return err
		}
		return os.Chtimes(dst, st.ModTime(), st.ModTime())
	})
	if err != nil {
		t.Fatalf("copy %s: %v", from, err)
	}
}

// install is a copy of the seed.
func (s *crashSeed) install(t *testing.T, bin string) *install {
	t.Helper()
	in := newInstall(t, bin)
	for from, to := range map[string]string{s.f.E.DataDir: in.env.DataDir, s.f.Dir: in.backupDir()} {
		copyTree(t, from, to)
	}
	return in
}

func (in *install) backupDir() string { return filepath.Join(in.root, "backups") }

// start runs the server and waits until it answers. Only a port taken by
// someone else in the meantime is retried.
func (in *install) start() {
	in.t.Helper()
	for range 3 {
		if in.tryStart() {
			return
		}
		if !strings.Contains(in.output.String(), "bind: ") {
			break
		}
	}
	in.t.Fatalf("the server did not start\n%s", in.output)
}

func (in *install) tryStart() bool {
	in.t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		in.t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	in.env.Cfg.PublicURL = "http://" + addr
	in.output = &bytes.Buffer{}
	in.cmd = exec.Command(in.bin)
	in.cmd.Env = []string{
		"HOME=" + in.root,
		"TMPDIR=" + filepath.Join(in.root, "tmp"),
		"TMP=" + filepath.Join(in.root, "tmp"), // Windows
		"SCRINIUM_ADDR=" + addr,
		"SCRINIUM_PUBLIC_URL=" + in.env.Cfg.PublicURL,
		"SCRINIUM_DATA_DIR=" + in.env.DataDir,
		"SCRINIUM_KEYSTORE=file",
		"SCRINIUM_ARGON2_MEMORY_KIB=8192",
		"SCRINIUM_ARGON2_ITERATIONS=1",
	}
	if fileExists(in.backupDir()) {
		in.cmd.Env = append(in.cmd.Env, "SCRINIUM_BACKUP_DIR="+in.backupDir())
	}
	in.cmd.Stdout, in.cmd.Stderr = in.output, in.output
	if err := in.cmd.Start(); err != nil {
		in.t.Fatal(err)
	}
	exited := make(chan struct{})
	in.exited = exited
	go func(cmd *exec.Cmd) {
		_ = cmd.Wait()
		close(exited)
	}(in.cmd)

	probe := &http.Client{Timeout: time.Second}
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		resp, err := probe.Get(in.env.Cfg.PublicURL + "/api/v1/health")
		if err == nil {
			resp.Body.Close()
		}
		select {
		case <-exited: // the answer, if any, came from another process
			return false
		default:
		}
		if err == nil && resp.StatusCode == http.StatusOK {
			return true
		}
	}
	in.kill()
	return false
}

// kill sends SIGKILL to the process started by this install and waits for it.
func (in *install) kill() {
	if in.cmd == nil || in.cmd.Process == nil {
		return
	}
	_ = in.cmd.Process.Kill() // an error means that it has already exited
	<-in.exited
}

// newClient is a client that reaches the child process over the network.
func (in *install) newClient() *Client {
	c := in.env.newClient()
	tr := &http.Transport{}
	in.t.Cleanup(tr.CloseIdleConnections)
	c.HTTP.Transport = tr
	return c
}

// ---------------------------------------------------------------------------
// Moments of a rotation, seen from the files
// ---------------------------------------------------------------------------

type stage int

const (
	sent          stage = iota // request sent: checks and first copy
	firstPartial               // first backup being written and verified
	firstDone                  // transaction, up to its commit
	committing                 // commit being written to the WAL, then second copy
	secondPartial              // second backup being written and verified
	secondDone                 // answer
	answered
	stages
)

func (s stage) String() string {
	return [...]string{"sent", "first backup partial", "first backup done",
		"committing", "second backup partial", "second backup done", "answered"}[s]
}

// walGrowth tells the commit of a rotation, which rewrites every record, from
// the few pages of an audit row.
const walGrowth = 64 << 10

func (in *install) walSize() int64 {
	st, err := os.Stat(in.env.DSN + "-wal")
	if err != nil {
		return 0
	}
	return st.Size()
}

// stage derives the stage from the files, given the number of backups and the
// size of the WAL before the request.
func (in *install) stage(backups int, wal int64) stage {
	entries, _ := os.ReadDir(in.backupDir())
	done, partial := -backups, false
	for _, e := range entries {
		switch {
		case strings.HasSuffix(e.Name(), backupSuffix):
			done++
		case strings.HasSuffix(e.Name(), ".partial"):
			partial = true
		}
	}
	switch {
	case done >= 2:
		return secondDone
	case done == 1 && partial:
		return secondPartial
	case done == 1 && in.walSize() > wal+walGrowth:
		return committing
	case done == 1:
		return firstDone
	case partial:
		return firstPartial
	}
	return sent
}

// moment is a fraction of the way from a stage to the next one.
type moment struct {
	at       stage
	fraction float64
}

// killMoments are concentrated around the commit of the transaction.
var killMoments = []moment{
	{sent, 0.3}, {sent, 0.8},
	{firstPartial, 0}, {firstPartial, 0.5},
	{firstDone, 0}, {firstDone, 0.25}, {firstDone, 0.5}, {firstDone, 0.75}, {firstDone, 0.9}, {firstDone, 1},
	{committing, 0}, {committing, 0.02}, {committing, 0.05}, {committing, 0.1}, {committing, 0.5},
	{secondPartial, 0}, {secondPartial, 0.5},
	{secondDone, 0},
}

// timeline holds when each stage was first seen, from the request.
type timeline [stages]time.Duration

func (tl timeline) last() stage {
	out := sent
	for i, d := range tl {
		if d > 0 {
			out = stage(i)
		}
	}
	return out
}

func (tl timeline) delay(m moment) time.Duration {
	if m.at >= answered {
		return 0
	}
	return time.Duration(m.fraction * float64(tl[m.at+1]-tl[m.at]))
}

// rotateAndKill sends a prepared rotation and kills the process at m, using
// the durations in tl. It returns the answer, nil if the connection broke
// before a whole one arrived, and the timeline of this run.
func (in *install) rotateAndKill(c *Client, path string, body map[string]any, m moment, tl timeline) (*Response, timeline) {
	in.t.Helper()
	req, err := http.NewRequest(http.MethodPost, in.env.absURL(path), bytes.NewReader(mustJSON(in.t, body)))
	if err != nil {
		in.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)
	backups, wal := len(backupNames(in.t, in.backupDir())), in.walSize()

	answer := make(chan *Response, 1)
	start := time.Now()
	go func() {
		resp, err := c.HTTP.Do(req)
		if err != nil {
			answer <- nil
			return
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			answer <- nil
			return
		}
		answer <- &Response{Method: req.Method, Status: resp.StatusCode, Header: resp.Header, Body: b, URL: req.URL}
	}()

	var seen timeline
	var out *Response
	reached, got := sent, false
	var killAt time.Time
	for {
		if !got {
			select {
			case out = <-answer:
				got = true
			default:
			}
		}
		now, cur := time.Now(), answered
		if !got {
			cur = max(reached, in.stage(backups, wal))
		}
		for ; reached < cur; reached++ {
			seen[reached+1] = now.Sub(start)
		}
		if killAt.IsZero() && reached >= m.at {
			killAt = now.Add(tl.delay(m))
		}
		if !killAt.IsZero() && !now.Before(killAt) || got {
			break
		}
		time.Sleep(100 * time.Microsecond)
	}
	in.kill()
	if !got {
		out = <-answer
	}
	return out, seen
}

// ---------------------------------------------------------------------------
// The invariant
// ---------------------------------------------------------------------------

// ringOf returns the keys that the logged-in user receives.
func (s *crashSeed) ringOf(t *testing.T, c *Client, priv *ecdh.PrivateKey) keyring {
	t.Helper()
	k := c.myKeys()
	ini := c.meKeysInitiatives()
	if k.RegistryKey == nil || ini[s.ini.ID] == "" {
		t.Fatal("me/keys lacks the registry key or the key of the initiative")
	}
	return keyring{unwrapKey(t, unb64(t, *k.RegistryKey), priv), unwrapKey(t, unb64(t, ini[s.ini.ID]), priv)}
}

// opensWith is openEnv for many records: it reports a wrong key and goes on.
func opensWith(t *testing.T, key []byte, env string) []byte {
	t.Helper()
	raw := unb64(t, env)
	if len(raw) < 17 || !bytes.Equal(raw[1:17], keyIDOf(key)) {
		return nil
	}
	return openEnv(t, key, raw)
}

// wantOneRing logs everyone in on f's installation and checks that every key
// and every record belongs to the same keyring, one of allowed, with the
// contents of the seed. It returns that keyring; f.C is then the principal.
func (s *crashSeed) wantOneRing(t *testing.T, f *KeyFixture, newClient func() *Client, teacher *Principal, allowed ...keyring) keyring {
	t.Helper()
	f.C = newClient()
	f.C.login(f.P, "/")
	ring := s.ringOf(t, f.C, f.UserPriv)
	if !slices.ContainsFunc(allowed, ring.equal) {
		t.Fatal("the principal's keys are neither the old ones nor the new ones")
	}
	f.Registry = ring.registry
	wantYearKeys(t, f.C, f.UserPriv, s.f.First)

	// The other holder.
	tc := newClient()
	tc.login(teacher, "/")
	if !s.ringOf(t, tc, s.teacher.Priv).equal(ring) {
		t.Error("the teacher and the principal have different keys")
	}
	for id, pub := range map[string][]byte{f.UserID: f.P.PublicKey, s.teacher.ID: s.teacher.P.PublicKey} {
		att := f.user(id).KeyAttestation
		// The principal has an attestation only after a rotation.
		if (id == s.teacher.ID || att != nil) && !strIs(att, b64(attestPublicKey(t, ring.registry, id, pub))) {
			t.Errorf("the attestation of %s is not made with the current registry key", id)
		}
	}

	// The recovery sheet.
	_, m := newClient().proveRecovery(s.f.First)
	if len(m.SchoolYears) != 1 || len(m.SchoolYears[0].Initiatives) != 1 {
		t.Fatalf("recovery material = %+v, want one year and one initiative", m)
	}
	y := m.SchoolYears[0]
	sheet := keyring{
		unwrapKey(t, unb64(t, y.WrappedRegistryKey), s.f.First.Priv),
		unwrapKey(t, unb64(t, y.Initiatives[0].WrappedKey), s.f.First.Priv),
	}
	if !sheet.equal(ring) {
		t.Error("the recovery sheet opens other keys than the principal's")
	}

	s.wantStudents(t, f, ring.registry)
	s.wantCredentials(t, f, tc, ring.initiative)
	f.wantAuditOK()
	return ring
}

func (s *crashSeed) wantStudents(t *testing.T, f *KeyFixture, key []byte) {
	t.Helper()
	list := f.C.listStudents(f.Year.ID, url.Values{"include_unassigned": {"true"}})
	if len(list) != len(s.students) {
		t.Fatalf("students = %d, want %d", len(list), len(s.students))
	}
	bad, badIndex := 0, 0
	for _, st := range list {
		plain := opensWith(t, key, st.EncryptedProfile)
		if plain == nil || !bytes.Equal(plain, s.students[st.ID]) {
			bad++
			continue
		}
		var profile struct {
			ExternalID string `json:"external_id"`
		}
		(&Response{Body: plain}).JSON(t, &profile)
		if !strIs(st.LookupHMAC, b64(lookupOf(t, key, profile.ExternalID))) {
			badIndex++
		}
	}
	if bad+badIndex > 0 {
		t.Errorf("of %d students, %d profiles and %d lookup indexes do not belong to the current key", len(list), bad, badIndex)
	}
}

func (s *crashSeed) wantCredentials(t *testing.T, f *KeyFixture, teacher *Client, key []byte) {
	t.Helper()
	if got := f.getInitiative(s.ini.ID).KeyID; got != b64(keyIDOf(key)) {
		t.Errorf("key_id of the initiative = %s, want the one of the current key", got)
	}
	rows := f.C.initiativeSnapshot(s.ini.ID).Credentials
	if len(rows) != len(s.creds) {
		t.Fatalf("credentials = %d, want %d", len(rows), len(s.creds))
	}
	indexes := map[string][]byte{}
	for _, v := range f.E.query("SELECT id, ai_id_index FROM credential") {
		indexes[asText(v[0])], _ = asBytes(v[1])
	}
	bad, badIndex := 0, 0
	for _, r := range rows {
		want := s.creds[r.ID]
		if r.InitialPasswordEnc == nil || !bytes.Equal(opensWith(t, key, r.AiIDEnc), want.Raw) ||
			string(opensWith(t, key, *r.InitialPasswordEnc)) != want.Password {
			bad++
			continue
		}
		if !bytes.Equal(indexes[r.ID], aiIDIndex(t, key, want.Raw)) {
			badIndex++
		}
	}
	if bad+badIndex > 0 {
		t.Errorf("of %d credentials, %d contents and %d pseudonym indexes do not belong to the current key", len(rows), bad, badIndex)
	}
	// The index as a teacher uses it.
	one := s.creds[rows[0].ID]
	got := teacher.lookupOK(pseudonymBody("audit", lookupEntry(s.ini.ID, aiIDIndex(t, key, one.Raw))))
	if got.Credential.ID != rows[0].ID {
		t.Errorf("lookup = %s, want %s", got.Credential.ID, rows[0].ID)
	}
}

// wantBackups checks every file with the name of a backup and restores, on an
// empty installation, those made since the seed. It returns their keyrings by
// file name.
func (s *crashSeed) wantBackups(t *testing.T, bin string, f *KeyFixture, teacher *Principal, allowed ...keyring) map[string]keyring {
	t.Helper()
	names := backupNames(t, f.Dir)
	out := map[string]keyring{}
	for _, n := range names {
		data, p := readBackup(t, filepath.Join(f.Dir, n))
		if !backupNameRE.MatchString(n) || !p.signatureOK(t) || p.Header.DBSize != int64(len(p.DB)) {
			t.Errorf("%s is not a complete, signed backup", n)
			continue
		}
		pub := signingKey(t, p.appKeys(t, 0, f.YearKeys.EpochKey)["audit/signing"]).Public().(ed25519.PublicKey)
		if b64(pub) != p.Header.SigningPublicKey {
			t.Errorf("%s is not signed with the key it contains", n)
		}
		if slices.Contains(s.backups, n) {
			continue
		}
		in := newInstall(t, bin)
		in.start()
		c := in.newClient()
		cand := c.uploadOK(data)
		wantStatus(t, c.restore(cand.RestoreID, epochEntry(f.Year.ID, f.YearKeys.EpochKey)), http.StatusNoContent)
		restored := s.fixtureOn(t, in.env, c, "", keyring{})
		restored.P = clonePrincipal(f.P)
		out[n] = s.wantOneRing(t, restored, in.newClient, clonePrincipal(teacher), allowed...)
		in.kill()
	}
	st := f.C.backupStatus()
	if st.BackupCount != len(names) || st.LastBackup == nil || !slices.Contains(names, st.LastBackup.FileName) {
		t.Errorf("backup status = %+v, want the %d complete files %v", st, len(names), names)
	}
	return out
}

// ---------------------------------------------------------------------------
// Scenarios
// ---------------------------------------------------------------------------

// rotationKind says which key a scenario rotates.
type rotationKind struct {
	name, entity string
	path         func(s *crashSeed) string
	rotated      func(k keyring, key []byte) keyring
	body         func(s *crashSeed, f *KeyFixture, k keyring, key []byte) map[string]any
	suggested    func(k keyList) int
}

var rotationKinds = []rotationKind{
	{
		name: "registry", entity: "registry_key",
		path:    func(*crashSeed) string { return registryKeyPath },
		rotated: func(k keyring, key []byte) keyring { return keyring{key, k.initiative} },
		body: func(_ *crashSeed, f *KeyFixture, _ keyring, key []byte) map[string]any {
			return f.rotateRegistryBody(f.C.registrySnapshot(), key)
		},
		suggested: func(k keyList) int { return len(k.Registry.SuggestedBy) },
	},
	{
		name: "initiative", entity: "initiative_key",
		path:    func(s *crashSeed) string { return initiativeKeyPath(s.ini.ID) },
		rotated: func(k keyring, key []byte) keyring { return keyring{k.registry, key} },
		body: func(s *crashSeed, f *KeyFixture, k keyring, key []byte) map[string]any {
			return f.rotateInitiativeBody(f.C.initiativeSnapshot(s.ini.ID), k.initiative, key)
		},
		suggested: func(k keyList) int { return len(k.Initiatives[0].SuggestedBy) },
	},
}

// crashResult is where a kill landed.
type crashResult struct {
	rotated bool // the new key is in force
	line    string
}

// crash runs one scenario: rotate, kill at m, restart, check, rotate again.
func (s *crashSeed) crash(t *testing.T, bin string, kind rotationKind, m moment, tl timeline) (crashResult, timeline) {
	t.Helper()
	in := s.install(t, bin)
	in.start()
	f := s.fixtureOn(t, in.env, in.newClient(), in.backupDir(), s.keys)
	teacher := clonePrincipal(s.teacher.P)
	// The code of the previous 30 s is valid too: the current one stays free
	// for the login after the crash.
	in.env.SetTime(time.Now().Add(-30 * time.Second))
	f.C.login(f.P, "/")

	key := randBytes(t, 32)
	fresh := kind.rotated(s.keys, key)
	answer, seen := in.rotateAndKill(f.C, kind.path(s)+"/rotate", kind.body(s, f, s.keys, key), m, tl)

	in.start()
	in.env.SetTime(time.Now())
	// Sessions are closed in the transaction of the rotation: read them
	// before anyone logs in again.
	old := in.newClient()
	old.Token = s.teacher.C.Token
	sessionStatus := old.Get("/auth/session").Status

	ring := s.wantOneRing(t, f, in.newClient, teacher, s.keys, fresh)
	rotated := ring.equal(fresh)
	res := crashResult{rotated, fmt.Sprintf("%-10s kill at %-21s +%3.0f%% (seen: %-21s) → %s key, answer received: %v",
		kind.name, m.at, m.fraction*100, seen.last(), map[bool]string{false: "old", true: "new"}[rotated], answer != nil)}
	t.Log(res.line)

	// What else the transaction writes is on the same side.
	wantSession, wantRows, wantNotices := http.StatusOK, 0, 1
	if rotated {
		wantSession, wantRows, wantNotices = http.StatusUnauthorized, 1, 0
	}
	if sessionStatus != wantSession {
		t.Errorf("session of the teacher = %d, want %d", sessionStatus, wantSession)
	}
	if n := countAudit(in.env.auditRows(), kind.entity, "rotated"); n != wantRows {
		t.Errorf("audit rows %s.rotated = %d, want %d", kind.entity, n, wantRows)
	}
	if n := kind.suggested(f.C.keyList()); n != wantNotices {
		t.Errorf("rotation notices = %d, want %d", n, wantNotices)
	}

	made := s.wantBackups(t, bin, f, teacher, s.keys, fresh)
	withKey := func(k keyring) bool {
		for _, r := range made {
			if r.equal(k) {
				return true
			}
		}
		return false
	}
	if rotated && !withKey(s.keys) {
		t.Errorf("the key changed without a backup under the old one: %d new backups", len(made))
	}
	if !rotated && withKey(fresh) {
		t.Error("a backup contains the new key, which is not in force")
	}
	if answer != nil {
		out := decodeRotation(t, answer)
		if !rotated {
			t.Error("the client got a success but the old key is in force")
		}
		if out.Records != crashRecords {
			t.Errorf("records = %d, want %d", out.Records, crashRecords)
		}
		if out.Backup == nil {
			t.Error("the answer has no second backup")
		} else if r, ok := made[out.Backup.FileName]; !ok || !r.equal(fresh) {
			t.Errorf("the backup of the answer, %s, does not contain the new key", out.Backup.FileName)
		}
	}

	// The rotation can be done again.
	key = randBytes(t, 32)
	out := decodeRotation(t, f.C.Post(kind.path(s)+"/rotate", kind.body(s, f, ring, key)))
	if out.Records != crashRecords || out.Backup == nil {
		t.Errorf("rotation after the crash = %+v, want %d records and a backup", out, crashRecords)
	}
	s.wantOneRing(t, f, in.newClient, teacher, kind.rotated(ring, key))
	return res, seen
}

func TestUS11_RotationKilledMidwayIsAtomic(t *testing.T) {
	if testing.Short() {
		t.Skip("runs and kills real servers")
	}
	t.Parallel()
	bin := buildServer(t)
	seed := newCrashSeed(t)

	// One rotation per key killed right after the answer: it also measures
	// how long the stages last.
	results := make([][]crashResult, len(rotationKinds))
	timelines := make([]timeline, len(rotationKinds))
	for i, kind := range rotationKinds {
		results[i] = make([]crashResult, len(killMoments)+1)
		t.Run(kind.name+"/answered", func(t *testing.T) {
			results[i][len(killMoments)], timelines[i] = seed.crash(t, bin, kind, moment{at: answered}, timeline{})
			t.Logf("stages first seen at %v", timelines[i])
		})
	}
	if t.Failed() {
		return // without a timeline the other moments mean nothing
	}

	slots := make(chan struct{}, crashProcesses)
	t.Run("killed", func(t *testing.T) {
		for i, kind := range rotationKinds {
			for j, m := range killMoments {
				t.Run(fmt.Sprintf("%s/%s+%.0f", kind.name, m.at, m.fraction*100), func(t *testing.T) {
					t.Parallel()
					slots <- struct{}{}
					defer func() { <-slots }()
					results[i][j], _ = seed.crash(t, bin, kind, m, timelines[i])
				})
			}
		}
	})
	for i, kind := range rotationKinds {
		landed := map[bool]int{}
		for _, r := range results[i] {
			if r.line != "" {
				landed[r.rotated]++
				t.Log(r.line)
			}
		}
		t.Logf("%s: %d kills left the old key, %d the new one", kind.name, landed[false], landed[true])
	}
}
