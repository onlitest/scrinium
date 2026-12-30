package apitest

// Helpers for the slice 3 tests (docs/specs/fetta-3.md): inviting, activating
// and logging in further users with real key pairs, delivering access keys,
// granting initiatives, looking up credentials, and read-only access to the
// tables listed in §7.

import (
	"bytes"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// Paths
// ---------------------------------------------------------------------------

const (
	usersPath         = "/api/v1/users"
	lockNoticesPath   = usersPath + "/lock-notices"
	consultationsPath = "/api/v1/consultations"
)

func invitationPath(userID string) string      { return usersPath + "/" + userID + "/invitation" }
func accessKeysPath(userID string) string      { return usersPath + "/" + userID + "/keys" }
func revokeUserPath(userID string) string      { return usersPath + "/" + userID + "/revoke" }
func grantsPath(iniID string) string           { return iniPath(iniID) + "/grants" }
func grantPath(iniID, userID string) string    { return grantsPath(iniID) + "/" + userID }
func revokeGrantPath(iniID, uID string) string { return grantPath(iniID, uID) + "/revoke" }

// ---------------------------------------------------------------------------
// Typed responses
// ---------------------------------------------------------------------------

// User mirrors the User schema.
type User struct {
	ID                  string     `json:"id"`
	FirstName           string     `json:"first_name"`
	LastName            string     `json:"last_name"`
	Role                string     `json:"role"`
	Status              string     `json:"status"`
	Username            *string    `json:"username"`
	PublicKey           *string    `json:"public_key"`
	KeyAttestation      *string    `json:"key_attestation"`
	CreatedAt           time.Time  `json:"created_at"`
	ActivatedAt         *time.Time `json:"activated_at"`
	LockedUntil         *time.Time `json:"locked_until"`
	InvitationExpiresAt *time.Time `json:"invitation_expires_at"`
	HasRegistryKey      bool       `json:"has_registry_key"`
	SchoolYearIDs       []string   `json:"school_year_ids"`
}

// Invitation mirrors the Invitation schema.
type Invitation struct {
	User           User      `json:"user"`
	ActivationCode string    `json:"activation_code"`
	ExpiresAt      time.Time `json:"expires_at"`
}

// Grant mirrors the Grant schema.
type Grant struct {
	InitiativeID   string  `json:"initiative_id"`
	UserID         string  `json:"user_id"`
	FirstName      string  `json:"first_name"`
	LastName       string  `json:"last_name"`
	Role           string  `json:"role"`
	StartsOn       string  `json:"starts_on"`
	EndsOn         string  `json:"ends_on"`
	AuthorizedBy   string  `json:"authorized_by"`
	LastReviewedOn *string `json:"last_reviewed_on"`
	State          string  `json:"state"`
	KeyMissing     bool    `json:"key_missing"` // slice 6
}

// LockNotice mirrors an element of GET /users/lock-notices.
type LockNotice struct {
	ID          string    `json:"id"`
	UserID      string    `json:"user_id"`
	FirstName   string    `json:"first_name"`
	LastName    string    `json:"last_name"`
	Cause       string    `json:"cause"`
	LockedAt    time.Time `json:"locked_at"`
	LockedUntil time.Time `json:"locked_until"`
}

// LookupResult mirrors the 200 body of POST /consultations.
type LookupResult struct {
	ConsultationID string `json:"consultation_id"`
	InitiativeID   string `json:"initiative_id"`
	Credential     struct {
		ID      string `json:"id"`
		Status  string `json:"status"`
		AiIDEnc string `json:"ai_id_enc"`
	} `json:"credential"`
	Student struct {
		ID               string  `json:"id"`
		EncryptedProfile string  `json:"encrypted_profile"`
		Classes          []Class `json:"classes"`
	} `json:"student"`
}

// ---------------------------------------------------------------------------
// Users
// ---------------------------------------------------------------------------

// Teacher is a further user of the school (a teacher or another principal)
// with a real P-256 key pair and its own client.
type Teacher struct {
	f    *Fixture
	C    *Client
	P    *Principal
	Priv *ecdh.PrivateKey
	ID   string
}

func inviteBody(first, last, role string) map[string]any {
	return map[string]any{"first_name": first, "last_name": last, "role": role}
}

func decodeInvitation(t *testing.T, r *Response, status int) Invitation {
	t.Helper()
	wantStatus(t, r, status)
	var inv Invitation
	r.JSON(t, &inv)
	if inv.User.ID == "" || inv.ActivationCode == "" {
		t.Fatalf("invitation without user id or code: %s", r.Body)
	}
	return inv
}

func (f *Fixture) invite(first, last, role string) Invitation {
	f.t.Helper()
	return decodeInvitation(f.t, f.C.Post(usersPath, inviteBody(first, last, role)), http.StatusCreated)
}

// prepareActivation runs activation start and totp for code and returns the
// activation id and a user ready to complete.
func (c *Client) prepareActivation(code, username string) (string, *Principal, *ecdh.PrivateKey) {
	c.t.Helper()
	st := c.startActivation(code)
	sec := c.createTOTP(st.ActivationID, username)
	priv := genP256(c.t)
	return st.ActivationID, &Principal{
		FirstName:     st.User.FirstName,
		LastName:      st.User.LastName,
		Username:      username,
		AuthSecret:    newAuthSecret(c.t),
		TOTPSecret:    sec.Secret,
		PublicKey:     priv.PublicKey().Bytes(),
		EncPrivateKey: sealEnv(c.t, randBytes(c.t, 32), priv.Bytes()),
		Argon2:        st.Argon2,
	}, priv
}

// newUser invites a user, activates the account and logs in. The login moves
// the fake clock by up to 30 seconds (TOTP codes are single use).
func (f *Fixture) newUser(first, last, role string) *Teacher {
	f.t.Helper()
	inv := f.invite(first, last, role)
	f.users++
	c := f.E.newClient()
	id, p, priv := c.prepareActivation(inv.ActivationCode, fmt.Sprintf("utente.%d", f.users))
	now := f.E.Now()
	wantStatus(f.t, c.Post(completePath(id), completeBody(f.t, p, now)), http.StatusNoContent)
	p.lastStep = now.Unix() / 30
	c.login(p, "/")
	return &Teacher{f: f, C: c, P: p, Priv: priv, ID: inv.User.ID}
}

// newTeacher returns an active, logged-in teacher without access keys.
func (f *Fixture) newTeacher(first, last string) *Teacher {
	f.t.Helper()
	return f.newUser(first, last, "teacher")
}

// readyTeacher returns a logged-in teacher holding the keys of the fixture's
// year.
func (f *Fixture) readyTeacher(first, last string) *Teacher {
	f.t.Helper()
	tc := f.newTeacher(first, last)
	f.deliver(tc, f.Year.ID)
	return tc
}

// readyPrincipal is readyTeacher for a second principal.
func (f *Fixture) readyPrincipal(first, last string) *Teacher {
	f.t.Helper()
	tc := f.newUser(first, last, "principal")
	f.deliver(tc, f.Year.ID)
	return tc
}

// at moves the clock to tm and logs in again the fixture's principal and the
// given users.
func (f *Fixture) at(tm time.Time, users ...*Teacher) {
	f.t.Helper()
	f.relogin(tm)
	for _, u := range users {
		u.C.login(u.P, "/")
	}
}

func (f *Fixture) listUsers() []User {
	f.t.Helper()
	r := f.C.Get(usersPath)
	wantStatus(f.t, r, http.StatusOK)
	return decodeItems[User](f.t, r)
}

func (f *Fixture) user(id string) User {
	f.t.Helper()
	for _, u := range f.listUsers() {
		if u.ID == id {
			return u
		}
	}
	f.t.Fatalf("user %s not listed", id)
	return User{}
}

func reasonBody(reason string) map[string]any { return map[string]any{"reason": reason} }

// ---------------------------------------------------------------------------
// Access keys
// ---------------------------------------------------------------------------

// Delivery is what the principal's browser wraps for a user.
type Delivery struct {
	RegistryKey, YearKey         []byte
	WrappedRegistry, WrappedYear []byte
	Attestation                  []byte
}

// attestPublicKey computes the attestation of fetta-3 §5.1.
func attestPublicKey(t *testing.T, registryKey []byte, userID string, publicKey []byte) []byte {
	t.Helper()
	m := hmac.New(sha256.New, hkdf32(t, registryKey, nil, "scrinium/key-attestation"))
	m.Write([]byte(userID))
	m.Write(publicKey)
	return m.Sum(nil)
}

// keysBody builds a PUT /users/{id}/keys body with fresh keys wrapped for
// publicKey.
func keysBody(t *testing.T, userID string, publicKey []byte, yearID string) (map[string]any, *Delivery) {
	t.Helper()
	d := &Delivery{RegistryKey: randBytes(t, 32), YearKey: randBytes(t, 32)}
	d.WrappedRegistry = wrapKey(t, d.RegistryKey, publicKey)
	d.WrappedYear = wrapKey(t, d.YearKey, publicKey)
	d.Attestation = attestPublicKey(t, d.RegistryKey, userID, publicKey)
	return map[string]any{
		"public_key":           b64(publicKey),
		"wrapped_registry_key": b64(d.WrappedRegistry),
		"school_year_id":       yearID,
		"wrapped_year_key":     b64(d.WrappedYear),
		"key_attestation":      b64(d.Attestation),
	}, d
}

func (f *Fixture) deliver(tc *Teacher, yearID string) *Delivery {
	f.t.Helper()
	body, d := keysBody(f.t, tc.ID, tc.P.PublicKey, yearID)
	wantStatus(f.t, f.C.Put(accessKeysPath(tc.ID), body), http.StatusNoContent)
	return d
}

// ---------------------------------------------------------------------------
// Grants
// ---------------------------------------------------------------------------

// grantBody builds a PUT grant body with the initiative key wrapped for tc.
func grantBody(t *testing.T, tc *Teacher, k *InitKeys, startsOn, endsOn string) map[string]any {
	t.Helper()
	return map[string]any{
		"public_key":  b64(tc.P.PublicKey),
		"wrapped_key": b64(wrapKey(t, k.Key, tc.P.PublicKey)),
		"starts_on":   startsOn,
		"ends_on":     endsOn,
	}
}

func decodeGrant(t *testing.T, r *Response) Grant {
	t.Helper()
	wantStatus(t, r, http.StatusOK)
	var g Grant
	r.JSON(t, &g)
	return g
}

func (f *Fixture) grant(ini Initiative, k *InitKeys, tc *Teacher, startsOn, endsOn string) Grant {
	f.t.Helper()
	return decodeGrant(f.t, f.C.Put(grantPath(ini.ID, tc.ID), grantBody(f.t, tc, k, startsOn, endsOn)))
}

// grantAll grants the initiative from today to its expiry.
func (f *Fixture) grantAll(ini Initiative, k *InitKeys, tc *Teacher) Grant {
	f.t.Helper()
	return f.grant(ini, k, tc, f.today(), ini.ExpiresOn)
}

func (f *Fixture) listGrants(iniID string) []Grant {
	f.t.Helper()
	r := f.C.Get(grantsPath(iniID))
	wantStatus(f.t, r, http.StatusOK)
	return decodeItems[Grant](f.t, r)
}

func (f *Fixture) grantOf(iniID, userID string) *Grant {
	f.t.Helper()
	for _, g := range f.listGrants(iniID) {
		if g.UserID == userID {
			return &g
		}
	}
	return nil
}

// mustGrantOf is grantOf failing the test when the grant is missing.
func (f *Fixture) mustGrantOf(iniID, userID string) Grant {
	f.t.Helper()
	g := f.grantOf(iniID, userID)
	if g == nil {
		f.t.Fatalf("no grant of user %s listed", userID)
	}
	return *g
}

// today is the current date in Europe/Rome. Rome is UTC+1 from the last Sunday
// of October to the last Sunday of March and UTC+2 otherwise; the tests use
// noon-like hours except where they state the UTC time explicitly.
func (f *Fixture) today() string {
	f.t.Helper()
	loc, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		f.t.Fatal(err)
	}
	return f.E.Now().In(loc).Format("2006-01-02")
}

