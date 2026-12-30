package apitest

// US-16: creation, reading and listing of initiatives (fetta-2 §4.3, §4.6).
//
// What a teacher may do on these routes (fetta-3 §4.5) is covered in
// teacher_routes_test.go.
//
// Not covered: 409 year_not_open. Years cannot be closed through the API
// yet, so no non-open year exists.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestInitiativeCreate_ReturnsInitiative(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative(withField("id_format", "hex"), withField("id_prefix", "lab-3.A_"),
		withField("id_suffix", "@scuola.example.org"))
	r := f.C.Get(iniPath(ini.ID))
	wantStatus(t, r, http.StatusOK)
	keys := jsonKeys(t, r.Body)
	for _, forbidden := range []string{"wrapped_key_recovery", "wrapped_key_for_recovery", "wrapped_key_for_user", "wrapped_key"} {
		if _, ok := keys[forbidden]; ok {
			t.Errorf("initiative response contains %q", forbidden)
		}
	}
	if bytes.Contains(r.Body, []byte(b64(k.WrappedRecovery))) || bytes.Contains(r.Body, []byte(b64(k.WrappedUser))) {
		t.Error("initiative response contains a wrapped key")
	}
	got := decodeInitiative(t, r)
	checks := map[string][2]string{
		"school_year_id": {got.SchoolYearID, f.Year.ID},
		"name":           {got.Name, "Laboratorio di scrittura assistita"},
		"ai_system":      {got.AISystem, "Assistente Sintetico"},
		"ai_partner":     {got.AIPartner, "Fornitore Fittizio Srl"},
		"purpose":        {got.Purpose, "Supporto alla revisione dei testi argomentativi"},
		"cohorts":        {got.Cohorts, "Classi terze della secondaria"},
		"description":    {got.Description, "Progetto pilota di prova"},
		"id_format":      {got.IDFormat, "hex"},
		"id_prefix":      {got.IDPrefix, "lab-3.A_"},
		"id_suffix":      {got.IDSuffix, "@scuola.example.org"},
		"activated_on":   {got.ActivatedOn, "2026-12-20"},
		"expires_on":     {got.ExpiresOn, "2027-06-30"},
		"status":         {got.Status, "active"},
		"key_id":         {got.KeyID, b64(k.KeyID)},
		"created_by":     {got.CreatedBy, f.UserID},
	}
	for name, c := range checks {
		if c[0] != c[1] {
			t.Errorf("%s = %q, want %q", name, c[0], c[1])
		}
	}
	if !got.RequiresInitialPassword {
		t.Error("requires_initial_password = false, want true")
	}
	if got.ExpiryOverrideReason != nil {
		t.Errorf("expiry_override_reason = %q, want null", *got.ExpiryOverrideReason)
	}
	if got.ExpiryAcknowledged {
		t.Error("expiry_acknowledged = true on a new initiative")
	}
	if ini.ID != got.ID {
		t.Errorf("GET id = %s, want %s", got.ID, ini.ID)
	}
	if ini.Status != "active" || ini.KeyID != b64(k.KeyID) || ini.ActivatedOn != "2026-12-20" ||
		ini.IDSuffix != "@scuola.example.org" {
		t.Errorf("201 body = %+v", ini)
	}
	wantCounts(t, got, 0, 0, 0, 0)
}

func TestInitiativeCreate_DefaultsPrefixSuffixAndDescription(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, _ := f.createInitiative(func(b map[string]any) {
		delete(b, "id_prefix")
		delete(b, "id_suffix")
		delete(b, "description")
	})
	r := f.C.Get(iniPath(ini.ID))
	wantStatus(t, r, http.StatusOK)
	if _, ok := jsonKeys(t, r.Body)["id_suffix"]; !ok {
		t.Errorf("initiative without id_suffix: %s", r.Body)
	}
	got := decodeInitiative(t, r)
	if got.IDPrefix != "" || got.IDSuffix != "" || got.Description != "" {
		t.Errorf("id_prefix = %q, id_suffix = %q, description = %q; want all empty", got.IDPrefix, got.IDSuffix, got.Description)
	}
	if got.IDFormat != "base32" {
		t.Errorf("id_format = %q, want base32", got.IDFormat)
	}
}

