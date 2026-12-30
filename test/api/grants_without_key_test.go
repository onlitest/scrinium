package apitest

// US-38: the grants that a reactivation leaves without a key, and the delivery
// that gives the keys back (fetta-6 §4.3, §4.4).

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestGrantWithoutKey_GivesNoAccess(t *testing.T) {
	t.Parallel()
	s := newReactivationScene(t)
	tc, year := s.T, s.Year.ID
	later := s.inYear(s.First, "Laboratorio di lingue", "2027-06-30", nil)
	s.grant(later.Initiative, later.K, tc, "2027-02-01", "2027-03-31")
	s.wantKeyMissing(s.Ini.ID, tc.ID, year, false)

	inv := s.reactivate(tc.ID)
	if g := s.mustGrantOf(s.Ini.ID, tc.ID); !g.KeyMissing || g.State != "active" {
		t.Errorf("grant during the reactivation = %+v, want active without a key", g)
	}
	tc.comeBack(inv.ActivationCode)
	s.handOver(tc) // the registry and year keys, as in slice 3
	s.wantKeyMissing(s.Ini.ID, tc.ID, year, true)
	s.wantKeyMissing(later.ID, tc.ID, year, true)
	s.wantKeyMissing(s.Ini.ID, s.UserID, year, false)
	if g := s.mustGrantOf(later.ID, tc.ID); g.State != "scheduled" {
		t.Errorf("state = %s, want scheduled: it depends on the dates only", g.State)
	}

	wantYearKeys(t, tc.C, tc.Priv, s.First)
	wantInitiativeKeys(t, tc.C, tc.Priv, nil)
	list := tc.C.Get(initiativesPath + "?school_year_id=" + year)
	wantStatus(t, list, http.StatusOK)
	if n := len(decodeItems[Initiative](t, list)); n != 0 {
		t.Errorf("initiatives of the teacher = %d, want 0", n)
	}
	if l := tc.C.studentInitiatives(s.Students[0].ID, year); len(l) != 0 {
		t.Errorf("initiatives of a student = %+v, want none", l)
	}
	for _, call := range teacherCalls(t, s.Ini.K, s.Students[0].ID) {
		if r := call.do(tc.C, s.Ini.ID, s.Ini.Secrets[0].ID); r.Status != http.StatusNotFound || r.Err().Error.Code != "not_found" {
			t.Errorf("%s = %d %s, want 404 not_found", call.name, r.Status, r.Body)
		}
	}
	wantError(t, tc.C.lookup(pseudonymBody("audit", lookupEntry(s.Ini.ID, s.Ini.Secrets[0].Index))), http.StatusNotFound, "not_found")
	if n := len(s.E.deniedAttempts(tc.ID)); n != 4 { // export, print, password, lookup
		t.Errorf("denied attempts = %d, want 4", n)
	}
}

// Reviews, the authorization report and the revocation count it as any other.
func TestGrantWithoutKey_CountsAsAGrant(t *testing.T) {
	t.Parallel()
	s := newReactivationScene(t)
	s.reactivate(s.T.ID)
	s.C.getPDF(authReportPath(s.Ini.ID), authReportName).has("Bianchini Adalgisa")

	s.relogin(time.Date(2027, 3, 21, 9, 0, 0, 0, time.UTC))
	s.wantReviewDue("90 days later", s.Ini.Initiative, "2027-03-20")
	s.review(s.Ini.ID)
	s.wantReviewDue("after the review", s.Ini.Initiative, "")
	if g := s.mustGrantOf(s.Ini.ID, s.T.ID); !g.KeyMissing || !strIs(g.LastReviewedOn, "2027-03-21") {
		t.Errorf("grant = %+v, want reviewed and still without a key", g)
	}
	wantStatus(t, s.C.Post(revokeGrantPath(s.Ini.ID, s.T.ID), reasonBody("Fine incarico")), http.StatusNoContent)
	if g := s.grantOf(s.Ini.ID, s.T.ID); g != nil {
		t.Errorf("grant still listed: %+v", g)
	}
}

