package apitest

// US-35: closing a year interrupted by the death of the process (fetta-5 §3.2
// and §9). The real server is killed with SIGKILL at many moments of a closing
// and started again: the year must be whole and usable, or shredded.

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/onlitest/scrinium/internal/clock"
	"github.com/onlitest/scrinium/internal/config"
)

// closingRecords are the students, each with a credential in each of the two
// initiatives to renew and in one that is not.
const closingRecords = 300

type closingSeed struct {
	f               *KeyFixture
	second          *RealYear
	extend, replace *IniData
	plain           *IniData
	teacher         *Teacher
}

func (s *closingSeed) initiatives() []*IniData { return []*IniData{s.extend, s.replace, s.plain} }

func (s *closingSeed) decisions() []*decision {
	return []*decision{decide(s.extend, "extend", reasonExtend), decide(s.replace, "replace", reasonReplace)}
}

// newClosingSeed prepares the installation in-process. The child processes use
// the real clock, so the year to close is the last one that really ended.
func newClosingSeed(t *testing.T) *closingSeed {
	t.Helper()
	now := time.Now()
	start := now.Year() - 1
	if now.Month() < time.September {
		start--
	}
	label := func(y int) string { return fmt.Sprintf("%d/%d", y, y+1) }

	dir := t.TempDir()
	e := newEnvWith(t, func(c *config.Config) {
		c.BackupDir = dir
		c.Clock.(*clock.Fake).Set(time.Date(start, 12, 20, 10, 0, 0, 0, time.UTC))
	})
	c := e.newClient()
	p, priv := c.activateReal(c.doSetup())
	c.login(p, "/")
	f := &KeyFixture{Fixture: &Fixture{t: t, E: e, C: c, P: p, UserPriv: priv}, Dir: dir, Registry: randBytes(t, 32)}
	f.First = f.openReal(label(start), true)
	f.Year, f.YearKeys, f.RecoveryPriv = f.First.Year, f.First.Keys, f.First.Priv
	f.AuditKey = auditKeyOf(t, f.YearKeys.EpochKey)
	f.UserID = c.session().User.ID
	s := &closingSeed{f: f}

	rows := make([]map[string]any, closingRecords)
	for i := range rows {
		profile := mustJSON(t, map[string]string{
			"first_name": "Sintetico", "last_name": fmt.Sprintf("Numero %d", i), "external_id": externalID(i),
		})
		rows[i] = importRow(sealEnv(t, f.Registry, profile), lookupOf(t, f.Registry, externalID(i)), classIn(3, "A", ""))
	}
	wantStatus(t, c.Post("/api/v1/students/import", importBody(f.Year.ID, rows...)), http.StatusOK)
	var students []*RealStudent
	for _, st := range c.listStudents(f.Year.ID, nil) {
		students = append(students, &RealStudent{Student: st})
	}
	beyond := now.AddDate(0, 2, 0).Format("2006-01-02")
	s.extend = f.inYear(f.First, "Tutor di matematica", beyond, students)
	s.replace = f.inYear(f.First, "Laboratorio di lingue", beyond, students)
	s.plain = f.inYear(f.First, "Biblioteca", f.Year.EndsOn, students)
	s.teacher = f.holder("Adalgisa", "Bianchini", "teacher")
	f.grantAll(s.extend.Initiative, s.extend.K, s.teacher)

	f.relogin(now.Add(-10 * time.Minute))
	s.second = f.openReal(label(start+1), false)
	f.handOverYear(s.teacher, s.second)
	// Today's backup: the servers will not start an automatic one.
	c.backup()
	e.Stop()
	return s
}

// closeStage is how far a closing went, seen from the files.
type closeStage int

const (
	closeSent       closeStage = iota // checks and transaction
	closeCommitting                   // commit being written to the WAL
	closeShredding                    // epoch key gone from the keystore
	closeBackup                       // backup being written, then the answer
	closeAnswered
	closeStages
)

func (s closeStage) String() string {
	return [...]string{"sent", "committing", "epoch key deleted", "backup", "answered"}[s]
}

type closeTimeline [closeStages]time.Duration

type closeMoment struct {
	at       closeStage
	fraction float64 // of the way to the next stage
}

// closeMoments are concentrated between the commit and the end of the
// destruction.
var closeMoments = []closeMoment{
	{closeSent, 0.1}, {closeSent, 0.4}, {closeSent, 0.7}, {closeSent, 0.9}, {closeSent, 1},
	{closeCommitting, 0}, {closeCommitting, 0.1}, {closeCommitting, 0.3}, {closeCommitting, 0.6}, {closeCommitting, 0.9}, {closeCommitting, 0.97}, {closeCommitting, 1},
	{closeShredding, 0}, {closeShredding, 0.5},
	{closeBackup, 0}, {closeBackup, 0.5},
}

