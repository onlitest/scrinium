package apitest

// US-19: automatic expiry and notices (fetta-2 §4.4).

import (
	"net/http"
	"sort"
	"testing"
	"time"
)

func TestInitiativeExpiry_LazyCheckUsesRomeDateAndIsIdempotent(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, ka := f.createInitiative(expiring("2027-01-10"))
	b, kb := f.createInitiative(withField("name", "Iniziativa di controllo"), expiring("2027-06-30"))
	students := f.newStudents(3)
	sa := f.generate(a, ka, students...)
	sb := f.generate(b, kb, students[0])
	f.revoke(sa[2].ID, "Credenziale compromessa")

	// 22:30 UTC on 10 January = 23:30 in Rome: still the last valid day.
	f.relogin(time.Date(2027, 1, 10, 22, 30, 0, 0, time.UTC))
	if got := f.getInitiative(a.ID); got.Status != "active" {
		t.Fatalf("on the expiry day status = %s, want active", got.Status)
	}
	if n := countAudit(f.E.auditRows(), "initiative", "expired"); n != 0 {
		t.Fatalf("initiative/expired rows = %d on the expiry day", n)
	}

	// 23:30 UTC on 10 January = 00:30 on 11 January in Rome.
	f.relogin(time.Date(2027, 1, 10, 23, 30, 0, 0, time.UTC))
	got := f.getInitiative(a.ID)
	if got.Status != "expired" {
		t.Fatalf("status = %s, want expired", got.Status)
	}
	wantCounts(t, got, 0, 0, 1, 2)
	want := map[string]string{sa[0].ID: "expired", sa[1].ID: "expired", sa[2].ID: "revoked"}
	for _, it := range f.listCredentials(a.ID) {
		if want[it.ID] != it.Status {
			t.Errorf("credential %s = %s, want %s", it.ID, it.Status, want[it.ID])
		}
	}
	if gb := f.getInitiative(b.ID); gb.Status != "active" {
		t.Errorf("other initiative status = %s, want active", gb.Status)
	}
	if s := f.credStatus(b.ID, sb[0].ID); s != "active" {
		t.Errorf("credential of the other initiative = %s, want active", s)
	}

	check := func(when string) {
		t.Helper()
		rows := auditRowsFor(f.E.auditRows(), "initiative", "expired")
		if len(rows) != 1 {
			t.Fatalf("%s: initiative/expired rows = %d, want 1", when, len(rows))
		}
		if rows[0].ActorID != nil {
			t.Errorf("%s: initiative/expired actor_id = %q, want NULL", when, *rows[0].ActorID)
		}
		f.wantRecordHMAC(&rows[0], a.ID)
	}
	check("first check")
	// Repeated requests and a restart do not expire it again.
	f.listInitiatives(f.Year.ID)
	f.notices()
	f.listCredentials(a.ID)
	check("after more requests")
	f.E.Restart()
	f.C.login(f.P, "/")
	f.getInitiative(a.ID)
	check("after restart")
	if v := f.C.verifyAudit(); v.Status != "ok" {
		t.Errorf("audit verify = %+v", v)
	}
}

func TestInitiativeExpiry_RunsAtStartup(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, ka := f.createInitiative(expiring("2027-01-10"))
	b, _ := f.createInitiative(expiring("2027-01-20"))
	f.generate(a, ka, f.newStudents(1)...)
	f.E.Stop()
	f.E.SetTime(time.Date(2027, 2, 1, 9, 0, 0, 0, time.UTC))
	f.E.Start()
	// No request has been made yet.
	rows := auditRowsFor(f.E.auditRows(), "initiative", "expired")
	if len(rows) != 2 {
		t.Fatalf("initiative/expired rows after startup = %d, want 2 (one per initiative)", len(rows))
	}
	for _, r := range rows {
		if r.ActorID != nil || r.ActorRole != nil {
			t.Errorf("seq %d: actor %v role %v, want NULL", r.Seq, r.ActorID, r.ActorRole)
		}
	}
	f.C.login(f.P, "/")
	ga := f.getInitiative(a.ID)
	if ga.Status != "expired" || f.getInitiative(b.ID).Status != "expired" {
		t.Errorf("statuses after startup check: %s", ga.Status)
	}
	wantCounts(t, ga, 0, 0, 0, 1)
	if n := countAudit(f.E.auditRows(), "initiative", "expired"); n != 2 {
		t.Errorf("initiative/expired rows = %d, want still 2", n)
	}
}

