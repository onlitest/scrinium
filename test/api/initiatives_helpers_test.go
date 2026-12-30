package apitest

// Helpers for the slice 2 tests (docs/specs/fetta-2.md): a fixture with real
// P-256 keys for the principal and the year's recovery key, client-side
// crypto (envelopes, ECIES wrapping, pseudonym index, passwords), typed
// responses and read-only access to the consultation tables (spec §7).

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"sort"
	"strings"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// Client-side crypto (fetta-1 §4–§5, fetta-2 §5)
// ---------------------------------------------------------------------------

// keyIDOf returns the first 16 bytes of SHA-256(key).
func keyIDOf(key []byte) []byte {
	s := sha256.Sum256(key)
	return append([]byte(nil), s[:16]...)
}

// sealEnv builds an AES-256-GCM envelope:
// 0x01 ‖ key_id(16) ‖ nonce(12) ‖ ciphertext ‖ tag(16), AAD = 0x01 ‖ key_id.
func sealEnv(t *testing.T, key, plaintext []byte) []byte {
	t.Helper()
	kid := keyIDOf(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	nonce := randBytes(t, 12)
	aad := append([]byte{0x01}, kid...)
	out := append([]byte{0x01}, kid...)
	out = append(out, nonce...)
	return gcm.Seal(out, nonce, plaintext, aad)
}

// openEnv opens an envelope built by sealEnv (or by a conforming client).
func openEnv(t *testing.T, key, env []byte) []byte {
	t.Helper()
	if len(env) < 1+16+12+16 || env[0] != 0x01 {
		t.Fatalf("malformed envelope (%d bytes)", len(env))
	}
	if !bytes.Equal(env[1:17], keyIDOf(key)) {
		t.Fatal("envelope key_id does not match the key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	pt, err := gcm.Open(nil, env[17:29], env[29:], env[:17])
	if err != nil {
		t.Fatalf("envelope does not open: %v", err)
	}
	return pt
}

func hkdf32(t *testing.T, secret, salt []byte, info string) []byte {
	t.Helper()
	k, err := hkdf.Key(sha256.New, secret, salt, info, 32)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func genP256(t *testing.T) *ecdh.PrivateKey {
	t.Helper()
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// wrapKey wraps a 32-byte data key for a P-256 public key (ECIES, fetta-1 §4):
// 0x01 ‖ ephemeral_pub(65) ‖ nonce(12) ‖ ciphertext(32) ‖ tag(16), with
// kek = HKDF-SHA-256(ECDH x, salt = ephemeral_pub ‖ recipient_pub, "scrinium/wrap").
func wrapKey(t *testing.T, dataKey, recipientPub []byte) []byte {
	t.Helper()
	rpub, err := ecdh.P256().NewPublicKey(recipientPub)
	if err != nil {
		t.Fatalf("recipient public key: %v", err)
	}
	eph := genP256(t)
	shared, err := eph.ECDH(rpub)
	if err != nil {
		t.Fatal(err)
	}
	ephPub := eph.PublicKey().Bytes()
	salt := append(append([]byte(nil), ephPub...), recipientPub...)
	kek := hkdf32(t, shared, salt, "scrinium/wrap")
	block, err := aes.NewCipher(kek)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	nonce := randBytes(t, 12)
	aad := append([]byte{0x01}, ephPub...)
	out := append([]byte{0x01}, ephPub...)
	out = append(out, nonce...)
	out = gcm.Seal(out, nonce, dataKey, aad)
	if len(out) != 126 {
		t.Fatalf("wrapped key is %d bytes, want 126", len(out))
	}
	return out
}

// unwrapKey reverses wrapKey with the recipient's private key.
func unwrapKey(t *testing.T, wrapped []byte, priv *ecdh.PrivateKey) []byte {
	t.Helper()
	if len(wrapped) != 126 || wrapped[0] != 0x01 {
		t.Fatalf("malformed wrapped key (%d bytes)", len(wrapped))
	}
	ephPub := wrapped[1:66]
	epk, err := ecdh.P256().NewPublicKey(ephPub)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := priv.ECDH(epk)
	if err != nil {
		t.Fatal(err)
	}
	salt := append(append([]byte(nil), ephPub...), priv.PublicKey().Bytes()...)
	kek := hkdf32(t, shared, salt, "scrinium/wrap")
	block, err := aes.NewCipher(kek)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	k, err := gcm.Open(nil, wrapped[66:78], wrapped[78:], wrapped[:66])
	if err != nil {
		t.Fatalf("wrapped key does not open: %v", err)
	}
	return k
}

// aiIDIndex = HMAC-SHA-256(HKDF(initiativeKey, "scrinium/ai-id"), raw).
func aiIDIndex(t *testing.T, initiativeKey, raw []byte) []byte {
	t.Helper()
	m := hmac.New(sha256.New, hkdf32(t, initiativeKey, nil, "scrinium/ai-id"))
	m.Write(raw)
	return m.Sum(nil)
}

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// formatAiID renders a raw 16-byte pseudonym (fetta-2 §5.1).
func formatAiID(raw []byte, format, prefix string) string {
	if format == "hex" {
		h := hex.EncodeToString(raw)
		return prefix + h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
	}
	if format == "syllables" {
		// Proquint: a 5-letter group per 16-bit big-endian word, bits 4-2-4-2-4.
		const consonants, vowels = "bdfghjklmnprstvz", "aiou"
		groups := make([]string, 0, 8)
		for i := 0; i < 16; i += 2 {
			w := int(raw[i])*256 + int(raw[i+1])
			groups = append(groups, string([]byte{
				consonants[w/4096], vowels[w/1024%4], consonants[w/64%16], vowels[w/16%4], consonants[w%16],
			}))
		}
		return prefix + strings.Join(groups, "-")
	}
	n := new(big.Int).SetBytes(raw)
	var digits [26]byte
	thirtyTwo := big.NewInt(32)
	mod := new(big.Int)
	for i := 25; i >= 0; i-- {
		n.DivMod(n, thirtyTwo, mod)
		digits[i] = crockford[mod.Int64()]
	}
	s := string(digits[:])
	return prefix + s[0:5] + "-" + s[5:10] + "-" + s[10:15] + "-" + s[15:20] + "-" + s[20:26]
}

const passwordAlphabet = "23456789" + "ABCDEFGHJKLMNPQRSTUVWXYZ" + "abdefghjmnqrty"

// genPassword draws 12 symbols of passwordAlphabet with at least one digit,
// one uppercase and one lowercase letter (fetta-2 §5.2).
func genPassword(t *testing.T) string {
	t.Helper()
	max := big.NewInt(int64(len(passwordAlphabet)))
	for {
		var b strings.Builder
		for i := 0; i < 12; i++ {
			n, err := rand.Int(rand.Reader, max)
			if err != nil {
				t.Fatal(err)
			}
			b.WriteByte(passwordAlphabet[n.Int64()])
		}
		p := b.String()
		if strings.ContainsAny(p, "23456789") && strings.ContainsAny(p, "ABCDEFGHJKLMNPQRSTUVWXYZ") &&
			strings.ContainsAny(p, "abdefghjmnqrty") {
			return p
		}
	}
}

// uuidBytes returns the 16 bytes of a textual UUID (nil if malformed).
func uuidBytes(id string) []byte {
	b, err := hex.DecodeString(strings.ReplaceAll(id, "-", ""))
	if err != nil || len(b) != 16 {
		return nil
	}
	return b
}

// auditKeyOf derives the year's audit key: HKDF-SHA-256(epoch_key, "scrinium/audit").
func auditKeyOf(t *testing.T, epochKey []byte) []byte {
	return hkdf32(t, epochKey, nil, "scrinium/audit")
}

// hmacMatchesID reports whether got is HMAC-SHA-256(key, id), with id either
// as its UUID text or as its 16 raw bytes (the specification does not fix the
// encoding of the id).
func hmacMatchesID(key []byte, id string, got []byte) bool {
	inputs := [][]byte{[]byte(id)}
	if b := uuidBytes(id); b != nil {
		inputs = append(inputs, b)
	}
	for _, in := range inputs {
		m := hmac.New(sha256.New, key)
		m.Write(in)
		if hmac.Equal(m.Sum(nil), got) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Typed responses
// ---------------------------------------------------------------------------

// flexBool accepts a JSON boolean or 0/1 (the DB stores 0/1).
type flexBool bool

func (b *flexBool) UnmarshalJSON(d []byte) error {
	switch strings.TrimSpace(string(d)) {
	case "true", "1":
		*b = true
	case "false", "0", "null":
		*b = false
	default:
		return fmt.Errorf("not a boolean: %s", d)
	}
	return nil
}

// Initiative mirrors the initiative in API responses (fetta-2 §4.3).
type Initiative struct {
	ID                      string         `json:"id"`
	SchoolID                string         `json:"school_id"`
	SchoolYearID            string         `json:"school_year_id"`
	Name                    string         `json:"name"`
	AISystem                string         `json:"ai_system"`
	AIPartner               string         `json:"ai_partner"`
	Purpose                 string         `json:"purpose"`
	Cohorts                 string         `json:"cohorts"`
	Description             string         `json:"description"`
	RequiresInitialPassword flexBool       `json:"requires_initial_password"`
	IDFormat                string         `json:"id_format"`
	IDPrefix                string         `json:"id_prefix"`
	IDSuffix                string         `json:"id_suffix"`
	ActivatedOn             string         `json:"activated_on"`
	ExpiresOn               string         `json:"expires_on"`
	ExpiryOverrideReason    *string        `json:"expiry_override_reason"`
	Status                  string         `json:"status"`
	KeyID                   string         `json:"key_id"`
	ExpiryAcknowledged      flexBool       `json:"expiry_acknowledged"`
	CreatedBy               string         `json:"created_by"`
	CredentialCounts        map[string]int `json:"credential_counts"`
}

// CredItem mirrors an element of GET /initiatives/{id}/credentials.
type CredItem struct {
	ID               string          `json:"id"`
	StudentID        string          `json:"student_id"`
	Status           string          `json:"status"`
	CreatedAt        json.RawMessage `json:"created_at"`
	RevokedAt        json.RawMessage `json:"revoked_at"`
	RevocationReason *string         `json:"revocation_reason"`
	Printed          flexBool        `json:"printed"`
}

// DataRow is a row of export or print.
type DataRow struct {
	CredentialID       string  `json:"credential_id"`
	StudentID          string  `json:"student_id"`
	AiIDEnc            string  `json:"ai_id_enc"`
	InitialPasswordEnc *string `json:"initial_password_enc"`
}

// DataResult is the body of export and print.
type DataResult struct {
	ConsultationID *string   `json:"consultation_id"`
	Rows           []DataRow `json:"rows"`
}

// Notices mirrors GET /initiatives/notices.
type Notices struct {
	Expired []struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		ExpiresOn string `json:"expires_on"`
	} `json:"expired"`
	Expiring []struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		ExpiresOn string `json:"expires_on"`
		DaysLeft  int    `json:"days_left"`
	} `json:"expiring"`
	ReviewsDue []struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		DueSince string `json:"due_since"`
	} `json:"reviews_due"`
}

func isNullJSON(r json.RawMessage) bool {
	s := strings.TrimSpace(string(r))
	return s == "" || s == "null"
}

// decodeItems decodes a list body given either as a JSON array or as
// {"items": [...]} (the convention of slice 1).
func decodeItems[T any](t *testing.T, r *Response) []T {
	t.Helper()
	var arr []T
	if err := json.Unmarshal(r.Body, &arr); err == nil {
		return arr
	}
	var obj struct {
		Items []T `json:"items"`
	}
	if err := json.Unmarshal(r.Body, &obj); err != nil || obj.Items == nil {
		t.Fatalf("list body is neither an array nor {items}: %s", r.Body)
	}
	return obj.Items
}

// jsonKeys returns the top-level keys of a JSON object body.
func jsonKeys(t *testing.T, body []byte) map[string]json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("not a JSON object: %v; %s", err, body)
	}
	return m
}

// wantOK accepts 200 or 204 (the specification does not fix the status of
// suspend and resume).
func wantOK(t *testing.T, r *Response) {
	t.Helper()
	if r.Status != http.StatusOK && r.Status != http.StatusNoContent {
		t.Fatalf("status = %d, want 200 or 204; body: %s", r.Status, r.Body)
	}
}

// wantFieldPrefix checks a 400 invalid_request with a fields key starting
// with prefix.
func wantFieldPrefix(t *testing.T, r *Response, prefix string) {
	t.Helper()
	e := wantError(t, r, http.StatusBadRequest, "invalid_request")
	keys := make([]string, 0, len(e.Error.Fields))
	for k := range e.Error.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if strings.HasPrefix(k, prefix) {
			return
		}
	}
	t.Fatalf("fields = %v, want a key starting with %q", e.Error.Fields, prefix)
}

// wantFieldAny checks a 400 invalid_request whose fields contain one of keys.
func wantFieldAny(t *testing.T, r *Response, keys ...string) {
	t.Helper()
	e := wantError(t, r, http.StatusBadRequest, "invalid_request")
	for _, k := range keys {
		if _, ok := e.Error.Fields[k]; ok {
			return
		}
	}
	t.Fatalf("fields = %v, want one of %v", e.Error.Fields, keys)
}

// ---------------------------------------------------------------------------
// Paths
// ---------------------------------------------------------------------------

const initiativesPath = "/api/v1/initiatives"

func iniPath(id string) string    { return initiativesPath + "/" + id }
func credsPath(id string) string  { return iniPath(id) + "/credentials" }
func exportPath(id string) string { return iniPath(id) + "/export" }
func printPath(id string) string  { return iniPath(id) + "/print" }
func credPath(id string) string   { return "/api/v1/credentials/" + id }

// ---------------------------------------------------------------------------
// Fixture
// ---------------------------------------------------------------------------

// Fixture is an environment with a logged-in principal whose public key is a
// real P-256 key, and an open year 2026/2027 whose recovery key is real too.
type Fixture struct {
	t            *testing.T
	E            *Env
	C            *Client
	P            *Principal
	UserPriv     *ecdh.PrivateKey
	UserID       string
	Year         SchoolYear
	YearKeys     *YearKeys
	RecoveryPriv *ecdh.PrivateKey
	AuditKey     []byte

	class *Class
	users int // users created by newUser, for unique usernames
}

// activateReal is activate with a real P-256 key pair; the private key is
// sealed with a random unlock key.
func (c *Client) activateReal(code string) (*Principal, *ecdh.PrivateKey) {
	c.t.Helper()
	st := c.startActivation(code)
	sec := c.createTOTP(st.ActivationID, defaultUsername)
	priv := genP256(c.t)
	p := &Principal{
		FirstName:     st.User.FirstName,
		LastName:      st.User.LastName,
		Username:      defaultUsername,
		AuthSecret:    newAuthSecret(c.t),
		TOTPSecret:    sec.Secret,
		PublicKey:     priv.PublicKey().Bytes(),
		EncPrivateKey: sealEnv(c.t, randBytes(c.t, 32), priv.Bytes()),
		Argon2:        st.Argon2,
	}
	now := c.env.Now()
	r := c.Post("/api/v1/activation/"+st.ActivationID+"/complete", completeBody(c.t, p, now))
	wantStatus(c.t, r, http.StatusNoContent)
	p.lastStep = now.Unix() / 30
	return p, priv
}

func newFixture(t *testing.T) *Fixture {
	t.Helper()
	e := newEnv(t)
	c := e.newClient()
	p, priv := c.activateReal(c.doSetup())
	c.login(p, "/")
	f := &Fixture{t: t, E: e, C: c, P: p, UserPriv: priv}
	f.Year, f.YearKeys, f.RecoveryPriv = f.openYearReal("2026/2027", true)
	f.AuditKey = auditKeyOf(t, f.YearKeys.EpochKey)
	f.UserID = c.session().User.ID
	return f
}

// openYearReal opens a year with a real P-256 recovery key.
func (f *Fixture) openYearReal(label string, withRegistryUser bool) (SchoolYear, *YearKeys, *ecdh.PrivateKey) {
	f.t.Helper()
	body, k := openYearBody(f.t, label, withRegistryUser)
	rec := genP256(f.t)
	k.RecoveryPublicKey = rec.PublicKey().Bytes()
	body["recovery_public_key"] = b64(k.RecoveryPublicKey)
	r := f.C.Post("/api/v1/school-years", body)
	wantStatus(f.t, r, http.StatusCreated)
	var y SchoolYear
	r.JSON(f.t, &y)
	if y.ID == "" {
		f.t.Fatalf("empty school year id: %s", r.Body)
	}
	return y, k, rec
}

// relogin moves the clock to tm and logs in again (the old session may have
// expired).
func (f *Fixture) relogin(tm time.Time) {
	f.t.Helper()
	f.E.SetTime(tm)
	f.C.login(f.P, "/")
}

// stepUpLogin runs the login flow with step_up: true for p. The client sends
// its current bearer on every step, including POST /auth/callback.
func (c *Client) stepUpLogin(p *Principal) LoginResult {
	c.t.Helper()
	id := c.authorize(c.loginURL("/", true))
	wantStatus(c.t, c.challenge(id, p.Username), http.StatusOK)
	r := c.submitLogin(id, p.Username, p.AuthSecret, c.freshTOTP(p))
	p.lastStep = c.env.Now().Unix() / 30
	return c.finishLogin(redirectTo(c.t, r, id))
}

// ---------------------------------------------------------------------------
// Initiatives
// ---------------------------------------------------------------------------

// InitKeys is what the browser generates for an initiative.
type InitKeys struct {
	Key, KeyID, WrappedUser, WrappedRecovery []byte
}

func (f *Fixture) newInitKeys(recoveryPub []byte) *InitKeys {
	key := randBytes(f.t, 32)
	return &InitKeys{
		Key:             key,
		KeyID:           keyIDOf(key),
		WrappedUser:     wrapKey(f.t, key, f.P.PublicKey),
		WrappedRecovery: wrapKey(f.t, key, recoveryPub),
	}
}

// initiativeBody returns a valid creation body for yearID.
func initiativeBody(yearID string, k *InitKeys) map[string]any {
	return map[string]any{
		"school_year_id":            yearID,
		"name":                      "Laboratorio di scrittura assistita",
		"ai_system":                 "Assistente Sintetico",
		"ai_partner":                "Fornitore Fittizio Srl",
		"purpose":                   "Supporto alla revisione dei testi argomentativi",
		"cohorts":                   "Classi terze della secondaria",
		"description":               "Progetto pilota di prova",
		"requires_initial_password": true,
		"id_format":                 "base32",
		"id_prefix":                 "",
		"id_suffix":                 "",
		"expires_on":                "2027-06-30",
		"key_id":                    b64(k.KeyID),
		"wrapped_key_for_user":      b64(k.WrappedUser),
		"wrapped_key_for_recovery":  b64(k.WrappedRecovery),
	}
}

// newInitiativeBody returns a body for the fixture's year with fresh keys.
func (f *Fixture) newInitiativeBody() (map[string]any, *InitKeys) {
	k := f.newInitKeys(f.YearKeys.RecoveryPublicKey)
	return initiativeBody(f.Year.ID, k), k
}

func decodeInitiative(t *testing.T, r *Response) Initiative {
	t.Helper()
	var ini Initiative
	r.JSON(t, &ini)
	if ini.ID == "" {
		t.Fatalf("initiative without id: %s", r.Body)
	}
	return ini
}

// createInitiative creates an initiative in the fixture's year, applying
// mods to the default body.
func (f *Fixture) createInitiative(mods ...func(map[string]any)) (Initiative, *InitKeys) {
	f.t.Helper()
	body, k := f.newInitiativeBody()
	for _, m := range mods {
		m(body)
	}
	r := f.C.Post(initiativesPath, body)
	wantStatus(f.t, r, http.StatusCreated)
	return decodeInitiative(f.t, r), k
}

func withField(key string, v any) func(map[string]any) {
	return func(b map[string]any) { b[key] = v }
}

func withoutPassword() func(map[string]any) {
	return withField("requires_initial_password", false)
}

func expiring(date string) func(map[string]any) {
	return withField("expires_on", date)
}

func (f *Fixture) getInitiative(id string) Initiative {
	f.t.Helper()
	r := f.C.Get(iniPath(id))
	wantStatus(f.t, r, http.StatusOK)
	return decodeInitiative(f.t, r)
}

func (f *Fixture) listInitiatives(yearID string) []Initiative {
	f.t.Helper()
	r := f.C.Get(initiativesPath + "?school_year_id=" + yearID)
	wantStatus(f.t, r, http.StatusOK)
	return decodeItems[Initiative](f.t, r)
}

func (f *Fixture) suspend(id string) {
	f.t.Helper()
	wantOK(f.t, f.C.Post(iniPath(id)+"/suspend", nil))
}

func (f *Fixture) resume(id string) {
	f.t.Helper()
	wantOK(f.t, f.C.Post(iniPath(id)+"/resume", nil))
}

func (f *Fixture) notices() Notices {
	f.t.Helper()
	r := f.C.Get(initiativesPath + "/notices")
	wantStatus(f.t, r, http.StatusOK)
	var n Notices
	r.JSON(f.t, &n)
	return n
}

// wantCounts checks credential_counts (all four keys must be present).
func wantCounts(t *testing.T, ini Initiative, active, suspended, revoked, expired int) {
	t.Helper()
	want := map[string]int{"active": active, "suspended": suspended, "revoked": revoked, "expired": expired}
	for k, v := range want {
		got, ok := ini.CredentialCounts[k]
		if !ok {
			t.Errorf("credential_counts lacks %q: %v", k, ini.CredentialCounts)
			continue
		}
		if got != v {
			t.Errorf("credential_counts[%s] = %d, want %d (all: %v)", k, got, v, ini.CredentialCounts)
		}
	}
}

// ---------------------------------------------------------------------------
// Students and credentials
// ---------------------------------------------------------------------------

// newStudents creates n students in class 3A of the fixture's year.
func (f *Fixture) newStudents(n int) []Student {
	f.t.Helper()
	if f.class == nil {
		cl := f.C.createClass(f.Year.ID, 3, "A", "")
		f.class = &cl
	}
	out := make([]Student, n)
	for i := range out {
		out[i] = f.C.createStudent(f.Year.ID, newLookupHMAC(f.t), f.class.ID)
	}
	return out
}

// CredSecret is what the client knows about a credential it generated.
type CredSecret struct {
	ID        string // filled after listing
	StudentID string
	Raw       []byte
	Index     []byte
	AiIDEnc   []byte
	Password  string
	PwdEnc    []byte
}

// credInput builds one generation element.
func (k *InitKeys) credInput(t *testing.T, studentID string, withPwd bool) (map[string]any, *CredSecret) {
	t.Helper()
	raw := randBytes(t, 16)
	s := &CredSecret{StudentID: studentID, Raw: raw, Index: aiIDIndex(t, k.Key, raw), AiIDEnc: sealEnv(t, k.Key, raw)}
	m := map[string]any{
		"student_id":  studentID,
		"ai_id_enc":   b64(s.AiIDEnc),
		"ai_id_index": b64(s.Index),
	}
	if withPwd {
		s.Password = genPassword(t)
		s.PwdEnc = sealEnv(t, k.Key, []byte(s.Password))
		m["initial_password_enc"] = b64(s.PwdEnc)
	}
	return m, s
}

func credBody(items ...map[string]any) map[string]any {
	if items == nil {
		items = []map[string]any{}
	}
	return map[string]any{"credentials": items}
}

// generate creates one credential per student and returns the secrets with
// their ids.
func (f *Fixture) generate(ini Initiative, k *InitKeys, students ...Student) []*CredSecret {
	f.t.Helper()
	var items []map[string]any
	var secrets []*CredSecret
	for _, s := range students {
		m, sec := k.credInput(f.t, s.ID, bool(ini.RequiresInitialPassword))
		items = append(items, m)
		secrets = append(secrets, sec)
	}
	r := f.C.Post(credsPath(ini.ID), credBody(items...))
	wantStatus(f.t, r, http.StatusCreated)
	var out struct {
		Created int `json:"created"`
	}
	r.JSON(f.t, &out)
	if out.Created != len(students) {
		f.t.Fatalf("created = %d, want %d", out.Created, len(students))
	}
	byStudent := map[string]string{}
	for _, it := range f.listCredentials(ini.ID) {
		if it.Status == "active" {
			byStudent[it.StudentID] = it.ID
		}
	}
	for _, s := range secrets {
		s.ID = byStudent[s.StudentID]
		if s.ID == "" {
			f.t.Fatalf("no active credential listed for student %s", s.StudentID)
		}
	}
	return secrets
}

func (f *Fixture) listCredentials(iniID string) []CredItem {
	f.t.Helper()
	r := f.C.Get(credsPath(iniID))
	wantStatus(f.t, r, http.StatusOK)
	return decodeItems[CredItem](f.t, r)
}

func credByID(items []CredItem, id string) *CredItem {
	for i := range items {
		if items[i].ID == id {
			return &items[i]
		}
	}
	return nil
}

func (f *Fixture) credStatus(iniID, credID string) string {
	f.t.Helper()
	it := credByID(f.listCredentials(iniID), credID)
	if it == nil {
		f.t.Fatalf("credential %s not listed", credID)
	}
	return it.Status
}

func (f *Fixture) revoke(credID, reason string) {
	f.t.Helper()
	wantStatus(f.t, f.C.Post(credPath(credID)+"/revoke", map[string]any{"reason": reason}), http.StatusNoContent)
}

func decodeData(t *testing.T, r *Response) DataResult {
	t.Helper()
	wantStatus(t, r, http.StatusOK)
	var d DataResult
	r.JSON(t, &d)
	return d
}

func (f *Fixture) exportOK(iniID string, body map[string]any) DataResult {
	f.t.Helper()
	return decodeData(f.t, f.C.Post(exportPath(iniID), body))
}

func (f *Fixture) printOK(iniID string, ids []string, note string) DataResult {
	f.t.Helper()
	body := map[string]any{"credential_ids": ids}
	if note != "" {
		body["note"] = note
	}
	return decodeData(f.t, f.C.Post(printPath(iniID), body))
}

// assertSecretsNotInDB checks that no pseudonym (raw or formatted) and no
// password appears in the database file.
func (f *Fixture) assertSecretsNotInDB(secrets []*CredSecret, format, prefix string) {
	f.t.Helper()
	for i, s := range secrets {
		f.E.assertNotInDB(fmt.Sprintf("pseudonym %d (raw)", i), s.Raw)
		f.E.assertNotInDB(fmt.Sprintf("pseudonym %d (formatted)", i), []byte(formatAiID(s.Raw, format, prefix)))
		f.E.assertNotInDB(fmt.Sprintf("pseudonym %d (hex)", i), []byte(formatAiID(s.Raw, "hex", "")))
		f.E.assertNotInDB(fmt.Sprintf("pseudonym %d (base32)", i), []byte(formatAiID(s.Raw, "base32", "")))
		f.E.assertNotInDB(fmt.Sprintf("pseudonym %d (syllables)", i), []byte(formatAiID(s.Raw, "syllables", "")))
		if s.Password != "" {
			f.E.assertNotInDB(fmt.Sprintf("password %d", i), []byte(s.Password))
		}
	}
}

// ---------------------------------------------------------------------------
// Audit
// ---------------------------------------------------------------------------

// wantRecordHMAC checks that row.record_hmac is the HMAC of id with the
// fixture year's audit key.
func (f *Fixture) wantRecordHMAC(row *AuditRow, id string) {
	f.t.Helper()
	if row.RecordHMACNull || len(row.RecordHMAC) != 32 {
		f.t.Errorf("seq %d %s/%s: record_hmac length %d, want 32", row.Seq, row.Entity, row.Action, len(row.RecordHMAC))
		return
	}
	if !hmacMatchesID(f.AuditKey, id, row.RecordHMAC) {
		f.t.Errorf("seq %d %s/%s: record_hmac is not HMAC(audit key, %s)", row.Seq, row.Entity, row.Action, id)
	}
}

// wantActorPrincipal checks actor and year of an audit row written by the
// fixture's principal.
func (f *Fixture) wantActorPrincipal(row *AuditRow) {
	f.t.Helper()
	if row.ActorID == nil || *row.ActorID != f.UserID || row.ActorRole == nil || *row.ActorRole != "principal" {
		f.t.Errorf("seq %d %s/%s: actor %v role %v, want the principal %s", row.Seq, row.Entity, row.Action, row.ActorID, row.ActorRole, f.UserID)
	}
	if row.SchoolYearID == nil || *row.SchoolYearID != f.Year.ID {
		f.t.Errorf("seq %d %s/%s: school_year_id %v, want %s", row.Seq, row.Entity, row.Action, row.SchoolYearID, f.Year.ID)
	}
	if row.AfterNull || len(row.AfterData) == 0 {
		return
	}
	if json.Valid(row.AfterData) {
		f.t.Errorf("seq %d %s/%s: after_data is plain JSON while the year is open", row.Seq, row.Entity, row.Action)
	}
}

// auditRowsFor returns the rows with entity/action.
func auditRowsFor(rows []AuditRow, entity, action string) []AuditRow {
	var out []AuditRow
	for _, r := range rows {
		if r.Entity == entity && r.Action == action {
			out = append(out, r)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Consultation tables (read-only, spec §7)
// ---------------------------------------------------------------------------

// ConsultationRow is one row of consultation.
type ConsultationRow struct {
	ID, SchoolID, SchoolYearID, InitiativeID, UserID string
	Operation, Reason, Outcome                       string
	NoteEnc                                          []byte
	NoteNull                                         bool
	CredentialCount                                  int64
}

func asText(v any) string {
	b, _ := asBytes(v)
	return string(b)
}

func asInt(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case float64:
		return int64(x)
	default:
		var n int64
		fmt.Sscan(asText(v), &n)
		return n
	}
}

// consultations reads the whole consultation table ordered by occurred_at.
func (e *Env) consultations() []ConsultationRow {
	e.t.Helper()
	db := e.openDB()
	defer db.Close()
	rows, err := db.Query(`SELECT id, school_id, school_year_id, initiative_id, user_id, operation, reason,
		note_enc, outcome, credential_count FROM consultation ORDER BY occurred_at`)
	if err != nil {
		e.t.Fatalf("query consultation: %v", err)
	}
	defer rows.Close()
	var out []ConsultationRow
	for rows.Next() {
		v := make([]any, 10)
		ptrs := make([]any, 10)
		for i := range v {
			ptrs[i] = &v[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			e.t.Fatalf("scan consultation: %v", err)
		}
		r := ConsultationRow{
			ID: asText(v[0]), SchoolID: asText(v[1]), SchoolYearID: asText(v[2]), InitiativeID: asText(v[3]),
			UserID: asText(v[4]), Operation: asText(v[5]), Reason: asText(v[6]), Outcome: asText(v[8]),
			CredentialCount: asInt(v[9]),
		}
		r.NoteEnc, r.NoteNull = asBytes(v[7])
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

// consultationHMACs returns the credential_hmac values of a consultation.
func (e *Env) consultationHMACs(consultationID string) [][]byte {
	e.t.Helper()
	db := e.openDB()
	defer db.Close()
	rows, err := db.Query(`SELECT credential_hmac FROM consultation_credential WHERE consultation_id = ?`, consultationID)
	if err != nil {
		e.t.Fatalf("query consultation_credential: %v", err)
	}
	defer rows.Close()
	var out [][]byte
	for rows.Next() {
		var v any
		if err := rows.Scan(&v); err != nil {
			e.t.Fatal(err)
		}
		b, _ := asBytes(v)
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

// wantConsultationHMACs checks that the consultation's credential rows are
// exactly the HMACs of credIDs.
func (f *Fixture) wantConsultationHMACs(consultationID string, credIDs []string) {
	f.t.Helper()
	got := f.E.consultationHMACs(consultationID)
	if len(got) != len(credIDs) {
		f.t.Fatalf("consultation_credential rows = %d, want %d", len(got), len(credIDs))
	}
	for _, id := range credIDs {
		found := false
		for _, h := range got {
			if len(h) == 32 && hmacMatchesID(f.AuditKey, id, h) {
				found = true
				break
			}
		}
		if !found {
			f.t.Errorf("no consultation_credential row with HMAC(audit key, %s)", id)
		}
	}
}

// onlyConsultation returns the single consultation row with id.
func (f *Fixture) consultationByID(id string) ConsultationRow {
	f.t.Helper()
	for _, c := range f.E.consultations() {
		if c.ID == id {
			return c
		}
	}
	f.t.Fatalf("no consultation row with id %s", id)
	return ConsultationRow{}
}

func repeatStr(s string, n int) string { return strings.Repeat(s, n) }
