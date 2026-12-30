package apitest

// US-22: delivery sheets (fetta-2 §4.5).

import (
	"bytes"
	"net/http"
	"testing"
)

func TestCredentialPrint_OrderPrintedFlagAndConsultation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	students := f.newStudents(3)
	s := f.generate(ini, k, students...)

	d := f.printOK(ini.ID, []string{s[2].ID, s[0].ID}, "")
	if d.ConsultationID == nil || *d.ConsultationID == "" {
		t.Fatal("print without consultation_id")
	}
	if len(d.Rows) != 2 || d.Rows[0].CredentialID != s[2].ID || d.Rows[1].CredentialID != s[0].ID {
		t.Fatalf("rows = %+v, want the requested order", d.Rows)
	}
	for i, want := range []*CredSecret{s[2], s[0]} {
		row := d.Rows[i]
		if row.StudentID != want.StudentID {
			t.Errorf("row %d student_id = %s, want %s", i, row.StudentID, want.StudentID)
		}
		if !bytes.Equal(unb64(t, row.AiIDEnc), want.AiIDEnc) {
			t.Errorf("row %d ai_id_enc differs", i)
		}
		if row.InitialPasswordEnc == nil || !bytes.Equal(unb64(t, *row.InitialPasswordEnc), want.PwdEnc) {
			t.Errorf("row %d initial_password_enc differs", i)
		}
	}
	items := f.listCredentials(ini.ID)
	for id, want := range map[string]bool{s[0].ID: true, s[1].ID: false, s[2].ID: true} {
		if it := credByID(items, id); it == nil || bool(it.Printed) != want {
			t.Errorf("credential %s printed = %v, want %v", id, it, want)
		}
	}
	c := f.consultationByID(*d.ConsultationID)
	if c.Operation != "print" || c.Reason != "credential_delivery" || c.CredentialCount != 2 ||
		c.InitiativeID != ini.ID || c.UserID != f.UserID || c.Outcome != "allowed" || c.SchoolYearID != f.Year.ID {
		t.Errorf("consultation = %+v", c)
	}
	if !c.NoteNull {
		t.Error("note_enc is not NULL without a note")
	}
	f.wantConsultationHMACs(c.ID, []string{s[0].ID, s[2].ID})
	if n := countAudit(f.E.auditRows(), "consultation", "recorded"); n != 1 {
		t.Errorf("consultation/recorded rows = %d, want 1", n)
	}
}

func TestCredentialPrint_ReprintRequiresNote(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	s := f.generate(ini, k, f.newStudents(2)...)
	// A note on a first print is allowed.
	first := f.printOK(ini.ID, []string{s[0].ID}, "Consegna in classe")
	if c := f.consultationByID(*first.ConsultationID); c.NoteNull {
		t.Error("note_enc is NULL with a note")
	}

	ids := []string{s[1].ID, s[0].ID}
	wantFieldError(t, f.C.Post(printPath(ini.ID), map[string]any{"credential_ids": ids}), "note")
	wantFieldError(t, f.C.Post(printPath(ini.ID), map[string]any{"credential_ids": ids, "note": "   "}), "note")
	wantFieldError(t, f.C.Post(printPath(ini.ID), map[string]any{"credential_ids": ids, "note": repeatStr("x", 501)}), "note")
	if it := credByID(f.listCredentials(ini.ID), s[1].ID); it == nil || it.Printed {
		t.Fatal("a refused reprint marked a credential as printed")
	}
	if n := len(f.E.consultations()); n != 1 {
		t.Fatalf("consultation rows = %d after refused reprints, want 1", n)
	}

	const note = "Tagliando smarrito dallo studente"
	d := f.printOK(ini.ID, ids, note)
	if len(d.Rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(d.Rows))
	}
	c := f.consultationByID(*d.ConsultationID)
	if c.NoteNull || bytes.Contains(c.NoteEnc, []byte(note)) {
		t.Error("reprint note missing or stored in clear")
	}
	if c.Reason != "credential_delivery" || c.Operation != "print" {
		t.Errorf("consultation = %+v", c)
	}
	for _, it := range f.listCredentials(ini.ID) {
		if !it.Printed {
			t.Errorf("credential %s not printed", it.ID)
		}
	}
	// 500 characters after trim is the limit.
	f.printOK(ini.ID, []string{s[0].ID}, "  "+repeatStr("r", 500)+"  ")
}

func TestCredentialPrint_Validation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	other, ko := f.createInitiative(withField("name", "Altra iniziativa"))
	students := f.newStudents(3)
	s := f.generate(ini, k, students...)
	so := f.generate(other, ko, students[0])
	f.revoke(s[2].ID, "Prova")

	wantFieldError(t, f.C.Post(printPath(ini.ID), map[string]any{"credential_ids": []string{}}), "credential_ids")
	wantFieldError(t, f.C.Post(printPath(ini.ID), map[string]any{}), "credential_ids")
	var many []string
	for i := 0; i < 2001; i++ {
		many = append(many, newUUID(t))
	}
	wantFieldError(t, f.C.Post(printPath(ini.ID), map[string]any{"credential_ids": many}), "credential_ids")

	cases := []struct {
		ids   []string
		field string
	}{
		{[]string{s[0].ID, s[2].ID}, "credential_ids[1]"},             // revoked
		{[]string{so[0].ID, s[0].ID}, "credential_ids[0]"},            // other initiative
		{[]string{s[0].ID, s[1].ID, newUUID(t)}, "credential_ids[2]"}, // unknown
		{[]string{s[0].ID, "not-a-uuid"}, "credential_ids[1]"},
	}
	for _, tc := range cases {
		wantFieldPrefix(t, f.C.Post(printPath(ini.ID), map[string]any{"credential_ids": tc.ids}), tc.field)
	}
	for _, it := range f.listCredentials(ini.ID) {
		if it.Printed {
			t.Errorf("credential %s printed by a refused request", it.ID)
		}
	}
	if n := len(f.E.consultations()); n != 0 {
		t.Errorf("consultation rows = %d after refused prints", n)
	}
	wantError(t, f.C.Post(printPath(ini.ID), []byte("nope")), http.StatusBadRequest, "invalid_request")
}

func TestCredentialPrint_NoPasswordInitiative(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative(withoutPassword())
	s := f.generate(ini, k, f.newStudents(1)...)
	d := f.printOK(ini.ID, []string{s[0].ID}, "")
	if len(d.Rows) != 1 || d.Rows[0].InitialPasswordEnc != nil {
		t.Errorf("rows = %+v, want one row with initial_password_enc null", d.Rows)
	}
}