// ---------------------------------------------------------------------------
// Lookups
// ---------------------------------------------------------------------------

func lookupEntry(iniID string, index []byte) map[string]any {
	return map[string]any{"initiative_id": iniID, "ai_id_index": b64(index)}
}

// pseudonymBody builds a lookup by pseudonym; reason "" leaves the field out.
func pseudonymBody(reason string, lookups ...map[string]any) map[string]any {
	b := map[string]any{"kind": "pseudonym", "lookups": lookups}
	if reason != "" {
		b["reason"] = reason
	}
	return b
}

// studentLookupBody builds a lookup by student; reason "" leaves the field out.
func studentLookupBody(reason, iniID, studentID string) map[string]any {
	b := map[string]any{"kind": "student", "initiative_id": iniID, "student_id": studentID}
	if reason != "" {
		b["reason"] = reason
	}
	return b
}

func withNote(b map[string]any, note string) map[string]any {
	b["note"] = note
	return b
}

func (c *Client) lookup(body map[string]any) *Response {
	c.t.Helper()
	return c.Post(consultationsPath, body)
}

func (c *Client) lookupOK(body map[string]any) LookupResult {
	c.t.Helper()
	r := c.lookup(body)
	wantStatus(c.t, r, http.StatusOK)
	var out LookupResult
	r.JSON(c.t, &out)
	if out.ConsultationID == "" {
		c.t.Fatalf("lookup without consultation_id: %s", r.Body)
	}
	return out
}