func TestInitiativeCreate_TextFieldLimits(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	bad := []struct {
		field string
		value any
	}{
		{"name", ""},
		{"name", "   "},
		{"name", repeatStr("a", 121)},
		{"name", nil},
		{"ai_system", ""},
		{"ai_system", repeatStr("s", 121)},
		{"ai_partner", " \t "},
		{"ai_partner", repeatStr("p", 121)},
		{"purpose", ""},
		{"purpose", repeatStr("f", 2001)},
		{"cohorts", "  "},
		{"cohorts", repeatStr("c", 2001)},
		{"description", repeatStr("d", 4001)},
		{"name", 42},
	}
	for _, tc := range bad {
		body, _ := f.newInitiativeBody()
		if tc.value == nil {
			delete(body, tc.field)
		} else {
			body[tc.field] = tc.value
		}
		wantFieldError(t, f.C.Post(initiativesPath, body), tc.field)
	}
	for _, field := range []string{"ai_system", "ai_partner", "purpose", "cohorts"} {
		body, _ := f.newInitiativeBody()
		delete(body, field)
		wantFieldError(t, f.C.Post(initiativesPath, body), field)
	}
	// Upper limits are inclusive and count characters, not bytes.
	ok := []map[string]any{
		{"name": repeatStr("à", 120), "ai_system": repeatStr("è", 120), "ai_partner": repeatStr("x", 120)},
		{"purpose": repeatStr("ù", 2000), "cohorts": repeatStr("c", 2000), "description": repeatStr("ò", 4000)},
		{"name": "  Corso breve  ", "description": ""},
	}
	for _, mods := range ok {
		body, _ := f.newInitiativeBody()
		for k, v := range mods {
			body[k] = v
		}
		wantStatus(t, f.C.Post(initiativesPath, body), http.StatusCreated)
	}
	if n := len(f.listInitiatives(f.Year.ID)); n != len(ok) {
		t.Fatalf("%d initiatives exist, want %d (invalid requests must not create any)", n, len(ok))
	}
}

func TestInitiativeCreate_FormatAndPrefixValidation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	bad := []struct {
		field string
		value any
	}{
		{"id_format", "uuid"},
		{"id_format", ""},
		{"id_format", "HEX"},
		{"id_format", "Syllables"},
		{"id_format", "syllable"},
		{"id_format", "proquint"},
		{"id_format", nil},
		{"id_prefix", repeatStr("a", 17)},
		{"id_prefix", "a b"},
		{"id_prefix", "è"},
		{"id_prefix", "a/b"},
		{"id_prefix", "AI:"},
		{"requires_initial_password", "yes"},
	}
	for _, tc := range bad {
		body, _ := f.newInitiativeBody()
		if tc.value == nil {
			delete(body, tc.field)
		} else {
			body[tc.field] = tc.value
		}
		wantFieldError(t, f.C.Post(initiativesPath, body), tc.field)
	}
	for _, prefix := range []string{"Ab0_.-Ab0_.-Ab0_", "S", "x-"} {
		ini, _ := f.createInitiative(withField("id_prefix", prefix))
		if ini.IDPrefix != prefix {
			t.Errorf("id_prefix = %q, want %q", ini.IDPrefix, prefix)
		}
	}
	ini, _ := f.createInitiative(withField("id_format", "hex"), withoutPassword())
	if ini.IDFormat != "hex" || ini.RequiresInitialPassword {
		t.Errorf("id_format = %q, requires_initial_password = %v", ini.IDFormat, ini.RequiresInitialPassword)
	}
}

func TestInitiativeCreate_Syllables(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	created, _ := f.createInitiative(withField("id_format", "syllables"), withField("id_prefix", "lab-"),
		withField("id_suffix", "@scuola.example.org"))
	for name, got := range map[string]Initiative{"201": created, "GET": f.getInitiative(created.ID)} {
		if got.IDFormat != "syllables" || got.IDPrefix != "lab-" || got.IDSuffix != "@scuola.example.org" {
			t.Errorf("%s: id_format = %q, id_prefix = %q, id_suffix = %q", name, got.IDFormat, got.IDPrefix, got.IDSuffix)
		}
	}
	list := f.listInitiatives(f.Year.ID)
	if len(list) != 1 || list[0].IDFormat != "syllables" {
		t.Errorf("list = %+v, want one initiative in syllables", list)
	}
}