func TestInitiativeExpiry_CredentialsRouteRunsTheCheck(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, ka := f.createInitiative(expiring("2027-01-10"))
	sa := f.generate(a, ka, f.newStudents(1)...)
	f.relogin(time.Date(2027, 1, 12, 9, 0, 0, 0, time.UTC))
	// The first request after the clock change is under /api/v1/credentials:
	// the credential is already expired when the revocation is evaluated.
	wantError(t, f.C.Post(credPath(sa[0].ID)+"/revoke", map[string]any{"reason": "Fine progetto"}),
		http.StatusConflict, "invalid_transition")
	if n := countAudit(f.E.auditRows(), "initiative", "expired"); n != 1 {
		t.Errorf("initiative/expired rows = %d, want 1", n)
	}
	if s := f.credStatus(a.ID, sa[0].ID); s != "expired" {
		t.Errorf("credential = %s, want expired", s)
	}
}

func TestInitiativeExpiry_SuspendedInitiativeExpiresToo(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, ka := f.createInitiative(expiring("2027-01-10"))
	students := f.newStudents(3)
	sa := f.generate(a, ka, students[0], students[1])
	f.revoke(sa[1].ID, "Uscita dal progetto")
	f.suspend(a.ID)
	f.relogin(time.Date(2027, 1, 15, 9, 0, 0, 0, time.UTC))
	got := f.getInitiative(a.ID)
	if got.Status != "expired" {
		t.Fatalf("status = %s, want expired", got.Status)
	}
	wantCounts(t, got, 0, 0, 1, 1)
	// Nothing works on an expired initiative.
	wantError(t, f.C.Post(iniPath(a.ID)+"/resume", nil), http.StatusConflict, "invalid_transition")
	wantError(t, f.C.Post(iniPath(a.ID)+"/suspend", nil), http.StatusConflict, "invalid_transition")
	item, _ := ka.credInput(t, students[2].ID, true)
	wantError(t, f.C.Post(credsPath(a.ID), credBody(item)), http.StatusConflict, "initiative_not_active")
	wantError(t, f.C.Post(exportPath(a.ID), map[string]any{"reason": "audit"}), http.StatusConflict, "initiative_not_active")
	wantError(t, f.C.Post(printPath(a.ID), map[string]any{"credential_ids": []string{sa[0].ID}}), http.StatusConflict, "initiative_not_active")
	wantError(t, f.C.Post(credPath(sa[0].ID)+"/revoke", map[string]any{"reason": "Prova"}), http.StatusConflict, "invalid_transition")
	wantError(t, f.C.Post(credPath(sa[1].ID)+"/revoke", map[string]any{"reason": "Prova"}), http.StatusConflict, "invalid_transition")
	if s := f.credStatus(a.ID, sa[1].ID); s != "revoked" {
		t.Errorf("revoked credential = %s, want revoked", s)
	}
}