// deniedLookup makes a well-formed lookup without a reason: a denied attempt
// that needs no initiative.
func (c *Client) deniedLookup() *Response {
	c.t.Helper()
	return c.lookup(studentLookupBody("", newUUID(c.t), newUUID(c.t)))
}

// lockByDenied makes five denied attempts and checks that only the fifth
// answers 423. It returns the time of the lock.
func (e *Env) lockByDenied(c *Client) time.Time {
	e.t.Helper()
	for i := 1; i <= 4; i++ {
		wantFieldError(e.t, c.deniedLookup(), "reason")
	}
	wantError(e.t, c.deniedLookup(), http.StatusLocked, "account_locked")
	return e.Now()
}

// lockByLogin makes five failed logins for p from an anonymous client. It
// returns the time of the lock.
func (e *Env) lockByLogin(p *Principal) time.Time {
	e.t.Helper()
	for i := 0; i < 5; i++ {
		wantError(e.t, e.failLogin(p), http.StatusUnauthorized, "invalid_credentials")
	}
	return e.Now()
}

// failLogin submits a wrong secret for p from an anonymous client.
func (e *Env) failLogin(p *Principal) *Response {
	e.t.Helper()
	c := e.newClient()
	return c.submitLogin(c.startLogin("/"), p.Username, newAuthSecret(e.t), totpAt(e.t, p.TOTPSecret, e.Now()))
}