// The searches for pseudonyms in clear depend on this helper being right.
func TestFormatAiID_SyllablesVector(t *testing.T) {
	t.Parallel()
	raw := []byte{0x7f, 0x00, 0x00, 0x01, 0xde, 0xad, 0xbe, 0xef, 0xfe, 0xdc, 0xba, 0x98, 0x76, 0x54, 0x32, 0x10}
	want := "lab-lusab-babad-tupot-ruroz-zuris-ropim-linih-gamib"
	if got := formatAiID(raw, "syllables", "lab-"); got != want {
		t.Errorf("formatAiID = %q, want %q", got, want)
	}
}

func TestInitiativeCreate_SuffixValidation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	bad := []any{
		repeatStr("a", 65),
		"@" + repeatStr("a", 64),
		"@scuola@example.org",
		"@@example.org",
		"@",
		"studenti@",
		"@scuola_media.example.org", // no underscore in the domain
		"a b",
		" @example.org",
		"a,b",
		"@example.org,x",
		"a\nb",
		"@example.org\n",
		"\r\n",
		"@citt\u00e0.example.org",
		"\u00e8",
		"=1+1",
		"+1",
		`"x"`,
		"'x",
		"a;b",
		"a/b",
		42,
	}
	for _, suffix := range bad {
		body, _ := f.newInitiativeBody()
		body["id_suffix"] = suffix
		r := f.C.Post(initiativesPath, body)
		if r.Status != http.StatusBadRequest {
			t.Errorf("id_suffix %q: status = %d, want 400", suffix, r.Status)
			continue
		}
		wantFieldError(t, r, "id_suffix")
	}
	if n := len(f.listInitiatives(f.Year.ID)); n != 0 {
		t.Errorf("%d initiatives exist after invalid requests", n)
	}

	good := []string{
		"",
		"@scuola.edu.it",
		"@a",
		"_studenti",
		"-3.A_",
		".x@Scuola-1.example.org",
		repeatStr("a", 64),
		"@" + repeatStr("a", 63),
	}
	listed := map[string]string{}
	for _, suffix := range good {
		ini, _ := f.createInitiative(withField("id_suffix", suffix))
		if ini.IDSuffix != suffix {
			t.Errorf("id_suffix = %q, want %q", ini.IDSuffix, suffix)
		}
		listed[ini.ID] = suffix
	}
	items := f.listInitiatives(f.Year.ID)
	if len(items) != len(good) {
		t.Errorf("%d initiatives listed, want %d", len(items), len(good))
	}
	for _, ini := range items {
		if want := listed[ini.ID]; ini.IDSuffix != want {
			t.Errorf("listed id_suffix = %q, want %q", ini.IDSuffix, want)
		}
	}
}

