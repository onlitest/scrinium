package apitest

// US-20: credential generation and listing (fetta-2 §4.5).

import (
	"net/http"
	"testing"
	"time"
)

func TestCredentialGenerate_CreatesAndLists(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	students := f.newStudents(4)
	first := f.generate(ini, k, students[0], students[1])
	f.E.Advance(2 * time.Second)
	second := f.generate(ini, k, students[2], students[3])
	all := append(append([]*CredSecret{}, first...), second...)

	r := f.C.Get(credsPath(ini.ID))
	wantStatus(t, r, http.StatusOK)
	assertNoCiphertexts(t, r.Body, all)
	items := decodeItems[CredItem](t, r)
	if len(items) != 4 {
		t.Fatalf("list = %d items, want 4", len(items))
	}
	// Ordered by created_at: the first batch comes first.
	firstIDs := map[string]bool{first[0].ID: true, first[1].ID: true}
	if !firstIDs[items[0].ID] || !firstIDs[items[1].ID] {
		t.Errorf("list order = %v, want the first batch first", []string{items[0].ID, items[1].ID, items[2].ID, items[3].ID})
	}
	byID := map[string]*CredSecret{}
	for _, s := range all {
		byID[s.ID] = s
	}
	for _, it := range items {
		s := byID[it.ID]
		if s == nil {
			t.Errorf("unexpected credential %s", it.ID)
			continue
		}
		if it.StudentID != s.StudentID || it.Status != "active" || bool(it.Printed) {
			t.Errorf("credential = %+v", it)
		}
		if isNullJSON(it.CreatedAt) {
			t.Errorf("credential %s without created_at", it.ID)
		}
		if !isNullJSON(it.RevokedAt) || it.RevocationReason != nil {
			t.Errorf("active credential with revoked_at %s / reason %v", it.RevokedAt, it.RevocationReason)
		}
	}
	wantCounts(t, f.getInitiative(ini.ID), 4, 0, 0, 0)

	rows := auditRowsFor(f.E.auditRows(), "credentials", "generated")
	if len(rows) != 2 {
		t.Fatalf("credentials/generated rows = %d, want 2 (one per request)", len(rows))
	}
	for i := range rows {
		f.wantActorPrincipal(&rows[i])
		if rows[i].RecordHMACNull || len(rows[i].RecordHMAC) != 32 {
			t.Errorf("credentials/generated record_hmac length %d", len(rows[i].RecordHMAC))
		}
		if rows[i].AfterNull || len(rows[i].AfterData) == 0 {
			t.Error("credentials/generated without after_data (it carries the count)")
		}
	}
}

func TestCredentialGenerate_PasswordPresenceMustMatchInitiative(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	withPwd, kp := f.createInitiative()
	noPwd, kn := f.createInitiative(withoutPassword(), withField("name", "Senza password"))
	students := f.newStudents(2)

	item, _ := kp.credInput(t, students[0].ID, false)
	wantFieldPrefix(t, f.C.Post(credsPath(withPwd.ID), credBody(item)), "credentials[0]")
	item, _ = kn.credInput(t, students[0].ID, true)
	wantFieldPrefix(t, f.C.Post(credsPath(noPwd.ID), credBody(item)), "credentials[0]")
	item, _ = kn.credInput(t, students[0].ID, false)
	item["initial_password_enc"] = nil
	wantStatus(t, f.C.Post(credsPath(noPwd.ID), credBody(item)), http.StatusCreated)
	f.generate(withPwd, kp, students[1])
	wantCounts(t, f.getInitiative(noPwd.ID), 1, 0, 0, 0)
	wantCounts(t, f.getInitiative(withPwd.ID), 1, 0, 0, 0)
}

