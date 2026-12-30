package apitest

// US-07: the initiative's expiry limits the grants, and grants are reviewed
// every 90 days (fetta-3 §4.4).

import (
	"net/http"
	"testing"
	"time"
)

func TestGrantExpiry_ShorteningTheInitiativeClampsGrants(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative() // expires 2027-06-30
	long := f.readyTeacher("Adalgisa", "Bianchini")
	short := f.readyTeacher("Bruno", "Abatelli")
	f.grant(ini, k, long, "2026-12-20", "2027-06-30")
	f.grant(ini, k, short, "2026-12-20", "2027-01-31")

	setExpiry := func(date string) {
		t.Helper()
		body := updateBody(ini)
		body["expires_on"] = date
		wantStatus(t, f.C.Put(iniPath(ini.ID), body), http.StatusOK)
	}
	wantEnds := func(when, l, s, principal string) {
		t.Helper()
		for id, want := range map[string]string{long.ID: l, short.ID: s, f.UserID: principal} {
			if g := f.mustGrantOf(ini.ID, id); g.EndsOn != want {
				t.Errorf("%s: ends_on of %s = %s, want %s", when, g.LastName, g.EndsOn, want)
			}
		}
	}
	setExpiry("2027-03-31")
	wantEnds("after shortening", "2027-03-31", "2027-01-31", "2027-03-31")
	setExpiry("2027-05-31")
	wantEnds("after extending", "2027-03-31", "2027-01-31", "2027-03-31")
	// The new limit for later changes is the current expiry.
	if g := f.grant(ini, k, long, "2026-12-20", "2027-05-31"); g.EndsOn != "2027-05-31" {
		t.Errorf("grant = %+v", g)
	}
	wantFieldError(t, f.C.Put(grantPath(ini.ID, long.ID), grantBody(t, long, k, "2026-12-20", "2027-06-01")), "ends_on")
}

// The creator's grant ends with the old expiry, but for a principal the dates
// do not count.
func TestGrantExpiry_PrincipalKeepsAccessAfterEndsOn(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative(expiring("2027-01-10"))
	s := f.generate(ini, k, f.newStudents(1)...)
	body := updateBody(ini)
	body["expires_on"] = "2027-06-30"
	wantStatus(t, f.C.Put(iniPath(ini.ID), body), http.StatusOK)
	f.relogin(time.Date(2027, 2, 1, 9, 0, 0, 0, time.UTC))
	if g := f.mustGrantOf(ini.ID, f.UserID); g.EndsOn != "2027-01-10" || g.State != "ended" {
		t.Errorf("creator's grant = %+v, want ended on 2027-01-10", g)
	}
	if m := f.C.meKeysInitiatives(); m[ini.ID] == "" {
		t.Error("me/keys of the principal lacks the initiative")
	}
	f.C.lookupOK(pseudonymBody("audit", lookupEntry(ini.ID, s[0].Index)))
}

func (f *Fixture) review(iniID string) {
	f.t.Helper()
	wantStatus(f.t, f.C.Post(grantsPath(iniID)+"/review", nil), http.StatusNoContent)
}

// wantReviewDue checks reviews_due: "" means that the list is empty,
// otherwise it contains only ini with that due_since.
func (f *Fixture) wantReviewDue(when string, ini Initiative, dueSince string) {
	f.t.Helper()
	n := f.notices()
	if n.ReviewsDue == nil {
		f.t.Fatalf("%s: reviews_due is missing or null", when)
	}
	if dueSince == "" {
		if len(n.ReviewsDue) != 0 {
			f.t.Errorf("%s: reviews_due = %+v, want empty", when, n.ReviewsDue)
		}
		return
	}
	if len(n.ReviewsDue) != 1 || n.ReviewsDue[0].ID != ini.ID || n.ReviewsDue[0].Name != ini.Name || n.ReviewsDue[0].DueSince != dueSince {
		f.t.Errorf("%s: reviews_due = %+v, want %s due since %s", when, n.ReviewsDue, ini.ID, dueSince)
	}
}

