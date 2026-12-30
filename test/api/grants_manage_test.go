package apitest

// US-07 and US-08: creating, updating, listing and revoking initiative grants
// (fetta-3 §4.4).

import (
	"bytes"
	"net/http"
	"testing"
	"time"
)

func TestGrant_CreateRoundTripAndEpochLayer(t *testing.T) {
	t.Parallel()
	f := newFixture(t) // today 2026-12-20
	ini, k := f.createInitiative()
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	body := grantBody(t, tc, k, "2026-12-20", "2027-03-31")
	g := decodeGrant(t, f.C.Put(grantPath(ini.ID, tc.ID), body))
	want := Grant{InitiativeID: ini.ID, UserID: tc.ID, FirstName: "Adalgisa", LastName: "Bianchini", Role: "teacher",
		StartsOn: "2026-12-20", EndsOn: "2027-03-31", AuthorizedBy: f.UserID, State: "active"}
	if g != want {
		t.Errorf("grant = %+v, want %+v", g, want)
	}
	if got := f.mustGrantOf(ini.ID, tc.ID); got != want {
		t.Errorf("listed grant = %+v, want %+v", got, want)
	}

	// The teacher unwraps the initiative key with the private key.
	m := tc.C.meKeysInitiatives()
	if len(m) != 1 || m[ini.ID] == "" {
		t.Fatalf("me/keys initiatives = %v, want the granted one", m)
	}
	if !bytes.Equal(unwrapKey(t, unb64(t, m[ini.ID]), tc.Priv), k.Key) {
		t.Error("the wrapped key does not open to the initiative key")
	}
	wrapped := unb64(t, body["wrapped_key"].(string))
	rows := f.E.query("SELECT wrapped_key FROM initiative_grant WHERE initiative_id = ? AND user_id = ?", ini.ID, tc.ID)
	if len(rows) != 1 {
		t.Fatalf("initiative_grant rows = %d, want 1", len(rows))
	}
	b, _ := asBytes(rows[0][0])
	if !bytes.Equal(openEpochLayer(t, f.YearKeys.EpochKey, f.Year.ID, b), wrapped) {
		t.Error("the epoch layer does not contain the wrapped key")
	}
	f.E.assertNotInDB("wrapped_key (without epoch layer)", wrapped)

	row := f.oneAudit("grant", "created")
	f.wantActorPrincipal(row)
	f.wantRecordHMAC(row, ini.ID)
	f.wantAfterContains(row, tc.ID, "2026-12-20", "2027-03-31")
	f.assertLogsWithout(map[string][]byte{"first name": []byte("Adalgisa"), "last name": []byte("Bianchini")})
	f.wantAuditOK()
}

func TestGrant_ListOrderAndCreator(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	z := f.readyTeacher("Zeno", "Bianchini")
	a := f.readyTeacher("Adalgisa", "Bianchini")
	b := f.readyTeacher("Walter", "Abatelli")
	for _, tc := range []*Teacher{z, a, b} {
		f.grantAll(ini, k, tc)
	}
	var got []string
	for _, g := range f.listGrants(ini.ID) {
		got = append(got, g.UserID)
	}
	if want := []string{b.ID, a.ID, z.ID, f.UserID}; !equalStrings(got, want) {
		t.Errorf("grants = %v, want by last name, first name %v", got, want)
	}
	g := f.mustGrantOf(ini.ID, f.UserID)
	if g.Role != "principal" || g.StartsOn != "2026-12-20" || g.EndsOn != ini.ExpiresOn || g.AuthorizedBy != f.UserID ||
		g.State != "active" {
		t.Errorf("creator's grant = %+v", g)
	}
	wantError(t, f.C.Get(grantsPath(newUUID(t))), http.StatusNotFound, "not_found")
}

func TestGrant_DateRulesOnCreation(t *testing.T) {
	t.Parallel()
	f := newFixture(t) // today 2026-12-20
	ini, k := f.createInitiative(expiring("2027-01-31"))
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	put := func(starts, ends string) *Response {
		return f.C.Put(grantPath(ini.ID, tc.ID), grantBody(t, tc, k, starts, ends))
	}
	wantFieldError(t, put("2026-12-19", "2027-01-10"), "starts_on")
	wantFieldError(t, put("2026-12-20", "2027-02-01"), "ends_on")
	wantFieldAny(t, put("2027-01-11", "2027-01-10"), "starts_on", "ends_on")
	wantFieldAny(t, put("2026-12-18", "2026-12-19"), "starts_on", "ends_on")
	wantFieldError(t, put("2027-02-30", "2027-01-31"), "starts_on")
	wantFieldError(t, put("2026-12-20", "31/01/2027"), "ends_on")
	for _, field := range []string{"starts_on", "ends_on"} {
		body := grantBody(t, tc, k, "2026-12-20", "2027-01-31")
		delete(body, field)
		wantFieldError(t, f.C.Put(grantPath(ini.ID, tc.ID), body), field)
	}
	if g := f.grantOf(ini.ID, tc.ID); g != nil {
		t.Fatalf("invalid requests created %+v", g)
	}

	// Boundaries: only today; from today to the expiry; only the last day.
	if g := decodeGrant(t, put("2026-12-20", "2026-12-20")); g.State != "active" {
		t.Errorf("one-day grant = %+v, want active", g)
	}
	if g := decodeGrant(t, put("2026-12-20", "2027-01-31")); g.State != "active" {
		t.Errorf("grant = %+v, want active", g)
	}
	if g := decodeGrant(t, put("2027-01-31", "2027-01-31")); g.State != "scheduled" {
		t.Errorf("grant on the last day = %+v, want scheduled", g)
	}
}

