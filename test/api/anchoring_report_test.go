package apitest

// US-31 and US-36: the proof in the deletion report (fetta-7 §4.5).

import (
	"testing"
	"time"
)

const (
	proofWaiting = "In attesa: Scrinium invia l'impronta del registro una volta al giorno. " +
		"Scarica di nuovo il verbale tra qualche giorno."
	proofOff = "Non disponibile: l'ancoraggio è disattivato."
)

// wantProof downloads the only deletion report and checks its proof line.
func (f *anchorFixture) wantProof(when, want string) {
	f.t.Helper()
	d := f.C.getPDF(reportPDFPath(f.C.reports()[0].ID), yearReportName)
	wantSection(f.t, d.sections(hProof), hProof, want)
	for _, other := range []string{"In attesa:", "Inviata il", "Confermata nel", "Non disponibile"} {
		if want[:9] != other[:9] {
			d.lacks(other)
		}
	}
	if f.t.Failed() {
		f.t.Fatalf("the proof line is wrong: %s", when)
	}
}

func TestUS31_ProofInTheDeletionReport(t *testing.T) {
	t.Parallel()
	f := newAnchorFixture(t)
	// An anchor made before the closing does not cover it.
	f.confirmed(900001, blockTime)
	f.nextDay()
	f.closeYear(f.First, nil)
	closed := f.oneAuditRow("school_year", "closed")
	f.wantProof("before the next anchor", proofWaiting)

	f.Cal.set("offline")
	f.E.Restart()
	f.E.waitStatuses("confirmed", "queued")
	f.wantProof("in the queue", proofWaiting)
	f.C.setAnchoring(false)
	f.wantProof("in the queue, turned off", proofOff)

	f.Cal.set("")
	f.C.setAnchoring(true)
	f.E.waitStatuses("confirmed", "submitted")
	seq := f.C.anchors()[0].Seq
	if seq < closed {
		t.Fatalf("anchor at seq %d, the report cites %d", seq, closed)
	}
	covers := " Copre il registro fino alla riga n. " + itoa(seq) + "."
	sent := "Inviata il 21/12/2026, in attesa di conferma." + covers
	f.wantProof("submitted", sent)

	// A later anchor does not take its place.
	f.relogin(time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC))
	f.E.Restart()
	f.E.waitStatuses("confirmed", "submitted", "submitted")
	f.wantProof("submitted, with a later anchor", sent)

	f.Cal.mine(900050, blockTime)
	f.E.Restart()
	f.E.waitStatuses("confirmed", "confirmed", "confirmed")
	confirmed := "Confermata nel blocco Bitcoin n. 900050." + covers
	f.wantProof("confirmed", confirmed)
	f.C.setAnchoring(false)
	f.wantProof("confirmed, turned off", confirmed)
}

func TestUS31_DeletionReportWithTheAnchoringOff(t *testing.T) {
	t.Parallel()
	f := newAnchorFixture(t)
	f.E.Restart()
	f.E.waitStatuses("submitted")
	f.C.setAnchoring(false)
	f.closeYear(f.First, nil)
	f.wantProof("turned off", proofOff)
}

// oneAuditRow is the seq of the only row with entity/action.
func (f *anchorFixture) oneAuditRow(entity, action string) int64 {
	f.t.Helper()
	return f.oneAudit(entity, action).Seq
}
