package apitest

// US-40: the technical sheet of the school (docs/specs/fetta-8.md §2.5).

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/onlitest/scrinium/internal/app"
)

// Headings of the sheet, in order.
const (
	hsChecklist   = "1. Checklist tecnica per il partner tecnologico della scuola (All. §15.4)"
	hsDeclaration = "2. Dichiarazione del partner tecnologico della scuola (All. §13)" // managed by a partner
	hsAttestation = "2. Auto-attestazione dell'Istituzione scolastica"                 // managed by the school
	hsLimits      = "3. Limiti dichiarati"
)

const (
	desktopText = "App desktop su un computer della scuola"
	serverText  = "Server d'istituto"
	sheetHowTo  = "Vale per tutte le iniziative della scuola. Le risposte «Sì» e «No» sono di Scrinium e riguardano " +
		"solo questa installazione. Dove si legge «Sì / No» la risposta va cerchiata a mano, con l'evidenza."
)

// Fixed texts of section 2: the draft notice and the closing sentence of each
// variant. The closing sentence of a partner starts with its name.
const (
	declarationNote = "La presente dichiarazione è efficace solo se firmata dal partner tecnologico della scuola. Riguarda solo Scrinium, non il registro " +
		"elettronico né il Sistema di IA. Per il registro delle operazioni valgono i limiti della sezione 3."
	declarationClosing = ", in qualità di partner tecnologico della scuola, dichiara che le misure tecniche e organizzative implementate " +
		"per la gestione delle utenze pseudonimizzate e della tabella di transcodifica, inclusa la separazione strutturale tra il dominio " +
		"del registro elettronico (Dominio A) e il dominio del Sistema di IA (Dominio B), sono conformi all'Allegato tecnico al decreto " +
		"del Ministro dell'istruzione e del merito 6 novembre 2026, n. 215, alle istruzioni documentate dell'Istituzione Scolastica e agli " +
		"obblighi applicabili in qualità di responsabile del trattamento ai sensi dell'articolo 28 del Regolamento (UE) 2016/679."
	attestationNote = "L'Istituzione Scolastica gestisce Scrinium direttamente. La presente dichiarazione è efficace solo " +
		"se firmata dal Dirigente Scolastico, acquisito il parere dell'RPD, e auto-attesta le misure adottate " +
		"dalla scuola. Riguarda solo Scrinium, non il registro elettronico né il Sistema di IA."
	attestationClosing = "L'Istituzione scolastica attesta che le misure tecniche e organizzative implementate per la gestione delle utenze " +
		"pseudonimizzate e della tabella di transcodifica in Scrinium, inclusa la separazione strutturale tra il Dominio A e il dominio del " +
		"Sistema di IA (Dominio B), sono conformi all'Allegato tecnico al decreto del Ministro dell'istruzione e del merito 6 novembre 2026, " +
		"n. 215, e agli obblighi applicabili in qualità di titolare del trattamento ai sensi degli articoli 24 e 32 del Regolamento (UE) 2016/679."
)

// attestationTexts is the table of the school: object and text.
var attestationTexts = [][2]string{
	{"Ruolo privacy", "L'Istituzione scolastica, titolare del trattamento, installa e gestisce Scrinium direttamente. Nessun soggetto esterno accede alla tabella di transcodifica per configurazione o manutenzione."},
	{"Separazione dei domini", "Attesta che la tabella di transcodifica è custodita esclusivamente nel Dominio A e che non esistono percorsi tecnici — API, query, viste, export, job ETL — attraverso i quali il Dominio B possa accedere ai dati identificativi."},
	{"Misure di sicurezza", "Attesta l'adozione di misure tecniche e organizzative ai sensi dell'art. 32 GDPR. In particolare, segregazione degli accessi, cifratura dei dati identificativi, registro delle operazioni che rende rilevabili le alterazioni nei limiti della sezione 3, custodia protetta dei backup, procedure di cancellazione irreversibile."},
	{"Affidamento a terzi", "Se affiderà installazione o assistenza a un soggetto esterno che può accedere ai dati, si impegna a designarlo responsabile del trattamento ai sensi dell'art. 28 GDPR e ad acquisirne la dichiarazione (All. §13)."},
	{"Cancellazione", "Si impegna alla cancellazione irreversibile della tabella di transcodifica al termine dell'anno scolastico, con produzione del verbale."},
	{"Verifiche", "Conserva le informazioni necessarie a dimostrare il rispetto degli obblighi e le mette a disposizione dell'RPD e delle autorità competenti."},
}