func TestInitiativeCreate_ExpiryRules(t *testing.T) {
	t.Parallel()
	f := newFixture(t) // today (Europe/Rome) is 2026-12-20; the year ends 2027-08-31
	bad := []map[string]any{
		{"expires_on": "2026-12-19"},
		{"expires_on": "2027-09-01"},
		{"expires_on": "2027-09-01", "expiry_override_reason": "   "},
		{"expires_on": "2027-09-01", "expiry_override_reason": ""},
		{"expires_on": "2027-02-30"},
		{"expires_on": "31/08/2027"},
		{"expires_on": "2027-8-31"},
		{"expires_on": ""},
		{"expires_on": nil},
	}
	for _, mods := range bad {
		body, _ := f.newInitiativeBody()
		for k, v := range mods {
			if v == nil {
				delete(body, k)
			} else {
				body[k] = v
			}
		}
		wantFieldError(t, f.C.Post(initiativesPath, body), "expires_on")
	}
	// A reason longer than 500 characters is not a valid reason.
	body, _ := f.newInitiativeBody()
	body["expires_on"] = "2027-09-01"
	body["expiry_override_reason"] = repeatStr("m", 501)
	wantFieldAny(t, f.C.Post(initiativesPath, body), "expires_on", "expiry_override_reason")
	if n := countAudit(f.E.auditRows(), "initiative", "created"); n != 0 {
		t.Fatalf("initiative/created rows = %d after invalid requests", n)
	}

	// Today is allowed.
	today, _ := f.createInitiative(expiring("2026-12-20"))
	if today.ExpiresOn != "2026-12-20" {
		t.Errorf("expires_on = %s", today.ExpiresOn)
	}
	// Up to ends_on: no override; a reason is ignored and stored as NULL.
	atEnd, _ := f.createInitiative(expiring("2027-08-31"), withField("expiry_override_reason", "Non serve"))
	if atEnd.ExpiryOverrideReason != nil {
		t.Errorf("expiry_override_reason = %q, want null when expires_on <= ends_on", *atEnd.ExpiryOverrideReason)
	}
	if got := f.getInitiative(atEnd.ID); got.ExpiryOverrideReason != nil {
		t.Errorf("stored expiry_override_reason = %q, want null", *got.ExpiryOverrideReason)
	}
	rows := f.E.auditRows()
	if n := countAudit(rows, "initiative", "expiry_overridden"); n != 0 {
		t.Errorf("initiative/expiry_overridden rows = %d, want 0 without override", n)
	}
	// Beyond ends_on with a reason: allowed and audited.
	over, _ := f.createInitiative(expiring("2027-10-15"), withField("expiry_override_reason", "Esami di fine corso a settembre"))
	got := f.getInitiative(over.ID)
	if got.ExpiresOn != "2027-10-15" || got.ExpiryOverrideReason == nil ||
		strings.TrimSpace(*got.ExpiryOverrideReason) != "Esami di fine corso a settembre" {
		t.Errorf("override initiative = expires_on %s reason %v", got.ExpiresOn, got.ExpiryOverrideReason)
	}
	// 500 characters is the inclusive limit.
	f.createInitiative(expiring("2027-09-01"), withField("expiry_override_reason", repeatStr("r", 500)))

	rows = f.E.auditRows()
	if n := countAudit(rows, "initiative", "created"); n != 4 {
		t.Errorf("initiative/created rows = %d, want 4", n)
	}
	ov := auditRowsFor(rows, "initiative", "expiry_overridden")
	if len(ov) != 2 {
		t.Fatalf("initiative/expiry_overridden rows = %d, want 2", len(ov))
	}
	f.wantRecordHMAC(&ov[0], over.ID)
	f.wantActorPrincipal(&ov[0])
	if ov[0].AfterNull || len(ov[0].AfterData) == 0 {
		t.Error("initiative/expiry_overridden without after_data (it carries the reason)")
	}
}

func TestInitiativeCreate_ExpiryTodayUsesRomeTime(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	// 23:30 UTC on 20 December is 00:30 on 21 December in Rome.
	f.relogin(time.Date(2026, 12, 20, 23, 30, 0, 0, time.UTC))
	body, _ := f.newInitiativeBody()
	body["expires_on"] = "2026-12-20"
	wantFieldError(t, f.C.Post(initiativesPath, body), "expires_on")
	ini, _ := f.createInitiative(expiring("2026-12-21"))
	if ini.ActivatedOn != "2026-12-21" {
		t.Errorf("activated_on = %s, want 2026-12-21 (today in Europe/Rome)", ini.ActivatedOn)
	}
}

func TestInitiativeCreate_ExpiryNotBeforeYearStart(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.relogin(time.Date(2027, 7, 10, 9, 0, 0, 0, time.UTC))
	y2, k2, _ := f.openYearReal("2027/2028", false)
	keys := f.newInitKeys(k2.RecoveryPublicKey)
	body := initiativeBody(y2.ID, keys)
	body["expires_on"] = "2027-08-15" // after today, before starts_on of 2027/2028
	wantFieldError(t, f.C.Post(initiativesPath, body), "expires_on")
	body["expires_on"] = "2027-09-01"
	r := f.C.Post(initiativesPath, body)
	wantStatus(t, r, http.StatusCreated)
	ini := decodeInitiative(t, r)
	if ini.SchoolYearID != y2.ID || ini.ExpiryOverrideReason != nil {
		t.Errorf("initiative = %+v", ini)
	}
	// 2028-08-31 is the end of 2027/2028: no override needed.
	keys = f.newInitKeys(k2.RecoveryPublicKey)
	body = initiativeBody(y2.ID, keys)
	body["expires_on"] = "2028-08-31"
	wantStatus(t, f.C.Post(initiativesPath, body), http.StatusCreated)
}

