package apitest

// US-39: the dossier of an initiative (docs/specs/fetta-8.md §2.4).

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Headings of the dossier, in order.
const (
	hdDocuments = "1. Documenti da conservare (All. §6)"
	hdPrincipal = "2. Checklist finale per il Dirigente Scolastico (All. §15.3)"
	hdTeachers  = "3. Docenti autorizzati (All. §6)"
	hdSignature = "Attestazione"
	hdSupplier  = "Modulo per il fornitore. Checklist tecnica per il partner tecnologico IA (All. §15.5)"
)

const (
	dossierHowTo = "L'Allegato tecnico (§6) chiede questo fascicolo prima dell'avvio dell'iniziativa. " +
		"Le risposte «Sì» e «No» sono di Scrinium. Dove si legge «Sì / No» la risposta spetta alla scuola: " +
		"cerchiala e scrivi l'evidenza. Il fascicolo non sostituisce il parere dell'RPD."
	// referencesText explains «All.» and «§», in the technical sheet too.
	referencesText = "All. = Allegato tecnico al DM 215/2026; § indica il paragrafo."
	teachersIntro  = "Ogni docente in elenco può consultare la tabella di transcodifica solo per questa iniziativa e solo nel periodo indicato."
	opinionNoted   = "Nel verbale di autorizzazione è annotato il parere dell'RPD/DPO."
	trainingNoted  = "Nel verbale di autorizzazione sono annotate date e note su informativa e formazione."
)

var dossierName = regexp.MustCompile(`^fascicolo-.+\.pdf$`)

// dossierFacts is what the dossier depends on, besides the initiative.
type dossierFacts struct {
	Teachers          int
	Opinion, Training bool  // the texts of the authorization are not empty
	BrokenSeq         int64 // 0 with an intact log
	Management        management
}

// managerEvidence is what the dossier says on the declaration of the school's
// partner: in the documents to keep and in the checklist of §15.3.
func managerEvidence(m management) (document, check string) {
	const draft = "Bozza da Scrinium: «Anno scolastico», «Scheda tecnica»."
	switch m.ManagedBy {
	case "partner":
		return m.Partner.Name + ". " + draft, "Partner: " + m.Partner.Name + "."
	case "school":
		return "La scuola gestisce Scrinium direttamente: al suo posto, l'auto-attestazione firmata dal Dirigente Scolastico. " + draft,
			"La scuola gestisce Scrinium direttamente: firma un'auto-attestazione, acquisito il parere dell'RPD."
	default:
		return "Partner tecnologico della scuola. " + draft, "Indica chi gestisce Scrinium in «Anno scolastico», «Scheda tecnica»."
	}
}

func documentsList(partner string, m management) []entry {
	declaration, _ := managerEvidence(m)
	return []entry{
		{"Verbale di autorizzazione dell'iniziativa IA", toFill, "Dirigente Scolastico. Da Scrinium: iniziativa, scheda «Verbale». Va firmato."},
		{"Valutazione di maturità del deployer", toFill, "Dirigente Scolastico. Riguarda dati, competenze, consapevolezza e coinvolgimento del personale."},
		{"Formazione e informativa agli utenti", toFill, "Istituzione scolastica. Interazione con l'IA, regole d'uso, divieto di inserire dati personali, canali di segnalazione."},
		{"DPIA", toFill, "Dirigente Scolastico, acquisite le valutazioni del DPO (art. 35 GDPR)."},
		{"Elenco docenti autorizzati", toFill, "Dirigente Scolastico. Sezione 3 di questo fascicolo."},
		{"Dichiarazione del partner tecnologico della scuola", toFill, declaration},
		{"Dichiarazione del partner tecnologico IA", toFill, "Partner tecnologico IA: " + partner + " (All. §14). Con la checklist allegata a questo fascicolo."},
		{"Log e report di audit", toFill, "Da Scrinium: «Registro», PDF delle consultazioni e report di integrità."},
		{"Verbale di cancellazione", toFill, "Da Scrinium, alla chiusura dell'anno scolastico."},
	}
}

