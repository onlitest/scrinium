package apitest

// US-17: the data and the PDF of the authorization report (fetta-5 §6).

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

var authReportName = regexp.MustCompile(`^verbale-autorizzazione-.+\.pdf$`)

func authorizationBody(notes, opinion string, reviewOn any) map[string]any {
	return map[string]any{"training_notes": notes, "dpo_opinion": opinion, "review_on": reviewOn}
}

func schoolBody(dpo, training string) map[string]any {
	return map[string]any{"dpo": dpo, "training_info": training}
}

type schoolProfile struct {
	Code         string `json:"code"`
	Name         string `json:"name"`
	DPO          string `json:"dpo"`
	TrainingInfo string `json:"training_info"`
}

type authorizationData struct {
	TrainingNotes string  `json:"training_notes"`
	DPOOpinion    string  `json:"dpo_opinion"`
	ReviewOn      *string `json:"review_on"`
}

const (
	dpoText      = "Avv. Ildebranda Perlini, dpo@example.org"
	trainingText = "Circolare e incontro con le famiglie"
	notesText    = "Incontro del 12 gennaio con i docenti"
	opinionText  = "Parere favorevole, prot. 77/B"
)

func TestUS17_SchoolProfile(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	read := func(r *Response) schoolProfile {
		t.Helper()
		wantStatus(t, r, http.StatusOK)
		for _, k := range []string{"code", "name", "dpo", "training_info"} {
			if _, ok := jsonKeys(t, r.Body)[k]; !ok {
				t.Errorf("school lacks %q: %s", k, r.Body)
			}
		}
		var p schoolProfile
		r.JSON(t, &p)
		return p
	}
	if p := read(f.C.Get(schoolPath)); p != (schoolProfile{schoolCode, schoolName, "", ""}) {
		t.Errorf("school = %+v, want empty texts", p)
	}
	want := schoolProfile{schoolCode, schoolName, dpoText, repeatStr("è", 1000)}
	if p := read(f.C.Put(schoolPath, schoolBody(want.DPO, want.TrainingInfo))); p != want {
		t.Errorf("updated school = %+v", p)
	}
	if p := read(f.C.Get(schoolPath)); p != want {
		t.Errorf("school = %+v", p)
	}
	row := f.oneAudit("school", "updated")
	wantActor(t, row, f.UserID, "principal")
	if !row.AfterNull && strings.Contains(f.afterData(row), "Perlini") {
		t.Error("school/updated contains the text")
	}
	wantFieldError(t, f.C.Put(schoolPath, schoolBody(repeatStr("x", 1001), "")), "dpo")
	wantFieldError(t, f.C.Put(schoolPath, schoolBody("", repeatStr("x", 1001))), "training_info")
	if p := read(f.C.Get(schoolPath)); p != want {
		t.Errorf("school after refused updates = %+v", p)
	}
	if p := read(f.C.Put(schoolPath, schoolBody("", ""))); p.DPO != "" || p.TrainingInfo != "" {
		t.Errorf("emptied school = %+v", p)
	}
	f.wantAuditOK()
}

