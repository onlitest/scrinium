package apitest

// US-08: after a revocation the app suggests rotating the keys that the user
// had (fetta-4 §6 «Avvisi»).

import (
	"net/http"
	"os"
	"testing"
	"time"
)

// removeDir deletes a folder, as if its drive had been unplugged.
func removeDir(t *testing.T, dir string) {
	t.Helper()
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
}

// wantSuggested checks the last names suggested for the registry (key "") and
// for each initiative, in any order. Initiatives not in want have none.
func wantSuggested(t *testing.T, when string, l keyList, want map[string][]string) {
	t.Helper()
	check := func(what string, got []revokedHolder, want []string) {
		t.Helper()
		left := map[string]int{}
		for _, h := range got {
			left[h.LastName]++
		}
		for _, n := range want {
			left[n]--
		}
		for n, c := range left {
			if c != 0 {
				t.Errorf("%s: %s suggested_by = %+v, want %v (%s)", when, what, got, want, n)
				return
			}
		}
	}
	check("registry", l.Registry.SuggestedBy, want[""])
	for _, i := range l.Initiatives {
		check(i.Name, i.SuggestedBy, want[i.ID])
	}
}

func TestUS08_RevocationSuggestsRotationUntilItIsDone(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	i1, k1 := f.createInitiative()
	i2, k2 := f.createInitiative(withField("name", "Seconda iniziativa"))
	tc := f.holder("Adalgisa", "Bianchini", "teacher")
	f.grantAll(i1, k1, tc)
	wantSuggested(t, "at first", f.C.keyList(), nil)

	wantStatus(t, f.C.Post(revokeUserPath(tc.ID), reasonBody("Fine incarico")), http.StatusNoContent)
	l := f.C.keyList()
	wantSuggested(t, "after the revocation", l, map[string][]string{"": {"Bianchini"}, i1.ID: {"Bianchini"}})
	if h := l.Registry.SuggestedBy; len(h) == 1 && (h[0].FirstName != "Adalgisa" || absDur(h[0].RevokedAt.Sub(f.E.Now())) > time.Second) {
		t.Errorf("suggested_by = %+v, want Adalgisa now", h[0])
	}

	// Each rotation clears the notices of its own key.
	f.rotateInitiative(i2.ID, k2)
	wantSuggested(t, "other initiative rotated", f.C.keyList(), map[string][]string{"": {"Bianchini"}, i1.ID: {"Bianchini"}})
	f.rotateRegistry()
	wantSuggested(t, "registry rotated", f.C.keyList(), map[string][]string{i1.ID: {"Bianchini"}})
	f.rotateInitiative(i1.ID, k1)
	wantSuggested(t, "everything rotated", f.C.keyList(), nil)
	if n := asInt(f.E.query("SELECT COUNT(*) FROM rotation_notice")[0][0]); n != 0 {
		t.Errorf("rotation_notice rows = %d, want 0", n)
	}
}

func TestUS08_RevokedGrantSuggestsOnlyThatInitiative(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	i1, k1 := f.createInitiative()
	f.createInitiative(withField("name", "Seconda iniziativa"))
	tc := f.holder("Adalgisa", "Bianchini", "teacher")
	f.grantAll(i1, k1, tc)
	wantStatus(t, f.C.Post(revokeGrantPath(i1.ID, tc.ID), reasonBody("Cambio di classe")), http.StatusNoContent)
	wantSuggested(t, "grant revoked", f.C.keyList(), map[string][]string{i1.ID: {"Bianchini"}})
	// The later revocation of the account adds the registry, not the
	// initiative again.
	wantStatus(t, f.C.Post(revokeUserPath(tc.ID), reasonBody("Fine incarico")), http.StatusNoContent)
	wantSuggested(t, "account revoked", f.C.keyList(), map[string][]string{"": {"Bianchini"}, i1.ID: {"Bianchini"}})
}

func TestUS08_NoSuggestionForUsersWithoutKeys(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	f.createInitiative()
	active := f.newTeacher("Adalgisa", "Bianchini")
	invited := f.invite("Bruno", "Abatelli", "teacher")
	for _, id := range []string{active.ID, invited.User.ID} {
		wantStatus(t, f.C.Post(revokeUserPath(id), reasonBody("Prova")), http.StatusNoContent)
	}
	wantSuggested(t, "no keys", f.C.keyList(), nil)
}