// principalChecklist is the table of §15.3.
func principalChecklist(t *testing.T, d *report, ini Initiative, year SchoolYear, x dossierFacts) []entry {
	t.Helper()
	log, logText := yes, fmt.Sprintf("Righe del registro controllate: %d, nessuna alterazione rilevata.", d.Checked)
	if x.BrokenSeq != 0 {
		log, logText = no, fmt.Sprintf("Alterazione rilevata alla riga n. %d del registro.", x.BrokenSeq)
	}
	_, declaration := managerEvidence(x.Management)
	opinion, training := "", ""
	if x.Opinion {
		opinion = opinionNoted
	}
	if x.Training {
		training = trainingNoted
	}
	return []entry{
		{"Finalità dell'iniziativa IA definita e documentata", yes, "La finalità è indicata all'inizio di questo fascicolo e nel verbale di autorizzazione."},
		{"Valutazione di maturità del deployer", toFill, ""},
		{"Verifica esclusione pratiche vietate e usi ad alto rischio non autorizzati", toFill, ""},
		{"DPIA effettuata (con RPD/DPO)", toFill, opinion},
		{"Separazione Dominio A (registro) / Dominio B (Sistema IA) verificata", yes,
			"Scrinium non ha collegamenti con sistemi IA: verso di loro esce solo un file di pseudonimi scaricato da una persona."},
		{"Tabella di transcodifica collocata nel registro/anagrafica (Dominio A)", toFill, tableEvidence},
		{"Dichiarazione del partner tecnologico della scuola acquisita", toFill, declaration},
		{"Dichiarazione del partner tecnologico IA acquisita", toFill, "Partner: " + ini.AIPartner + "."},
		{"Accessi limitati a Dirigente Scolastico e Docenti interessati (ACL nominative)", yes,
			fmt.Sprintf("Docenti abilitati: %d. Nomi e periodi nella sezione 3.", x.Teachers)},
		{"Log accessi alla tabella attivi e verificabili", log, logText},
		{"Docenti informati sui prompt non identificativi", toFill, training},
		{"Studenti sensibilizzati sul divieto di inserire dati personali", toFill, "Il foglio di consegna delle credenziali riporta il divieto."},
		{"Cancellazione irreversibile pianificata a fine anno scolastico", yes,
			"L'iniziativa scade il " + itDate(t, ini.ExpiresOn) + ", l'anno scolastico finisce il " + itDate(t, year.EndsOn) +
				". La chiusura dell'anno distrugge la chiave di epoca e produce il verbale di cancellazione. Distrutto anche il foglio di recupero, pseudonimi e password non si aprono più, nemmeno dai backup."},
	}
}

// supplierChecklist is the table of §15.5: nothing in it comes from Scrinium.
func supplierChecklist() []entry {
	var out []entry
	for _, s := range []string{
		"Provisioning delle utenze con il solo ID pseudonimo e gli attributi tecnici/didattici minimi privi di elementi che consentano l'identificazione diretta o indiretta del soggetto interessato (elenco dei campi ricevuti)",
		"Assenza di raccolta o richiesta di elementi identificativi in fase di attivazione, autenticazione, erogazione e assistenza",
		"Assenza di API, integrazioni o funzioni di ricongiungimento verso il Dominio A (test negativo documentato)",
		"Esclusione dell'addestramento, affinamento o miglioramento del Sistema di IA con informazioni conferite, prompt e output",
		"Nessun utilizzo di informazioni conferite, prompt e output al di fuori del perimetro del servizio affidato",
		"Adozione di adeguate misure di sicurezza e procedure di gestione degli incidenti",
		"Log con contenuti minimizzati, protetti da alterazioni e accessi non autorizzati; accessi tracciati e report disponibili per le verifiche",
		"Politica di conservazione documentata per prompt, output, file e log; restituzione ove richiesta e cancellazione irreversibile a fine anno scolastico, con report",
		"Elenco aggiornato di componenti di terze parti e subfornitori, con obblighi equivalenti e comunicazione preventiva delle variazioni",
		"Infrastrutture di erogazione e conservazione localizzate nell'UE/SEE; qualificazioni per i servizi cloud della PA ove applicabili",
		"Procedure di gestione degli incidenti con segnalazione tempestiva all'Istituzione Scolastica, inclusi gli eventi che interessino la separazione dei domini",
		"Informazione agli utenti dell'interazione con il Sistema di IA",
		"Valutazione del Sistema di IA ai sensi dell'AI Act e relativa dichiarazione [anche ai sensi dell'art. 6 (4) AI Act ove ne ricorrano i presupposti]",
		"Documentazione tecnica e funzionale disponibile e aggiornata; dichiarazione di conformità sottoscritta",
	} {
		out = append(out, entry{s, toFill, ""})
	}
	return out
}