// limitTexts is the table of §2.5: limit and meaning.
var limitTexts = [][2]string{
	{"Registro delle operazioni", "Scrinium annota in un registro ricerche, export, stampe, modifiche e cancellazioni. Chi dispone dei privilegi di amministratore sul computer può modificarne i file. La verifica di integrità rileva l'alterazione delle singole righe, ma non la impedisce, e non rileva la rimozione delle righe finali né la riscrittura completa del registro. Per rilevarle occorre il confronto con i report di integrità e le prove di data conservati su un supporto separato."},
	{"Password e foglio di recupero", "Il foglio di recupero è un documento cartaceo che la scuola stampa all'apertura di ogni anno scolastico. Contiene il codice con cui il Dirigente Scolastico può riottenere l'accesso ai dati se perde la password, o con cui può subentrare un nuovo Dirigente. La protezione dei dati dipende dalla robustezza delle password e dalla custodia del foglio: chiunque ne sia in possesso può subentrare al Dirigente Scolastico, anche senza autorizzazione. L'uso del foglio in Scrinium è annotato nel registro."},
	{"Computer compromesso", "Un programma malevolo in esecuzione sul computer può acquisire i dati visualizzati dall'utente durante la sessione. La protezione del computer è a carico della scuola."},
	{"Docente revocato", "La revoca di un docente ne impedisce l'accesso tramite Scrinium. Un docente che abbia conservato copia di una chiave di cifratura potrebbe utilizzarla su dati ottenuti con altri mezzi, per esempio un backup precedente. Dopo una revoca si raccomanda di sostituire le chiavi e cancellare i backup precedenti."},
	{"Backup precedenti", "Un backup è una copia dei dati a una certa data: le cancellazioni successive in Scrinium non lo modificano. Con la password che un utente abilitato usava a quella data, un backup consente di leggere i nomi degli studenti anche dopo la loro cancellazione. Dopo la chiusura dell'anno, pseudonimi e password iniziali restano leggibili solo con il foglio di recupero di quell'anno, finché non viene distrutto. I backup non più necessari vanno cancellati."},
	{"Blocco temporaneo dell'account", "L'account di un utente si blocca per 30 minuti dopo 5 accessi falliti in 10 minuti (password o codice di verifica errati) o dopo 5 ricerche non consentite in 10 minuti. Al termine sono possibili nuovi tentativi: il blocco rallenta chi prova a indovinare le credenziali, ma non lo esclude definitivamente. Ogni tentativo è annotato nel registro e ogni blocco è segnalato al Dirigente Scolastico."},
	{"Chiave di epoca", "La chiave di epoca è una delle chiavi che proteggono i dati di un anno scolastico. È conservata sul computer o sul server in cui è installato Scrinium e viene distrutta alla chiusura dell'anno. Da sola non consente di leggere nomi e pseudonimi, ma consente di leggere note e dettagli del registro."},
}

// sheetFacts is what the checklist depends on.
type sheetFacts struct {
	Principals, Teachers, Reports int
	BrokenSeq                     int64  // 0 with an intact log
	LastBackup                    string // YYYY-MM-DD; "" without a backup
	Anchoring                     bool
	Partner                       *techPartner // nil when the school manages Scrinium
}

