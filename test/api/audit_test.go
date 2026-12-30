package apitest

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

type verifyResult struct {
	Status         string `json:"status"`
	RowsChecked    int    `json:"rows_checked"`
	FirstBrokenSeq *int64 `json:"first_broken_seq"`
}

func (c *Client) verifyAudit() verifyResult {
	c.t.Helper()
	r := c.Post("/api/v1/audit/verify", nil)
	wantStatus(c.t, r, http.StatusOK)
	var v verifyResult
	r.JSON(c.t, &v)
	return v
}

// fullFlow exercises every in-scope write so that the audit log contains
// every kind of event.
func fullFlow(t *testing.T) (*Env, *Client, *Principal, SchoolYear) {
	t.Helper()
	e, c, p, y := bootstrapWithYear(t)
	wantStatus(t, c.Post(recoveryPath(y.ID), map[string]any{"check_code": defaultCheckCode}), http.StatusNoContent)
	cl := c.createClass(y.ID, 1, "A", "")
	s := c.createStudent(y.ID, newLookupHMAC(t), cl.ID)
	wantStatus(t, c.Put("/api/v1/students/"+s.ID, studentBody(y.ID, newEnvelope(t), nil, cl.ID)), http.StatusOK)
	r := c.Post("/api/v1/students/import", importBody(y.ID,
		importRow(newEnvelope(t), newLookupHMAC(t), classIn(2, "B", "")),
		importRow(newEnvelope(t), nil, nil),
	))
	wantStatus(t, r, http.StatusOK)
	// A failed login attempt.
	c2 := e.newClient()
	id := c2.startLogin("/")
	wantStatus(t, c2.submitLogin(id, p.Username, newAuthSecret(t), c2.freshTOTP(p)), http.StatusUnauthorized)
	return e, c, p, y
}

func TestUS30_VerifyOKOnFreshFlow(t *testing.T) {
	t.Parallel()
	e, c, _, _ := fullFlow(t)
	v := c.verifyAudit()
	if v.Status != "ok" || v.FirstBrokenSeq != nil {
		t.Fatalf("verify = %+v, want ok with null first_broken_seq", v)
	}
	if n := len(e.auditRows()); v.RowsChecked < 1 || v.RowsChecked > n {
		t.Errorf("rows_checked = %d, table has %d rows", v.RowsChecked, n)
	}
}

func TestUS30_VerifyRequiresSession(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.newClient()
	c.doSetup()
	wantError(t, c.Post("/api/v1/audit/verify", nil), http.StatusUnauthorized, "unauthenticated")
}

func TestUS30_AuditLogRejectsUpdateAndDelete(t *testing.T) {
	t.Parallel()
	e, _, _ := bootstrap(t)
	e.Stop()
	db := e.openDB()
	if _, err := db.Exec(`UPDATE audit_log SET action = 'tampered' WHERE seq = 1`); err == nil {
		t.Error("UPDATE on audit_log succeeded, want trigger abort")
	}
	if _, err := db.Exec(`DELETE FROM audit_log WHERE seq = 1`); err == nil {
		t.Error("DELETE on audit_log succeeded, want trigger abort")
	}
	db.Close()
	rows := e.auditRows()
	if len(rows) == 0 {
		t.Fatal("audit_log is empty after a rejected DELETE")
	}
	if rows[0].Seq != 1 || rows[0].Action == "tampered" {
		t.Fatalf("audit_log changed: first row %+v", rows[0])
	}
}

// tamperAndVerify closes the app, runs the statements on the SQLite file,
// restarts the app, logs in again and returns the verification result.
func tamperAndVerify(t *testing.T, e *Env, p *Principal, stmts ...string) verifyResult {
	t.Helper()
	e.Stop()
	db := e.openDB()
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	db.Close()
	e.Start()
	c := e.newClient()
	c.login(p, "/")
	return c.verifyAudit()
}