// dossier generates the dossier of an initiative of year and checks all that
// follows from the facts: the three checklists, the signature, the supplier form.
func (f *KeyFixture) dossier(ini Initiative, year SchoolYear, x dossierFacts) *report {
	f.t.Helper()
	d := f.E.createReport(f.C, dossierPath(ini.ID), dossierName, "initiative", "dossier_created")
	d.has("Fascicolo dell'iniziativa IA")
	d.split(hdDocuments, hdPrincipal, hdTeachers, hdSignature, hdSupplier)
	d.wantChecklist(hdDocuments, "Documento Presente Chi lo prepara e dove si trova", documentsList(ini.AIPartner, x.Management))
	d.wantChecklist(hdPrincipal, "Controllo Sì / No Evidenza", principalChecklist(f.t, d, ini, year, x))
	if !x.Opinion {
		d.lacks(opinionNoted)
	}
	if !x.Training {
		d.lacks(trainingNoted)
	}
	if x.BrokenSeq != 0 {
		d.lacks("nessuna alterazione rilevata")
	}
	wantSignature(f.t, hdSignature, d.Sections[hdSignature])
	d.wantSupplierForm(ini)
	return d
}

// wantSupplierForm checks the checklist for the supplier, on pages of its own.
func (d *report) wantSupplierForm(ini Initiative) {
	d.t.Helper()
	text := d.Sections[hdSupplier]
	cutTight(d.t, text, "Istituzione scolastica", schoolName, "Sistema di IA", ini.AISystem, "Partner tecnologico IA", ini.AIPartner,
		"Da compilare e firmare a cura del partner tecnologico IA, insieme alla dichiarazione di conformità (All. §14).")
	wantReferencesAfter(d.t, text, "Partner tecnologico IA", ini.AIPartner)
	d.wantChecklist(hdSupplier, "Requisito Attuato Evidenza tecnica", supplierChecklist())
	_, end := cutTight(d.t, text, "dichiarazione di conformità sottoscritta", "Dichiarazione", "Per il partner tecnologico IA")
	wantSignature(d.t, "the end of the supplier form", end[2])

	first := d.supplierPage()
	if first == 0 {
		d.t.Fatal("the supplier form is on the first page")
	}
	// Only the header of the page, the same as on the page before, precedes it.
	head, _, _ := strings.Cut(d.Pages[first], tight(hdSupplier))
	if !strings.HasPrefix(d.Pages[first-1], head) {
		d.t.Errorf("before the supplier form, on its page: %q", head)
	}
}

// wantReferencesAfter checks that the row «Riferimenti» comes right after the
// row with this label and value.
func wantReferencesAfter(t *testing.T, text, label, value string) {
	t.Helper()
	if !strings.Contains(text, tight(label+value+"Riferimenti"+referencesText)) {
		t.Errorf("no row «Riferimenti» with %q right after «%s»; text: %s", referencesText, label, text)
	}
}

// supplierPage is the index of the page where the supplier form starts.
func (d *report) supplierPage() int {
	d.t.Helper()
	for i, p := range d.Pages {
		if strings.Contains(p, tight(hdSupplier)) {
			return i
		}
	}
	d.t.Fatal("no page has the supplier form")
	return 0
}

// wantNoStaffForTheSupplier checks the pages to send to the supplier.
func (d *report) wantNoStaffForTheSupplier(names ...string) {
	d.t.Helper()
	pages := strings.ToLower(strings.Join(d.Pages[d.supplierPage():], ""))
	for _, n := range append(names, principalFirst, principalLast) {
		if strings.Contains(pages, strings.ToLower(tight(n))) {
			d.t.Errorf("the supplier form names %q", n)
		}
	}
}

// dossierGrant is a row of section 3; dates are YYYY-MM-DD, Review "" is none.
type dossierGrant struct{ Teacher, From, To, ByFirst, ByLast, Review string }

var periodRE = regexp.MustCompile(`\d\d/\d\d/\d{4}.{1,5}?\d\d/\d\d/\d{4}`)

// wantTeachers checks that section 3 has these rows, in order, and no other.
func (d *report) wantTeachers(grants ...dossierGrant) {
	d.t.Helper()
	text := d.Sections[hdTeachers]
	n := len(periodRE.FindAllString(text, -1))
	if len(grants) == 0 {
		d.wantIn(hdTeachers, noTeachersText)
		if n != 0 || strings.Contains(text, tight(teachersIntro)) || strings.Contains(text, tight("Ultimo riesame")) {
			d.t.Errorf("section 3 = %q, want only %q", text, noTeachersText)
		}
		return
	}
	cutTight(d.t, text, teachersIntro, "Docente Periodo Autorizzato da Ultimo riesame")
	d.lacks(noTeachersText)
	last := -1
	for _, g := range grants {
		review := "—"
		if g.Review != "" {
			review = itDate(d.t, g.Review)
		}
		q := func(s string) string { return regexp.QuoteMeta(tight(s)) }
		at := regexp.MustCompile(q(g.Teacher) + `.{0,5}?` + itDate(d.t, g.From) + `.{1,5}?` + itDate(d.t, g.To) +
			"(?:" + q(g.ByLast+g.ByFirst) + "|" + q(g.ByFirst+g.ByLast) + ")" + review).FindStringIndex(text)
		if at == nil || at[0] <= last {
			d.t.Errorf("section 3 lacks %+v, or it is out of order; text: %s", g, text)
			continue
		}
		last = at[0]
	}
	if n != len(grants) {
		d.t.Errorf("section 3 has %d periods, want %d; text: %s", n, len(grants), text)
	}
}

