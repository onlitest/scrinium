package apitest

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
	"time"
)

func (c *Client) myKeys() MyKeys {
	c.t.Helper()
	r := c.Get("/api/v1/me/keys")
	wantStatus(c.t, r, http.StatusOK)
	var k MyKeys
	r.JSON(c.t, &k)
	return k
}

func (c *Client) listYears() []SchoolYear {
	c.t.Helper()
	r := c.Get("/api/v1/school-years")
	wantStatus(c.t, r, http.StatusOK)
	var out struct {
		Items []SchoolYear `json:"items"`
	}
	r.JSON(c.t, &out)
	return out.Items
}

func TestMeKeys_BeforeFirstYear(t *testing.T) {
	t.Parallel()
	_, c, p := bootstrap(t)
	k := c.myKeys()
	if !bytes.Equal(unb64(t, k.PublicKey), p.PublicKey) {
		t.Error("public_key differs from the one sent at activation")
	}
	if !bytes.Equal(unb64(t, k.EncryptedPrivateKey), p.EncPrivateKey) {
		t.Error("encrypted_private_key differs from the one sent at activation")
	}
	if k.Argon2 != p.Argon2 {
		t.Errorf("argon2 = %+v, want activation params %+v", k.Argon2, p.Argon2)
	}
	if k.RegistryKey != nil {
		t.Errorf("registry_key = %q, want null", *k.RegistryKey)
	}
	if len(k.SchoolYears) != 0 {
		t.Errorf("school_years = %v, want empty", k.SchoolYears)
	}
}

func TestUS09_MeKeysReturnsWrappedKeysExactlyAsSent(t *testing.T) {
	t.Parallel()
	_, c, _ := bootstrap(t)
	y, sent := c.openYear("2026/2027", true)
	k := c.myKeys()
	if k.RegistryKey == nil || !bytes.Equal(unb64(t, *k.RegistryKey), sent.WrappedRegistryUser) {
		t.Errorf("registry_key differs from wrapped_registry_key_for_user")
	}
	if len(k.SchoolYears) != 1 {
		t.Fatalf("school_years = %d entries, want 1", len(k.SchoolYears))
	}
	if k.SchoolYears[0].SchoolYearID != y.ID {
		t.Errorf("school_year_id = %s, want %s", k.SchoolYears[0].SchoolYearID, y.ID)
	}
	if !bytes.Equal(unb64(t, k.SchoolYears[0].WrappedYearKey), sent.WrappedYearKeyUser) {
		t.Error("wrapped_year_key differs from wrapped_year_key_for_user (epoch layer not removed)")
	}
}

func TestUS09_OpenYearComputesDates(t *testing.T) {
	t.Parallel()
	e, c, _ := bootstrap(t)
	y, _ := c.openYear("2026/2027", true)
	if y.Label != "2026/2027" || y.Status != "open" || y.StartsOn != "2026-09-01" || y.EndsOn != "2027-08-31" || y.RecoveryVerified {
		t.Fatalf("year = %+v", y)
	}
	years := c.listYears()
	if len(years) != 1 || years[0] != y {
		t.Fatalf("list = %+v, want [%+v]", years, y)
	}
	row := wantAudit(t, e.auditRows(), "school_year", "opened")
	if row.SchoolYearID == nil || *row.SchoolYearID != y.ID {
		t.Errorf("school_year/opened school_year_id = %v, want %s", row.SchoolYearID, y.ID)
	}
	if row.ActorRole == nil || *row.ActorRole != "principal" {
		t.Errorf("school_year/opened actor_role = %v, want principal", row.ActorRole)
	}
}

func TestUS09_OpenYearLabelValidation(t *testing.T) {
	t.Parallel()
	_, c, _ := bootstrap(t)
	for _, label := range []string{"2026/27", "2026/2028", "2026-2027", "26/27", "2026/2026", "", "abcd/efgh"} {
		body, _ := openYearBody(t, label, true)
		wantFieldError(t, c.Post("/api/v1/school-years", body), "label")
	}
	if n := len(c.listYears()); n != 0 {
		t.Fatalf("%d years created by invalid requests", n)
	}
}

