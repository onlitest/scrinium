package apitest

// US-29: the key that opens the audit values in the browser (fetta-7 §3.3).

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

func (c *Client) auditKey(yearID string) []byte {
	c.t.Helper()
	r := c.Get(auditKeyPath(yearID))
	wantStatus(c.t, r, http.StatusOK)
	var out struct {
		Key string `json:"key"`
	}
	r.JSON(c.t, &out)
	return unb64(c.t, out.Key)
}

func TestUS29_AuditKeyOpensValuesAndNotes(t *testing.T) {
	t.Parallel()
	s := newRegisterScene(t)
	key := s.C.auditKey(s.Year.ID)
	if !bytes.Equal(key, s.AuditKey) {
		t.Fatal("the key is not HKDF-SHA-256(epoch_key, \"scrinium/audit\")")
	}
	opened := 0
	for _, item := range s.C.auditList("school_year_id=" + s.Year.ID) {
		for _, d := range []*string{item.BeforeData, item.AfterData} {
			if d != nil {
				if plain := openEnv(t, key, unb64(t, *d)); !json.Valid(plain) {
					t.Errorf("seq %d %s/%s: the value is not JSON", item.Seq, item.Entity, item.Action)
				}
				opened++
			}
		}
	}
	if opened == 0 {
		t.Error("no sealed value in the list")
	}
	list := s.C.consultationList(s.Year.ID).Items
	if n := list[len(list)-1].NoteEnc; n == nil || string(openEnv(t, key, unb64(t, *n))) != noteExport {
		t.Error("the key does not open the note")
	}
}

func TestUS29_AuditKeyOfEachOpenYear(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	second := f.openSecond()
	for _, y := range []*RealYear{f.First, second} {
		if !bytes.Equal(f.C.auditKey(y.Year.ID), auditKeyOf(t, y.Keys.EpochKey)) {
			t.Errorf("wrong key for %s", y.Year.Label)
		}
	}
	f.closeYear(f.First, second)
	wantError(t, f.C.Get(auditKeyPath(f.Year.ID)), http.StatusConflict, "year_not_open")
	wantError(t, f.C.Get(auditKeyPath(newUUID(t))), http.StatusNotFound, "not_found")
	f.C.auditKey(second.Year.ID)
}

func TestUS29_AuditKeyNeedsAPrincipalAndStepUp(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	f.wantPrincipalOnly(f.newTeacher("Adalgisa", "Bianchini"), apiCall{"GET", auditKeyPath(f.Year.ID), nil})
	f.wantStepUp(func() *Response { return f.C.Get(auditKeyPath(f.Year.ID)) })
}