func TestUS30_VerifyDetectsModifiedRow(t *testing.T) {
	t.Parallel()
	e, _, p, _ := fullFlow(t)
	v := tamperAndVerify(t, e, p,
		`DROP TRIGGER audit_log_no_update`,
		`UPDATE audit_log SET action = 'tampered' WHERE seq = 2`,
	)
	if v.Status != "broken" || v.FirstBrokenSeq == nil || *v.FirstBrokenSeq != 2 {
		t.Fatalf("verify = %+v, want broken at seq 2", v)
	}
}

func TestUS30_VerifyDetectsModifiedLaterRow(t *testing.T) {
	t.Parallel()
	e, _, p, _ := fullFlow(t)
	rows := e.auditRows()
	target := wantAudit(t, rows, "student", "created").Seq
	v := tamperAndVerify(t, e, p,
		`DROP TRIGGER audit_log_no_update`,
		`UPDATE audit_log SET actor_role = 'teacher' WHERE seq = `+itoa(target),
	)
	if v.Status != "broken" || v.FirstBrokenSeq == nil || *v.FirstBrokenSeq != target {
		t.Fatalf("verify = %+v, want broken at seq %d", v, target)
	}
}

func TestUS30_VerifyDetectsDeletedRow(t *testing.T) {
	t.Parallel()
	e, _, p, _ := fullFlow(t)
	v := tamperAndVerify(t, e, p,
		`DROP TRIGGER audit_log_no_delete`,
		`DELETE FROM audit_log WHERE seq = 3`,
	)
	if v.Status != "broken" || v.FirstBrokenSeq == nil || *v.FirstBrokenSeq != 3 {
		t.Fatalf("verify = %+v, want broken at seq 3", v)
	}
}

