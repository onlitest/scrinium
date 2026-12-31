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
	hsDeclaration = "2. Dichiarazione del partner tecnologico della scuola (All. §13)"
	hsLimits      = "3. Limiti dichiarati"
)

const (
	desktopText = "App desktop su un computer della scuola"
	serverText  = "Server d'istituto"
	sheetHowTo  = "Vale per tutte le iniziative della scuola. Le risposte «Sì» e «No» sono di Scrinium e riguardano " +
		"solo questa installazione. Dove si legge «Sì / No» la risposta va cerchiata a mano, con l'evidenza."
	draftText = "Bozza: vale solo se firmata. La rilascia il partner tecnologico della scuola, se c'è. " +
		"Se la scuola ha installato Scrinium in autonomia, il decreto non specifica chi la firma: da decidere con l'RPD."
)

// limitTexts are the sentences that §2.5 fixes for the limits.
var limitTexts = []string{
	"Da sola non basta a leggere nomi e pseudonimi.",
	"Se mancano le ultime righe la verifica non se ne accorge: conserva altrove i report di integrità e le prove.",
	"dentro Scrinium resta nel registro",
}

// sheetFacts is what the checklist depends on.
type sheetFacts struct {
	Principals, Teachers, Reports int
	BrokenSeq                     int64  // 0 with an intact log
	LastBackup                    string // YYYY-MM-DD; "" without a backup
	Anchoring                     bool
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
			"Scrinium non invia dati personali a fornitori: il file degli pseudonimi lo trasmette la scuola. Chi installa o assiste per conto della scuola può essere responsabile del trattamento (art. 28)."},
	}
}

// sheet generates the technical sheet and checks all that follows from the
// facts.
func (e *Env) sheet(c *Client, x sheetFacts) *report {
	e.t.Helper()
	day := rome(e.t, e.Now()).Format("2006-01-02")
	d := e.createReport(c, technicalSheetPath, regexp.MustCompile("^scheda-tecnica-"+day+`\.pdf$`), "technical_sheet", "created")
	d.has("Scheda tecnica della scuola")
	d.split(hsChecklist, hsDeclaration, hsLimits)
	d.wantChecklist(hsChecklist, "Requisito Attuato Evidenza tecnica", technicalChecklist(e.t, x))
	_, parts := cutTight(e.t, d.Sections[hsDeclaration], draftText, "Oggetto Impegno minimo",
		"Ruolo privacy", "Separazione dei domini", "Misure di sicurezza", "Sub-responsabili", "Cancellazione / restituzione", "Audit e ispezioni",
		"Il partner tecnologico della scuola dichiara che", "Dichiarazione", "Per il partner tecnologico della scuola")
	wantSignature(e.t, "the end of the declaration", parts[len(parts)-1])
	d.wantIn(hsLimits, append([]string{"Limite Che cosa significa"}, limitTexts...)...)
	return d
}

func TestUS40_SheetWithoutYears(t *testing.T) {
	t.Parallel()
	e, c, _ := bootstrap(t)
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
	for _, on := range []bool{true, false} {
		f.C.setAnchoring(on)
		f.E.sheet(f.C, sheetFacts{Principals: 1, Anchoring: on})
		f.dossier(ini.Initiative, f.Year, dossierFacts{})
	}
	settle()
	if got := requests(); got != n {
		t.Errorf("the documents made %d requests, want none", got-n)
	}
}

func TestUS40_SheetAccess(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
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
