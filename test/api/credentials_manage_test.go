package apitest

// US-23 (new password), US-24 (revoke), US-25 (replace): fetta-2 §4.5.

import (
	"bytes"
	"net/http"
	"testing"
)

func pwdBody(t *testing.T, key []byte, password string) map[string]any {
	return map[string]any{"initial_password_enc": b64(sealEnv(t, key, []byte(password)))}
}

func TestCredentialPassword_ResetOverwritesAndRecordsConsultation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	s := f.generate(ini, k, f.newStudents(2)...)
	newPwd := genPassword(t)
	newEnc := sealEnv(t, k.Key, []byte(newPwd))
	r := f.C.Post(credPath(s[0].ID)+"/password", map[string]any{"initial_password_enc": b64(newEnc)})
	wantStatus(t, r, http.StatusNoContent)

	d := f.printOK(ini.ID, []string{s[0].ID, s[1].ID}, "")
	if d.Rows[0].InitialPasswordEnc == nil || !bytes.Equal(unb64(t, *d.Rows[0].InitialPasswordEnc), newEnc) {
		t.Error("the new password envelope did not replace the old one")
	}
	if string(openEnv(t, k.Key, unb64(t, *d.Rows[0].InitialPasswordEnc))) != newPwd {
		t.Error("the stored envelope does not open to the new password")
	}
	if d.Rows[1].InitialPasswordEnc == nil || !bytes.Equal(unb64(t, *d.Rows[1].InitialPasswordEnc), s[1].PwdEnc) {
		t.Error("another credential's password changed")
	}
	if !bytes.Equal(unb64(t, d.Rows[0].AiIDEnc), s[0].AiIDEnc) {
		t.Error("the pseudonym changed with the password")
	}

	var resets []ConsultationRow
	for _, c := range f.E.consultations() {
		switch c.Operation {
		case "password":
			resets = append(resets, c)
		case "read":
			t.Errorf("consultation = %+v: read is only for the lookup of a student", c)
		}
	}
	if len(resets) != 1 {
		t.Fatalf("consultation rows with operation password = %d, want 1", len(resets))
	}
	c := resets[0]
	if c.Reason != "credential_delivery" || c.InitiativeID != ini.ID || c.UserID != f.UserID || c.Outcome != "allowed" {
		t.Errorf("password consultation = %+v", c)
	}
	rows := auditRowsFor(f.E.auditRows(), "credential", "password_reset")
	if len(rows) != 1 {
		t.Fatalf("credential/password_reset rows = %d, want 1", len(rows))
	}
	f.wantActorPrincipal(&rows[0])
	f.wantRecordHMAC(&rows[0], s[0].ID)
}

func TestCredentialPassword_Validation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	s := f.generate(ini, k, f.newStudents(1)...)
	other := f.newInitKeys(f.YearKeys.RecoveryPublicKey)
	bad := newEnvelopeN(t, 20)
	for _, body := range []map[string]any{
		{},
		{"initial_password_enc": nil},
		{"initial_password_enc": "***"},
		{"initial_password_enc": b64(bad)},
		{"initial_password_enc": b64(sealEnv(t, other.Key, []byte(genPassword(t))))},
	} {
		wantFieldError(t, f.C.Post(credPath(s[0].ID)+"/password", body), "initial_password_enc")
	}
	if n := countAudit(f.E.auditRows(), "credential", "password_reset"); n != 0 {
		t.Errorf("credential/password_reset rows = %d after invalid requests", n)
	}
	if n := len(f.E.consultations()); n != 0 {
		t.Errorf("consultation rows = %d after invalid requests", n)
	}
}

func TestCredentialPassword_StateRules(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	noPwd, kn := f.createInitiative(withoutPassword())
	sn := f.generate(noPwd, kn, f.newStudents(1)...)
	// The initiative does not use passwords: a password is inconsistent.
	wantError(t, f.C.Post(credPath(sn[0].ID)+"/password", pwdBody(t, kn.Key, genPassword(t))), http.StatusBadRequest, "invalid_request")

	ini, k := f.createInitiative()
	s := f.generate(ini, k, f.newStudents(1)...)
	f.revoke(s[0].ID, "Prova")
	r := f.C.Post(credPath(s[0].ID)+"/password", pwdBody(t, k.Key, genPassword(t)))
	if r.Status != http.StatusConflict {
		t.Errorf("password on a revoked credential = %d %s, want 409", r.Status, r.Body)
	}
	if n := countAudit(f.E.auditRows(), "credential", "password_reset"); n != 0 {
		t.Errorf("credential/password_reset rows = %d", n)
	}
}