func TestDelivery_GivesBackTheInitiativeKeys(t *testing.T) {
	t.Parallel()
	s := newReactivationScene(t)
	tc, year := s.T, s.Year.ID
	other := s.inYear(s.First, "Laboratorio di lingue", "2027-06-30", s.Students[:1])
	left := s.inYear(s.First, "Giornalino", "2027-06-30", nil)
	s.grantAll(other.Initiative, other.K, tc)
	s.grantAll(left.Initiative, left.K, tc)
	tc.comeBack(s.reactivate(tc.ID).ActivationCode)

	entry := keyFor(t, tc, s.Ini.ID, s.Ini.K.Key)
	body := s.deliveryBody(tc, s.First, entry, keyFor(t, tc, other.ID, other.K.Key))
	wantStatus(t, s.C.Put(accessKeysPath(tc.ID), body), http.StatusNoContent)

	// The same session reads its initiatives again; the one left out waits.
	wantRegistryKey(t, tc.C, tc.Priv, s.Registry)
	wantYearKeys(t, tc.C, tc.Priv, s.First)
	wantInitiativeKeys(t, tc.C, tc.Priv, map[string][]byte{s.Ini.ID: s.Ini.K.Key, other.ID: other.K.Key})
	tc.wantReads(s.Ini)
	tc.wantReads(other)
	s.wantKeyMissing(s.Ini.ID, tc.ID, year, false)
	s.wantKeyMissing(left.ID, tc.ID, year, true)

	wrapped := unb64(t, entry["wrapped_key"].(string))
	if !bytes.Equal(openEpochLayer(t, s.YearKeys.EpochKey, year, s.E.storedGrantKey(s.Ini.ID, tc.ID)), wrapped) {
		t.Error("the epoch layer does not contain the delivered key")
	}
	s.E.assertNotInDB("wrapped_key (without epoch layer)", wrapped)

	// One event for the whole delivery, with the number of initiatives; a
	// delivery without them does not mention any.
	wantStatus(t, s.C.Put(accessKeysPath(tc.ID), s.deliveryBody(tc, s.First)), http.StatusNoContent)
	rows := auditRowsFor(s.E.auditRows(), "user", "keys_delivered")
	if len(rows) != 3 {
		t.Fatalf("user/keys_delivered rows = %d, want 3", len(rows))
	}
	for i, want := range []any{nil, 2.0, nil} {
		s.wantRecordHMAC(&rows[i], tc.ID)
		data := map[string]any{}
		if !rows[i].AfterNull {
			if err := json.Unmarshal([]byte(s.afterData(&rows[i])), &data); err != nil {
				t.Fatal(err)
			}
		}
		if data["initiatives"] != want {
			t.Errorf("delivery %d: initiatives in after_data = %v, want %v", i, data["initiatives"], want)
		}
	}
	tc.wantReads(s.Ini) // the empty delivery took nothing away
	s.wantAuditOK()
}

// The keys may change while the teacher is away.
func TestGrantWithoutKey_RotationInBetween(t *testing.T) {
	t.Parallel()
	s := newReactivationScene(t)
	tc := s.T
	oldKey := s.Ini.K.Key
	stale := s.rotateInitiativeBody(s.C.initiativeSnapshot(s.Ini.ID), oldKey, randBytes(t, 32))
	inv := s.reactivate(tc.ID)
	wantError(t, s.C.Post(initiativeKeyPath(s.Ini.ID)+"/rotate", stale), http.StatusConflict, "stale_snapshot")

	if h := s.C.initiativeSnapshot(s.Ini.ID).Holders; len(h) != 1 || h[0].UserID != s.UserID {
		t.Errorf("holders of the initiative key = %+v, want only the principal", h)
	}
	if h := s.C.registrySnapshot().Holders; len(h) != 1 || h[0].UserID != s.UserID {
		t.Errorf("holders of the registry key = %+v, want only the principal", h)
	}
	s.rotateInitiative(s.Ini.ID, s.Ini.K)
	s.rotateRegistry()
	if bytes.Equal(s.Ini.K.Key, oldKey) {
		t.Fatal("the key did not change: the test proves nothing")
	}
	if b := s.E.storedGrantKey(s.Ini.ID, tc.ID); len(b) != 0 {
		t.Errorf("wrapped key after the rotation = %d bytes, want 0", len(b))
	}

	tc.comeBack(inv.ActivationCode)
	s.wantKeyMissing(s.Ini.ID, tc.ID, s.Year.ID, true)
	body := s.deliveryBody(tc, s.First, keyFor(t, tc, s.Ini.ID, s.Ini.K.Key))
	wantStatus(t, s.C.Put(accessKeysPath(tc.ID), body), http.StatusNoContent)
	wantRegistryKey(t, tc.C, tc.Priv, s.Registry)
	tc.wantReads(s.Ini)
	s.wantKeyMissing(s.Ini.ID, tc.ID, s.Year.ID, false)
}