func countFiles(dir string) int {
	entries, _ := os.ReadDir(dir)
	return len(entries)
}

// fileCount counts the files of the keystore, also in subfolders.
func fileCount(dir string) int {
	n := 0
	_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return nil
	})
	return n
}

// closeAndKill sends the prepared closing and kills the process at m. The
// answer is nil if the connection broke before a whole one arrived.
func (in *install) closeAndKill(c *Client, yearID string, body map[string]any, m closeMoment, tl closeTimeline) (*Response, closeTimeline) {
	in.t.Helper()
	req, err := http.NewRequest(http.MethodPost, in.env.absURL(closePath(yearID)), bytes.NewReader(mustJSON(in.t, body)))
	if err != nil {
		in.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)
	backups, keys, wal := countFiles(in.backupDir()), fileCount(in.env.keystoreDir()), in.walSize()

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

	var seen closeTimeline
	var out *Response
	var killAt time.Time
	reached, got := closeSent, false
	for {
		select {
		case out = <-answer:
			got = true
		default:
		}
		cur := reached
		switch {
		case got:
			cur = closeAnswered
		case countFiles(in.backupDir()) > backups:
			cur = max(cur, closeBackup)
		case fileCount(in.env.keystoreDir()) < keys:
			cur = max(cur, closeShredding)
		case in.walSize() > wal+walGrowth:
			cur = max(cur, closeCommitting)
		}
		now := time.Now()
		for ; reached < cur; reached++ {
			seen[reached+1] = now.Sub(start)
		}
		if killAt.IsZero() && reached >= m.at {
			killAt = now
			if m.at < closeAnswered {
				killAt = now.Add(time.Duration(m.fraction * float64(tl[m.at+1]-tl[m.at])))
			}
		}
		if got || !killAt.IsZero() && !now.Before(killAt) {
			break
		}
		time.Sleep(50 * time.Microsecond)
	}
	in.kill()
	if !got {
		out = <-answer
	}
	return out, seen
}

// statusOnDisk reads the status of the year from a copy, without touching the
// files that the next start must repair.
func (in *install) statusOnDisk(yearID string) string {
	in.t.Helper()
	dir := in.t.TempDir()
	copyTree(in.t, in.env.DataDir, dir)
	e := &Env{t: in.t, DataDir: dir, DSN: filepath.Join(dir, "scrinium.db")}
	return asText(e.query("SELECT status FROM school_year WHERE id = ?", yearID)[0][0])
}

// crash runs one scenario: close, kill at m, restart, check.
func (s *closingSeed) crash(t *testing.T, bin string, m closeMoment, tl closeTimeline) (string, closeTimeline) {
	t.Helper()
	in := newInstall(t, bin)
	for from, to := range map[string]string{s.f.E.DataDir: in.env.DataDir, s.f.Dir: in.backupDir()} {
		copyTree(t, from, to)
	}
	in.start()
	base := *s.f.Fixture
	base.t, base.E, base.C, base.P = t, in.env, in.newClient(), clonePrincipal(s.f.P)
	f := &KeyFixture{Fixture: &base, Dir: in.backupDir(), Registry: s.f.Registry, First: s.f.First}
	teacher := clonePrincipal(s.teacher.P)
	// The code of the previous 30 s is valid too: the current one stays free
	// for the login after the crash.
	in.env.SetTime(time.Now().Add(-30 * time.Second))
	f.C.login(f.P, "/")

	ds := s.decisions()
	answer, seen := in.closeAndKill(f.C, f.Year.ID, f.closeBody(f.First, s.second, ds...), m, tl)
	onDisk := in.statusOnDisk(f.Year.ID)

	in.start()
	in.env.SetTime(time.Now())
	f.C = in.newClient()
	f.C.login(f.P, "/")
	y := f.C.fullYear(f.Year.ID)
	line := fmt.Sprintf("kill at %-17s +%3.0f%% → on disk %-8s, after the restart %-8s, answer received: %v", m.at, m.fraction*100, onDisk, y.Status, answer != nil)
	t.Log(line)
	if (onDisk == "open") != (y.Status == "open") {
		t.Errorf("year %s on disk, %s after the restart", onDisk, y.Status)
	}

	switch y.Status {
	case "open":
		if answer != nil {
			t.Errorf("the client got %d but the year is open", answer.Status)
		}
		s.wantWhole(t, f)
		// The closing can be done again.
		ds = s.decisions()
		if out := f.closeYear(f.First, s.second, ds...); out.SchoolYear.Status != "shredded" || out.Backup == nil {
			t.Errorf("closing after the crash = %+v, want shredded and a backup", out)
		}
	case "shredded":
		if answer != nil {
			decodeClosed(t, answer)
		}
	default:
		t.Fatalf("year %s after the restart, want open or shredded", y.Status)
	}
	s.wantShredded(t, in, f, teacher, ds)
	return line, seen
}