func byPrincipal(teacher, from, to, review string) dossierGrant {
	return dossierGrant{teacher, from, to, principalFirst, principalLast, review}
}

func TestUS39_DossierWithoutTeachers(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	ini := f.inYear(f.First, "Tutor di matematica", "2027-06-30", nil)
	// Texts of the school, not of the initiative: they fill no evidence.
	wantStatus(t, f.C.Put(schoolPath, schoolBody(dpoText, trainingText)), http.StatusOK)
	f.E.SetTime(time.Date(2026, 12, 20, 23, 30, 0, 0, time.UTC)) // already the 21st in Rome
	f.C.login(f.P, "/")
	d := f.dossier(ini.Initiative, f.Year, dossierFacts{})
	f.wantOutcomes(d, true, true)
	f.wantRecordHMAC(&d.Row, ini.ID)
	d.wantTeachers()
	d.wantData(
		[2]string{"Istituzione scolastica", schoolName},
		[2]string{"Iniziativa IA", ini.Name},
		[2]string{"Finalità didattica", ini.Purpose},
		[2]string{"Sistema di IA", ini.AISystem},
		[2]string{"Partner tecnologico IA", ini.AIPartner},
		[2]string{"Periodo", "dal 20/12/2026 al 30/06/2027"},
		[2]string{"Data e ora", "21/12/2026"},
		[2]string{"Generato da", principalLast},
		[2]string{"Come si usa", dossierHowTo},
		[2]string{"Riferimenti", referencesText},
	)
	wantReferencesAfter(t, d.Data, "Come si usa", dossierHowTo)
	if !strings.Contains(d.Data, rome(t, f.E.Now()).Format("15:04")) || !strings.Contains(d.Data, principalFirst) {
		t.Errorf("data = %q, want time and author", d.Data)
	}
	d.wantNoStaffForTheSupplier()
	f.wantAuditOK()
}

// Two initiatives with different suppliers: each dossier is only about its own.
func TestUS39_DossiersOfTwoInitiatives(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	students := f.addStudents("Rossini", "Verdini")
	math := f.inYear(f.First, "Tutor di matematica", "2027-06-30", students,
		withField("ai_system", "Calcolatutto"), withField("ai_partner", "Numeri Fittizi Srl"))
	books := f.inYear(f.First, "Biblioteca", "2027-05-31", students[:1],
		withField("ai_system", "Leggitutto"), withField("ai_partner", "Pagine Inventate SpA"))

	// Created out of order: the dossier sorts by last name and first name.
	zoe := f.holder("Zoe", "Bianchini", "teacher")
	ada := f.holder("Adalgisa", "Bianchini", "teacher")
	bruno := f.holder("Bruno", "Abatelli", "teacher")
	gone := f.holder("Dorotea", "Fumagalli", "teacher")
	ds := f.holder("Carla", "Contini", "principal")
	f.grant(math.Initiative, math.K, zoe, "2026-12-20", "2027-05-28")
	f.grant(math.Initiative, math.K, ada, "2026-12-20", "2027-01-10") // over
	f.grant(math.Initiative, math.K, gone, "2026-12-20", "2027-06-30")
	f.grantAll(math.Initiative, math.K, ds)                                                                         // a principal is not listed
	f.review(math.ID)                                                                                               // today, 20 December
	decodeGrant(t, ds.C.Put(grantPath(math.ID, bruno.ID), grantBody(t, bruno, math.K, "2027-04-01", "2027-06-15"))) // in the future
	f.grant(books.Initiative, books.K, ada, "2026-12-21", "2027-05-31")
	wantStatus(t, f.C.Post(revokeGrantPath(math.ID, gone.ID), reasonBody("Prova")), http.StatusNoContent)

	f.relogin(time.Date(2027, 2, 10, 9, 0, 0, 0, time.UTC))
	staff := []string{"Bianchini", "Zoe", "Adalgisa", "Abatelli", "Contini", "Fumagalli"}
	d := f.dossier(math.Initiative, f.Year, dossierFacts{Teachers: 3})
	d.wantTeachers(
		dossierGrant{"Abatelli Bruno", "2027-04-01", "2027-06-15", "Carla", "Contini", ""},
		byPrincipal("Bianchini Adalgisa", "2026-12-20", "2027-01-10", "2026-12-20"),
		byPrincipal("Bianchini Zoe", "2026-12-20", "2027-05-28", "2026-12-20"),
	)
	d.lacks("Fumagalli", books.Name, books.AISystem, books.AIPartner)
	d.wantNoStaffForTheSupplier(staff...)
	d.wantNoStudents(students, math, books)

	d = f.dossier(books.Initiative, f.Year, dossierFacts{Teachers: 1})
	d.wantTeachers(byPrincipal("Bianchini Adalgisa", "2026-12-21", "2027-05-31", ""))
	d.lacks("Zoe", "Abatelli", "Contini", "Fumagalli", math.Name, math.AISystem, math.AIPartner)
	d.wantNoStaffForTheSupplier(staff...)
	d.wantNoStudents(students, math, books)
}

