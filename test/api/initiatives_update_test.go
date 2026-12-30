package apitest

// US-16 (edit) and US-18: PUT, suspend and resume (fetta-2 §4.3).

import (
	"bytes"
	"net/http"
	"testing"
	"time"
)

// updateBody returns a valid PUT body with the current values of ini.
func updateBody(ini Initiative) map[string]any {
	return map[string]any{
		"name":        ini.Name,
		"ai_system":   ini.AISystem,
		"ai_partner":  ini.AIPartner,
		"purpose":     ini.Purpose,
		"cohorts":     ini.Cohorts,
		"description": ini.Description,
		"expires_on":  ini.ExpiresOn,
	}
}

func TestInitiativeUpdate_ChangesTextFieldsAndExpiry(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative(withField("id_prefix", "lab-"), withField("id_suffix", "@scuola.example.org"))
	body := map[string]any{
		"name":        "Laboratorio rinominato",
		"ai_system":   "Assistente Sintetico 2",
		"ai_partner":  "Altro Fornitore Fittizio",
		"purpose":     "Nuova finalità didattica",
		"cohorts":     "Classi quarte",
		"description": "",
		"expires_on":  "2027-05-31",
	}
	r := f.C.Put(iniPath(ini.ID), body)
	wantStatus(t, r, http.StatusOK)
	got := f.getInitiative(ini.ID)
	if got.Name != "Laboratorio rinominato" || got.AISystem != "Assistente Sintetico 2" ||
		got.AIPartner != "Altro Fornitore Fittizio" || got.Purpose != "Nuova finalità didattica" ||
		got.Cohorts != "Classi quarte" || got.Description != "" || got.ExpiresOn != "2027-05-31" {
		t.Errorf("after PUT: %+v", got)
	}
	if got.IDFormat != "base32" || got.IDPrefix != "lab-" || got.IDSuffix != "@scuola.example.org" ||
		!got.RequiresInitialPassword || got.KeyID != b64(k.KeyID) ||
		got.Status != "active" || got.ActivatedOn != "2026-12-20" {
		t.Errorf("PUT changed immutable fields: %+v", got)
	}
	rows := f.E.auditRows()
	upd := auditRowsFor(rows, "initiative", "updated")
	if len(upd) != 1 {
		t.Fatalf("initiative/updated rows = %d, want 1", len(upd))
	}
	f.wantActorPrincipal(&upd[0])
	f.wantRecordHMAC(&upd[0], ini.ID)
	if n := countAudit(rows, "initiative", "expiry_overridden"); n != 0 {
		t.Errorf("initiative/expiry_overridden rows = %d", n)
	}
}

func TestInitiativeUpdate_ImmutableFieldsDoNotChange(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative(withField("id_prefix", "lab-"), withField("id_suffix", "@scuola.example.org"))
	other := f.newInitKeys(f.YearKeys.RecoveryPublicKey)
	body := updateBody(ini)
	body["name"] = "Nome nuovo"
	body["id_format"] = "hex"
	body["id_prefix"] = "altro"
	body["id_suffix"] = "@altro.example.org"
	body["requires_initial_password"] = false
	body["key_id"] = b64(other.KeyID)
	body["wrapped_key_for_user"] = b64(other.WrappedUser)
	body["wrapped_key_for_recovery"] = b64(other.WrappedRecovery)
	r := f.C.Put(iniPath(ini.ID), body)
	switch r.Status {
	case http.StatusOK, http.StatusBadRequest:
	default:
		t.Fatalf("PUT with immutable fields = %d %s, want 200 (ignored) or 400", r.Status, r.Body)
	}
	got := f.getInitiative(ini.ID)
	if got.IDFormat != "base32" || got.IDPrefix != "lab-" || got.IDSuffix != "@scuola.example.org" ||
		!got.RequiresInitialPassword || got.KeyID != b64(k.KeyID) {
		t.Errorf("immutable fields changed: %+v", got)
	}
	if m := f.C.meKeysInitiatives(); !bytes.Equal(unb64(t, m[ini.ID]), k.WrappedUser) {
		t.Error("PUT changed the wrapped key")
	}
}