func TestGrant_TodayIsTheRomeDate(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	// 23:30 UTC on 21 December = 00:30 on 22 December in Rome.
	f.at(time.Date(2026, 12, 21, 23, 30, 0, 0, time.UTC), tc)
	wantFieldError(t, f.C.Put(grantPath(ini.ID, tc.ID), grantBody(t, tc, k, "2026-12-21", "2027-01-31")), "starts_on")
	if g := f.grant(ini, k, tc, "2026-12-22", "2026-12-22"); g.State != "active" {
		t.Errorf("grant = %+v, want active", g)
	}
	wantStatus(t, tc.C.Get(iniPath(ini.ID)), http.StatusOK)
}

// The access opens on starts_on and closes after ends_on, by the Rome date.
func TestGrant_StateFollowsTheDates(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	f.grant(ini, k, tc, "2027-01-10", "2027-01-12")

	check := func(when time.Time, state string) {
		t.Helper()
		f.at(when, tc)
		if g := f.mustGrantOf(ini.ID, tc.ID); g.State != state {
			t.Errorf("%s: state = %s, want %s", when, g.State, state)
		}
		m := tc.C.meKeysInitiatives()
		r := tc.C.Get(iniPath(ini.ID))
		list := tc.C.Get(initiativesPath + "?school_year_id=" + f.Year.ID)
		wantStatus(t, list, http.StatusOK)
		n := len(decodeItems[Initiative](t, list))
		if state == "active" {
			wantStatus(t, r, http.StatusOK)
			if len(m) != 1 || n != 1 {
				t.Errorf("%s: %d keys and %d initiatives, want 1 and 1", when, len(m), n)
			}
			return
		}
		wantError(t, r, http.StatusNotFound, "not_found")
		if len(m) != 0 || n != 0 {
			t.Errorf("%s: %d keys and %d initiatives, want none", when, len(m), n)
		}
	}
	check(time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC), "scheduled")
	check(time.Date(2027, 1, 9, 22, 30, 0, 0, time.UTC), "scheduled") // 23:30 on the 9th in Rome
	check(time.Date(2027, 1, 9, 23, 30, 0, 0, time.UTC), "active")    // 00:30 on the 10th
	check(time.Date(2027, 1, 12, 22, 30, 0, 0, time.UTC), "active")   // 23:30 on the 12th
	check(time.Date(2027, 1, 12, 23, 30, 0, 0, time.UTC), "ended")    // 00:30 on the 13th
	// The row stays: the principal can still see and extend it.
	if n := f.E.userRows("initiative_grant", tc.ID); n != 1 {
		t.Errorf("initiative_grant rows = %d, want 1", n)
	}
}

func TestGrant_Update(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	f.grant(ini, k, tc, "2026-12-20", "2026-12-24")
	wantStatus(t, f.C.Post(grantsPath(ini.ID)+"/review", nil), http.StatusNoContent)

	f.at(time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC), tc)
	put := func(starts, ends string) *Response {
		return f.C.Put(grantPath(ini.ID, tc.ID), grantBody(t, tc, k, starts, ends))
	}
	// The stored starts_on is allowed, any other past date is not.
	wantFieldError(t, put("2026-12-21", "2027-01-31"), "starts_on")
	wantFieldError(t, put("2026-12-19", "2027-01-31"), "starts_on")
	wantFieldError(t, put("2026-12-20", "2026-12-27"), "ends_on")

	body := grantBody(t, tc, k, "2026-12-20", "2027-01-31")
	g := decodeGrant(t, f.C.Put(grantPath(ini.ID, tc.ID), body))
	if g.State != "active" || g.StartsOn != "2026-12-20" || g.EndsOn != "2027-01-31" || !strIs(g.LastReviewedOn, "2026-12-20") {
		t.Errorf("updated grant = %+v, want active with last_reviewed_on unchanged", g)
	}
	if m := tc.C.meKeysInitiatives(); m[ini.ID] != body["wrapped_key"] {
		t.Error("the update did not replace the wrapped key")
	}
	if g := decodeGrant(t, put("2027-01-05", "2027-01-31")); g.State != "scheduled" {
		t.Errorf("moved grant = %+v, want scheduled", g)
	}
	rows := f.E.auditRows()
	if c, u := countAudit(rows, "grant", "created"), countAudit(rows, "grant", "updated"); c != 1 || u != 2 {
		t.Errorf("grant/created = %d, grant/updated = %d; want 1 and 2", c, u)
	}
	upd := auditRowsFor(rows, "grant", "updated")[0]
	f.wantActorPrincipal(&upd)
	f.wantRecordHMAC(&upd, ini.ID)
	f.wantAfterContains(&upd, tc.ID, "2026-12-20", "2027-01-31")
}