func TestCredentialRevoke_SetsReasonAndTime(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	s := f.generate(ini, k, f.newStudents(2)...)
	const reason = "Dati personali inseriti nel sistema IA"
	f.revoke(s[0].ID, reason)
	items := f.listCredentials(ini.ID)
	it := credByID(items, s[0].ID)
	if it == nil || it.Status != "revoked" || isNullJSON(it.RevokedAt) || it.RevocationReason == nil || *it.RevocationReason != reason {
		t.Fatalf("revoked credential = %+v", it)
	}
	if o := credByID(items, s[1].ID); o == nil || o.Status != "active" {
		t.Errorf("other credential = %+v", o)
	}
	wantError(t, f.C.Post(credPath(s[0].ID)+"/revoke", map[string]any{"reason": "Di nuovo"}), http.StatusConflict, "invalid_transition")
	rows := auditRowsFor(f.E.auditRows(), "credential", "revoked")
	if len(rows) != 1 {
		t.Fatalf("credential/revoked rows = %d, want 1", len(rows))
	}
	f.wantActorPrincipal(&rows[0])
	f.wantRecordHMAC(&rows[0], s[0].ID)
	if rows[0].AfterNull || len(rows[0].AfterData) == 0 || bytes.Contains(rows[0].AfterData, []byte(reason)) {
		t.Error("credential/revoked after_data missing or with the reason in clear")
	}
	// A revoked credential is not exported.
	d := f.exportOK(ini.ID, map[string]any{"reason": "security"})
	if len(d.Rows) != 1 || d.Rows[0].CredentialID != s[1].ID {
		t.Errorf("export rows = %+v, want only the active credential", d.Rows)
	}
}

func TestCredentialRevoke_ReasonValidation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	s := f.generate(ini, k, f.newStudents(1)...)
	for _, body := range []map[string]any{
		{}, {"reason": ""}, {"reason": "   "}, {"reason": repeatStr("m", 501)}, {"reason": 5},
	} {
		wantFieldError(t, f.C.Post(credPath(s[0].ID)+"/revoke", body), "reason")
	}
	if st := f.credStatus(ini.ID, s[0].ID); st != "active" {
		t.Fatalf("status = %s after invalid revocations", st)
	}
	f.revoke(s[0].ID, " "+repeatStr("m", 500)+" ")
}

func TestCredentialReplace_RevokesOldAndCreatesUnlinkedNew(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	students := f.newStudents(2)
	s := f.generate(ini, k, students...)
	body, ns := k.credInput(t, students[0].ID, true)
	delete(body, "student_id")
	r := f.C.Post(credPath(s[0].ID)+"/replace", body)
	wantStatus(t, r, http.StatusCreated)
	keys := jsonKeys(t, r.Body)
	if len(keys) != 1 {
		t.Errorf("replace body = %s, want only {id}", r.Body)
	}
	var out struct {
		ID string `json:"id"`
	}
	r.JSON(t, &out)
	if out.ID == "" || out.ID == s[0].ID {
		t.Fatalf("new id = %q", out.ID)
	}
	if bytes.Contains(r.Body, []byte(s[0].ID)) {
		t.Error("replace response mentions the old credential")
	}

	lr := f.C.Get(credsPath(ini.ID))
	wantStatus(t, lr, http.StatusOK)
	items := decodeItems[CredItem](t, lr)
	old, nw := credByID(items, s[0].ID), credByID(items, out.ID)
	if old == nil || old.Status != "revoked" || old.RevocationReason == nil || *old.RevocationReason != "replaced" || isNullJSON(old.RevokedAt) {
		t.Errorf("old credential = %+v, want revoked with reason replaced", old)
	}
	if nw == nil || nw.Status != "active" || nw.StudentID != students[0].ID || nw.Printed {
		t.Errorf("new credential = %+v", nw)
	}
	// No field of the new credential points to the old one.
	if nw != nil {
		raw := []byte(nw.ID + nw.StudentID + nw.Status + string(nw.CreatedAt))
		if bytes.Contains(raw, []byte(s[0].ID)) {
			t.Error("the new credential refers to the old one")
		}
	}
	d := f.exportOK(ini.ID, map[string]any{"reason": "platform_provisioning"})
	found := false
	for _, row := range d.Rows {
		if row.CredentialID == s[0].ID {
			t.Error("the replaced credential is still exported")
		}
		if row.CredentialID == out.ID {
			found = true
			if !bytes.Equal(unb64(t, row.AiIDEnc), ns.AiIDEnc) {
				t.Error("the new credential has another ai_id_enc")
			}
		}
	}
	if !found {
		t.Error("the new credential is not exported")
	}
	rows := f.E.auditRows()
	rev := auditRowsFor(rows, "credential", "revoked")
	if len(rev) != 1 {
		t.Fatalf("credential/revoked rows = %d, want 1", len(rev))
	}
	f.wantRecordHMAC(&rev[0], s[0].ID)
	if n := countAudit(rows, "credentials", "generated"); n != 2 {
		t.Errorf("credentials/generated rows = %d, want 2 (generation + replacement)", n)
	}
	wantCounts(t, f.getInitiative(ini.ID), 2, 0, 1, 0)
}