func TestInitiativeUpdate_Validation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, _ := f.createInitiative()
	bad := []struct {
		field string
		value any
	}{
		{"name", "  "},
		{"name", repeatStr("n", 121)},
		{"ai_system", ""},
		{"ai_partner", repeatStr("p", 121)},
		{"purpose", repeatStr("f", 2001)},
		{"cohorts", ""},
		{"description", repeatStr("d", 4001)},
		{"expires_on", "2026-12-19"},
		{"expires_on", "2027-09-01"},
		{"expires_on", "2027-13-01"},
	}
	for _, tc := range bad {
		body := updateBody(ini)
		body[tc.field] = tc.value
		wantFieldError(t, f.C.Put(iniPath(ini.ID), body), tc.field)
	}
	wantError(t, f.C.Put(iniPath(ini.ID), []byte("[")), http.StatusBadRequest, "invalid_request")
	if got := f.getInitiative(ini.ID); got.Name != ini.Name || got.ExpiresOn != ini.ExpiresOn {
		t.Errorf("invalid PUT changed the initiative: %+v", got)
	}
	if n := countAudit(f.E.auditRows(), "initiative", "updated"); n != 0 {
		t.Errorf("initiative/updated rows = %d after invalid requests", n)
	}
}

func TestInitiativeUpdate_ExpiryOverride(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, _ := f.createInitiative()
	body := updateBody(ini)
	body["expires_on"] = "2027-09-20"
	body["expiry_override_reason"] = "  "
	wantFieldError(t, f.C.Put(iniPath(ini.ID), body), "expires_on")

	body["expiry_override_reason"] = "Recupero delle attività a settembre"
	wantStatus(t, f.C.Put(iniPath(ini.ID), body), http.StatusOK)
	got := f.getInitiative(ini.ID)
	if got.ExpiresOn != "2027-09-20" || got.ExpiryOverrideReason == nil || *got.ExpiryOverrideReason != "Recupero delle attività a settembre" {
		t.Errorf("after override: expires_on %s reason %v", got.ExpiresOn, got.ExpiryOverrideReason)
	}
	rows := f.E.auditRows()
	if n := countAudit(rows, "initiative", "updated"); n != 1 {
		t.Errorf("initiative/updated rows = %d, want 1", n)
	}
	ov := auditRowsFor(rows, "initiative", "expiry_overridden")
	if len(ov) != 1 {
		t.Fatalf("initiative/expiry_overridden rows = %d, want 1", len(ov))
	}
	f.wantRecordHMAC(&ov[0], ini.ID)

	// Back within ends_on: the reason is ignored and stored as NULL.
	body["expires_on"] = "2027-08-31"
	body["expiry_override_reason"] = "Non più necessaria"
	wantStatus(t, f.C.Put(iniPath(ini.ID), body), http.StatusOK)
	got = f.getInitiative(ini.ID)
	if got.ExpiresOn != "2027-08-31" || got.ExpiryOverrideReason != nil {
		t.Errorf("after PUT within ends_on: expires_on %s reason %v, want reason null", got.ExpiresOn, got.ExpiryOverrideReason)
	}
	rows = f.E.auditRows()
	if n := countAudit(rows, "initiative", "expiry_overridden"); n != 1 {
		t.Errorf("initiative/expiry_overridden rows = %d, want still 1", n)
	}
	if n := countAudit(rows, "initiative", "updated"); n != 2 {
		t.Errorf("initiative/updated rows = %d, want 2", n)
	}
}

func TestInitiativeUpdate_AllowedWhenSuspendedNotWhenExpired(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, _ := f.createInitiative(expiring("2027-01-10"))
	f.suspend(ini.ID)
	body := updateBody(ini)
	body["name"] = "Modificata da sospesa"
	wantStatus(t, f.C.Put(iniPath(ini.ID), body), http.StatusOK)
	if got := f.getInitiative(ini.ID); got.Name != "Modificata da sospesa" || got.Status != "suspended" {
		t.Errorf("after PUT on suspended: name %q status %s", got.Name, got.Status)
	}
	f.relogin(time.Date(2027, 1, 11, 9, 0, 0, 0, time.UTC))
	body["name"] = "Modificata da scaduta"
	body["expires_on"] = "2027-03-01"
	wantError(t, f.C.Put(iniPath(ini.ID), body), http.StatusConflict, "initiative_not_active")
	if got := f.getInitiative(ini.ID); got.Name != "Modificata da sospesa" || got.Status != "expired" {
		t.Errorf("expired initiative changed: name %q status %s", got.Name, got.Status)
	}
}

