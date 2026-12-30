package apitest

// US-06: delivering the registry key and the year key (fetta-3 §4.3).

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"net/http"
	"testing"
	"time"
)

// openEpochLayer opens the server's epoch layer: an envelope sealed with the
// epoch key whose key_id is the UUID of the year (fetta-1 §3.5).
func openEpochLayer(t *testing.T, epochKey []byte, yearID string, env []byte) []byte {
	t.Helper()
	if len(env) < 45 || env[0] != 0x01 || !bytes.Equal(env[1:17], uuidBytes(yearID)) {
		t.Fatalf("not an epoch envelope of year %s (%d bytes)", yearID, len(env))
	}
	block, err := aes.NewCipher(epochKey)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	pt, err := gcm.Open(nil, env[17:29], env[29:], env[:17])
	if err != nil {
		t.Fatalf("epoch layer does not open: %v", err)
	}
	return pt
}

func TestAccessKeys_RoundTripAndEpochLayer(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	d := f.deliver(tc, f.Year.ID)

	k := tc.C.myKeys()
	if k.RegistryKey == nil || len(k.SchoolYears) != 1 || k.SchoolYears[0].SchoolYearID != f.Year.ID {
		t.Fatalf("me/keys = %+v, want the registry key and the year key", k)
	}
	if got := unwrapKey(t, unb64(t, *k.RegistryKey), tc.Priv); !bytes.Equal(got, d.RegistryKey) {
		t.Error("the registry key does not unwrap to the delivered key")
	}
	if got := unwrapKey(t, unb64(t, k.SchoolYears[0].WrappedYearKey), tc.Priv); !bytes.Equal(got, d.YearKey) {
		t.Error("the year key does not unwrap to the delivered key")
	}

	// Stored: the year key inside the epoch layer, the registry key as sent.
	reg := f.E.query("SELECT wrapped_key FROM user_registry_key WHERE user_id = ?", tc.ID)
	year := f.E.query("SELECT wrapped_key FROM user_year_key WHERE user_id = ? AND school_year_id = ?", tc.ID, f.Year.ID)
	if len(reg) != 1 || len(year) != 1 {
		t.Fatalf("stored keys: %d registry, %d year; want 1 and 1", len(reg), len(year))
	}
	if b, _ := asBytes(reg[0][0]); !bytes.Equal(b, d.WrappedRegistry) {
		t.Error("the stored registry key differs from the delivered one")
	}
	b, _ := asBytes(year[0][0])
	if !bytes.Equal(openEpochLayer(t, f.YearKeys.EpochKey, f.Year.ID, b), d.WrappedYear) {
		t.Error("the epoch layer does not contain the delivered year key")
	}
	f.E.assertNotInDB("wrapped_year_key (without epoch layer)", d.WrappedYear)

	u := f.user(tc.ID)
	if !u.HasRegistryKey || !equalStrings(u.SchoolYearIDs, []string{f.Year.ID}) || !strIs(u.KeyAttestation, b64(d.Attestation)) {
		t.Errorf("user after the delivery = %+v", u)
	}
	row := f.oneAudit("user", "keys_delivered")
	f.wantActorPrincipal(row) // also checks school_year_id
	f.wantRecordHMAC(row, tc.ID)
	f.wantAuditOK()
}

func TestAccessKeys_RepeatedDeliveryReplaces(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	f.deliver(tc, f.Year.ID)
	d := f.deliver(tc, f.Year.ID)
	k := tc.C.myKeys()
	if k.RegistryKey == nil || len(k.SchoolYears) != 1 {
		t.Fatalf("me/keys = %+v", k)
	}
	if !bytes.Equal(unb64(t, *k.RegistryKey), d.WrappedRegistry) || !bytes.Equal(unb64(t, k.SchoolYears[0].WrappedYearKey), d.WrappedYear) {
		t.Error("the second delivery did not replace the keys")
	}
	if u := f.user(tc.ID); !strIs(u.KeyAttestation, b64(d.Attestation)) || len(u.SchoolYearIDs) != 1 {
		t.Errorf("user = %+v", u)
	}
	if f.E.userRows("user_year_key", tc.ID) != 1 || f.E.userRows("user_registry_key", tc.ID) != 1 {
		t.Error("duplicated key rows")
	}
}