// technicalChecklist is the table of §15.4, with the embedded provider. An
// intact log is not a «Sì»: on a local installation it is not immutable.
func technicalChecklist(t *testing.T, x sheetFacts) []entry {
	t.Helper()
	log, backup, anchoring := toFill, "Nessun backup eseguito.", "Ancoraggio OpenTimestamps non attivo."
	if x.BrokenSeq != 0 {
		log = no
	}
	if x.LastBackup != "" {
		backup = "Ultimo backup: " + itDate(t, x.LastBackup) + "."
	}
	if x.Anchoring {
		anchoring = "Ancoraggio OpenTimestamps attivo."
	}
	teachers := fmt.Sprintf("%d docenti", x.Teachers)
	if x.Teachers == 1 {
		teachers = "1 docente"
	}
	manager := "La scuola gestisce Scrinium direttamente, senza un responsabile esterno."
	if x.Partner != nil {
		manager = "Partner tecnologico della scuola: " + x.Partner.Name + ". La designazione a responsabile del trattamento (art. 28) " +
			"e gli eventuali sub-responsabili vanno verificati dalla scuola."
	}
	return []entry{
		{"Generazione pseudonimi casuali (CSPRNG, almeno 128 bit) non derivati da dati personali", yes,
			"128 bit dal generatore crittografico del sistema; nessun dato personale entra nel calcolo."},
		{"Tabella di transcodifica in area protetta del registro/anagrafica (Dominio A)", toFill, tableEvidence},
		{"Separazione strutturale Dominio A / Dominio B verificata e attestata", yes, "Le rotte esposte coincidono con l'elenco approvato, che non ne prevede per sistemi IA."},
		{"ACL nominative e segregazione accessi per ruolo", yes, fmt.Sprintf("Account attivi: %d DS, %s. Scrinium non prevede un ruolo ATA. "+
			"Il docente usa le credenziali delle sole iniziative per cui è abilitato, nel periodo indicato.", x.Principals, teachers)},
		{"MFA obbligatoria o misura equivalente per profili abilitati", yes,
			"Codice a tempo (TOTP) a ogni accesso. Dopo 15 minuti è richiesto di nuovo per ricerche, export, stampe, revoche, cambio delle chiavi, registro e chiusura dell'anno."},
		{"Assenza API/query/vista/export/job di ricongiungimento verso il Dominio B (test negativo)", yes,
			fmt.Sprintf("Rotte controllate: %d, tutte nell'elenco approvato della versione %s.", approvedRoutes(t), app.Version)},
		{"Cifratura a riposo o misure equivalenti per tabella e backup", yes,
			"Nomi degli studenti, pseudonimi e password iniziali sono cifrati con AES-256-GCM. Le chiavi si aprono con la password degli utenti abilitati o con il foglio di recupero. Gli altri dati, anche nei backup, non sono cifrati da Scrinium. " + backup},
		{"Logging completo, immodificabile, di accessi/modifiche/export/cancellazioni", log,
			"Registra ricerche, export, stampe, modifiche e cancellazioni, non gli elenchi solo visualizzati. Catena di impronte SHA-256 con firma Ed25519: rileva le righe alterate, ma non impedisce di alterarle né si accorge se mancano le ultime (sezione 3). Da valutare con l'RPD. " + anchoring},
		{"Funzione di cancellazione irreversibile con report finale", yes,
			fmt.Sprintf("La chiusura dell'anno distrugge la chiave di epoca. Distrutto anche il foglio di recupero, pseudonimi e password dell'anno non si aprono più, nemmeno dai backup. I nomi degli studenti restano fino alla pulizia degli studenti. Verbali di cancellazione prodotti: %d.", x.Reports)},
		{"Gestione sub-responsabili e conformità art. 28 GDPR", toFill,
			"Scrinium non invia dati personali a fornitori: il file degli pseudonimi lo trasmette la scuola. " + manager},
	}
}

// sheet generates the technical sheet and checks all that follows from the
// facts. Who manages Scrinium must be saved already, the same as in the facts.
func (e *Env) sheet(c *Client, x sheetFacts) *report {
	e.t.Helper()
	day := rome(e.t, e.Now()).Format("2006-01-02")
	d := e.createReport(c, technicalSheetPath, regexp.MustCompile("^scheda-tecnica-"+day+`\.pdf$`), "technical_sheet", "created")
	d.has("Scheda tecnica della scuola")
	if x.Partner != nil {
		d.split(hsChecklist, hsDeclaration, hsLimits)
		d.wantPartnerDeclaration(*x.Partner)
	} else {
		d.split(hsChecklist, hsAttestation, hsLimits)
		d.wantSchoolAttestation()
	}
	d.wantChecklist(hsChecklist, "Requisito Attuato Evidenza tecnica", technicalChecklist(e.t, x))
	d.wantStatements(hsLimits, "Limite Che cosa significa", limitTexts)
	return d
}

// wantStatements checks a table of two columns, in order; it returns what
// follows the last row.
func (d *report) wantStatements(heading, columns string, rows [][2]string) string {
	d.t.Helper()
	want := []string{columns}
	for _, r := range rows {
		want = append(want, r[0]+r[1])
	}
	_, parts := cutTight(d.t, d.Sections[heading], want...)
	return parts[len(parts)-1]
}

// wantPartnerDeclaration checks section 2 when a partner manages Scrinium.
func (d *report) wantPartnerDeclaration(p techPartner) {
	d.t.Helper()
	_, parts := cutTight(d.t, d.Sections[hsDeclaration],
		"Partner tecnologico "+p.Name, "Codice fiscale o partita IVA "+p.TaxCode, "Sede "+p.Address,
		"Rappresentante "+p.Representative, "Email o PEC "+p.Email,
		declarationNote, "Oggetto Impegno minimo",
		"Ruolo privacy", "Separazione dei domini", "Misure di sicurezza", "Sub-responsabili", "Cancellazione / restituzione", "Audit e ispezioni",
		p.Name+declarationClosing, "Dichiarazione", "Per il partner tecnologico della scuola: "+p.Representative)
	wantSignature(d.t, "the end of the declaration", parts[len(parts)-1])
	d.lacks(hsAttestation, attestationNote, attestationClosing, "Che cosa attesta la scuola", "conformi al presente Allegato")
}