func TestUS17_AuthorizationData(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	ini := f.inYear(f.First, "Tutor di matematica", "2027-01-10", nil)
	other := f.inYear(f.First, "Biblioteca", "2027-06-30", nil)
	path := authorizationPath(ini.ID)
	read := func(r *Response) authorizationData {
		t.Helper()
		wantStatus(t, r, http.StatusOK)
		for _, k := range []string{"training_notes", "dpo_opinion", "review_on"} {
			if _, ok := jsonKeys(t, r.Body)[k]; !ok {
				t.Errorf("authorization data lack %q: %s", k, r.Body)
			}
		}
		var a authorizationData
		r.JSON(t, &a)
		return a
	}
	is := func(when string, a authorizationData, notes, opinion, review string) {
		t.Helper()
		if a.TrainingNotes != notes || a.DPOOpinion != opinion || (a.ReviewOn == nil) != (review == "") || review != "" && !strIs(a.ReviewOn, review) {
			t.Errorf("%s: authorization data = %+v", when, a)
		}
	}
	is("at first", read(f.C.Get(path)), "", "", "")
	long := repeatStr("è", 2000)
	is("updated", read(f.C.Put(path, authorizationBody(notesText, long, "2027-06-15"))), notesText, long, "2027-06-15")
	is("read again", read(f.C.Get(path)), notesText, long, "2027-06-15")
	is("another initiative", read(f.C.Get(authorizationPath(other.ID))), "", "", "")
	row := f.oneAudit("initiative", "authorization_updated")
	wantActor(t, row, f.UserID, "principal")
	f.wantRecordHMAC(row, ini.ID)
	if !row.AfterNull && strings.Contains(f.afterData(row), "gennaio") {
		t.Error("initiative/authorization_updated contains the text")
	}
	wantFieldError(t, f.C.Put(path, authorizationBody(repeatStr("x", 2001), "", nil)), "training_notes")
	wantFieldError(t, f.C.Put(path, authorizationBody("", repeatStr("x", 2001), nil)), "dpo_opinion")
	for _, bad := range []string{"15/06/2027", "2027-02-30", "domani", ""} {
		wantFieldError(t, f.C.Put(path, authorizationBody("", "", bad)), "review_on")
	}
	is("after refused updates", read(f.C.Get(path)), notesText, long, "2027-06-15")

	// Whatever the status.
	f.suspend(ini.ID)
	is("suspended", read(f.C.Put(path, authorizationBody("a", "", nil))), "a", "", "")
	f.openSecond()
	if s := f.getInitiative(ini.ID).Status; s != "expired" {
		t.Fatalf("status = %s, want expired", s)
	}
	is("expired", read(f.C.Put(path, authorizationBody("b", "", "2027-09-01"))), "b", "", "2027-09-01")
	seq := f.E.lastSeq()
	f.closeYear(f.First, nil)
	is("closed", read(f.C.Put(path, authorizationBody("c", "d", nil))), "c", "d", "")
	f.C.getPDF(authReportPath(ini.ID), authReportName).has("Tutor di matematica")
	f.E.wantNoPlainAudit(seq, "")
	f.wantAuditOK()
}

func TestUS17_PrincipalsOnly(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	ini := f.inYear(f.First, "Tutor di matematica", "2027-06-30", nil)
	teacher := f.holder("Adalgisa", "Bianchini", "teacher")
	f.grantAll(ini.Initiative, ini.K, teacher)
	anon := f.E.newClient()
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{"GET", schoolPath, nil}, {"PUT", schoolPath, schoolBody("", "")},
		{"GET", authorizationPath(ini.ID), nil}, {"PUT", authorizationPath(ini.ID), authorizationBody("", "", nil)},
		{"GET", authReportPath(ini.ID), nil},
	} {
		wantError(t, teacher.C.Do(c.method, c.path, c.body), http.StatusForbidden, "forbidden")
		wantError(t, anon.Do(c.method, c.path, c.body), http.StatusUnauthorized, "unauthenticated")
	}
	unknown := newUUID(t)
	wantError(t, f.C.Get(authorizationPath(unknown)), http.StatusNotFound, "not_found")
	wantError(t, f.C.Put(authorizationPath(unknown), authorizationBody("", "", nil)), http.StatusNotFound, "not_found")
	wantError(t, f.C.Get(authReportPath(unknown)), http.StatusNotFound, "not_found")
}

// The headings of the model, in its order.
var authHeadings = []string{
	"Istituzione Scolastica", "Iniziativa IA", "Finalità didattica", "Sistema di IA utilizzato", "Coorti coinvolte",
	"Docenti interessati", "Periodo", "Misure adottate", "Informativa e formazione", "RPD/DPO", "Data di riesame", "Autorizzazione",
}

// statement matches words that would declare something in a field left empty.
var statement = regexp.MustCompile(`(?i)(^|[^\pL])(non|nessun[oa]?|assente|n\.\s?d\.|n/a|n\.\s?a\.|sì|è|sono|stat[oaie]|previst[oaie]|designat[oa]|favorevole|informati)([^\pL]|$)`)