func TestInitiativeCreate_KeyFormats(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	wk := func(n int) []byte { return newWrappedKey(t)[:n] }
	v2 := newWrappedKey(t)
	v2[0] = 0x02
	bad := []struct {
		field string
		value any
	}{
		{"key_id", b64(randBytes(t, 15))},
		{"key_id", b64(randBytes(t, 17))},
		{"key_id", b64(randBytes(t, 32))},
		{"key_id", "***"},
		{"key_id", nil},
		{"wrapped_key_for_user", b64(wk(125))},
		{"wrapped_key_for_user", b64(append(newWrappedKey(t), 0x00))},
		{"wrapped_key_for_user", b64(v2)},
		{"wrapped_key_for_user", "not base64!"},
		{"wrapped_key_for_user", nil},
		{"wrapped_key_for_recovery", b64(wk(64))},
		{"wrapped_key_for_recovery", b64(v2)},
		{"wrapped_key_for_recovery", nil},
	}
	for _, tc := range bad {
		body, _ := f.newInitiativeBody()
		if tc.value == nil {
			delete(body, tc.field)
		} else {
			body[tc.field] = tc.value
		}
		wantFieldError(t, f.C.Post(initiativesPath, body), tc.field)
	}
	if n := len(f.listInitiatives(f.Year.ID)); n != 0 {
		t.Fatalf("%d initiatives created by invalid requests", n)
	}
}

func TestInitiativeCreate_YearValidation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	body, _ := f.newInitiativeBody()
	body["school_year_id"] = newUUID(t)
	wantError(t, f.C.Post(initiativesPath, body), http.StatusNotFound, "not_found")
	body["school_year_id"] = "not-a-uuid"
	wantFieldError(t, f.C.Post(initiativesPath, body), "school_year_id")
	delete(body, "school_year_id")
	wantFieldError(t, f.C.Post(initiativesPath, body), "school_year_id")
	wantError(t, f.C.Post(initiativesPath, []byte("{not json")), http.StatusBadRequest, "invalid_request")
}

func TestInitiativeCreate_AuditRow(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, _ := f.createInitiative()
	rows := f.E.auditRows()
	created := auditRowsFor(rows, "initiative", "created")
	if len(created) != 1 {
		t.Fatalf("initiative/created rows = %d, want 1", len(created))
	}
	f.wantActorPrincipal(&created[0])
	f.wantRecordHMAC(&created[0], ini.ID)
	if n := countAudit(rows, "initiative", "expiry_overridden"); n != 0 {
		t.Errorf("initiative/expiry_overridden rows = %d without override", n)
	}
	if v := f.C.verifyAudit(); v.Status != "ok" {
		t.Errorf("audit verify = %+v", v)
	}
}

// meKeysInitiatives decodes GET /me/keys → initiatives.
func (c *Client) meKeysInitiatives() map[string]string {
	c.t.Helper()
	r := c.Get("/api/v1/me/keys")
	wantStatus(c.t, r, http.StatusOK)
	var out struct {
		Initiatives *[]struct {
			InitiativeID string `json:"initiative_id"`
			WrappedKey   string `json:"wrapped_key"`
		} `json:"initiatives"`
	}
	r.JSON(c.t, &out)
	if out.Initiatives == nil {
		c.t.Fatalf("me/keys without initiatives: %s", r.Body)
	}
	m := map[string]string{}
	for _, i := range *out.Initiatives {
		m[i.InitiativeID] = i.WrappedKey
	}
	return m
}

func TestInitiativeKeys_MeKeysAndEpochLayer(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if m := f.C.meKeysInitiatives(); len(m) != 0 {
		t.Fatalf("me/keys initiatives = %v before any initiative", m)
	}
	ini, k := f.createInitiative()
	m := f.C.meKeysInitiatives()
	if len(m) != 1 {
		t.Fatalf("me/keys initiatives = %v, want one", m)
	}
	w := unb64(t, m[ini.ID])
	if !bytes.Equal(w, k.WrappedUser) {
		t.Fatal("me/keys wrapped_key differs from wrapped_key_for_user (epoch layer not removed?)")
	}
	if !bytes.Equal(unwrapKey(t, w, f.UserPriv), k.Key) {
		t.Fatal("the principal cannot unwrap the initiative key")
	}
	if !bytes.Equal(unwrapKey(t, k.WrappedRecovery, f.RecoveryPriv), k.Key) {
		t.Fatal("the recovery key cannot unwrap the initiative key")
	}
	f.E.Stop()
	f.E.assertNotInDB("initiative key", k.Key)
	f.E.assertNotInDB("wrapped_key_for_user (without epoch layer)", k.WrappedUser)
	f.E.assertNotInDB("wrapped_key_for_recovery (without epoch layer)", k.WrappedRecovery)
	f.E.Start()
	c2 := f.E.newClient()
	c2.login(f.P, "/")
	if got := c2.meKeysInitiatives()[ini.ID]; !bytes.Equal(unb64(t, got), k.WrappedUser) {
		t.Fatal("after restart me/keys does not return wrapped_key_for_user")
	}
}