// Each text of the authorization changes only its own evidence; the answer is
// still of the school.
func TestUS39_DossierWithOpinionAndTraining(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	ini := f.inYear(f.First, "Tutor di matematica", "2027-06-30", nil)
	for _, c := range []struct{ notes, opinion string }{{notesText, ""}, {"", opinionText}, {notesText, opinionText}, {"", ""}} {
		wantStatus(t, f.C.Put(authorizationPath(ini.ID), authorizationBody(c.notes, c.opinion, nil)), http.StatusOK)
		f.dossier(ini.Initiative, f.Year, dossierFacts{Training: c.notes != "", Opinion: c.opinion != ""})
	}
}

// The dossier does not wait for who manages Scrinium, but says it when known.
func TestUS39_DossierFollowsManagement(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	ini := f.inYear(f.First, "Tutor di matematica", "2027-06-30", nil)
	f.dossier(ini.Initiative, f.Year, dossierFacts{}) // not set yet
	f.C.setManagement(byPartner(samplePartner))
	f.dossier(ini.Initiative, f.Year, dossierFacts{Management: byPartner(samplePartner)})
	f.C.setManagement(bySchool)
	f.dossier(ini.Initiative, f.Year, dossierFacts{Management: bySchool}).lacks(samplePartner.Name)
}

func TestUS39_DossierInAnyStatus(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	ini := f.inYear(f.First, "Tutor di matematica", "2027-01-20", f.addStudents("Rossini"))
	want := func(status string) {
		t.Helper()
		if s := f.getInitiative(ini.ID).Status; s != status {
			t.Fatalf("status = %s, want %s", s, status)
		}
		f.dossier(ini.Initiative, f.Year, dossierFacts{}).wantTeachers()
	}
	want("active")
	f.suspend(ini.ID)
	want("suspended")
	f.relogin(time.Date(2027, 2, 10, 9, 0, 0, 0, time.UTC))
	want("expired")
	seq := f.E.lastSeq()
	f.closeYear(f.First, nil)
	want("closed")
	f.E.wantNoPlainAudit(seq, "")
	f.wantAuditOK()
}

// Someone with full access to the computer changes a row of the log.
func TestUS39_DossierWithAnAlteredLog(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	ini := f.inYear(f.First, "Tutor di matematica", "2027-06-30", nil)
	target := f.oneAudit("initiative", "created").Seq
	f.E.tampered([]string{"audit_log"}, sqlChange("UPDATE audit_log SET action = 'deleted' WHERE seq = ?", target), func() {
		f.wantOutcomes(f.dossier(ini.Initiative, f.Year, dossierFacts{BrokenSeq: target}), true, false)
	})
	f.dossier(ini.Initiative, f.Year, dossierFacts{}) // the original file is back
}

func TestUS39_DossierAccess(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	ini := f.inYear(f.First, "Tutor di matematica", "2027-06-30", nil)
	teacher := f.holder("Adalgisa", "Bianchini", "teacher")
	f.grantAll(ini.Initiative, ini.K, teacher) // not even with a grant
	f.wantPrincipalOnly(teacher, apiCall{"POST", dossierPath(ini.ID), nil})
	wantError(t, f.C.Post(dossierPath(newUUID(t)), nil), http.StatusNotFound, "not_found")
	if n := countAudit(f.E.auditRows(), "initiative", "dossier_created"); n != 0 {
		t.Errorf("refused requests wrote %d audit rows", n)
	}
	f.E.SetTime(f.C.session().AuthTime.Add(16 * time.Minute)) // no step-up
	f.dossier(ini.Initiative, f.Year, dossierFacts{Teachers: 1})
}