func TestGrantReview_DueAfter90Days(t *testing.T) {
	t.Parallel()
	f := newFixture(t) // today 2026-12-20
	ini, k := f.createInitiative(expiring("2027-08-31"))
	// Only the principal's grant: never due.
	alone, _ := f.createInitiative(withField("name", "Senza docenti"), expiring("2027-08-31"))
	tc := f.readyTeacher("Adalgisa", "Bianchini")
	f.grantAll(ini, k, tc)
	f.wantReviewDue("at the start", ini, "")

	f.relogin(time.Date(2027, 3, 19, 10, 0, 0, 0, time.UTC)) // 89 days
	f.wantReviewDue("after 89 days", ini, "")
	f.relogin(time.Date(2027, 3, 20, 10, 0, 0, 0, time.UTC)) // 90 days
	f.wantReviewDue("after 90 days", ini, "2027-03-20")
	f.relogin(time.Date(2027, 3, 25, 10, 0, 0, 0, time.UTC))
	f.wantReviewDue("after 95 days", ini, "2027-03-20")

	// Suspended initiatives are not reported.
	f.suspend(ini.ID)
	f.wantReviewDue("suspended", ini, "")
	f.resume(ini.ID)
	f.wantReviewDue("resumed", ini, "2027-03-20")

	// The notices' ack is about expiry only.
	wantStatus(t, f.C.Post(initiativesPath+"/notices/ack", nil), http.StatusNoContent)
	f.wantReviewDue("after notices/ack", ini, "2027-03-20")

	own := f.mustGrantOf(ini.ID, f.UserID).LastReviewedOn
	f.review(ini.ID)
	f.wantReviewDue("after the review", ini, "")
	if g := f.mustGrantOf(ini.ID, tc.ID); !strIs(g.LastReviewedOn, "2027-03-25") {
		t.Errorf("grant after the review = %+v", g)
	}
	if g := f.mustGrantOf(ini.ID, f.UserID); (g.LastReviewedOn == nil) != (own == nil) || (own != nil && *own != *g.LastReviewedOn) {
		t.Errorf("the review touched the principal's grant: %+v", g)
	}
	row := f.oneAudit("grant", "reviewed")
	f.wantActorPrincipal(row)
	f.wantRecordHMAC(row, ini.ID)

	// 25 March + 90 days = 23 June.
	f.relogin(time.Date(2027, 6, 22, 10, 0, 0, 0, time.UTC))
	f.wantReviewDue("89 days after the review", ini, "")
	f.relogin(time.Date(2027, 6, 23, 10, 0, 0, 0, time.UTC))
	f.wantReviewDue("90 days after the review", ini, "2027-06-23")

	f.review(alone.ID) // nothing to review: still 204
	wantError(t, f.C.Post(grantsPath(newUUID(t))+"/review", nil), http.StatusNotFound, "not_found")
}

func TestGrantReview_OldestActiveGrantCounts(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ini, k := f.createInitiative(expiring("2027-08-31"))
	ended := f.readyTeacher("Carla", "Cortesi")
	first := f.readyTeacher("Adalgisa", "Bianchini")
	second := f.readyTeacher("Bruno", "Abatelli")
	f.grant(ini, k, ended, "2026-12-20", "2027-01-31")
	f.grant(ini, k, first, "2027-01-04", "2027-08-31")
	f.grant(ini, k, second, "2027-01-10", "2027-08-31")

	// 90 days after the ended grant started: it does not count.
	f.relogin(time.Date(2027, 3, 21, 10, 0, 0, 0, time.UTC))
	f.wantReviewDue("only the ended grant is old", ini, "")
	// 4 January + 90 days = 4 April; 10 January + 90 days = 10 April.
	f.relogin(time.Date(2027, 4, 12, 10, 0, 0, 0, time.UTC))
	f.wantReviewDue("both due", ini, "2027-04-04")
	wantStatus(t, f.C.Post(revokeGrantPath(ini.ID, first.ID), reasonBody("Fine incarico")), http.StatusNoContent)
	f.wantReviewDue("the oldest was revoked", ini, "2027-04-10")
	// Changing the period is not a review.
	f.grant(ini, k, second, "2027-01-10", "2027-07-31")
	f.wantReviewDue("after an update", ini, "2027-04-10")
	wantStatus(t, f.C.Post(revokeUserPath(second.ID), reasonBody("Fine incarico")), http.StatusNoContent)
	f.wantReviewDue("the last teacher was revoked", ini, "")
}
