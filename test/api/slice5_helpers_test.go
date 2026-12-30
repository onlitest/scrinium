package apitest

// Helpers for the slice 5 tests (docs/specs/fetta-5.md): initiatives beyond
// the end of the year, what the browser prepares to close it, the traces that
// must disappear, and the text of the PDF documents.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ledongthuc/pdf"
)

const (
	yearsPath          = "/api/v1/school-years"
	reportsPath        = "/api/v1/deletion-reports"
	studentCleanupPath = "/api/v1/students/cleanup"
	schoolPath         = "/api/v1/school"
)

func closingPath(yearID string) string         { return yearsPath + "/" + yearID + "/closing" }
func closingSnapshotPath(yearID string) string { return closingPath(yearID) + "/snapshot" }
func closePath(yearID string) string           { return yearsPath + "/" + yearID + "/close" }
func sheetDestroyedPath(yearID string) string  { return yearsPath + "/" + yearID + "/sheet-destroyed" }
func reportPDFPath(id string) string           { return reportsPath + "/" + id + "/pdf" }
func authorizationPath(iniID string) string    { return iniPath(iniID) + "/authorization" }
func authReportPath(iniID string) string       { return iniPath(iniID) + "/authorization-report" }

// july is the day on which openSecond opens 2027/2028.
const july = "2027-07-10"

// ---------------------------------------------------------------------------
// Typed responses
// ---------------------------------------------------------------------------

// FullYear is SchoolYear with the fields added by slice 5.
type FullYear struct {
	SchoolYear
	RecoveryPublicKey string     `json:"recovery_public_key"`
	ClosedAt          *time.Time `json:"closed_at"`
	ShreddedAt        *time.Time `json:"shredded_at"`
	SheetDestroyedAt  *time.Time `json:"sheet_destroyed_at"`
}

type closingInfo struct {
	SchoolYear  FullYear `json:"school_year"`
	Early       bool     `json:"early"`
	Credentials int      `json:"credentials"`
	Initiatives []struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Status      string `json:"status"`
		ExpiresOn   string `json:"expires_on"`
		Credentials int    `json:"credentials"`
		BeyondEnd   bool   `json:"beyond_end"`
	} `json:"initiatives"`
	TargetYears []struct {
		ID                string `json:"id"`
		Label             string `json:"label"`
		EndsOn            string `json:"ends_on"`
		RecoveryPublicKey string `json:"recovery_public_key"`
		KeyHeld           bool   `json:"key_held"`
	} `json:"target_years"`
	RegistryRecoveryLeft bool `json:"registry_recovery_left"`
}

type snapshotCredential struct {
	ID                 string  `json:"id"`
	StudentID          string  `json:"student_id"`
	AiIDEnc            string  `json:"ai_id_enc"`
	InitialPasswordEnc *string `json:"initial_password_enc"`
}