func TestUS09_OpenYearFieldValidation(t *testing.T) {
	t.Parallel()
	_, c, _ := bootstrap(t)
	badPub := newPublicKey(t)
	badPub[0] = 0x03
	cases := []struct {
		field string
		value any
	}{
		{"recovery_public_key", b64(badPub)},
		{"recovery_public_key", b64(newPublicKey(t)[:64])},
		{"recovery_check_hash", b64(randBytes(t, 31))},
		{"epoch_key", b64(randBytes(t, 31))},
		{"wrapped_year_key_for_user", b64(newWrappedKey(t)[:125])},
		{"wrapped_year_key_for_recovery", b64(append([]byte{0x02}, newWrappedKey(t)[1:]...))},
		{"wrapped_registry_key_for_recovery", b64(append(newWrappedKey(t), 0x00))},
		{"wrapped_registry_key_for_user", b64(newWrappedKey(t)[:100])},
	}
	for _, tc := range cases {
		body, _ := openYearBody(t, "2026/2027", true)
		body[tc.field] = tc.value
		wantFieldError(t, c.Post("/api/v1/school-years", body), tc.field)
	}
	for _, field := range []string{"recovery_public_key", "recovery_check_hash", "epoch_key",
		"wrapped_year_key_for_user", "wrapped_year_key_for_recovery", "wrapped_registry_key_for_recovery"} {
		body, _ := openYearBody(t, "2026/2027", true)
		delete(body, field)
		wantFieldError(t, c.Post("/api/v1/school-years", body), field)
	}
	if n := len(c.listYears()); n != 0 {
		t.Fatalf("%d years created by invalid requests", n)
	}
}

func TestUS09_FirstYearRequiresRegistryKeyForUser(t *testing.T) {
	t.Parallel()
	_, c, _ := bootstrap(t)
	body, _ := openYearBody(t, "2026/2027", false)
	wantFieldError(t, c.Post("/api/v1/school-years", body), "wrapped_registry_key_for_user")
}

func TestUS09_SecondYearRejectsRegistryKeyForUser(t *testing.T) {
	t.Parallel()
	e, c, p, _ := bootstrapWithYear(t)
	e.SetTime(time.Date(2027, 7, 10, 9, 0, 0, 0, time.UTC))
	c.login(p, "/")
	body, _ := openYearBody(t, "2027/2028", true)
	wantError(t, c.Post("/api/v1/school-years", body), http.StatusConflict, "registry_key_exists")
	// Without it the year opens, and the registry key is unchanged.
	before := c.myKeys().RegistryKey
	y2, sent := c.openYear("2027/2028", false)
	k := c.myKeys()
	if before == nil || k.RegistryKey == nil || *k.RegistryKey != *before {
		t.Error("registry key changed when opening the second year")
	}
	found := false
	for _, sy := range k.SchoolYears {
		if sy.SchoolYearID == y2.ID {
			found = true
			if !bytes.Equal(unb64(t, sy.WrappedYearKey), sent.WrappedYearKeyUser) {
				t.Error("second year's wrapped key differs from the one sent")
			}
		}
	}
	if !found || len(k.SchoolYears) != 2 {
		t.Errorf("school_years = %+v, want both years", k.SchoolYears)
	}
}

func TestUS09_YearAlreadyOpenUnlessWithin60Days(t *testing.T) {
	t.Parallel()
	e, c, p, _ := bootstrapWithYear(t)

	// 2026-12-20: 2026/2027 ends in more than 60 days.
	body, _ := openYearBody(t, "2027/2028", false)
	wantError(t, c.Post("/api/v1/school-years", body), http.StatusConflict, "year_already_open")

	// 2027-06-25: 67 days before 31 August → still refused.
	e.SetTime(time.Date(2027, 6, 25, 9, 0, 0, 0, time.UTC))
	c.login(p, "/")
	body, _ = openYearBody(t, "2027/2028", false)
	wantError(t, c.Post("/api/v1/school-years", body), http.StatusConflict, "year_already_open")

	// 2027-07-10: 52 days before → allowed.
	e.SetTime(time.Date(2027, 7, 10, 9, 0, 0, 0, time.UTC))
	c.login(p, "/")
	y2, _ := c.openYear("2027/2028", false)
	if y2.StartsOn != "2027-09-01" || y2.EndsOn != "2028-08-31" {
		t.Errorf("year 2 = %+v", y2)
	}
	years := c.listYears()
	if len(years) != 2 || years[0].Label != "2027/2028" || years[1].Label != "2026/2027" {
		t.Fatalf("years = %+v, want newest first", years)
	}
	if n := countAudit(e.auditRows(), "school_year", "opened"); n != 2 {
		t.Errorf("school_year/opened rows = %d, want 2", n)
	}
}