func TestInitiativeKeys_MeKeysKeepsSuspendedAndExpired(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, _ := f.createInitiative(expiring("2027-01-10"))
	b, _ := f.createInitiative()
	f.suspend(b.ID)
	f.relogin(time.Date(2027, 1, 12, 9, 0, 0, 0, time.UTC))
	if got := f.getInitiative(a.ID).Status; got != "expired" {
		t.Fatalf("status = %s, want expired", got)
	}
	m := f.C.meKeysInitiatives()
	if _, ok := m[a.ID]; !ok {
		t.Error("me/keys lacks the expired initiative")
	}
	if _, ok := m[b.ID]; !ok {
		t.Error("me/keys lacks the suspended initiative")
	}
}

func TestInitiativeYear_RecoveryPublicKey(t *testing.T) {
	t.Parallel()
	_, c, _ := bootstrap(t)
	body, k := openYearBody(t, "2026/2027", true)
	r := c.Post("/api/v1/school-years", body)
	wantStatus(t, r, http.StatusCreated)
	var y struct {
		ID                string `json:"id"`
		RecoveryPublicKey string `json:"recovery_public_key"`
	}
	r.JSON(t, &y)
	if !bytes.Equal(unb64(t, y.RecoveryPublicKey), k.RecoveryPublicKey) {
		t.Errorf("POST recovery_public_key = %q, want the key sent", y.RecoveryPublicKey)
	}
	r = c.Get("/api/v1/school-years")
	wantStatus(t, r, http.StatusOK)
	var list struct {
		Items []struct {
			ID                string `json:"id"`
			RecoveryPublicKey string `json:"recovery_public_key"`
		} `json:"items"`
	}
	r.JSON(t, &list)
	if len(list.Items) != 1 || !bytes.Equal(unb64(t, list.Items[0].RecoveryPublicKey), k.RecoveryPublicKey) {
		t.Errorf("GET school-years recovery_public_key = %+v", list.Items)
	}
}

func TestInitiativeList_OrderedPerYearWithCounts(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	var ids []string
	for i := 0; i < 3; i++ {
		ini, _ := f.createInitiative(withField("name", "Iniziativa "+string(rune('A'+i))), expiring("2027-08-31"))
		ids = append(ids, ini.ID)
		f.E.Advance(2 * time.Second)
	}
	list := f.listInitiatives(f.Year.ID)
	var got []string
	for _, i := range list {
		got = append(got, i.ID)
		wantCounts(t, i, 0, 0, 0, 0)
	}
	if !equalStrings(got, ids) {
		t.Fatalf("list = %v, want %v (by created_at)", got, ids)
	}
	// Another year has its own list.
	f.relogin(time.Date(2027, 7, 10, 9, 0, 0, 0, time.UTC))
	y2, k2, _ := f.openYearReal("2027/2028", false)
	r := f.C.Post(initiativesPath, func() map[string]any {
		b := initiativeBody(y2.ID, f.newInitKeys(k2.RecoveryPublicKey))
		b["expires_on"] = "2027-09-15"
		return b
	}())
	wantStatus(t, r, http.StatusCreated)
	other := decodeInitiative(t, r)
	if l := f.listInitiatives(y2.ID); len(l) != 1 || l[0].ID != other.ID {
		t.Errorf("year 2 list = %+v", l)
	}
	if l := f.listInitiatives(f.Year.ID); len(l) != 3 {
		t.Errorf("year 1 list has %d items, want 3", len(l))
	}
	wantError(t, f.C.Get(initiativesPath), http.StatusBadRequest, "invalid_request")
	wantError(t, f.C.Get(initiativesPath+"?school_year_id=not-a-uuid"), http.StatusBadRequest, "invalid_request")
}

func TestInitiativeGet_CredentialCounts(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	secrets := f.generate(ini, k, f.newStudents(3)...)
	f.revoke(secrets[2].ID, "Dati personali inseriti nel sistema")
	wantCounts(t, f.getInitiative(ini.ID), 2, 0, 1, 0)
	list := f.listInitiatives(f.Year.ID)
	if len(list) != 1 {
		t.Fatalf("list = %d items", len(list))
	}
	wantCounts(t, list[0], 2, 0, 1, 0)
	f.suspend(ini.ID)
	wantCounts(t, f.getInitiative(ini.ID), 0, 2, 1, 0)
}