func TestGrant_AuthorizedByTheWritingPrincipal(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	ds := f.readyPrincipal("Bruno", "Abatelli")
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	f.grantAll(ini, k, tc)
	g := decodeGrant(t, ds.C.Put(grantPath(ini.ID, tc.ID), grantBody(t, tc, k, "2026-12-20", "2027-02-28")))
	if g.AuthorizedBy != ds.ID {
		t.Errorf("authorized_by = %s, want the second principal %s", g.AuthorizedBy, ds.ID)
	}
}

func TestGrant_UserConditions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	put := func(userID string, pub []byte) *Response {
		return f.C.Put(grantPath(ini.ID, userID), map[string]any{
			"public_key": b64(pub), "wrapped_key": b64(wrapKey(t, k.Key, pub)),
			"starts_on": "2026-12-20", "ends_on": "2027-01-31",
		})
	}
	someKey := genP256(t).PublicKey().Bytes()
	inv := f.invite("Carla", "Cortesi", "teacher")
	wantError(t, put(inv.User.ID, someKey), http.StatusConflict, "user_not_active")
	wantError(t, put(newUUID(t), someKey), http.StatusNotFound, "not_found")

	tc := f.newTeacher("Adalgisa", "Bianchini")
	wantError(t, put(tc.ID, tc.P.PublicKey), http.StatusConflict, "user_not_active") // no keys yet
	f.deliver(tc, f.Year.ID)
	wantError(t, put(tc.ID, someKey), http.StatusConflict, "public_key_mismatch")

	// A locked user can be granted, a revoked one cannot.
	f.E.lockByLogin(tc.P)
	wantStatus(t, put(tc.ID, tc.P.PublicKey), http.StatusOK)
	wantStatus(t, f.C.Post(revokeUserPath(tc.ID), reasonBody("Fine incarico")), http.StatusNoContent)
	wantError(t, put(tc.ID, tc.P.PublicKey), http.StatusConflict, "user_not_active")

	other := f.readyTeacher("Bruno", "Abatelli")
	wantError(t, f.C.Put(grantPath(newUUID(t), other.ID), grantBody(t, other, k, "2026-12-20", "2027-01-31")),
		http.StatusNotFound, "not_found")
	if n := f.E.userRows("initiative_grant", other.ID); n != 0 {
		t.Errorf("initiative_grant rows = %d, want 0", n)
	}
}

// The year key that counts is the one of the initiative's year.
func TestGrant_NeedsTheKeyOfTheInitiativeYear(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	f.at(time.Date(2027, 7, 10, 9, 0, 0, 0, time.UTC), tc)
	y2, k2, _ := f.openYearReal("2027/2028", false)
	k := f.newInitKeys(k2.RecoveryPublicKey)
	body := initiativeBody(y2.ID, k)
	body["expires_on"] = "2028-06-30"
	r := f.C.Post(initiativesPath, body)
	wantStatus(t, r, http.StatusCreated)
	ini := decodeInitiative(t, r)
	gb := grantBody(t, tc, k, "2027-07-10", "2028-06-30")
	wantError(t, f.C.Put(grantPath(ini.ID, tc.ID), gb), http.StatusConflict, "user_not_active")
	f.deliver(tc, y2.ID)
	decodeGrant(t, f.C.Put(grantPath(ini.ID, tc.ID), gb))
	if m := tc.C.meKeysInitiatives(); m[ini.ID] != gb["wrapped_key"] {
		t.Error("me/keys does not return the inner layer for the second year")
	}
}