func TestGrantWithoutKey_ClosingSkipsIt(t *testing.T) {
	t.Parallel()
	var tc, other *Teacher
	s := newClosingScene(t, func(s *closingScene) {
		tc = s.holder("Adalgisa", "Bianchini", "teacher")
		other = s.holder("Bruno", "Abatelli", "teacher")
		s.grantAll(s.Extend.Initiative, s.Extend.K, tc)
		s.grantAll(s.Extend.Initiative, s.Extend.K, other)
	})
	s.handOverYear(other, s.Second)
	tc.comeBack(s.reactivate(tc.ID).ActivationCode)
	s.handOverYear(tc, s.First)
	s.handOverYear(tc, s.Second)
	s.wantKeyMissing(s.Extend.ID, tc.ID, s.First.Year.ID, true)

	holders := map[string]bool{}
	for _, h := range s.C.closingSnapshot(s.First.Year.ID, s.Second.Year.ID, s.Extend.ID).of(t, s.Extend.ID).Holders {
		holders[h.UserID] = true
	}
	if len(holders) != 2 || !holders[s.UserID] || !holders[other.ID] {
		t.Errorf("holders = %v, want the principal and the teacher with the key", holders)
	}
	ds := s.decisions()
	s.closeYear(s.First, s.Second, ds...)
	renewed := s.getInitiative(s.E.renewedID(s.Extend.ID))
	if g := s.grantOf(renewed.ID, tc.ID); g != nil {
		t.Errorf("the grant without a key was renewed: %+v", g)
	}
	s.wantKeyMissing(renewed.ID, other.ID, s.Second.Year.ID, false)
	// A closed initiative has no keys at all: none of them is missing.
	s.wantKeyMissing(s.Extend.ID, tc.ID, s.First.Year.ID, false)

	// It is given again in the new year.
	s.grantAll(renewed, &InitKeys{Key: ds[0].Key}, tc)
	tc.C.login(tc.P, "/")
	wantInitiativeKeys(t, tc.C, tc.Priv, map[string][]byte{renewed.ID: ds[0].Key})
}

func TestDelivery_InitiativesValidation(t *testing.T) {
	t.Parallel()
	s := newReactivationScene(t)
	tc := s.T
	tc.comeBack(s.reactivate(tc.ID).ActivationCode)
	good := keyFor(t, tc, s.Ini.ID, s.Ini.K.Key)
	many := func(n int) []map[string]any {
		var out []map[string]any
		for range n {
			out = append(out, map[string]any{"id": newUUID(t), "wrapped_key": good["wrapped_key"]})
		}
		return out
	}
	dump := s.E.stateDump()
	put := func(list ...map[string]any) *Response {
		return s.C.Put(accessKeysPath(tc.ID), s.deliveryBody(tc, s.First, list...))
	}
	wantFieldError(t, put(many(101)...), "initiatives")
	wantFieldError(t, put(good, good), "initiatives")
	for _, bad := range []map[string]any{
		{"id": s.Ini.ID},
		{"wrapped_key": good["wrapped_key"]},
		{"id": "not-a-uuid", "wrapped_key": good["wrapped_key"]},
		{"id": s.Ini.ID, "wrapped_key": b64(newWrappedKey(t)[:125])},
		{"id": s.Ini.ID, "wrapped_key": ""},
	} {
		wantFieldPrefix(t, put(bad), "initiatives")
	}
	wantError(t, put(many(100)...), http.StatusConflict, "stale_snapshot") // not too many
	s.E.wantUnchanged("refused deliveries", dump)
}