func TestCredentialGenerate_Validation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	students := f.newStudents(2)
	other := f.newInitKeys(f.YearKeys.RecoveryPublicKey)
	badVersion := sealEnv(t, k.Key, randBytes(t, 16))
	badVersion[0] = 0x02

	cases := []struct {
		name  string
		edit  func(first, second map[string]any)
		field string
	}{
		{"unknown student", func(_, s map[string]any) { s["student_id"] = newUUID(t) }, "credentials[1]"},
		{"student id not a uuid", func(_, s map[string]any) { s["student_id"] = "abc" }, "credentials[1]"},
		{"missing student", func(_, s map[string]any) { delete(s, "student_id") }, "credentials[1]"},
		{"repeated student", func(f0, s map[string]any) { s["student_id"] = f0["student_id"] }, "credentials[1]"},
		{"index too short", func(_, s map[string]any) { s["ai_id_index"] = b64(randBytes(t, 31)) }, "credentials[1]"},
		{"index too long", func(_, s map[string]any) { s["ai_id_index"] = b64(randBytes(t, 33)) }, "credentials[1]"},
		{"missing index", func(_, s map[string]any) { delete(s, "ai_id_index") }, "credentials[1]"},
		{"repeated index", func(f0, s map[string]any) { s["ai_id_index"] = f0["ai_id_index"] }, "credentials[1]"},
		{"ai_id_enc other key", func(_, s map[string]any) { s["ai_id_enc"] = b64(sealEnv(t, other.Key, randBytes(t, 16))) }, "credentials[1]"},
		{"password other key", func(_, s map[string]any) {
			s["initial_password_enc"] = b64(sealEnv(t, other.Key, []byte(genPassword(t))))
		}, "credentials[1]"},
		{"ai_id_enc wrong version", func(_, s map[string]any) { s["ai_id_enc"] = b64(badVersion) }, "credentials[1]"},
		{"ai_id_enc too short", func(_, s map[string]any) { s["ai_id_enc"] = b64(newEnvelopeN(t, 43)) }, "credentials[1]"},
		{"ai_id_enc not base64url", func(_, s map[string]any) { s["ai_id_enc"] = "***" }, "credentials[1]"},
		{"missing ai_id_enc", func(_, s map[string]any) { delete(s, "ai_id_enc") }, "credentials[1]"},
		{"missing password", func(_, s map[string]any) { delete(s, "initial_password_enc") }, "credentials[1]"},
	}
	for _, tc := range cases {
		a, _ := k.credInput(t, students[0].ID, true)
		b, _ := k.credInput(t, students[1].ID, true)
		tc.edit(a, b)
		r := f.C.Post(credsPath(ini.ID), credBody(a, b))
		if r.Status != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400; body %s", tc.name, r.Status, r.Body)
			continue
		}
		wantFieldPrefix(t, r, tc.field)
	}
	// Request-level checks.
	wantFieldError(t, f.C.Post(credsPath(ini.ID), credBody()), "credentials")
	wantFieldError(t, f.C.Post(credsPath(ini.ID), map[string]any{}), "credentials")
	var many []map[string]any
	for i := 0; i < 2001; i++ {
		m, _ := k.credInput(t, newUUID(t), true)
		many = append(many, m)
	}
	wantFieldError(t, f.C.Post(credsPath(ini.ID), credBody(many...)), "credentials")
	wantError(t, f.C.Post(credsPath(ini.ID), []byte(`{"credentials":`)), http.StatusBadRequest, "invalid_request")

	if n := len(f.listCredentials(ini.ID)); n != 0 {
		t.Fatalf("%d credentials created by invalid requests (all or nothing)", n)
	}
	if n := countAudit(f.E.auditRows(), "credentials", "generated"); n != 0 {
		t.Errorf("credentials/generated rows = %d after invalid requests", n)
	}
}

func TestCredentialGenerate_ExistingCredentialConflict(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	students := f.newStudents(3)
	s0 := f.generate(ini, k, students[0])

	a, _ := k.credInput(t, students[1].ID, true)
	b, _ := k.credInput(t, students[0].ID, true)
	c, _ := k.credInput(t, students[2].ID, true)
	e := wantError(t, f.C.Post(credsPath(ini.ID), credBody(a, b, c)), http.StatusConflict, "credential_exists")
	if _, ok := e.Error.Fields["credentials[1].student_id"]; !ok {
		t.Errorf("fields = %v, want credentials[1].student_id", e.Error.Fields)
	}
	if items := f.listCredentials(ini.ID); len(items) != 1 || items[0].ID != s0[0].ID {
		t.Fatalf("credentials after conflict = %+v, want only the existing one", items)
	}

	// A revoked credential does not block a new one.
	f.revoke(s0[0].ID, "Credenziale persa")
	again := f.generate(ini, k, students[0])
	if again[0].ID == s0[0].ID {
		t.Fatal("the new credential has the id of the revoked one")
	}
	items := f.listCredentials(ini.ID)
	if len(items) != 2 {
		t.Fatalf("credentials = %d, want 2 (revoked + new)", len(items))
	}

	// The same student in another initiative is fine.
	other, ko := f.createInitiative(withField("name", "Altra iniziativa"))
	f.generate(other, ko, students[0])
}