func TestUS30_VerifyDetectsForgedSignature(t *testing.T) {
	t.Parallel()
	e, _, p, _ := fullFlow(t)
	// Recompute nothing: replace the signature of seq 4 with zeros.
	v := tamperAndVerify(t, e, p,
		`DROP TRIGGER audit_log_no_update`,
		`UPDATE audit_log SET signature = zeroblob(64) WHERE seq = 4`,
	)
	if v.Status != "broken" || v.FirstBrokenSeq == nil || *v.FirstBrokenSeq != 4 {
		t.Fatalf("verify = %+v, want broken at seq 4", v)
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// auditHash computes the row hash as defined in spec §3.7.
func auditHash(r AuditRow) []byte {
	h := sha256.New()
	h.Write(r.PrevHash)
	var seq [8]byte
	binary.BigEndian.PutUint64(seq[:], uint64(r.Seq))
	h.Write(seq[:])
	field := func(b []byte, null bool) {
		var l [4]byte
		if null {
			binary.BigEndian.PutUint32(l[:], 0xFFFFFFFF)
			h.Write(l[:])
			return
		}
		binary.BigEndian.PutUint32(l[:], uint32(len(b)))
		h.Write(l[:])
		h.Write(b)
	}
	str := func(s *string) {
		if s == nil {
			field(nil, true)
			return
		}
		field([]byte(*s), false)
	}
	field([]byte(r.OccurredAt), false)
	str(r.SchoolID)
	str(r.ActorID)
	str(r.ActorRole)
	field([]byte(r.Entity), false)
	field([]byte(r.Action), false)
	str(r.SchoolYearID)
	field(r.RecordHMAC, r.RecordHMACNull)
	field(r.BeforeData, r.BeforeNull)
	field(r.AfterData, r.AfterNull)
	return h.Sum(nil)
}

func TestUS30_AuditChainStructure(t *testing.T) {
	t.Parallel()
	e, _, _, _ := fullFlow(t)
	rows := e.auditRows()
	prev := make([]byte, 32)
	for i, r := range rows {
		if r.Seq != int64(i+1) {
			t.Fatalf("row %d has seq %d, want %d (no gaps)", i, r.Seq, i+1)
		}
		if !bytes.Equal(r.PrevHash, prev) {
			t.Errorf("seq %d: prev_hash does not match the previous hash", r.Seq)
		}
		if len(r.Hash) != 32 {
			t.Errorf("seq %d: hash length %d", r.Seq, len(r.Hash))
		}
		if want := auditHash(r); !bytes.Equal(r.Hash, want) {
			t.Errorf("seq %d (%s/%s): hash differs from SHA-256 over the spec §3.7 encoding", r.Seq, r.Entity, r.Action)
		}
		if len(r.Signature) != 64 {
			t.Errorf("seq %d: signature length %d, want 64 (Ed25519)", r.Seq, len(r.Signature))
		}
		if _, err := time.Parse("2006-01-02T15:04:05.000Z", r.OccurredAt); err != nil {
			t.Errorf("seq %d: occurred_at %q is not RFC 3339 UTC with milliseconds", r.Seq, r.OccurredAt)
		}
		prev = r.Hash
	}
}

func TestUS30_AuditEventsRecorded(t *testing.T) {
	t.Parallel()
	e, c, _, y := fullFlow(t)
	wantStatus(t, c.Post("/auth/logout", nil), http.StatusNoContent)
	rows := e.auditRows()
	for _, ev := range [][2]string{
		{"setup", "notice_acknowledged"}, {"school", "created"}, {"user", "invited"},
		{"user", "activated"}, {"auth", "login_succeeded"}, {"auth", "login_failed"},
		{"auth", "logout"}, {"school_year", "opened"}, {"school_year", "recovery_verified"},
		{"class", "created"}, {"student", "created"}, {"student", "updated"}, {"students", "imported"},
	} {
		wantAudit(t, rows, ev[0], ev[1])
	}
	// Actions of the logged-in principal carry actor and role.
	for _, r := range rows {
		switch r.Entity + "/" + r.Action {
		case "school_year/opened", "class/created", "student/created", "student/updated", "students/imported":
			if r.ActorID == nil || r.ActorRole == nil || *r.ActorRole != "principal" {
				t.Errorf("seq %d %s/%s: actor %v role %v, want the principal", r.Seq, r.Entity, r.Action, r.ActorID, r.ActorRole)
			}
			if r.SchoolYearID == nil || *r.SchoolYearID != y.ID {
				t.Errorf("seq %d %s/%s: school_year_id %v, want %s", r.Seq, r.Entity, r.Action, r.SchoolYearID, y.ID)
			}
		}
		switch r.Entity + "/" + r.Action {
		case "student/created", "student/updated", "class/created":
			if r.RecordHMACNull || len(r.RecordHMAC) != 32 {
				t.Errorf("seq %d %s/%s: record_hmac length %d, want 32", r.Seq, r.Entity, r.Action, len(r.RecordHMAC))
			}
		}
	}
}

func TestUS30_AuditDataEncryptedWhileYearOpen(t *testing.T) {
	t.Parallel()
	e, _, _, _ := fullFlow(t)
	rows := e.auditRows()
	opened := wantAudit(t, rows, "school_year", "opened").Seq
	for _, r := range rows {
		if r.Seq <= opened {
			continue
		}
		for name, d := range map[string][]byte{"before_data": r.BeforeData, "after_data": r.AfterData} {
			if len(d) == 0 {
				continue
			}
			if json.Valid(d) {
				t.Errorf("seq %d %s/%s: %s is plain JSON while a year is open: %s", r.Seq, r.Entity, r.Action, name, d)
			}
		}
	}
}

func TestAudit_NoPersonalData(t *testing.T) {
	t.Parallel()
	e, _, _, _ := fullFlow(t)
	needles := []string{principalFirst, principalLast}
	for _, r := range e.auditRows() {
		cols := map[string][]byte{
			"before_data": r.BeforeData, "after_data": r.AfterData, "entity": []byte(r.Entity),
			"action": []byte(r.Action), "occurred_at": []byte(r.OccurredAt), "record_hmac": r.RecordHMAC,
		}
		for name, p := range map[string]*string{"school_id": r.SchoolID, "actor_id": r.ActorID,
			"actor_role": r.ActorRole, "school_year_id": r.SchoolYearID} {
			if p != nil {
				cols[name] = []byte(*p)
			}
		}
		for col, v := range cols {
			lv := strings.ToLower(string(v))
			for _, n := range needles {
				if strings.Contains(lv, strings.ToLower(n)) {
					t.Errorf("seq %d %s/%s: column %s contains the principal's name %q", r.Seq, r.Entity, r.Action, col, n)
				}
			}
		}
	}
}
