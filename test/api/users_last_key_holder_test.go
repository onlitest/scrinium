package apitest

// US-08: a revocation never removes the last usable copy of a key
// (fetta-3 §4.2 «Ultima copia di una chiave», §4.4). Only another active or
// locked principal counts as a holder: a teacher cannot hand keys over.

import (
	"net/http"
	"testing"
	"time"
)

// wantRevokeRefused makes by revoke target, expects 409 last_key_holder and
// checks that nothing changed: account, keys, grants, sessions, audit.
func (f *Fixture) wantRevokeRefused(when string, by, target *Client, targetID string) {
	f.t.Helper()
	before := map[string]int64{}
	for _, table := range userTables {
		before[table] = f.E.userRows(table, targetID)
	}
	revoked := countAudit(f.E.auditRows(), "user", "revoked")
	r := by.Post(revokeUserPath(targetID), reasonBody("Fine incarico"))
	if r.Status != http.StatusConflict || r.Err().Error.Code != "last_key_holder" {
		f.t.Fatalf("%s: revoke = %d %s, want 409 last_key_holder", when, r.Status, r.Body)
	}
	for _, table := range userTables {
		if n := f.E.userRows(table, targetID); n != before[table] {
			f.t.Errorf("%s: %s rows = %d after the refusal, want %d", when, table, n, before[table])
		}
	}
	if n := countAudit(f.E.auditRows(), "user", "revoked"); n != revoked {
		f.t.Errorf("%s: user/revoked rows = %d after the refusal, want %d", when, n, revoked)
	}
	list := by.Get(usersPath)
	wantStatus(f.t, list, http.StatusOK)
	for _, u := range decodeItems[User](f.t, list) {
		if u.ID == targetID && u.Status != "active" {
			f.t.Errorf("%s: status = %s after the refusal, want active", when, u.Status)
		}
	}
	target.session()
}

func (f *Fixture) wantRevoked(when string, by *Client, targetID string) {
	f.t.Helper()
	if r := by.Post(revokeUserPath(targetID), reasonBody("Fine incarico")); r.Status != http.StatusNoContent {
		f.t.Fatalf("%s: revoke = %d %s, want 204", when, r.Status, r.Body)
	}
	for _, table := range userTables {
		if n := f.E.userRows(table, targetID); n != 0 {
			f.t.Errorf("%s: %s rows = %d after the revocation, want 0", when, table, n)
		}
	}
}

func TestLastKeyHolder_HandOverStepByStep(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	active, ka := f.createInitiative()
	suspended, ks := f.createInitiative(withField("name", "Iniziativa sospesa"))
	f.suspend(suspended.ID)
	ds := f.newUser("Bruno", "Abatelli", "principal")

	f.wantRevokeRefused("no keys handed over", ds.C, f.C, f.UserID)
	f.deliver(ds, f.Year.ID)
	f.wantRevokeRefused("registry and year keys only", ds.C, f.C, f.UserID)
	f.grantAll(active, ka, ds)
	f.wantRevokeRefused("suspended initiative missing", ds.C, f.C, f.UserID)
	f.grantAll(suspended, ks, ds)
	f.wantRevoked("everything handed over", ds.C, f.UserID)

	wantError(t, f.C.Get("/auth/session"), http.StatusUnauthorized, "unauthenticated")
	if m := ds.C.meKeysInitiatives(); len(m) != 2 {
		t.Errorf("me/keys initiatives of the new holder = %d, want 2", len(m))
	}
	wantActor(t, f.oneAudit("user", "revoked"), ds.ID, "principal")
	if v := ds.C.verifyAudit(); v.Status != "ok" {
		t.Errorf("audit verify = %+v", v)
	}
}

func TestLastKeyHolder_ActiveInitiativeAloneBlocks(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	ds := f.readyPrincipal("Bruno", "Abatelli")
	f.wantRevokeRefused("active initiative missing", ds.C, f.C, f.UserID)
	f.grantAll(ini, k, ds)
	f.wantRevoked("handed over", ds.C, f.UserID)
}