func TestDelivery_StaleInitiativesSaveNothing(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	tc := f.holder("Adalgisa", "Bianchini", "teacher")
	missing := f.inYear(f.First, "Tutor di matematica", "2027-06-30", nil)
	withKey := f.inYear(f.First, "Biblioteca", "2027-08-31", nil)
	noGrant := f.inYear(f.First, "Giornalino", "2027-08-31", nil)
	f.grantAll(missing.Initiative, missing.K, tc)
	f.grantAll(withKey.Initiative, withKey.K, tc)
	second := f.openSecond()
	f.handOverYear(tc, second)
	otherYear := f.inYear(second, "Laboratorio di lingue", "2028-06-30", nil)
	f.grantAll(otherYear.Initiative, otherYear.K, tc)

	tc.comeBack(f.reactivate(tc.ID).ActivationCode)
	f.handOver(tc)
	f.grantAll(withKey.Initiative, withKey.K, tc)
	delivered := countAudit(f.E.auditRows(), "user", "keys_delivered")
	dump := f.E.stateDump()
	good := keyFor(t, tc, missing.ID, missing.K.Key)
	for name, bad := range map[string]map[string]any{
		"unknown initiative":         keyFor(t, tc, newUUID(t), missing.K.Key),
		"grant that has its key":     keyFor(t, tc, withKey.ID, withKey.K.Key),
		"no grant":                   keyFor(t, tc, noGrant.ID, noGrant.K.Key),
		"initiative of another year": keyFor(t, tc, otherYear.ID, otherYear.K.Key),
	} {
		r := f.C.Put(accessKeysPath(tc.ID), f.deliveryBody(tc, f.First, good, bad))
		if r.Status != http.StatusConflict || r.Err().Error.Code != "stale_snapshot" {
			t.Errorf("%s = %d %s, want 409 stale_snapshot", name, r.Status, r.Body)
		}
		f.E.wantUnchanged(name, dump)
	}
	if n := countAudit(f.E.auditRows(), "user", "keys_delivered"); n != delivered {
		t.Errorf("user/keys_delivered rows = %d, want still %d", n, delivered)
	}

	// Alone it is accepted, even if the initiative has expired meanwhile: only
	// closed ones are refused. Then the key is no longer missing.
	if got := f.getInitiative(missing.ID).Status; got != "expired" {
		t.Fatalf("status = %s, want expired", got)
	}
	wantStatus(t, f.C.Put(accessKeysPath(tc.ID), f.deliveryBody(tc, f.First, good)), http.StatusNoContent)
	f.wantKeyMissing(missing.ID, tc.ID, f.Year.ID, false)
	f.wantKeyMissing(otherYear.ID, tc.ID, second.Year.ID, true)
	wantError(t, f.C.Put(accessKeysPath(tc.ID), f.deliveryBody(tc, f.First, good)), http.StatusConflict, "stale_snapshot")
}

// The route of slice 3 gives the key back too, without a new period.
func TestGrantWithoutKey_PutGrantRestoresIt(t *testing.T) {
	t.Parallel()
	s := newReactivationScene(t)
	tc := s.T
	was := s.mustGrantOf(s.Ini.ID, tc.ID)
	created := countAudit(s.E.auditRows(), "grant", "created")
	s.relogin(s.E.Now().Add(48 * time.Hour)) // starts_on is now in the past
	tc.comeBack(s.reactivate(tc.ID).ActivationCode)

	body := grantBody(t, tc, s.Ini.K, was.StartsOn, was.EndsOn)
	wantError(t, s.C.Put(grantPath(s.Ini.ID, tc.ID), body), http.StatusConflict, "user_not_active") // no year key yet
	s.handOver(tc)
	if g := decodeGrant(t, s.C.Put(grantPath(s.Ini.ID, tc.ID), body)); g != was {
		t.Errorf("grant = %+v, want as before %+v", g, was)
	}
	s.wantKeyMissing(s.Ini.ID, tc.ID, s.Year.ID, false)
	tc.wantReads(s.Ini)
	rows := s.E.auditRows()
	if c, u := countAudit(rows, "grant", "created"), countAudit(rows, "grant", "updated"); c != created || u != 1 {
		t.Errorf("grant/created = %d, grant/updated = %d; want %d and 1", c, u, created)
	}
}
