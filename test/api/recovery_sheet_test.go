package apitest

// US-34: replacing the recovery sheet of an open year (fetta-4 §5).

import (
	"bytes"
	"net/http"
	"testing"
	"time"
)

const newCheckCode = "9ABCDEFG"

type sheetMaterial struct {
	EpochKey    string `json:"epoch_key"`
	Initiatives []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"initiatives"`
}

// newSheet wraps the keys of the first year for a new recovery key pair.
func (f *KeyFixture) newSheet(inis map[string][]byte) (map[string]any, *RealYear) {
	f.t.Helper()
	y := &RealYear{Year: f.Year, Keys: f.YearKeys, Priv: genP256(f.t), YearKey: f.First.YearKey}
	pub := y.Priv.PublicKey().Bytes()
	list := []map[string]any{}
	for id, key := range inis {
		list = append(list, map[string]any{"id": id, "wrapped_key": b64(wrapKey(f.t, key, pub))})
	}
	return map[string]any{
		"recovery_public_key":  b64(pub),
		"recovery_check_hash":  b64(checkCodeHash(newCheckCode)),
		"wrapped_year_key":     b64(wrapKey(f.t, y.YearKey, pub)),
		"wrapped_registry_key": b64(wrapKey(f.t, f.Registry, pub)),
		"initiatives":          list,
	}, y
}

func (f *KeyFixture) preparePath() string { return sheetPath(f.Year.ID) + "/prepare" }

func TestUS34_NewSheetReplacesTheOldOne(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	ini, k := f.createInitiative()
	tc := f.holder("Adalgisa", "Bianchini", "teacher")
	wantStatus(t, f.C.Post(recoveryPath(f.Year.ID), map[string]any{"check_code": defaultCheckCode}), http.StatusNoContent)

	r := f.C.Post(f.preparePath(), nil)
	wantStatus(t, r, http.StatusOK)
	var m sheetMaterial
	r.JSON(t, &m)
	if !bytes.Equal(unb64(t, m.EpochKey), f.YearKeys.EpochKey) {
		t.Error("epoch_key is not the one of the year")
	}
	if len(m.Initiatives) != 1 || m.Initiatives[0].ID != ini.ID || m.Initiatives[0].Name != ini.Name {
		t.Errorf("initiatives = %+v", m.Initiatives)
	}
	f.wantActorPrincipal(f.oneAudit("school_year", "recovery_prepared"))
	tc.C.session() // preparing closes nothing

	body, sheet := f.newSheet(map[string][]byte{ini.ID: k.Key})
	wantStatus(t, f.C.Put(sheetPath(f.Year.ID), body), http.StatusNoContent)
	f.wantActorPrincipal(f.oneAudit("school_year", "recovery_replaced"))
	f.C.session()
	wantSessionClosed(t, "a teacher", tc.C)
	tc.C.login(tc.P, "/")

	// The new sheet has to be verified with its own code.
	if y := f.C.listYears(); len(y) != 1 || y[0].RecoveryVerified {
		t.Errorf("years = %+v, want recovery_verified false", y)
	}
	wantError(t, f.C.Post(recoveryPath(f.Year.ID), map[string]any{"check_code": defaultCheckCode}), http.StatusUnprocessableEntity, "check_code_mismatch")
	wantStatus(t, f.C.Post(recoveryPath(f.Year.ID), map[string]any{"check_code": newCheckCode}), http.StatusNoContent)

	c := f.E.newClient()
	wantError(t, c.Post(recoveriesPath, publicKeysBody(f.YearKeys.RecoveryPublicKey)), http.StatusNotFound, "unknown_recovery_key")
	c, rec := f.recover("reset", f.UserID, defaultUsername, sheet)
	wantRegistryKey(t, c, rec.Priv, f.Registry)
	wantYearKeys(t, c, rec.Priv, f.First)
	wantInitiativeKeys(t, c, rec.Priv, map[string][]byte{ini.ID: k.Key})
	f.E.assertNotInDB("epoch key", f.YearKeys.EpochKey)
	f.assertLogsWithout(map[string][]byte{"epoch key": f.YearKeys.EpochKey})
	f.C = c
	f.wantAuditOK()
}

func TestUS34_NewSheetNeedsEveryInitiative(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	i1, k1 := f.createInitiative()
	i2, k2 := f.createInitiative(withField("name", "Iniziativa sospesa"))
	f.suspend(i2.ID)
	tc := f.newTeacher("Adalgisa", "Bianchini")
	dump := f.E.stateDump()
	for name, inis := range map[string]map[string][]byte{
		"none": {}, "suspended one missing": {i1.ID: k1.Key},
		"unknown one": {i1.ID: k1.Key, i2.ID: k2.Key, newUUID(t): randBytes(t, 32)},
	} {
		body, _ := f.newSheet(inis)
		r := f.C.Put(sheetPath(f.Year.ID), body)
		if r.Status != http.StatusConflict || r.Err().Error.Code != "stale_snapshot" {
			t.Errorf("%s: %d %s, want 409 stale_snapshot", name, r.Status, r.Body)
		}
	}
	f.E.wantUnchanged("refused sheets", dump)
	tc.C.session()
	f.E.newClient().proveRecovery(f.First) // the old sheet still works
	body, _ := f.newSheet(map[string][]byte{i1.ID: k1.Key, i2.ID: k2.Key})
	wantStatus(t, f.C.Put(sheetPath(f.Year.ID), body), http.StatusNoContent)
}

func TestUS34_NewSheetValidation(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	dump := f.E.stateDump()
	for field, value := range map[string]any{
		"recovery_public_key":  b64(randBytes(t, 64)),
		"recovery_check_hash":  b64(randBytes(t, 31)),
		"wrapped_year_key":     b64(randBytes(t, 125)),
		"wrapped_registry_key": "",
	} {
		t.Run(field, func(t *testing.T) {
			body, _ := f.newSheet(nil)
			body[field] = value
			wantFieldError(t, f.C.Put(sheetPath(f.Year.ID), body), field)
		})
	}
	body, _ := f.newSheet(nil)
	wantError(t, f.C.Put(sheetPath(newUUID(t)), body), http.StatusNotFound, "not_found")
	wantError(t, f.C.Post(sheetPath(newUUID(t))+"/prepare", nil), http.StatusNotFound, "not_found")
	f.E.wantUnchanged("refused sheets", dump)
}

func TestUS34_NewSheetIsForPrincipalsWithStepUp(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	tc := f.holder("Adalgisa", "Bianchini", "teacher")
	body, _ := f.newSheet(nil)
	wantError(t, tc.C.Post(f.preparePath(), nil), http.StatusForbidden, "forbidden")
	wantError(t, tc.C.Put(sheetPath(f.Year.ID), body), http.StatusForbidden, "forbidden")
	f.E.Advance(16 * time.Minute)
	wantError(t, f.C.Post(f.preparePath(), nil), http.StatusUnauthorized, "step_up_required")
	wantError(t, f.C.Put(sheetPath(f.Year.ID), body), http.StatusUnauthorized, "step_up_required")
	if n := countAudit(f.E.auditRows(), "school_year", "recovery_prepared"); n != 0 {
		t.Errorf("recovery_prepared rows = %d, want 0", n)
	}
	f.C.stepUpLogin(f.P)
	wantStatus(t, f.C.Put(sheetPath(f.Year.ID), body), http.StatusNoContent)
}