func TestUS09_YearExists(t *testing.T) {
	t.Parallel()
	e, c, p, _ := bootstrapWithYear(t)
	e.SetTime(time.Date(2027, 7, 10, 9, 0, 0, 0, time.UTC))
	c.login(p, "/")
	body, _ := openYearBody(t, "2026/2027", false)
	wantError(t, c.Post("/api/v1/school-years", body), http.StatusConflict, "year_exists")
}

func TestUS09_EpochKeyNeverStoredInDatabase(t *testing.T) {
	t.Parallel()
	e, c, _ := bootstrap(t)
	_, sent := c.openYear("2026/2027", true)
	// Write more data so that the epoch-derived audit key is in use.
	y := c.listYears()[0]
	cl := c.createClass(y.ID, 1, "A", "")
	c.createStudent(y.ID, newLookupHMAC(t), cl.ID)
	e.Stop() // flush everything to the database file
	e.assertNotInDB("epoch key", sent.EpochKey)
}

func TestUS09_StoredWrappedKeysCarryEpochLayer(t *testing.T) {
	t.Parallel()
	e, c, p := bootstrap(t)
	_, sent := c.openYear("2026/2027", true)
	e.Stop()
	e.assertNotInDB("wrapped_year_key_for_user", sent.WrappedYearKeyUser)
	e.assertNotInDB("wrapped_year_key_for_recovery", sent.WrappedYearKeyRecovery)
	e.assertNotInDB("wrapped_registry_key_for_recovery", sent.WrappedRegistryRecov)

	// After a restart (epoch key read back from the keystore) me/keys still
	// returns the inner layer.
	e.Start()
	c2 := e.newClient()
	c2.login(p, "/")
	k := c2.myKeys()
	if len(k.SchoolYears) != 1 || !bytes.Equal(unb64(t, k.SchoolYears[0].WrappedYearKey), sent.WrappedYearKeyUser) {
		t.Fatal("after restart me/keys does not return the wrapped year key as sent")
	}
}

func TestUS09_OnlyAuthenticatedCanOpenYear(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.newClient()
	c.activate(c.doSetup())
	body, _ := openYearBody(t, "2026/2027", true)
	wantError(t, c.Post("/api/v1/school-years", body), http.StatusUnauthorized, "unauthenticated")
}

func recoveryPath(yearID string) string {
	return "/api/v1/school-years/" + yearID + "/recovery/verify"
}

func TestUS10_RecoveryVerifyAcceptsCanonicalAndAliases(t *testing.T) {
	t.Parallel()
	for _, input := range []string{
		defaultCheckCode,
		strings.ToLower(defaultCheckCode),
		"7K0M-1QXA",
		" 7k0m 1qxa ",
		"7KOM1QXA", // O → 0
		"7K0MIQXA", // I → 1
		"7k0mlqxa", // l → 1
		"7-k-o-m-L-q-x-a",
	} {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			e, c, _, y := bootstrapWithYear(t)
			r := c.Post(recoveryPath(y.ID), map[string]any{"check_code": input})
			wantStatus(t, r, http.StatusNoContent)
			years := c.listYears()
			if len(years) != 1 || !years[0].RecoveryVerified {
				t.Fatalf("recovery_verified not set: %+v", years)
			}
			wantAudit(t, e.auditRows(), "school_year", "recovery_verified")
		})
	}
}

func TestUS10_RecoveryVerifyMismatch(t *testing.T) {
	t.Parallel()
	e, c, _, y := bootstrapWithYear(t)
	for _, input := range []string{"7K0M1QXB", "7K0M1QX", "7K0M1QXAA", "", "ZZZZZZZZ"} {
		r := c.Post(recoveryPath(y.ID), map[string]any{"check_code": input})
		wantError(t, r, http.StatusUnprocessableEntity, "check_code_mismatch")
	}
	if c.listYears()[0].RecoveryVerified {
		t.Fatal("recovery_verified set after mismatches")
	}
	if n := countAudit(e.auditRows(), "school_year", "recovery_verified"); n != 0 {
		t.Fatalf("school_year/recovery_verified rows = %d, want 0", n)
	}
}

func TestUS10_RecoveryVerifyUnknownYear(t *testing.T) {
	t.Parallel()
	_, c, _, _ := bootstrapWithYear(t)
	r := c.Post(recoveryPath(newUUID(t)), map[string]any{"check_code": defaultCheckCode})
	wantError(t, r, http.StatusNotFound, "not_found")
}