// tryLogin submits correct credentials for p from an anonymous client and
// returns the response of step 4, without creating a session.
func (e *Env) tryLogin(p *Principal) *Response {
	e.t.Helper()
	c := e.newClient()
	r := c.submitLogin(c.startLogin("/"), p.Username, p.AuthSecret, c.freshTOTP(p))
	if r.Status == http.StatusOK {
		p.lastStep = e.Now().Unix() / 30
	}
	return r
}

func (f *Fixture) lockNotices() []LockNotice {
	f.t.Helper()
	r := f.C.Get(lockNoticesPath)
	wantStatus(f.t, r, http.StatusOK)
	return decodeItems[LockNotice](f.t, r)
}

// ---------------------------------------------------------------------------
// Read-only database access (fetta-3 §7)
// ---------------------------------------------------------------------------

// query runs a SELECT and returns every row as raw values.
func (e *Env) query(q string, args ...any) [][]any {
	e.t.Helper()
	db := e.openDB()
	defer db.Close()
	rows, err := db.Query(q, args...)
	if err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
	defer rows.Close()
	return scanAll(e.t, rows)
}

func scanAll(t *testing.T, rows *sql.Rows) [][]any {
	t.Helper()
	cols, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var out [][]any
	for rows.Next() {
		v := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range v {
			ptrs[i] = &v[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// userRows counts the rows of table that belong to userID.
func (e *Env) userRows(table, userID string) int64 {
	e.t.Helper()
	return asInt(e.query("SELECT COUNT(*) FROM "+table+" WHERE user_id = ?", userID)[0][0])
}

// userTables are the tables emptied for a revoked user.
var userTables = []string{"user_registry_key", "user_year_key", "initiative_grant", "user_session"}

// Attempt is a row of consultation with the slice 3 columns; nil means NULL.
type Attempt struct {
	ID, SchoolYearID, UserID, Operation, Outcome string
	InitiativeID, Reason, DenialCause            *string
	NoteEnc                                      []byte
	CredentialCount                              int64
}

func (a Attempt) String() string {
	s := func(p *string) string {
		if p == nil {
			return "NULL"
		}
		return *p
	}
	return fmt.Sprintf("{%s %s cause=%s reason=%s initiative=%s year=%s user=%s count=%d}",
		a.Operation, a.Outcome, s(a.DenialCause), s(a.Reason), s(a.InitiativeID), a.SchoolYearID, a.UserID, a.CredentialCount)
}

// attempts returns the consultation rows of userID in insertion order.
func (e *Env) attempts(userID string) []Attempt {
	e.t.Helper()
	var out []Attempt
	for _, v := range e.query(`SELECT id, school_year_id, user_id, operation, outcome, initiative_id, reason,
		denial_cause, note_enc, credential_count FROM consultation WHERE user_id = ? ORDER BY occurred_at, rowid`, userID) {
		a := Attempt{
			ID: asText(v[0]), SchoolYearID: asText(v[1]), UserID: asText(v[2]), Operation: asText(v[3]), Outcome: asText(v[4]),
			InitiativeID: asStrPtr(v[5]), Reason: asStrPtr(v[6]), DenialCause: asStrPtr(v[7]), CredentialCount: asInt(v[9]),
		}
		a.NoteEnc, _ = asBytes(v[8])
		out = append(out, a)
	}
	return out
}

// deniedAttempts returns the denied consultation rows of userID.
func (e *Env) deniedAttempts(userID string) []Attempt {
	e.t.Helper()
	var out []Attempt
	for _, a := range e.attempts(userID) {
		if a.Outcome == "denied" {
			out = append(out, a)
		}
	}
	return out
}

func strIs(p *string, want string) bool { return p != nil && *p == want }

// wantDenied checks a denied row; initiativeID "" means NULL.
func wantDenied(t *testing.T, a Attempt, operation, cause, initiativeID string) {
	t.Helper()
	ok := a.Outcome == "denied" && a.Operation == operation && strIs(a.DenialCause, cause) && a.CredentialCount == 0
	if initiativeID == "" {
		ok = ok && a.InitiativeID == nil
	} else {
		ok = ok && strIs(a.InitiativeID, initiativeID)
	}
	if !ok {
		t.Errorf("consultation row = %s, want denied %s, cause %s, initiative %q, count 0", a, operation, cause, initiativeID)
	}
}

// ---------------------------------------------------------------------------
// Audit
// ---------------------------------------------------------------------------

// afterData opens after_data with the audit key of the fixture's year.
func (f *Fixture) afterData(row *AuditRow) string {
	f.t.Helper()
	if row.AfterNull {
		f.t.Fatalf("seq %d %s/%s: after_data is NULL", row.Seq, row.Entity, row.Action)
	}
	pt := openEnv(f.t, f.AuditKey, row.AfterData)
	if !json.Valid(pt) {
		f.t.Fatalf("seq %d %s/%s: after_data is not JSON", row.Seq, row.Entity, row.Action)
	}
	return string(pt)
}

// wantAfterContains checks that after_data contains every one of values.
func (f *Fixture) wantAfterContains(row *AuditRow, values ...string) {
	f.t.Helper()
	d := f.afterData(row)
	for _, v := range values {
		if !strings.Contains(d, v) {
			f.t.Errorf("seq %d %s/%s: after_data lacks %q", row.Seq, row.Entity, row.Action, v)
		}
	}
}

// oneAudit returns the only row with entity/action.
func (f *Fixture) oneAudit(entity, action string) *AuditRow {
	f.t.Helper()
	rows := auditRowsFor(f.E.auditRows(), entity, action)
	if len(rows) != 1 {
		f.t.Fatalf("%s/%s rows = %d, want 1", entity, action, len(rows))
	}
	return &rows[0]
}

// wantActor checks the actor of an audit row.
func wantActor(t *testing.T, row *AuditRow, id, role string) {
	t.Helper()
	if !strIs(row.ActorID, id) || !strIs(row.ActorRole, role) {
		t.Errorf("seq %d %s/%s: actor is not %s (%s)", row.Seq, row.Entity, row.Action, id, role)
	}
}

func (f *Fixture) wantAuditOK() {
	f.t.Helper()
	if v := f.C.verifyAudit(); v.Status != "ok" || v.FirstBrokenSeq != nil {
		f.t.Errorf("audit verify = %+v, want ok", v)
	}
}

// assertLogsWithout fails if a consultation row, or an audit row (also after
// opening after_data and before_data with the year's audit key), contains one
// of the secrets in any encoding.
func (f *Fixture) assertLogsWithout(secrets map[string][]byte) {
	f.t.Helper()
	check := func(where string, data []byte) {
		for name, s := range secrets {
			for enc, b := range encodings(s) {
				if bytes.Contains(data, b) {
					f.t.Errorf("%s contains %s (%s)", where, name, enc)
				}
			}
		}
	}
	for _, row := range f.E.query("SELECT * FROM consultation") {
		for _, v := range row {
			b, _ := asBytes(v)
			check("consultation", b)
		}
	}
	for _, r := range f.E.auditRows() {
		where := fmt.Sprintf("audit seq %d %s/%s", r.Seq, r.Entity, r.Action)
		for _, d := range [][]byte{r.BeforeData, r.AfterData} {
			check(where, d)
			if len(d) > 17 && bytes.Equal(d[1:17], keyIDOf(f.AuditKey)) {
				check(where+" (opened)", openEnv(f.t, f.AuditKey, d))
			}
		}
	}
}
