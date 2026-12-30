package apitest

// US-07: the grants of a user (fetta-3 §4.9).

import (
	"net/http"
	"slices"
	"testing"
	"time"
)

// UserGrant mirrors the UserGrant schema.
type UserGrant struct {
	Grant
	InitiativeName   string `json:"initiative_name"`
	InitiativeStatus string `json:"initiative_status"`
}

func userGrantsPath(userID, yearID string) string {
	return usersPath + "/" + userID + "/grants?school_year_id=" + yearID
}

func (f *Fixture) userGrants(userID, yearID string) []UserGrant {
	f.t.Helper()
	r := f.C.Get(userGrantsPath(userID, yearID))
	wantStatus(f.t, r, http.StatusOK)
	return decodeItems[UserGrant](f.t, r)
}

func TestUserGrants_ShapeOrderAndStates(t *testing.T) {
	t.Parallel()
	f := newFixture(t) // today 2026-12-20
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	other := f.readyTeacher("Bruno", "Abatelli")
	var want, own []UserGrant
	// Not in name order; two share the name and are ordered by id.
	for _, g := range []struct{ name, starts, ends, state string }{
		{"Musica", "2027-02-01", "2027-03-31", "scheduled"},
		{"Teatro", "2026-12-20", "2026-12-21", "ended"},
		{"Arte", "2026-12-20", "2027-01-31", "active"},
		{"Musica", "2026-12-22", "2026-12-23", "active"},
	} {
		ini, k := f.createInitiative(withField("name", g.name))
		f.grant(ini, k, tc, g.starts, g.ends)
		want = append(want, UserGrant{Grant{InitiativeID: ini.ID, UserID: tc.ID, FirstName: "Adalgisa", LastName: "Bianchini",
			Role: "teacher", StartsOn: g.starts, EndsOn: g.ends, AuthorizedBy: f.UserID, State: g.state}, g.name, "active"})
		own = append(own, UserGrant{f.mustGrantOf(ini.ID, f.UserID), g.name, "active"})
	}
	// Not the teacher's: only the other teacher's and the principal's.
	ini, k := f.createInitiative(withField("name", "Botanica"))
	f.grantAll(ini, k, other)
	own = append(own, UserGrant{f.mustGrantOf(ini.ID, f.UserID), "Botanica", "active"})
	f.suspend(want[2].InitiativeID)
	want[2].InitiativeStatus, own[2].InitiativeStatus = "suspended", "suspended"
	f.relogin(time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC))

	for _, l := range [][]UserGrant{want, own} {
		slices.SortFunc(l, func(a, b UserGrant) int {
			return slices.Compare([]string{a.InitiativeName, a.InitiativeID}, []string{b.InitiativeName, b.InitiativeID})
		})
	}
	r := f.C.Get(userGrantsPath(tc.ID, f.Year.ID))
	wantStatus(t, r, http.StatusOK)
	wantItemKeys(t, r.Body, len(want), "authorized_by", "ends_on", "first_name", "initiative_id", "initiative_name",
		"initiative_status", "key_missing", "last_name", "last_reviewed_on", "role", "starts_on", "state", "user_id")
	if got := decodeItems[UserGrant](t, r); !slices.Equal(got, want) {
		t.Errorf("teacher's grants = %+v, want %+v", got, want)
	}
	if got := f.userGrants(f.UserID, f.Year.ID); !slices.Equal(got, own) {
		t.Errorf("principal's grants = %+v, want %+v", got, own)
	}

	// last_reviewed_on is the one of the initiative's list.
	wantStatus(t, f.C.Post(grantsPath(want[0].InitiativeID)+"/review", nil), http.StatusNoContent)
	if g := f.userGrants(tc.ID, f.Year.ID)[0]; !strIs(g.LastReviewedOn, "2026-12-23") {
		t.Errorf("reviewed grant = %+v, want last_reviewed_on 2026-12-23", g)
	}
}

func TestUserGrants_EmptyLists(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	revoked := f.readyTeacher("Adalgisa", "Bianchini")
	f.grantAll(ini, k, revoked)
	wantStatus(t, f.C.Post(revokeUserPath(revoked.ID), reasonBody("Fine incarico")), http.StatusNoContent)
	for name, id := range map[string]string{
		"without grants": f.readyTeacher("Bruno", "Abatelli").ID,
		"invited":        f.invite("Carla", "Cortesi", "teacher").User.ID,
		"revoked":        revoked.ID,
	} {
		t.Run(name, func(t *testing.T) {
			r := f.C.Get(userGrantsPath(id, f.Year.ID))
			wantStatus(t, r, http.StatusOK)
			wantItemKeys(t, r.Body, 0) // [], not null
		})
	}
}

func TestUserGrants_OnlyTheRequestedYear(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative()
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	f.grantAll(ini, k, tc)
	f.relogin(time.Date(2027, 7, 10, 9, 0, 0, 0, time.UTC))
	y2, _, _ := f.openYearReal("2027/2028", false)
	// Requests under /users run the expiry check themselves (§4.2).
	if l := f.userGrants(tc.ID, y2.ID); len(l) != 0 {
		t.Errorf("grants in the second year = %+v, want none", l)
	}
	if l := f.userGrants(tc.ID, f.Year.ID); len(l) != 1 || l[0].InitiativeStatus != "expired" || l[0].State != "ended" {
		t.Errorf("grants in the first year = %+v, want one, ended, of the expired initiative", l)
	}
}

func TestUserGrants_AfterGrantRevocation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	a, ka := f.createInitiative(withField("name", "Arte"))
	b, kb := f.createInitiative(withField("name", "Botanica"))
	f.grantAll(a, ka, tc)
	f.grantAll(b, kb, tc)
	wantStatus(t, f.C.Post(revokeGrantPath(a.ID, tc.ID), reasonBody("Cambio di classe")), http.StatusNoContent)
	if l := f.userGrants(tc.ID, f.Year.ID); len(l) != 1 || l[0].InitiativeID != b.ID {
		t.Errorf("grants = %+v, want only the one not revoked", l)
	}
}

// Like the other §4.9 list: no step-up, no consultation row, no audit row.
func TestUserGrants_NoStepUpAndNoRecords(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.createInitiative()
	f.E.Advance(16 * time.Minute)
	audit := len(f.E.auditRows())
	if l := f.userGrants(f.UserID, f.Year.ID); len(l) != 1 {
		t.Errorf("grants = %+v, want 1", l)
	}
	if n := len(f.E.auditRows()); n != audit {
		t.Errorf("audit rows = %d, want still %d", n, audit)
	}
	if n := len(f.E.query("SELECT id FROM consultation")); n != 0 {
		t.Errorf("consultation rows = %d, want 0", n)
	}
}

func TestUserGrants_Errors(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	wantYearErrors(t, f.C, usersPath+"/"+tc.ID+"/grants")
	wantError(t, f.C.Get(userGrantsPath(newUUID(t), f.Year.ID)), http.StatusNotFound, "not_found")
	anon := f.E.newClient()
	for _, path := range []string{
		userGrantsPath(tc.ID, f.Year.ID), // also the teacher's own
		userGrantsPath(newUUID(t), f.Year.ID),
		userGrantsPath(tc.ID, "not-a-uuid"),
	} {
		// Session, then role, then validation and existence.
		wantError(t, anon.Get(path), http.StatusUnauthorized, "unauthenticated")
		wantError(t, tc.C.Get(path), http.StatusForbidden, "forbidden")
	}
}