func TestInitiativeSuspendResume_CascadesToCredentials(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	other, ok2 := f.createInitiative(withField("name", "Altra iniziativa"))
	students := f.newStudents(3)
	secrets := f.generate(ini, k, students...)
	otherSecrets := f.generate(other, ok2, students[0])
	f.revoke(secrets[2].ID, "Credenziale compromessa")

	f.suspend(ini.ID)
	got := f.getInitiative(ini.ID)
	if got.Status != "suspended" {
		t.Fatalf("status = %s, want suspended", got.Status)
	}
	wantCounts(t, got, 0, 2, 1, 0)
	want := map[string]string{secrets[0].ID: "suspended", secrets[1].ID: "suspended", secrets[2].ID: "revoked"}
	for _, it := range f.listCredentials(ini.ID) {
		if want[it.ID] != it.Status {
			t.Errorf("credential %s status = %s, want %s", it.ID, it.Status, want[it.ID])
		}
	}
	if s := f.credStatus(other.ID, otherSecrets[0].ID); s != "active" {
		t.Errorf("credential of another initiative = %s, want active", s)
	}
	wantError(t, f.C.Post(iniPath(ini.ID)+"/suspend", nil), http.StatusConflict, "invalid_transition")

	f.resume(ini.ID)
	got = f.getInitiative(ini.ID)
	if got.Status != "active" {
		t.Fatalf("status = %s, want active", got.Status)
	}
	wantCounts(t, got, 2, 0, 1, 0)
	if s := f.credStatus(ini.ID, secrets[2].ID); s != "revoked" {
		t.Errorf("revoked credential after resume = %s, want revoked", s)
	}
	wantError(t, f.C.Post(iniPath(ini.ID)+"/resume", nil), http.StatusConflict, "invalid_transition")

	rows := f.E.auditRows()
	for _, a := range []string{"suspended", "resumed"} {
		rs := auditRowsFor(rows, "initiative", a)
		if len(rs) != 1 {
			t.Errorf("initiative/%s rows = %d, want 1", a, len(rs))
			continue
		}
		f.wantActorPrincipal(&rs[0])
		f.wantRecordHMAC(&rs[0], ini.ID)
	}
}

func TestInitiativeSuspended_BlocksCredentialOperations(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	students := f.newStudents(3)
	secrets := f.generate(ini, k, students[0], students[1])
	f.suspend(ini.ID)

	item, _ := k.credInput(t, students[2].ID, true)
	wantError(t, f.C.Post(credsPath(ini.ID), credBody(item)), http.StatusConflict, "initiative_not_active")
	wantError(t, f.C.Post(exportPath(ini.ID), map[string]any{"reason": "platform_provisioning"}), http.StatusConflict, "initiative_not_active")
	wantError(t, f.C.Post(printPath(ini.ID), map[string]any{"credential_ids": []string{secrets[0].ID}}), http.StatusConflict, "initiative_not_active")
	pwd := map[string]any{"initial_password_enc": b64(sealEnv(t, k.Key, []byte(genPassword(t))))}
	wantError(t, f.C.Post(credPath(secrets[0].ID)+"/password", pwd), http.StatusConflict, "initiative_not_active")
	repl, _ := k.credInput(t, students[0].ID, true)
	delete(repl, "student_id")
	wantError(t, f.C.Post(credPath(secrets[0].ID)+"/replace", repl), http.StatusConflict, "initiative_not_active")

	// Validation comes before the state check.
	wantFieldError(t, f.C.Post(exportPath(ini.ID), map[string]any{"reason": "nope"}), "reason")
	wantError(t, f.C.Post(credsPath(ini.ID), credBody()), http.StatusBadRequest, "invalid_request")

	// Revocation does not require an active initiative.
	f.revoke(secrets[1].ID, "Uscita dal progetto")
	f.resume(ini.ID)
	if s := f.credStatus(ini.ID, secrets[1].ID); s != "revoked" {
		t.Errorf("credential revoked while suspended = %s after resume, want revoked", s)
	}
	if s := f.credStatus(ini.ID, secrets[0].ID); s != "active" {
		t.Errorf("credential = %s after resume, want active", s)
	}
	if n := len(f.E.consultations()); n != 0 {
		t.Errorf("%d consultation rows written by refused operations", n)
	}
}

func TestInitiativeResume_PastExpiryIsInvalid(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative(expiring("2027-01-10"))
	secrets := f.generate(ini, k, f.newStudents(2)...)
	f.suspend(ini.ID)
	f.relogin(time.Date(2027, 1, 11, 10, 0, 0, 0, time.UTC))
	wantError(t, f.C.Post(iniPath(ini.ID)+"/resume", nil), http.StatusConflict, "invalid_transition")
	got := f.getInitiative(ini.ID)
	if got.Status != "expired" {
		t.Errorf("status = %s, want expired", got.Status)
	}
	wantCounts(t, got, 0, 0, 0, 2)
	for _, s := range secrets {
		if st := f.credStatus(ini.ID, s.ID); st != "expired" {
			t.Errorf("credential = %s, want expired", st)
		}
	}
	wantError(t, f.C.Post(iniPath(ini.ID)+"/suspend", nil), http.StatusConflict, "invalid_transition")
	if n := countAudit(f.E.auditRows(), "initiative", "resumed"); n != 0 {
		t.Errorf("initiative/resumed rows = %d", n)
	}
}