func TestInitiativeNotices_ExpiringWithin30Days(t *testing.T) {
	t.Parallel()
	f := newFixture(t) // today 2026-12-20
	t0, _ := f.createInitiative(withField("name", "Scade oggi"), expiring("2026-12-20"))
	t30, _ := f.createInitiative(withField("name", "Scade tra 30 giorni"), expiring("2027-01-19"))
	f.createInitiative(withField("name", "Scade tra 31 giorni"), expiring("2027-01-20"))
	s, _ := f.createInitiative(withField("name", "Sospesa in scadenza"), expiring("2027-01-05"))
	f.suspend(s.ID)

	n := f.notices()
	if n.Expired == nil || len(n.Expired) != 0 {
		t.Errorf("expired = %+v, want an empty array", n.Expired)
	}
	if len(n.Expiring) != 2 {
		t.Fatalf("expiring = %+v, want 2 items", n.Expiring)
	}
	want := map[string]struct {
		name, date string
		days       int
	}{
		t0.ID:  {"Scade oggi", "2026-12-20", 0},
		t30.ID: {"Scade tra 30 giorni", "2027-01-19", 30},
	}
	for _, it := range n.Expiring {
		w, ok := want[it.ID]
		if !ok {
			t.Errorf("unexpected expiring item %+v", it)
			continue
		}
		if it.Name != w.name || it.ExpiresOn != w.date || it.DaysLeft != w.days {
			t.Errorf("expiring item = %+v, want %+v", it, w)
		}
	}
}

func TestInitiativeNotices_ExpiredUntilAcknowledged(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	e1, _ := f.createInitiative(withField("name", "Prima scaduta"), expiring("2026-12-25"))
	e2, _ := f.createInitiative(withField("name", "Seconda scaduta"), expiring("2026-12-28"))
	e3, _ := f.createInitiative(withField("name", "Terza scaduta"), expiring("2027-01-03"))
	f.createInitiative(withField("name", "Ancora valida"), expiring("2027-06-30"))

	f.relogin(time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC))
	n := f.notices()
	var got []string
	for _, it := range n.Expired {
		got = append(got, it.ID)
		switch it.ID {
		case e1.ID:
			if it.Name != "Prima scaduta" || it.ExpiresOn != "2026-12-25" {
				t.Errorf("expired item = %+v", it)
			}
		case e2.ID:
			if it.Name != "Seconda scaduta" || it.ExpiresOn != "2026-12-28" {
				t.Errorf("expired item = %+v", it)
			}
		}
	}
	sort.Strings(got)
	want := []string{e1.ID, e2.ID}
	sort.Strings(want)
	if !equalStrings(got, want) {
		t.Fatalf("expired = %v, want %v", got, want)
	}
	// e3 expires in 5 days.
	if len(n.Expiring) != 1 || n.Expiring[0].ID != e3.ID || n.Expiring[0].DaysLeft != 5 {
		t.Errorf("expiring = %+v, want e3 with 5 days left", n.Expiring)
	}

	wantStatus(t, f.C.Post(initiativesPath+"/notices/ack", nil), http.StatusNoContent)
	if n := f.notices(); len(n.Expired) != 0 {
		t.Errorf("expired after ack = %+v, want empty", n.Expired)
	}
	if !f.getInitiative(e1.ID).ExpiryAcknowledged || !f.getInitiative(e2.ID).ExpiryAcknowledged {
		t.Error("expiry_acknowledged not set by ack")
	}
	if f.getInitiative(e3.ID).ExpiryAcknowledged {
		t.Error("ack set expiry_acknowledged on an initiative that was not expired")
	}

	// A later expiry shows up again, alone.
	f.relogin(time.Date(2027, 1, 5, 10, 0, 0, 0, time.UTC))
	n = f.notices()
	if len(n.Expired) != 1 || n.Expired[0].ID != e3.ID {
		t.Errorf("expired = %+v, want only e3", n.Expired)
	}
	// Ack is idempotent.
	wantStatus(t, f.C.Post(initiativesPath+"/notices/ack", nil), http.StatusNoContent)
	wantStatus(t, f.C.Post(initiativesPath+"/notices/ack", nil), http.StatusNoContent)
	if n := f.notices(); len(n.Expired) != 0 {
		t.Errorf("expired after second ack = %+v", n.Expired)
	}
}