func TestUS17_ReportWithEverything(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	students := f.addStudents("Rossini", "Verdini")
	ini := f.inYear(f.First, "Tutor di matematica", "2027-06-30", students, withField("description", "Appunto interno riservato"),
		withField("purpose", "Più autonomia nello studio: perché e «come»"))
	one := f.holder("Adalgisa", "Bianchini", "teacher")
	f.grant(ini.Initiative, ini.K, one, "2027-01-11", "2027-05-28")
	f.holder("Bruno", "Abatelli", "teacher") // without a grant
	ds := f.holder("Carla", "Contini", "principal")
	f.grantAll(ini.Initiative, ini.K, ds)
	wantStatus(t, f.C.Put(schoolPath, schoolBody(dpoText, trainingText)), http.StatusOK)
	wantStatus(t, f.C.Put(authorizationPath(ini.ID), authorizationBody(notesText, opinionText, "2027-04-15")), http.StatusOK)

	d := f.C.getPDF(authReportPath(ini.ID), authReportName)
	d.has("Verbale di autorizzazione dell'iniziativa IA")
	sec := d.sections(authHeadings...)
	wantSection(t, sec, "Istituzione Scolastica", schoolName)
	wantSection(t, sec, "Iniziativa IA", "Tutor di matematica")
	wantSection(t, sec, "Finalità didattica", "Più autonomia nello studio: perché e «come»")
	wantSection(t, sec, "Sistema di IA utilizzato", ini.AISystem, ini.AIPartner)
	wantSection(t, sec, "Coorti coinvolte", ini.Cohorts)
	// A column of the list may be called «Periodo» too, like the next heading.
	teachers := map[string]string{"teachers": sec["Docenti interessati"] + " " + sec["Periodo"]}
	wantSection(t, teachers, "teachers", "Bianchini Adalgisa", "11/01/2027", "28/05/2027")
	wantSection(t, sec, "Periodo", "20/12/2026", "30/06/2027")
	if len(sec["Misure adottate"]) < 40 {
		t.Errorf("measures = %q, want the text of the model", sec["Misure adottate"])
	}
	wantSection(t, sec, "Informativa e formazione", trainingText, notesText)
	wantSection(t, sec, "RPD/DPO", dpoText, opinionText)
	wantSection(t, sec, "Data di riesame", "15/04/2027")
	if !strings.Contains(strings.ToLower(sec["Autorizzazione"]), "firma") {
		t.Errorf("authorization = %q, want room for the signature", sec["Autorizzazione"])
	}
	if s := teachers["teachers"]; strings.Contains(s, "Abatelli") || strings.Contains(s, "Contini") {
		t.Errorf("teachers = %q, want only those with a grant", s)
	}
	d.lacks("Appunto interno riservato")
	d.wantNoStudents(students, ini)
}

// An empty field is room to write, never a statement.
func TestUS17_ReportWithEmptyFields(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	ini := f.inYear(f.First, "Tutor di matematica", "2027-06-30", nil)
	d := f.C.getPDF(authReportPath(ini.ID), authReportName)
	sec := d.sections(authHeadings...)
	for _, h := range []string{"Docenti interessati", "Informativa e formazione", "RPD/DPO", "Data di riesame"} {
		if m := statement.FindString(sec[h]); m != "" {
			t.Errorf("section %q = %q: %q declares something", h, sec[h], strings.TrimSpace(m))
		}
	}
	if regexp.MustCompile(`\d{4}`).MatchString(sec["Data di riesame"]) {
		t.Errorf("review date = %q, want it empty", sec["Data di riesame"])
	}
	// Half of a pair does not fill the other half.
	wantStatus(t, f.C.Put(schoolPath, schoolBody(dpoText, "")), http.StatusOK)
	sec = f.C.getPDF(authReportPath(ini.ID), authReportName).sections(authHeadings...)
	wantSection(t, sec, "RPD/DPO", dpoText)
	if m := statement.FindString(strings.Replace(sec["RPD/DPO"], dpoText, "", 1)); m != "" {
		t.Errorf("section RPD/DPO = %q: %q declares something", sec["RPD/DPO"], strings.TrimSpace(m))
	}
}