func TestCredentialGenerate_AiIDCollision(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	students := f.newStudents(3)
	s0 := f.generate(ini, k, students[0])

	a, _ := k.credInput(t, students[1].ID, true)
	b, _ := k.credInput(t, students[2].ID, true)
	b["ai_id_index"] = b64(s0[0].Index)
	wantError(t, f.C.Post(credsPath(ini.ID), credBody(a, b)), http.StatusConflict, "ai_id_collision")
	if n := len(f.listCredentials(ini.ID)); n != 1 {
		t.Fatalf("credentials after collision = %d, want 1", n)
	}
	// The index is unique across initiatives too.
	other, ko := f.createInitiative(withField("name", "Altra iniziativa"))
	c, _ := ko.credInput(t, students[1].ID, true)
	c["ai_id_index"] = b64(s0[0].Index)
	wantError(t, f.C.Post(credsPath(other.ID), credBody(c)), http.StatusConflict, "ai_id_collision")
	// A revoked credential keeps its index.
	f.revoke(s0[0].ID, "Prova")
	d, _ := k.credInput(t, students[1].ID, true)
	d["ai_id_index"] = b64(s0[0].Index)
	wantError(t, f.C.Post(credsPath(ini.ID), credBody(d)), http.StatusConflict, "ai_id_collision")
	// Retrying with a fresh pseudonym works.
	f.generate(ini, k, students[1], students[2])
}

func TestCredentialGenerate_Max2000(t *testing.T) {
	if testing.Short() {
		t.Skip("creates 2000 students")
	}
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative(withoutPassword())
	var rows []map[string]any
	for i := 0; i < 2000; i++ {
		rows = append(rows, importRow(newEnvelope(t), newLookupHMAC(t), classIn(4, "B", "")))
	}
	wantStatus(t, f.C.Post("/api/v1/students/import", importBody(f.Year.ID, rows...)), http.StatusOK)
	students := f.C.listStudents(f.Year.ID, nil)
	if len(students) != 2000 {
		t.Fatalf("%d students imported, want 2000", len(students))
	}
	f.generate(ini, k, students...)
	wantCounts(t, f.getInitiative(ini.ID), 2000, 0, 0, 0)
	if n := countAudit(f.E.auditRows(), "credentials", "generated"); n != 1 {
		t.Errorf("credentials/generated rows = %d, want 1", n)
	}
}

func TestCredential_SecretsNeverStoredInClear(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative(withField("id_prefix", "lab-"))
	students := f.newStudents(3)
	secrets := f.generate(ini, k, students...)
	f.exportOK(ini.ID, map[string]any{"reason": "platform_provisioning", "note": "Caricamento"})
	f.printOK(ini.ID, []string{secrets[0].ID, secrets[1].ID}, "")
	newPwd := genPassword(t)
	wantStatus(t, f.C.Post(credPath(secrets[2].ID)+"/password",
		map[string]any{"initial_password_enc": b64(sealEnv(t, k.Key, []byte(newPwd)))}), http.StatusNoContent)
	repl, rs := k.credInput(t, students[1].ID, true)
	delete(repl, "student_id")
	wantStatus(t, f.C.Post(credPath(secrets[1].ID)+"/replace", repl), http.StatusCreated)
	f.E.Stop()
	all := append(secrets, rs, &CredSecret{Raw: secrets[2].Raw, Password: newPwd})
	f.assertSecretsNotInDB(all, "base32", "lab-")
	f.E.assertNotInDB("initiative key", k.Key)
}