func TestInitiativeRoutes_RequireSession(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	secrets := f.generate(ini, k, f.newStudents(1)...)
	anon := f.E.newClient()
	id, cid := ini.ID, secrets[0].ID
	gets := []string{
		initiativesPath + "?school_year_id=" + f.Year.ID, iniPath(id), credsPath(id), initiativesPath + "/notices",
	}
	for _, p := range gets {
		wantError(t, anon.Get(p), http.StatusUnauthorized, "unauthenticated")
	}
	posts := map[string]any{
		initiativesPath:                  map[string]any{},
		iniPath(id) + "/suspend":         nil,
		iniPath(id) + "/resume":          nil,
		initiativesPath + "/notices/ack": nil,
		credsPath(id):                    map[string]any{},
		exportPath(id):                   map[string]any{"reason": "audit"},
		printPath(id):                    map[string]any{"credential_ids": []string{cid}},
		credPath(cid) + "/password":      map[string]any{},
		credPath(cid) + "/revoke":        map[string]any{"reason": "x"},
		credPath(cid) + "/replace":       map[string]any{},
	}
	for p, body := range posts {
		wantError(t, anon.Post(p, body), http.StatusUnauthorized, "unauthenticated")
	}
	wantError(t, anon.Put(iniPath(id), map[string]any{}), http.StatusUnauthorized, "unauthenticated")
	if got := f.credStatus(id, cid); got != "active" {
		t.Errorf("credential status = %s after anonymous calls", got)
	}
}

func TestInitiativeRoutes_UnknownIDsAreNotFound(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	students := f.newStudents(1)
	id := newUUID(t)
	wantError(t, f.C.Get(iniPath(id)), http.StatusNotFound, "not_found")
	wantError(t, f.C.Get(credsPath(id)), http.StatusNotFound, "not_found")
	up := updateBody(ini)
	wantError(t, f.C.Put(iniPath(id), up), http.StatusNotFound, "not_found")
	wantError(t, f.C.Post(iniPath(id)+"/suspend", nil), http.StatusNotFound, "not_found")
	wantError(t, f.C.Post(iniPath(id)+"/resume", nil), http.StatusNotFound, "not_found")
	item, _ := k.credInput(t, students[0].ID, true)
	wantError(t, f.C.Post(credsPath(id), credBody(item)), http.StatusNotFound, "not_found")
	wantError(t, f.C.Post(exportPath(id), map[string]any{"reason": "audit"}), http.StatusNotFound, "not_found")
	wantError(t, f.C.Post(printPath(id), map[string]any{"credential_ids": []string{newUUID(t)}}), http.StatusNotFound, "not_found")

	cid := newUUID(t)
	wantError(t, f.C.Post(credPath(cid)+"/password", map[string]any{"initial_password_enc": b64(sealEnv(t, k.Key, []byte(genPassword(t))))}),
		http.StatusNotFound, "not_found")
	wantError(t, f.C.Post(credPath(cid)+"/revoke", map[string]any{"reason": "Prova"}), http.StatusNotFound, "not_found")
	repl, _ := k.credInput(t, students[0].ID, true)
	delete(repl, "student_id")
	wantError(t, f.C.Post(credPath(cid)+"/replace", repl), http.StatusNotFound, "not_found")
}

// assertNoCiphertexts fails if body contains a key or value that belongs to
// the encrypted side of a credential.
func assertNoCiphertexts(t *testing.T, body []byte, secrets []*CredSecret) {
	t.Helper()
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	for _, s := range []string{"ai_id_enc", "ai_id_index", "initial_password_enc"} {
		if bytes.Contains(body, []byte(`"`+s+`"`)) {
			t.Errorf("body contains the key %q", s)
		}
	}
	for _, s := range secrets {
		for _, b := range [][]byte{s.AiIDEnc, s.Index, s.PwdEnc, s.Raw} {
			if len(b) > 0 && bytes.Contains(body, []byte(b64(b))) {
				t.Error("body contains a credential ciphertext, index or raw pseudonym")
			}
		}
	}
	assertNoPseudonymFields(t, body)
}