// wantSchoolAttestation checks section 2 when the school manages Scrinium.
func (d *report) wantSchoolAttestation() {
	d.t.Helper()
	before, _ := cutTight(d.t, d.Sections[hsAttestation], "Oggetto Che cosa attesta la scuola")
	if !strings.Contains(before, tight(attestationNote)) {
		d.t.Errorf("before the table = %q, want %q", before, attestationNote)
	}
	end := d.wantStatements(hsAttestation, "Oggetto Che cosa attesta la scuola", attestationTexts)
	_, parts := cutTight(d.t, end, attestationClosing, "Attestazione", "Il Dirigente Scolastico")
	wantSignature(d.t, "the end of the attestation", parts[len(parts)-1])
	d.lacks(hsDeclaration, declarationNote, declarationClosing, "Oggetto Impegno minimo", "Per il partner tecnologico della scuola:")
}

func TestUS40_SheetWithoutYears(t *testing.T) {
	t.Parallel()
	e, c, _ := bootstrap(t)
	c.setManagement(bySchool)
	d := e.sheet(c, sheetFacts{Principals: 1})
	d.wantData(
		[2]string{"Istituzione scolastica", schoolName},
		[2]string{"Data e ora", rome(t, e.Now()).Format("02/01/2006")},
		[2]string{"Generato da", principalLast},
		[2]string{"Versione di Scrinium", app.Version},
		[2]string{"Installazione", serverText},
		[2]string{"Come si usa", sheetHowTo},
		[2]string{"Riferimenti", referencesText},
	)
	wantReferencesAfter(t, d.Data, "Come si usa", sheetHowTo)
	if !strings.Contains(d.Data, rome(t, e.Now()).Format("15:04")) || !strings.Contains(d.Data, principalFirst) {
		t.Errorf("data = %q, want time and author", d.Data)
	}
	d.lacks(desktopText)
	if v := c.verifyAll(); v.Status != "ok" {
		t.Errorf("verification = %s", v)
	}
}

func TestUS40_SheetOnTheDesktop(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir, desktopMode)
	f.C.setManagement(bySchool)
	d := f.E.sheet(f.C, sheetFacts{Principals: 1})
	if !strings.Contains(d.Data, tight("Installazione "+desktopText)) {
		t.Errorf("data = %q, want the installation %q", d.Data, desktopText)
	}
	d.lacks(serverText)
}

// Only active accounts count; the sheet says nothing about initiatives,
// teachers and students.
func TestUS40_SheetCountsAccounts(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	students := f.addStudents("Rossini")
	ini := f.inYear(f.First, "Tutor di matematica", "2027-06-30", students)
	ada := f.holder("Adalgisa", "Bianchini", "teacher")
	bruno := f.holder("Bruno", "Abatelli", "teacher")
	f.holder("Carla", "Contini", "principal")
	f.invite("Ermete", "Invitato", "teacher")
	f.grantAll(ini.Initiative, ini.K, ada)
	f.C.setManagement(bySchool)

	d := f.E.sheet(f.C, sheetFacts{Principals: 2, Teachers: 2})
	f.wantOutcomes(d, true, true)
	d.lacks(ini.Name, ini.AIPartner, "Bianchini", "Abatelli", "Contini", "Invitato")
	d.wantNoStudents(students, ini)
	wantStatus(t, f.C.Post(revokeUserPath(bruno.ID), reasonBody("Prova")), http.StatusNoContent)
	f.E.sheet(f.C, sheetFacts{Principals: 2, Teachers: 1})
}

// Someone with full access to the computer changes a row of the log.
func TestUS40_SheetWithAnAlteredLog(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	f.C.setManagement(bySchool)
	f.C.createClass(f.Year.ID, 1, "B", "")
	target := f.oneAudit("class", "created").Seq
	f.E.tampered([]string{"audit_log"}, sqlChange("UPDATE audit_log SET action = 'deleted' WHERE seq = ?", target), func() {
		f.wantOutcomes(f.E.sheet(f.C, sheetFacts{Principals: 1, BrokenSeq: target}), true, false)
	})
	f.E.sheet(f.C, sheetFacts{Principals: 1}) // the original file is back
}