// Without any initiative the registry key and the year key are enough.
func TestLastKeyHolder_RegistryAndYearKeys(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ds := f.newUser("Bruno", "Abatelli", "principal")
	f.wantRevokeRefused("no keys", ds.C, f.C, f.UserID)
	// The holder may be a principal other than the revoking one.
	f.readyPrincipal("Carla", "Cortesi")
	f.wantRevoked("a third principal holds the keys", ds.C, f.UserID)
}

// A teacher with every key and grant is not a remaining holder.
func TestLastKeyHolder_TeachersDoNotCount(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ds := f.newUser("Bruno", "Abatelli", "principal")
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	f.wantRevokeRefused("a teacher holds the registry and year keys", ds.C, f.C, f.UserID)

	ini, k := f.createInitiative()
	f.grantAll(ini, k, tc)
	f.wantRevokeRefused("a teacher holds everything", ds.C, f.C, f.UserID)
	f.deliver(ds, f.Year.ID)
	f.wantRevokeRefused("only a teacher shares the initiative", ds.C, f.C, f.UserID)

	// The teacher can be revoked: the first principal keeps the keys.
	f.wantRevoked("the teacher", ds.C, tc.ID)
	f.grantAll(ini, k, ds)
	f.wantRevoked("a principal holds everything", ds.C, f.UserID)
}

func TestLastKeyHolder_EveryOpenYearCounts(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ds := f.readyPrincipal("Bruno", "Abatelli")
	f.at(time.Date(2027, 7, 10, 9, 0, 0, 0, time.UTC), ds)
	y2, _, _ := f.openYearReal("2027/2028", false)
	f.wantRevokeRefused("second year missing", ds.C, f.C, f.UserID)
	f.deliver(ds, y2.ID)
	f.wantRevoked("both years handed over", ds.C, f.UserID)
}

func TestLastKeyHolder_ExpiredInitiativeDoesNotBlock(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, _ := f.createInitiative(expiring("2027-01-10"))
	ds := f.readyPrincipal("Bruno", "Abatelli")
	f.wantRevokeRefused("before the expiry", ds.C, f.C, f.UserID)
	f.at(time.Date(2027, 1, 12, 9, 0, 0, 0, time.UTC), ds)
	// The revocation is the first request since: it runs the expiry check
	// itself (fetta-3 §4.2).
	if n := countAudit(f.E.auditRows(), "initiative", "expired"); n != 0 {
		t.Fatalf("initiative/expired rows = %d before any request, want 0", n)
	}
	f.wantRevoked("after the expiry", ds.C, f.UserID)
	f.wantRecordHMAC(f.oneAudit("initiative", "expired"), ini.ID)
}

func TestLastKeyHolder_InvitedAndRevokedUsersDoNotCount(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	ds := f.newUser("Bruno", "Abatelli", "principal")
	f.invite("Carla", "Cortesi", "principal")
	former := f.readyPrincipal("Adalgisa", "Bianchini")
	f.grantAll(ini, k, former)
	f.wantRevoked("the other holder", f.C, former.ID)
	f.wantRevokeRefused("only an invited and a revoked user besides", ds.C, f.C, f.UserID)
}

func TestLastKeyHolder_LockedHolderCounts(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	ds := f.newUser("Bruno", "Abatelli", "principal")
	holder := f.readyPrincipal("Adalgisa", "Bianchini")
	f.grantAll(ini, k, holder)
	f.E.lockByLogin(holder.P)
	if u := f.user(holder.ID); u.Status != "locked" {
		t.Fatalf("status = %s, want locked", u.Status)
	}
	f.wantRevoked("the other holder is locked", ds.C, f.UserID)
}

