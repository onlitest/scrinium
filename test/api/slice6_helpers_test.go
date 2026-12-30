package apitest

// Helpers for the slice 6 tests (docs/specs/fetta-6.md): what the browser
// prepares to change a password, a teacher who forgot it and comes back, and
// the delivery that gives back the keys of the initiatives.

import (
	"bytes"
	"crypto/ecdh"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

const (
	passwordPath        = "/api/v1/me/password"
	passwordStartPath   = passwordPath + "/start"
	activationStartPath = "/api/v1/activation/start"
)

func reactivationPath(userID string) string { return usersPath + "/" + userID + "/reactivation" }

// ---------------------------------------------------------------------------
// Password change
// ---------------------------------------------------------------------------

// NewPassword is what the browser derives from a new password.
type NewPassword struct {
	Argon2        Argon2
	AuthSecret    []byte
	UnlockKey     []byte
	EncPrivateKey []byte
}

func (c *Client) startPasswordChange() Argon2 {
	c.t.Helper()
	r := c.Post(passwordStartPath, nil)
	wantStatus(c.t, r, http.StatusOK)
	var out struct {
		Argon2 Argon2 `json:"argon2"`
	}
	r.JSON(c.t, &out)
	return out.Argon2
}

// preparePassword starts a change and seals the same private key again.
func (c *Client) preparePassword(priv *ecdh.PrivateKey) *NewPassword {
	c.t.Helper()
	n := &NewPassword{Argon2: c.startPasswordChange(), AuthSecret: newAuthSecret(c.t), UnlockKey: randBytes(c.t, 32)}
	n.EncPrivateKey = sealEnv(c.t, n.UnlockKey, priv.Bytes())
	return n
}

func (n *NewPassword) body(currentSecret []byte, code string) map[string]any {
	return map[string]any{
		"current_auth_secret":   b64(currentSecret),
		"totp_code":             code,
		"auth_secret":           b64(n.AuthSecret),
		"encrypted_private_key": b64(n.EncPrivateKey),
	}
}

// changePassword sends n with the right credentials of p, which then holds
// the new ones. It may move the clock by up to 30 seconds.
func (c *Client) changePassword(p *Principal, n *NewPassword) {
	c.t.Helper()
	wantStatus(c.t, c.Post(passwordPath, n.body(p.AuthSecret, c.freshTOTP(p))), http.StatusNoContent)
	p.lastStep = c.env.Now().Unix() / 30
	p.AuthSecret, p.EncPrivateKey, p.Argon2 = n.AuthSecret, n.EncPrivateKey, n.Argon2
}

// wrongPassword sends n with a wrong current password and a good code.
func (c *Client) wrongPassword(p *Principal, n *NewPassword) *Response {
	c.t.Helper()
	return c.Post(passwordPath, n.body(newAuthSecret(c.t), c.freshTOTP(p)))
}

// loginParams returns the Argon2id parameters given at login for username.
func (e *Env) loginParams(username string) Argon2 {
	e.t.Helper()
	c := e.newClient()
	r := c.challenge(c.startLogin("/"), username)
	wantStatus(e.t, r, http.StatusOK)
	var out struct {
		Argon2 Argon2 `json:"argon2"`
	}
	r.JSON(e.t, &out)
	return out.Argon2
}

// ---------------------------------------------------------------------------
// Reactivation
// ---------------------------------------------------------------------------

func (f *Fixture) reactivate(userID string) Invitation {
	f.t.Helper()
	return decodeInvitation(f.t, f.C.Post(reactivationPath(userID), nil), http.StatusOK)
}

// comeBack activates tc again with code, a new password and a new key pair,
// and logs in.
func (tc *Teacher) comeBack(code string) {
	t := tc.f.t
	t.Helper()
	c := tc.f.E.newClient()
	id, p, priv := c.prepareActivation(code, tc.P.Username)
	now := tc.f.E.Now()
	wantStatus(t, c.Post(completePath(id), completeBody(t, p, now)), http.StatusNoContent)
	p.lastStep = now.Unix() / 30
	c.login(p, "/")
	tc.C, tc.P, tc.Priv = c, p, priv
}

// activationUsername starts an activation and returns user.username.
func (c *Client) activationUsername(code string) *string {
	c.t.Helper()
	r := c.Post(activationStartPath, map[string]any{"activation_code": code})
	wantStatus(c.t, r, http.StatusOK)
	raw, ok := jsonKeys(c.t, jsonKeys(c.t, r.Body)["user"])["username"]
	if !ok {
		c.t.Fatalf("activation start without user.username: %s", r.Body)
	}
	var out *string
	if err := json.Unmarshal(raw, &out); err != nil {
		c.t.Fatal(err)
	}
	return out
}

// userColumns reads columns of app_user.
func (e *Env) userColumns(userID string, columns ...string) []any {
	e.t.Helper()
	rows := e.query("SELECT "+strings.Join(columns, ", ")+" FROM app_user WHERE id = ?", userID)
	if len(rows) != 1 {
		e.t.Fatalf("app_user rows = %d, want 1", len(rows))
	}
	return rows[0]
}

// wantAfterData checks that after_data is exactly want.
func (f *Fixture) wantAfterData(row *AuditRow, want map[string]any) {
	f.t.Helper()
	var got map[string]any
	if err := json.Unmarshal([]byte(f.afterData(row)), &got); err != nil {
		f.t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		f.t.Errorf("seq %d %s/%s: after_data = %v, want %v", row.Seq, row.Entity, row.Action, got, want)
	}
}

// ---------------------------------------------------------------------------
// Grants without a key
// ---------------------------------------------------------------------------

// reactivationScene is a teacher with every key and a grant on an initiative
// with two credentials.
type reactivationScene struct {
	*KeyFixture
	Students []*RealStudent
	Ini      *IniData
	T        *Teacher
}

func newReactivationScene(t *testing.T) *reactivationScene {
	t.Helper()
	s := &reactivationScene{KeyFixture: newKeyFixture(t)}
	s.Students = s.addStudents("Rossini", "Verdini")
	s.Ini = s.inYear(s.First, "Tutor di matematica", "2027-06-30", s.Students)
	s.T = s.holder("Adalgisa", "Bianchini", "teacher")
	s.grantAll(s.Ini.Initiative, s.Ini.K, s.T)
	return s
}

// keyFor is an entry of the delivery: the initiative key wrapped for u.
func keyFor(t *testing.T, u *Teacher, iniID string, key []byte) map[string]any {
	t.Helper()
	return map[string]any{"id": iniID, "wrapped_key": b64(wrapKey(t, key, u.P.PublicKey))}
}

// deliveryBody holds the real keys of y for u, with the given initiatives.
func (f *KeyFixture) deliveryBody(u *Teacher, y *RealYear, initiatives ...map[string]any) map[string]any {
	f.t.Helper()
	if initiatives == nil {
		initiatives = []map[string]any{}
	}
	return map[string]any{
		"public_key":           b64(u.P.PublicKey),
		"wrapped_registry_key": b64(wrapKey(f.t, f.Registry, u.P.PublicKey)),
		"school_year_id":       y.Year.ID,
		"wrapped_year_key":     b64(wrapKey(f.t, y.YearKey, u.P.PublicKey)),
		"key_attestation":      b64(attestPublicKey(f.t, f.Registry, u.ID, u.P.PublicKey)),
		"initiatives":          initiatives,
	}
}

// storedGrantKey returns the wrapped_key column of a grant.
func (e *Env) storedGrantKey(iniID, userID string) []byte {
	e.t.Helper()
	rows := e.query("SELECT wrapped_key FROM initiative_grant WHERE initiative_id = ? AND user_id = ?", iniID, userID)
	if len(rows) != 1 {
		e.t.Fatalf("initiative_grant rows = %d, want 1", len(rows))
	}
	b, _ := asBytes(rows[0][0])
	return b
}

// wantKeyMissing checks key_missing of a grant in the initiative's list and in
// the user's.
func (f *Fixture) wantKeyMissing(iniID, userID, yearID string, want bool) {
	f.t.Helper()
	if g := f.mustGrantOf(iniID, userID); g.KeyMissing != want {
		f.t.Errorf("grant in the initiative's list = %+v, want key_missing %v", g, want)
	}
	for _, g := range f.userGrants(userID, yearID) {
		if g.InitiativeID == iniID {
			if g.KeyMissing != want {
				f.t.Errorf("grant in the user's list = %+v, want key_missing %v", g, want)
			}
			return
		}
	}
	f.t.Errorf("the user's list lacks the grant on %s", iniID)
}

// wantReads checks that u unwraps the key of ini and reads its pseudonyms.
func (u *Teacher) wantReads(ini *IniData) {
	t := u.f.t
	t.Helper()
	wrapped := u.C.meKeysInitiatives()[ini.ID]
	if wrapped == "" {
		t.Fatalf("me/keys lacks initiative %q", ini.Name)
	}
	key := unwrapKey(t, unb64(t, wrapped), u.Priv)
	if !bytes.Equal(key, ini.K.Key) {
		t.Fatalf("the key of %q does not open to the current key", ini.Name)
	}
	rows := decodeData(t, u.C.Post(exportPath(ini.ID), map[string]any{"reason": "audit"})).Rows
	if len(rows) != len(ini.Secrets) {
		t.Fatalf("exported rows = %d, want %d", len(rows), len(ini.Secrets))
	}
	for _, r := range rows {
		if !bytes.Equal(openEnv(t, key, unb64(t, r.AiIDEnc)), ini.secret(t, r.CredentialID).Raw) {
			t.Errorf("credential %s opens to another pseudonym", r.CredentialID)
		}
	}
}