// The date of the last backup is the one in Rome. The sheet needs no open year.
func TestUS40_SheetBackupsAndDeletions(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	facts := sheetFacts{Principals: 1}
	f.C.setManagement(bySchool)
	f.E.sheet(f.C, facts)
	f.C.backup()
	f.relogin(time.Date(2027, 1, 14, 23, 30, 0, 0, time.UTC)) // already the 15th in Rome
	f.C.backup()
	f.relogin(time.Date(2027, 1, 18, 9, 0, 0, 0, time.UTC))
	facts.LastBackup = "2027-01-15"
	f.E.sheet(f.C, facts)

	f.closeYear(f.First, nil) // no open year any more, so no backup either
	facts.Reports = 1
	f.E.sheet(f.C, facts)
	f.wantAuditOK()
}

// Closings and removals of students make a report each, and a backup.
func TestUS40_SheetCountsDeletionReports(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t)
	student := f.addStudent("Rossini", "X1")
	second := f.openSecond()
	f.closeYear(f.First, second)
	f.C.setManagement(bySchool)
	facts := sheetFacts{Principals: 1, Reports: 1, LastBackup: f.today()}
	f.E.sheet(f.C, facts)
	decodeCleanup(t, f.C.Post(studentCleanupPath, f.cleanupBody(randBytes(t, 32), student.ID)))
	facts.Reports = 2
	f.E.sheet(f.C, facts)
}

// The anchoring is only reported: neither document asks anything to the
// Internet, not even with a confirmed proof to verify.
func TestUS40_SheetAnchoring(t *testing.T) {
	t.Parallel()
	f := newAnchorFixture(t)
	ini := f.inYear(f.First, "Tutor di matematica", "2027-06-30", nil)
	f.confirmed(900001, blockTime)
	requests := func() int { return len(f.Cal.requests("")) + len(f.Exp.requests("")) }
	n := requests()
	f.C.setManagement(bySchool)
	for _, on := range []bool{true, false} {
		f.C.setAnchoring(on)
		f.E.sheet(f.C, sheetFacts{Principals: 1, Anchoring: on})
		f.dossier(ini.Initiative, f.Year, dossierFacts{Management: bySchool})
	}
	settle()
	if got := requests(); got != n {
		t.Errorf("the documents made %d requests, want none", got-n)
	}
}

// Without an explicit choice there is no sheet, and nothing in the log.
func TestUS40_SheetNeedsManagement(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	seq := f.E.lastSeq()
	wantError(t, f.C.Post(technicalSheetPath, nil), http.StatusConflict, "management_not_set")
	if got := f.E.lastSeq(); got != seq {
		t.Errorf("the refused request wrote %d audit rows", got-seq)
	}
	f.C.setManagement(bySchool)
	f.E.sheet(f.C, sheetFacts{Principals: 1})
}

// Each sheet has the variant and the details saved last.
func TestUS40_SheetFollowsManagement(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	other := techPartner{"Officina Digitale Immaginaria", "ESX1234567X", "Calle Inventada 7, Madrid", "Casimira Ventolini", "info@officina.example"}
	for _, p := range []techPartner{samplePartner, other} {
		f.C.setManagement(byPartner(p))
		f.wantOutcomes(f.E.sheet(f.C, sheetFacts{Principals: 1, Partner: &p}), true, true)
	}
	f.C.setManagement(bySchool)
	d := f.E.sheet(f.C, sheetFacts{Principals: 1})
	for _, p := range []techPartner{samplePartner, other} {
		d.lacks(p.values()...)
	}
	f.wantAuditOK()
}

func TestUS40_SheetAccess(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	f.C.setManagement(bySchool)
	f.wantPrincipalOnly(f.newTeacher("Adalgisa", "Bianchini"), apiCall{"POST", technicalSheetPath, nil})
	if n := countAudit(f.E.auditRows(), "technical_sheet", "created"); n != 0 {
		t.Errorf("refused requests wrote %d audit rows", n)
	}
	f.E.SetTime(f.C.session().AuthTime.Add(16 * time.Minute)) // no step-up
	f.E.sheet(f.C, sheetFacts{Principals: 1, Teachers: 1})
}

// The annual kit is gone.
func TestUS40_NoComplianceKit(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	r := f.C.Post("/api/v1/compliance-kit", map[string]any{"school_year_id": f.Year.ID})
	if r.Status != http.StatusNotFound && r.Status != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 404 or 405", r.Status)
	}
	if n := countAudit(f.E.auditRows(), "compliance_kit", "created"); n != 0 {
		t.Errorf("the old route wrote %d audit rows", n)
	}
}