type closingSnapshotInitiative struct {
	ID             string               `json:"id"`
	KeyID          string               `json:"key_id"`
	Credentials    []snapshotCredential `json:"credentials"`
	Holders        []keyHolder          `json:"holders"`
	SkippedHolders []struct {
		UserID    string `json:"user_id"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
	} `json:"skipped_holders"`
}

type closingSnapshot struct {
	Revision    string                      `json:"revision"`
	Initiatives []closingSnapshotInitiative `json:"initiatives"`
}

func (s closingSnapshot) of(t *testing.T, iniID string) closingSnapshotInitiative {
	t.Helper()
	for _, i := range s.Initiatives {
		if i.ID == iniID {
			return i
		}
	}
	t.Fatalf("the snapshot lacks initiative %s", iniID)
	return closingSnapshotInitiative{}
}

type yearClosed struct {
	SchoolYear FullYear `json:"school_year"`
	ReportID   string   `json:"report_id"`
	Renewed    []struct {
		FromID string `json:"from_id"`
		ID     string `json:"id"`
		Name   string `json:"name"`
	} `json:"renewed"`
	Backup *backupFile `json:"backup"`
}

type deletionReport struct {
	ID              string    `json:"id"`
	Kind            string    `json:"kind"`
	SchoolYearLabel *string   `json:"school_year_label"`
	OccurredAt      time.Time `json:"occurred_at"`
	ActorName       string    `json:"actor_name"`
	Records         int       `json:"records"`
}

func (c *Client) fullYear(id string) FullYear {
	c.t.Helper()
	r := c.Get(yearsPath)
	wantStatus(c.t, r, http.StatusOK)
	for _, y := range decodeItems[FullYear](c.t, r) {
		if y.ID == id {
			return y
		}
	}
	c.t.Fatalf("year %s not listed", id)
	return FullYear{}
}

func (c *Client) closing(yearID string) closingInfo {
	c.t.Helper()
	r := c.Get(closingPath(yearID))
	wantStatus(c.t, r, http.StatusOK)
	var out closingInfo
	r.JSON(c.t, &out)
	return out
}

func snapshotBody(targetID string, ids ...string) map[string]any {
	if ids == nil {
		ids = []string{}
	}
	return map[string]any{"target_year_id": targetID, "initiative_ids": ids}
}

func (c *Client) closingSnapshot(yearID, targetID string, ids ...string) closingSnapshot {
	c.t.Helper()
	r := c.Post(closingSnapshotPath(yearID), snapshotBody(targetID, ids...))
	wantStatus(c.t, r, http.StatusOK)
	var s closingSnapshot
	r.JSON(c.t, &s)
	if s.Revision == "" || len(s.Initiatives) != len(ids) {
		c.t.Fatalf("snapshot = %s, want a revision and %d initiatives", r.Body, len(ids))
	}
	return s
}

func (c *Client) reports() []deletionReport {
	c.t.Helper()
	r := c.Get(reportsPath)
	wantStatus(c.t, r, http.StatusOK)
	return decodeItems[deletionReport](c.t, r)
}

// ---------------------------------------------------------------------------
// Initiatives and holders
// ---------------------------------------------------------------------------

// IniData is an initiative with everything the browser knows about it.
type IniData struct {
	Initiative
	K       *InitKeys
	Secrets []*CredSecret
}

func (d *IniData) secret(t *testing.T, credID string) *CredSecret {
	t.Helper()
	for _, s := range d.Secrets {
		if s.ID == credID {
			return s
		}
	}
	t.Fatalf("unknown credential %s", credID)
	return nil
}

// inYear creates an initiative of y with one credential per student. A reason
// is always sent: it is ignored when the date does not need it.
func (f *KeyFixture) inYear(y *RealYear, name, expiresOn string, students []*RealStudent, mods ...func(map[string]any)) *IniData {
	f.t.Helper()
	k := f.newInitKeys(y.Keys.RecoveryPublicKey)
	body := initiativeBody(y.Year.ID, k)
	body["name"], body["expires_on"], body["expiry_override_reason"] = name, expiresOn, "Prova"
	for _, m := range mods {
		m(body)
	}
	r := f.C.Post(initiativesPath, body)
	wantStatus(f.t, r, http.StatusCreated)
	d := &IniData{Initiative: decodeInitiative(f.t, r), K: k}
	if len(students) > 0 {
		var list []Student
		for _, s := range students {
			list = append(list, s.Student)
		}
		d.Secrets = f.generate(d.Initiative, k, list...)
	}
	return d
}

// handOverYear gives u the real registry key and the key of y.
func (f *KeyFixture) handOverYear(u *Teacher, y *RealYear) {
	f.t.Helper()
	wantStatus(f.t, f.C.Put(accessKeysPath(u.ID), map[string]any{
		"public_key":           b64(u.P.PublicKey),
		"wrapped_registry_key": b64(wrapKey(f.t, f.Registry, u.P.PublicKey)),
		"school_year_id":       y.Year.ID,
		"wrapped_year_key":     b64(wrapKey(f.t, y.YearKey, u.P.PublicKey)),
		"key_attestation":      b64(attestPublicKey(f.t, f.Registry, u.ID, u.P.PublicKey)),
	}), http.StatusNoContent)
}

// ---------------------------------------------------------------------------
// Closing
// ---------------------------------------------------------------------------

// decision is the choice of the principal for an initiative beyond the end.
type decision struct {
	From           *IniData
	Action, Reason string

	// Filled by closeBody for a renewal.
	Key []byte
	New map[string]*CredSecret // by source credential
}

func (d *decision) renews() bool { return d.Action != "close" }

func decide(from *IniData, action, reason string) *decision {
	return &decision{From: from, Action: action, Reason: reason}
}

// closeBody asks for the snapshot, when needed, and prepares the request.
func (f *KeyFixture) closeBody(y, target *RealYear, decisions ...*decision) map[string]any {
	f.t.Helper()
	body := map[string]any{"label": y.Year.Label}
	var ids []string
	for _, d := range decisions {
		if d.renews() {
			ids = append(ids, d.From.ID)
		}
	}
	var snap closingSnapshot
	if len(ids) > 0 {
		snap = f.C.closingSnapshot(y.Year.ID, target.Year.ID, ids...)
		body["target_year_id"], body["revision"] = target.Year.ID, snap.Revision
	}
	list := []map[string]any{}
	for _, d := range decisions {
		m := map[string]any{"initiative_id": d.From.ID, "action": d.Action, "reason": d.Reason}
		if d.renews() {
			m["renewal"] = f.renewalBody(d, snap.of(f.t, d.From.ID), target)
		}
		list = append(list, m)
	}
	body["decisions"] = list
	return body
}

// renewalBody seals the credentials with a new key, as the browser does.
func (f *KeyFixture) renewalBody(d *decision, s closingSnapshotInitiative, target *RealYear) map[string]any {
	f.t.Helper()
	d.Key, d.New = randBytes(f.t, 32), map[string]*CredSecret{}
	creds, holders := []map[string]any{}, []map[string]any{}
	for _, c := range s.Credentials {
		n := &CredSecret{StudentID: c.StudentID}
		if d.Action == "extend" {
			n.Raw = openEnv(f.t, d.From.K.Key, unb64(f.t, c.AiIDEnc))
			if c.InitialPasswordEnc != nil {
				n.Password = string(openEnv(f.t, d.From.K.Key, unb64(f.t, *c.InitialPasswordEnc)))
			}
		} else {
			n.Raw = randBytes(f.t, 16)
			if d.From.RequiresInitialPassword {
				n.Password = genPassword(f.t)
			}
		}
		n.AiIDEnc, n.Index = sealEnv(f.t, d.Key, n.Raw), aiIDIndex(f.t, d.Key, n.Raw)
		var pwd any
		if n.Password != "" {
			n.PwdEnc = sealEnv(f.t, d.Key, []byte(n.Password))
			pwd = b64(n.PwdEnc)
		}
		d.New[c.ID] = n
		creds = append(creds, map[string]any{
			"source_id": c.ID, "ai_id_enc": b64(n.AiIDEnc), "ai_id_index": b64(n.Index), "initial_password_enc": pwd,
		})
	}
	for _, h := range s.Holders {
		holders = append(holders, map[string]any{
			"user_id": h.UserID, "wrapped_key": b64(wrapKey(f.t, d.Key, unb64(f.t, h.PublicKey))),
		})
	}
	return map[string]any{
		"key_id": b64(keyIDOf(d.Key)), "credentials": creds, "holders": holders,
		"wrapped_key_recovery": b64(wrapKey(f.t, d.Key, target.Keys.RecoveryPublicKey)),
	}
}

func decodeClosed(t *testing.T, r *Response) yearClosed {
	t.Helper()
	wantStatus(t, r, http.StatusOK)
	var out yearClosed
	r.JSON(t, &out)
	return out
}

// closeYear runs a whole closing.
func (f *KeyFixture) closeYear(y, target *RealYear, decisions ...*decision) yearClosed {
	f.t.Helper()
	return decodeClosed(f.t, f.C.Post(closePath(y.Year.ID), f.closeBody(y, target, decisions...)))
}

// deepCopy returns the body as plain JSON values, free to be altered.
func deepCopy(t *testing.T, body map[string]any) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(mustJSON(t, body), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// renewedID returns the initiative born from fromID.
func (e *Env) renewedID(fromID string) string {
	e.t.Helper()
	rows := e.query("SELECT id FROM initiative WHERE renewed_from = ?", fromID)
	if len(rows) != 1 {
		e.t.Fatalf("initiatives renewed from %s = %d, want 1", fromID, len(rows))
	}
	return asText(rows[0][0])
}

// wantRenewedCredentials checks the credentials of an active renewed
// initiative as the principal's browser reads them.
func (f *KeyFixture) wantRenewedCredentials(d *decision, newID string) {
	f.t.Helper()
	rows := f.exportOK(newID, map[string]any{"reason": "audit"}).Rows
	if len(rows) != len(d.New) {
		f.t.Fatalf("%s: credentials = %d, want %d", d.From.Name, len(rows), len(d.New))
	}
	// The export names no student: the rest is read from the table.
	indexes, students := map[string][]byte{}, map[string]string{}
	for _, v := range f.E.query("SELECT id, ai_id_index, student_id FROM credential WHERE initiative_id = ?", newID) {
		indexes[asText(v[0])], _ = asBytes(v[1])
		students[asText(v[0])] = asText(v[2])
	}
	byStudent := map[string]*CredSecret{}
	for source, n := range d.New {
		byStudent[n.StudentID] = n
		old := d.From.secret(f.t, source)
		if same := bytes.Equal(old.Raw, n.Raw) && old.Password == n.Password; same != (d.Action == "extend") {
			f.t.Errorf("%s: same pseudonym and password = %v", d.Action, same)
		}
	}
	bad := 0
	for _, r := range rows {
		n := byStudent[students[r.CredentialID]]
		if n == nil || d.New[r.CredentialID] != nil || !bytes.Equal(opensWith(f.t, d.Key, r.AiIDEnc), n.Raw) ||
			!bytes.Equal(indexes[r.CredentialID], n.Index) || (r.InitialPasswordEnc == nil) != (n.Password == "") ||
			r.InitialPasswordEnc != nil && string(opensWith(f.t, d.Key, *r.InitialPasswordEnc)) != n.Password {
			bad++
		}
	}
	if bad > 0 {
		f.t.Errorf("%s: %d of %d renewed credentials are wrong", d.From.Name, bad, len(rows))
	}
}

// ---------------------------------------------------------------------------
// What must be gone
// ---------------------------------------------------------------------------

func containsAny(data, secret []byte) bool {
	for _, enc := range encodings(secret) {
		if bytes.Contains(data, enc) {
			return true
		}
	}
	return false
}

// wantNoTrace looks in raw bytes for anything that belonged to y: envelopes
// carry the id of their key after the version byte, so one search per key
// finds every wrapped key of the year and every pseudonym and password.
func wantNoTrace(t *testing.T, where string, data []byte, y *RealYear, inis ...*IniData) {
	t.Helper()
	if bytes.Contains(data, append([]byte{1}, uuidBytes(y.Year.ID)...)) {
		t.Errorf("%s: a wrapped key of year %s is still there", where, y.Year.Label)
	}
	if containsAny(data, y.Keys.EpochKey) {
		t.Errorf("%s: the epoch key of year %s is still there", where, y.Year.Label)
	}
	for _, i := range inis {
		if bytes.Contains(data, append([]byte{1}, i.K.KeyID...)) {
			t.Errorf("%s: an envelope of initiative %q is still there", where, i.Name)
		}
		for _, s := range i.Secrets {
			if bytes.Contains(data, s.Index) {
				t.Errorf("%s: a pseudonym index of initiative %q is still there", where, i.Name)
				break
			}
		}
	}
}

// keystoreBytes concatenates the files of the keystore.
func (e *Env) keystoreBytes() []byte {
	e.t.Helper()
	var all []byte
	for _, b := range dirSnapshot(e.t, e.keystoreDir()) {
		all = append(append(all, b...), '\n')
	}
	return all
}

// lockKeystore makes deletions from the keystore fail until unlock.
func (e *Env) lockKeystore() (unlock func()) {
	e.t.Helper()
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		e.t.Skip("needs folder permissions")
	}
	chmod := func(mode os.FileMode) {
		err := filepath.WalkDir(e.keystoreDir(), func(p string, d os.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return err
			}
			return os.Chmod(p, mode)
		})
		if err != nil {
			e.t.Fatal(err)
		}
	}
	chmod(0o500)
	unlock = func() { chmod(0o700) }
	e.t.Cleanup(unlock)
	return unlock
}

// lastSeq is the seq of the last audit row.
func (e *Env) lastSeq() int64 {
	e.t.Helper()
	return asInt(e.query("SELECT MAX(seq) FROM audit_log")[0][0])
}

// wantNoPlainAudit checks that no row after seq has readable data; yearID ""
// means every row, otherwise only the rows of that year.
func (e *Env) wantNoPlainAudit(seq int64, yearID string) {
	e.t.Helper()
	for _, r := range e.auditRows() {
		if r.Seq <= seq || yearID != "" && !strIs(r.SchoolYearID, yearID) {
			continue
		}
		for _, d := range [][]byte{r.BeforeData, r.AfterData} {
			if len(d) > 0 && json.Valid(d) {
				e.t.Errorf("seq %d %s/%s is in clear: %s", r.Seq, r.Entity, r.Action, d)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// PDF
// ---------------------------------------------------------------------------

// document is the text of a PDF: Text with single spaces, for phrases; Tight
// without any space, for values that may be split over lines.
type document struct {
	t           *testing.T
	Text, Tight string
}

var spaces = regexp.MustCompile(`[\s\x{00a0}]+`)

func normalize(s string) string {
	s = strings.NewReplacer("’", "'", "\u00ad", "").Replace(s)
	return strings.TrimSpace(spaces.ReplaceAllString(s, " "))
}

func tight(s string) string { return strings.ReplaceAll(normalize(s), " ", "") }

// getPDF downloads a document and checks what every PDF has in common.
func (c *Client) getPDF(path string, name *regexp.Regexp) *document {
	c.t.Helper()
	r := c.Get(path)
	wantStatus(c.t, r, http.StatusOK)
	if ct := r.Header.Get("Content-Type"); ct != "application/pdf" {
		c.t.Errorf("Content-Type = %q, want application/pdf", ct)
	}
	if cc := r.Header.Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		c.t.Errorf("Cache-Control = %q, want no-store", cc)
	}
	disp, params, err := mime.ParseMediaType(r.Header.Get("Content-Disposition"))
	if err != nil || disp != "attachment" || !name.MatchString(params["filename"]) {
		c.t.Errorf("Content-Disposition = %q, want an attachment named %s", r.Header.Get("Content-Disposition"), name)
	}
	return readPDF(c.t, r.Body)
}

func readPDF(t *testing.T, data []byte) *document {
	t.Helper()
	rd, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("not a readable PDF: %v", err)
	}
	var text strings.Builder
	for i := 1; i <= rd.NumPage(); i++ {
		p := rd.Page(i)
		s, err := p.GetPlainText(nil)
		if err != nil {
			t.Fatalf("page %d: %v", i, err)
		}
		text.WriteString(s + "\n")

		box := p.V.Key("MediaBox")
		for v := p.V.Key("Parent"); box.IsNull() && !v.IsNull(); v = v.Key("Parent") {
			box = v.Key("MediaBox")
		}
		w, h := box.Index(2).Float64()-box.Index(0).Float64(), box.Index(3).Float64()-box.Index(1).Float64()
		if w < 594 || w > 597 || h < 841 || h > 843 {
			t.Errorf("page %d is %.0f × %.0f pt, want A4", i, w, h)
		}
		for _, n := range p.Fonts() {
			font := p.Font(n).V
			if d := font.Key("DescendantFonts"); d.Len() > 0 {
				font = d.Index(0)
			}
			desc := font.Key("FontDescriptor")
			if desc.Key("FontFile2").IsNull() && desc.Key("FontFile3").IsNull() && desc.Key("FontFile").IsNull() {
				t.Errorf("page %d: font %s is not embedded", i, n)
			}
		}
	}
	out := &document{t: t, Text: normalize(text.String()), Tight: tight(text.String())}
	if out.Tight == "" {
		t.Fatal("the PDF has no extractable text")
	}
	return out
}

func (d *document) has(values ...string) {
	d.t.Helper()
	for _, v := range values {
		if !strings.Contains(d.Tight, tight(v)) {
			d.t.Errorf("the PDF lacks %q; text: %s", v, d.Text)
		}
	}
}

func (d *document) lacks(values ...string) {
	d.t.Helper()
	low := strings.ToLower(d.Tight)
	for _, v := range values {
		if v != "" && strings.Contains(low, strings.ToLower(tight(v))) {
			d.t.Errorf("the PDF contains %q", v)
		}
	}
}

// sections checks that the headings appear in this order and returns the text
// that follows each one, up to the next.
func (d *document) sections(headings ...string) map[string]string {
	d.t.Helper()
	out, rest, last := map[string]string{}, d.Text, ""
	for _, h := range headings {
		before, after, ok := strings.Cut(rest, h)
		if !ok {
			d.t.Fatalf("heading %q is missing after %q; text: %s", h, last, d.Text)
		}
		if last != "" {
			out[last] = strings.TrimSpace(before)
		}
		rest, last = after, h
	}
	out[last] = strings.TrimSpace(rest)
	return out
}

// wantSection checks that the section contains every value.
func wantSection(t *testing.T, sections map[string]string, heading string, values ...string) {
	t.Helper()
	for _, v := range values {
		if !strings.Contains(tight(sections[heading]), tight(v)) {
			t.Errorf("section %q = %q, want %q in it", heading, sections[heading], v)
		}
	}
}

// wantNoStudents checks that a document names no student, class member id or
// pseudonym, in any format.
func (d *document) wantNoStudents(students []*RealStudent, inis ...*IniData) {
	d.t.Helper()
	for _, s := range students {
		var p struct {
			LastName string `json:"last_name"`
		}
		if err := json.Unmarshal(s.Profile, &p); err != nil {
			d.t.Fatal(err)
		}
		d.lacks(p.LastName, s.ID)
	}
	for _, i := range inis {
		for _, s := range i.Secrets {
			d.lacks(formatAiID(s.Raw, "hex", ""), formatAiID(s.Raw, "base32", ""),
				formatAiID(s.Raw, "syllables", ""), s.Password, s.ID)
		}
	}
}

func rome(t *testing.T, tm time.Time) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Fatal(err)
	}
	return tm.In(loc)
}

// ---------------------------------------------------------------------------
// Student cleanup
// ---------------------------------------------------------------------------

type studentCleanup struct {
	StudentIDs []string `json:"student_ids"`
	Enrolled   int      `json:"enrolled"`
	Kept       int      `json:"kept"`
}

type cleanupResult struct {
	Deleted  int         `json:"deleted"`
	ReportID string      `json:"report_id"`
	Backup   *backupFile `json:"backup"`
}

func (c *Client) studentCleanup() studentCleanup {
	c.t.Helper()
	r := c.Get(studentCleanupPath)
	wantStatus(c.t, r, http.StatusOK)
	var out studentCleanup
	r.JSON(c.t, &out)
	slices.Sort(out.StudentIDs)
	return out
}

// cleanupBody is the body of a rotation to newKey without the students of
// gone, listed apart.
func (f *KeyFixture) cleanupBody(newKey []byte, gone ...string) map[string]any {
	f.t.Helper()
	s := f.C.registrySnapshot()
	kept := s.Students[:0:0]
	for _, st := range s.Students {
		if !slices.Contains(gone, st.ID) {
			kept = append(kept, st)
		}
	}
	s.Students = kept
	body := f.rotateRegistryBody(s, newKey)
	if gone == nil {
		gone = []string{}
	}
	body["delete_student_ids"] = gone
	return body
}

func decodeCleanup(t *testing.T, r *Response) cleanupResult {
	t.Helper()
	wantStatus(t, r, http.StatusOK)
	var out cleanupResult
	r.JSON(t, &out)
	return out
}

func idsOf(students ...*RealStudent) []string {
	out := []string{}
	for _, s := range students {
		out = append(out, s.ID)
	}
	slices.Sort(out)
	return out
}

func (f *KeyFixture) addStudents(names ...string) []*RealStudent {
	f.t.Helper()
	var out []*RealStudent
	for i, n := range names {
		out = append(out, f.addStudent(n, fmt.Sprintf("X%d-%s", i, n)))
	}
	return out
}