func TestGrant_Validation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	for _, c := range []struct {
		field string
		value any
	}{
		{"public_key", nil}, {"public_key", b64(tc.P.PublicKey[:64])},
		{"wrapped_key", nil}, {"wrapped_key", b64(newWrappedKey(t)[:125])}, {"wrapped_key", b64(append(newWrappedKey(t), 0))},
	} {
		body := grantBody(t, tc, k, "2026-12-20", "2027-01-31")
		if c.value == nil {
			delete(body, c.field)
		} else {
			body[c.field] = c.value
		}
		wantFieldError(t, f.C.Put(grantPath(ini.ID, tc.ID), body), c.field)
	}
	// The principal's own grant.
	own := map[string]any{"public_key": b64(f.P.PublicKey), "wrapped_key": b64(wrapKey(t, k.Key, f.P.PublicKey)),
		"starts_on": "2026-12-20", "ends_on": "2027-01-31"}
	wantFieldError(t, f.C.Put(grantPath(ini.ID, f.UserID), own), "user_id")
	if g := f.mustGrantOf(ini.ID, f.UserID); g.EndsOn != ini.ExpiresOn {
		t.Errorf("own grant changed: %+v", g)
	}
	if n := countAudit(f.E.auditRows(), "grant", "created") + countAudit(f.E.auditRows(), "grant", "updated"); n != 0 {
		t.Errorf("grant audit rows = %d, want 0", n)
	}
}

func TestGrant_InitiativeState(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative(expiring("2027-01-10"))
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	f.suspend(ini.ID)
	f.grant(ini, k, tc, "2026-12-20", "2027-01-05")

	f.at(time.Date(2027, 1, 12, 9, 0, 0, 0, time.UTC), tc)
	wantError(t, f.C.Put(grantPath(ini.ID, tc.ID), grantBody(t, tc, k, "2027-01-12", "2027-01-12")),
		http.StatusConflict, "initiative_not_active")
	// Revoking works in any state.
	wantStatus(t, f.C.Post(revokeGrantPath(ini.ID, tc.ID), reasonBody("Progetto finito")), http.StatusNoContent)
	if g := f.grantOf(ini.ID, tc.ID); g != nil {
		t.Errorf("grant still listed: %+v", g)
	}
}

func TestGrantRevoke_ImmediateAndAudited(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	f.grantAll(ini, k, tc)
	wantStatus(t, tc.C.Get(iniPath(ini.ID)), http.StatusOK)

	for _, body := range []map[string]any{{}, reasonBody(" "), reasonBody(repeatStr("x", 501))} {
		wantFieldError(t, f.C.Post(revokeGrantPath(ini.ID, tc.ID), body), "reason")
	}
	const reason = "Cambio di classe del docente"
	wantStatus(t, f.C.Post(revokeGrantPath(ini.ID, tc.ID), reasonBody(reason)), http.StatusNoContent)
	if n := f.E.userRows("initiative_grant", tc.ID); n != 0 {
		t.Errorf("initiative_grant rows = %d, want 0", n)
	}
	wantError(t, tc.C.Get(iniPath(ini.ID)), http.StatusNotFound, "not_found")
	if m := tc.C.meKeysInitiatives(); len(m) != 0 {
		t.Errorf("me/keys initiatives = %v after the revocation", m)
	}
	// The account and its other keys stay.
	if k := tc.C.myKeys(); k.RegistryKey == nil || len(k.SchoolYears) != 1 {
		t.Errorf("me/keys = %+v", k)
	}

	row := f.oneAudit("grant", "revoked")
	f.wantActorPrincipal(row)
	f.wantRecordHMAC(row, ini.ID)
	f.wantAfterContains(row, reason)

	wantError(t, f.C.Post(revokeGrantPath(ini.ID, tc.ID), reasonBody("Di nuovo")), http.StatusNotFound, "not_found")
	wantError(t, f.C.Post(revokeGrantPath(newUUID(t), tc.ID), reasonBody("Prova")), http.StatusNotFound, "not_found")
	// It can be granted again: a new creation.
	f.grantAll(ini, k, tc)
	if n := countAudit(f.E.auditRows(), "grant", "created"); n != 2 {
		t.Errorf("grant/created rows = %d, want 2", n)
	}
	f.wantAuditOK()
}

func TestGrantRevoke_OwnGrantAndStepUp(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	f.grantAll(ini, k, tc)
	wantFieldError(t, f.C.Post(revokeGrantPath(ini.ID, f.UserID), reasonBody("Prova")), "user_id")
	f.mustGrantOf(ini.ID, f.UserID)

	f.E.Advance(16 * time.Minute)
	wantError(t, f.C.Post(revokeGrantPath(ini.ID, tc.ID), map[string]any{}), http.StatusUnauthorized, "step_up_required")
	f.mustGrantOf(ini.ID, tc.ID)
	// Creating, updating and reviewing need no step-up.
	f.grant(ini, k, tc, "2026-12-20", "2027-01-31")
	wantStatus(t, f.C.Post(grantsPath(ini.ID)+"/review", nil), http.StatusNoContent)
	f.C.stepUpLogin(f.P)
	wantStatus(t, f.C.Post(revokeGrantPath(ini.ID, tc.ID), reasonBody("Prova")), http.StatusNoContent)
}
