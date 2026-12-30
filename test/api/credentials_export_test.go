package apitest

// US-21: export towards the AI platform (fetta-2 §4.5).

import (
	"bytes"
	"net/http"
	"sort"
	"strings"
	"testing"
)

func TestCredentialExport_ActiveRowsAndConsultation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	other, ko := f.createInitiative(withField("name", "Altra iniziativa"))
	students := f.newStudents(3)
	secrets := f.generate(ini, k, students...)
	f.generate(other, ko, students[0])
	f.revoke(secrets[2].ID, "Credenziale compromessa")

	const note = "Caricamento iniziale delle utenze"
	r := f.C.Post(exportPath(ini.ID), map[string]any{"reason": "platform_provisioning", "note": note})
	d := decodeData(t, r)
	if d.ConsultationID == nil || *d.ConsultationID == "" {
		t.Fatalf("export without consultation_id: %s", r.Body)
	}
	if len(d.Rows) != 2 {
		t.Fatalf("rows = %d, want 2 (only active credentials of this initiative)", len(d.Rows))
	}
	byID := map[string]*CredSecret{secrets[0].ID: secrets[0], secrets[1].ID: secrets[1]}
	for _, row := range d.Rows {
		s := byID[row.CredentialID]
		if s == nil {
			t.Fatalf("unexpected row for credential %s", row.CredentialID)
		}
		if !bytes.Equal(unb64(t, row.AiIDEnc), s.AiIDEnc) {
			t.Error("ai_id_enc differs from the envelope sent")
		}
		if !bytes.Equal(openEnv(t, k.Key, unb64(t, row.AiIDEnc)), s.Raw) {
			t.Error("ai_id_enc does not open to the pseudonym")
		}
		if row.InitialPasswordEnc == nil || !bytes.Equal(unb64(t, *row.InitialPasswordEnc), s.PwdEnc) {
			t.Error("initial_password_enc differs from the envelope sent")
		}
	}
	// The export rows never carry the student.
	if bytes.Contains(r.Body, []byte("student_id")) {
		t.Error("export rows contain student_id")
	}
	for _, s := range students {
		if bytes.Contains(r.Body, []byte(s.ID)) {
			t.Error("export body contains a student id")
		}
	}

	cons := f.E.consultations()
	if len(cons) != 1 {
		t.Fatalf("consultation rows = %d, want 1", len(cons))
	}
	c := cons[0]
	if c.ID != *d.ConsultationID || c.Operation != "export" || c.Reason != "platform_provisioning" ||
		c.InitiativeID != ini.ID || c.UserID != f.UserID || c.SchoolYearID != f.Year.ID ||
		c.Outcome != "allowed" || c.CredentialCount != 2 || c.SchoolID == "" {
		t.Errorf("consultation row = %+v", c)
	}
	if c.NoteNull || len(c.NoteEnc) == 0 {
		t.Error("note_enc is NULL although a note was given")
	} else if bytes.Contains(c.NoteEnc, []byte(note)) || strings.Contains(string(c.NoteEnc), "Caricamento") {
		t.Error("note_enc contains the note in clear")
	}
	f.wantConsultationHMACs(c.ID, []string{secrets[0].ID, secrets[1].ID})

	rec := auditRowsFor(f.E.auditRows(), "consultation", "recorded")
	if len(rec) != 1 {
		t.Fatalf("consultation/recorded rows = %d, want 1", len(rec))
	}
	f.wantActorPrincipal(&rec[0])
	f.wantRecordHMAC(&rec[0], c.ID)
}