// wantWhole checks that the year still opens, as if nothing had been asked.
func (s *closingSeed) wantWhole(t *testing.T, f *KeyFixture) {
	t.Helper()
	wantYearKeys(t, f.C, f.UserPriv, f.First, s.second)
	want := map[string][]byte{}
	for _, i := range s.initiatives() {
		want[i.ID] = i.K.Key
	}
	wantInitiativeKeys(t, f.C, f.UserPriv, want)
	if n := len(f.C.reports()) + len(f.listInitiatives(s.second.Year.ID)); n != 0 {
		t.Errorf("reports and renewed initiatives of an open year = %d, want 0", n)
	}
	for _, i := range []*IniData{s.extend, s.replace} {
		rows, bad := f.exportOK(i.ID, map[string]any{"reason": "audit"}).Rows, 0
		secrets := map[string]*CredSecret{}
		for _, sec := range i.Secrets {
			secrets[sec.ID] = sec
		}
		for _, r := range rows {
			if sec := secrets[r.CredentialID]; sec == nil || !bytes.Equal(opensWith(t, i.K.Key, r.AiIDEnc), sec.Raw) {
				bad++
			}
		}
		if len(rows) != closingRecords || bad > 0 {
			t.Errorf("%s: %d credentials, %d wrong; want %d", i.Name, len(rows), bad, closingRecords)
		}
	}
}

func (s *closingSeed) wantShredded(t *testing.T, in *install, f *KeyFixture, teacher *Principal, ds []*decision) {
	t.Helper()
	y := f.C.fullYear(f.Year.ID)
	if y.ClosedAt == nil || y.ShreddedAt == nil {
		t.Errorf("year = %+v, want both dates", y)
	}
	wantNoTrace(t, "database", in.env.dbFileBytes(), f.First, s.initiatives()...)
	if containsAny(in.env.keystoreBytes(), f.YearKeys.EpochKey) {
		t.Error("the epoch key is still in the keystore")
	}
	reports := f.C.reports()
	if len(reports) != 1 || reports[0].Records != 3*closingRecords {
		t.Fatalf("reports = %+v, want one with %d records", reports, 3*closingRecords)
	}
	f.C.getPDF(reportPDFPath(reports[0].ID), yearReportName).has("Completata")

	want := map[string][]byte{}
	for _, d := range ds {
		id := in.env.renewedID(d.From.ID)
		want[id] = d.Key
		f.wantRenewedCredentials(d, id)
	}
	wantYearKeys(t, f.C, f.UserPriv, s.second)
	wantInitiativeKeys(t, f.C, f.UserPriv, want)
	tc := in.newClient()
	tc.login(teacher, "/")
	wantYearKeys(t, tc, s.teacher.Priv, s.second)
	wantInitiativeKeys(t, tc, s.teacher.Priv, map[string][]byte{in.env.renewedID(s.extend.ID): ds[0].Key})

	rows := in.env.auditRows()
	if a, b := countAudit(rows, "school_year", "closed"), countAudit(rows, "initiative", "renewed"); a != 1 || b != 2 {
		t.Errorf("audit rows: %d closed, %d renewed; want 1 and 2", a, b)
	}
	in.env.wantNoPlainAudit(auditRowsFor(rows, "school_year", "opened")[0].Seq, "")
	f.wantAuditOK()
	for _, n := range backupNames(t, f.Dir) {
		if data, p := readBackup(t, filepath.Join(f.Dir, n)); !p.signatureOK(t) || len(data) == 0 {
			t.Errorf("%s is not a complete, signed backup", n)
		}
	}
}

func TestUS35_ClosingKilledMidwayIsAllOrNothing(t *testing.T) {
	if testing.Short() {
		t.Skip("runs and kills real servers")
	}
	t.Parallel()
	bin := buildServer(t)
	seed := newClosingSeed(t)

	// The first closing is killed right after the answer: it also measures how
	// long the stages last.
	var tl closeTimeline
	t.Run("answered", func(t *testing.T) {
		_, tl = seed.crash(t, bin, closeMoment{at: closeAnswered}, closeTimeline{})
		t.Logf("stages first seen at %v", tl)
	})
	if t.Failed() {
		return // without a timeline the other moments mean nothing
	}
	slots := make(chan struct{}, crashProcesses)
	lines := make([]string, len(closeMoments))
	t.Run("killed", func(t *testing.T) {
		for i, m := range closeMoments {
			t.Run(fmt.Sprintf("%s+%.0f", m.at, m.fraction*100), func(t *testing.T) {
				t.Parallel()
				slots <- struct{}{}
				defer func() { <-slots }()
				lines[i], _ = seed.crash(t, bin, m, tl)
			})
		}
	})
	for _, l := range lines {
		if l != "" {
			t.Log(l)
		}
	}
}