func TestAccessKeys_SecondYear(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	f.at(time.Date(2027, 7, 10, 9, 0, 0, 0, time.UTC), tc)
	y2, _, _ := f.openYearReal("2027/2028", false)
	if u := f.user(tc.ID); !equalStrings(u.SchoolYearIDs, []string{f.Year.ID}) {
		t.Fatalf("school_year_ids = %v, want only the first year", u.SchoolYearIDs)
	}
	d := f.deliver(tc, y2.ID)
	if u := f.user(tc.ID); len(u.SchoolYearIDs) != 2 {
		t.Errorf("school_year_ids = %v, want both years", u.SchoolYearIDs)
	}
	k := tc.C.myKeys()
	found := false
	for _, y := range k.SchoolYears {
		if y.SchoolYearID == y2.ID {
			found = bytes.Equal(unwrapKey(t, unb64(t, y.WrappedYearKey), tc.Priv), d.YearKey)
		}
	}
	if len(k.SchoolYears) != 2 || !found {
		t.Errorf("me/keys school_years = %+v, want both years", k.SchoolYears)
	}
	rows := auditRowsFor(f.E.auditRows(), "user", "keys_delivered")
	if len(rows) != 2 || !strIs(rows[1].SchoolYearID, y2.ID) {
		t.Errorf("user/keys_delivered does not carry the second year")
	}
}

func TestAccessKeys_UserStateAndPublicKey(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	inv := f.invite("Adalgisa", "Bianchini", "teacher")
	someKey := genP256(t).PublicKey().Bytes()
	body, _ := keysBody(t, inv.User.ID, someKey, f.Year.ID)
	wantError(t, f.C.Put(accessKeysPath(inv.User.ID), body), http.StatusConflict, "user_not_active")
	wantError(t, f.C.Put(accessKeysPath(newUUID(t)), body), http.StatusNotFound, "not_found")

	tc := f.newTeacher("Bruno", "Abatelli")
	body, _ = keysBody(t, tc.ID, someKey, f.Year.ID)
	wantError(t, f.C.Put(accessKeysPath(tc.ID), body), http.StatusConflict, "public_key_mismatch")
	body, _ = keysBody(t, tc.ID, tc.P.PublicKey, newUUID(t))
	wantError(t, f.C.Put(accessKeysPath(tc.ID), body), http.StatusNotFound, "not_found")
	if u := f.user(tc.ID); u.HasRegistryKey || len(u.SchoolYearIDs) != 0 || u.KeyAttestation != nil {
		t.Errorf("refused deliveries stored something: %+v", u)
	}

	// A locked user can receive keys, a revoked one cannot.
	f.E.lockByLogin(tc.P)
	f.deliver(tc, f.Year.ID)
	wantStatus(t, f.C.Post(revokeUserPath(tc.ID), reasonBody("Fine incarico")), http.StatusNoContent)
	body, _ = keysBody(t, tc.ID, tc.P.PublicKey, f.Year.ID)
	wantError(t, f.C.Put(accessKeysPath(tc.ID), body), http.StatusConflict, "user_not_active")
	if n := f.E.userRows("user_registry_key", tc.ID); n != 0 {
		t.Errorf("user_registry_key rows of the revoked user = %d", n)
	}
	if n := countAudit(f.E.auditRows(), "user", "keys_delivered"); n != 1 {
		t.Errorf("user/keys_delivered rows = %d, want 1", n)
	}
}

func TestAccessKeys_Validation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	for _, c := range []struct {
		field string
		value any
	}{
		{"public_key", nil}, {"public_key", b64(tc.P.PublicKey[:64])}, {"public_key", "not base64!"},
		{"wrapped_registry_key", nil}, {"wrapped_registry_key", b64(newWrappedKey(t)[:125])},
		{"wrapped_registry_key", b64(append(newWrappedKey(t), 0))},
		{"wrapped_year_key", nil}, {"wrapped_year_key", b64(newWrappedKey(t)[:125])},
		{"wrapped_year_key", b64(append(newWrappedKey(t), 0))},
		{"school_year_id", nil}, {"school_year_id", "not-a-uuid"},
		{"key_attestation", nil}, {"key_attestation", b64(randBytes(t, 31))}, {"key_attestation", b64(randBytes(t, 33))},
	} {
		body, _ := keysBody(t, tc.ID, tc.P.PublicKey, f.Year.ID)
		if c.value == nil {
			delete(body, c.field)
		} else {
			body[c.field] = c.value
		}
		wantFieldError(t, f.C.Put(accessKeysPath(tc.ID), body), c.field)
	}
	if u := f.user(tc.ID); u.HasRegistryKey || len(u.SchoolYearIDs) != 0 {
		t.Errorf("invalid deliveries stored something: %+v", u)
	}
}