func TestCredentialExport_ReasonsAndNote(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	f.generate(ini, k, f.newStudents(1)...)
	for _, reason := range []any{"credential_delivery", "teaching_support", "", "other", "PLATFORM_PROVISIONING", 3, nil} {
		body := map[string]any{"reason": reason}
		if reason == nil {
			delete(body, "reason")
		}
		wantFieldError(t, f.C.Post(exportPath(ini.ID), body), "reason")
	}
	wantFieldError(t, f.C.Post(exportPath(ini.ID), map[string]any{"reason": "audit", "note": repeatStr("n", 501)}), "note")
	wantError(t, f.C.Post(exportPath(ini.ID), []byte("{")), http.StatusBadRequest, "invalid_request")
	if n := len(f.E.consultations()); n != 0 {
		t.Fatalf("%d consultation rows after invalid exports", n)
	}

	got := map[string]bool{}
	ids := map[string]bool{}
	for _, body := range []map[string]any{
		{"reason": "security"},
		{"reason": "audit", "note": repeatStr("è", 500)},
		{"reason": "platform_provisioning", "note": ""},
	} {
		d := f.exportOK(ini.ID, body)
		if len(d.Rows) != 1 || d.ConsultationID == nil {
			t.Fatalf("export %v = %+v", body, d)
		}
		ids[*d.ConsultationID] = true
	}
	if len(ids) != 3 {
		t.Errorf("consultation ids not distinct: %v", ids)
	}
	cons := f.E.consultations()
	if len(cons) != 3 {
		t.Fatalf("consultation rows = %d, want 3", len(cons))
	}
	for _, c := range cons {
		got[c.Reason] = true
		if c.Operation != "export" {
			t.Errorf("operation = %s", c.Operation)
		}
		if c.Reason == "security" && !c.NoteNull {
			t.Error("note_enc is not NULL without a note")
		}
		if c.Reason == "audit" && c.NoteNull {
			t.Error("note_enc is NULL with a note")
		}
	}
	var reasons []string
	for r := range got {
		reasons = append(reasons, r)
	}
	sort.Strings(reasons)
	if !equalStrings(reasons, []string{"audit", "platform_provisioning", "security"}) {
		t.Errorf("reasons = %v", reasons)
	}
	if n := countAudit(f.E.auditRows(), "consultation", "recorded"); n != 3 {
		t.Errorf("consultation/recorded rows = %d, want 3", n)
	}
}

func TestCredentialExport_NoPasswordInitiative(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative(withoutPassword())
	secrets := f.generate(ini, k, f.newStudents(2)...)
	r := f.C.Post(exportPath(ini.ID), map[string]any{"reason": "platform_provisioning"})
	d := decodeData(t, r)
	if len(d.Rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(d.Rows))
	}
	for _, row := range d.Rows {
		if row.InitialPasswordEnc != nil {
			t.Errorf("initial_password_enc = %q, want null", *row.InitialPasswordEnc)
		}
	}
	f.wantConsultationHMACs(*d.ConsultationID, []string{secrets[0].ID, secrets[1].ID})
}

func TestCredentialExport_EmptyWritesNoConsultation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	r := f.C.Post(exportPath(ini.ID), map[string]any{"reason": "platform_provisioning"})
	wantStatus(t, r, http.StatusOK)
	keys := jsonKeys(t, r.Body)
	if string(bytes.TrimSpace(keys["rows"])) != "[]" {
		t.Errorf("rows = %s, want []", keys["rows"])
	}
	if v, ok := keys["consultation_id"]; ok && !isNullJSON(v) && string(v) != `""` {
		t.Errorf("consultation_id = %s, want none", v)
	}
	// Only revoked credentials: still empty.
	s := f.generate(ini, k, f.newStudents(1)...)
	f.revoke(s[0].ID, "Prova")
	d := f.exportOK(ini.ID, map[string]any{"reason": "security"})
	if len(d.Rows) != 0 {
		t.Errorf("rows = %d, want 0", len(d.Rows))
	}
	if n := len(f.E.consultations()); n != 0 {
		t.Errorf("consultation rows = %d, want 0", n)
	}
	if n := countAudit(f.E.auditRows(), "consultation", "recorded"); n != 0 {
		t.Errorf("consultation/recorded rows = %d, want 0", n)
	}
}