// Only what the revoked user holds counts, whatever others are missing.
func TestLastKeyHolder_OnlyTheTargetsKeysCount(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.createInitiative() // only the first principal holds this key
	ds := f.readyPrincipal("Bruno", "Abatelli")

	// The second principal is the only holder of an initiative of its own.
	k := f.newInitKeys(f.YearKeys.RecoveryPublicKey)
	k.WrappedUser = wrapKey(t, k.Key, ds.P.PublicKey)
	r := ds.C.Post(initiativesPath, initiativeBody(f.Year.ID, k))
	wantStatus(t, r, http.StatusCreated)
	own := decodeInitiative(t, r)
	f.wantRevokeRefused("own initiative", f.C, ds.C, ds.ID)

	body := map[string]any{"public_key": b64(f.P.PublicKey), "wrapped_key": b64(wrapKey(t, k.Key, f.P.PublicKey)),
		"starts_on": f.today(), "ends_on": own.ExpiresOn}
	wantStatus(t, ds.C.Put(grantPath(own.ID, f.UserID), body), http.StatusOK)
	f.wantRevoked("own initiative handed over", f.C, ds.ID)
}

func TestLastKeyHolder_OrderOfChecks(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.createInitiative()
	// The last holder revoking itself.
	wantError(t, f.C.Post(revokeUserPath(f.UserID), reasonBody("Prova")), http.StatusConflict, "cannot_revoke_self")
	ds := f.newUser("Bruno", "Abatelli", "principal")
	wantFieldError(t, ds.C.Post(revokeUserPath(f.UserID), reasonBody(" ")), "reason")
	f.E.Advance(16 * time.Minute)
	wantError(t, ds.C.Post(revokeUserPath(f.UserID), reasonBody("Prova")), http.StatusUnauthorized, "step_up_required")
}

// The same rule for a single grant.
func TestLastKeyHolder_OnlyGrantOfAnInitiative(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative(expiring("2027-01-10"))
	ds := f.readyPrincipal("Bruno", "Abatelli")
	tc := f.readyTeacher("Adalgisa", "Bianchini")

	refused := func(when string, by *Client, userID string) {
		t.Helper()
		revoked := countAudit(f.E.auditRows(), "grant", "revoked")
		r := by.Post(revokeGrantPath(ini.ID, userID), reasonBody("Fine incarico"))
		if r.Status != http.StatusConflict || r.Err().Error.Code != "last_key_holder" {
			t.Fatalf("%s: revoke = %d %s, want 409 last_key_holder", when, r.Status, r.Body)
		}
		if n := f.E.userRows("initiative_grant", userID); n != 1 {
			t.Errorf("%s: initiative_grant rows = %d after the refusal, want 1", when, n)
		}
		if n := countAudit(f.E.auditRows(), "grant", "revoked"); n != revoked {
			t.Errorf("%s: grant/revoked rows = %d after the refusal, want %d", when, n, revoked)
		}
	}
	refused("only grant", ds.C, f.UserID)
	f.grantAll(ini, k, tc)
	refused("only a teacher besides", ds.C, f.UserID)
	f.suspend(ini.ID)
	refused("suspended", ds.C, f.UserID)
	f.resume(ini.ID)

	// With another principal's grant the first one can go; then that is the
	// last one, and the teacher's can still be revoked.
	f.grantAll(ini, k, ds)
	wantStatus(t, ds.C.Post(revokeGrantPath(ini.ID, f.UserID), reasonBody("Passaggio di consegne")), http.StatusNoContent)
	refused("second principal's grant", f.C, ds.ID)
	wantStatus(t, f.C.Post(revokeGrantPath(ini.ID, tc.ID), reasonBody("Fine incarico")), http.StatusNoContent)

	// An expired initiative does not hold the grant back.
	f.at(time.Date(2027, 1, 12, 9, 0, 0, 0, time.UTC))
	wantStatus(t, f.C.Post(revokeGrantPath(ini.ID, ds.ID), reasonBody("Progetto finito")), http.StatusNoContent)
	if n := f.E.userRows("initiative_grant", ds.ID); n != 0 {
		t.Errorf("initiative_grant rows = %d, want 0", n)
	}
}