func TestCredentialReplace_Rules(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	students := f.newStudents(3)
	s := f.generate(ini, k, students...)
	other := f.newInitKeys(f.YearKeys.RecoveryPublicKey)
	repl := func() map[string]any {
		b, _ := k.credInput(t, students[0].ID, true)
		delete(b, "student_id")
		return b
	}

	// Validation.
	cases := []struct {
		edit  func(map[string]any)
		field string
	}{
		{func(b map[string]any) { b["ai_id_index"] = b64(randBytes(t, 31)) }, "ai_id_index"},
		{func(b map[string]any) { delete(b, "ai_id_index") }, "ai_id_index"},
		{func(b map[string]any) { b["ai_id_enc"] = b64(sealEnv(t, other.Key, randBytes(t, 16))) }, "ai_id_enc"},
		{func(b map[string]any) { delete(b, "ai_id_enc") }, "ai_id_enc"},
		{func(b map[string]any) { b["initial_password_enc"] = b64(sealEnv(t, other.Key, []byte("x"))) }, "initial_password_enc"},
		{func(b map[string]any) { delete(b, "initial_password_enc") }, "initial_password_enc"},
	}
	for _, tc := range cases {
		b := repl()
		tc.edit(b)
		wantFieldError(t, f.C.Post(credPath(s[0].ID)+"/replace", b), tc.field)
	}
	// Collision with an existing index: nothing changes.
	b := repl()
	b["ai_id_index"] = b64(s[1].Index)
	wantError(t, f.C.Post(credPath(s[0].ID)+"/replace", b), http.StatusConflict, "ai_id_collision")
	if st := f.credStatus(ini.ID, s[0].ID); st != "active" {
		t.Fatalf("old credential = %s after a failed replacement, want active", st)
	}
	if n := len(f.listCredentials(ini.ID)); n != 3 {
		t.Fatalf("credentials = %d after failed replacements, want 3", n)
	}
	// A revoked credential cannot be replaced.
	f.revoke(s[2].ID, "Prova")
	r := f.C.Post(credPath(s[2].ID)+"/replace", repl())
	if r.Status != http.StatusConflict {
		t.Errorf("replace of a revoked credential = %d %s, want 409", r.Status, r.Body)
	}
	if n := countAudit(f.E.auditRows(), "credentials", "generated"); n != 1 {
		t.Errorf("credentials/generated rows = %d, want 1", n)
	}

	// Initiative without passwords: a password is inconsistent.
	np, kn := f.createInitiative(withoutPassword(), withField("name", "Senza password"))
	sn := f.generate(np, kn, students[0])
	b2, _ := kn.credInput(t, students[0].ID, true)
	delete(b2, "student_id")
	wantFieldError(t, f.C.Post(credPath(sn[0].ID)+"/replace", b2), "initial_password_enc")
	b3, _ := kn.credInput(t, students[0].ID, false)
	delete(b3, "student_id")
	wantStatus(t, f.C.Post(credPath(sn[0].ID)+"/replace", b3), http.StatusCreated)
}
