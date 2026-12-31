package compliance

// The answers that a black-box test cannot reach (docs/specs/fetta-8.md §2.2,
// §2.4–2.6): a failed route check, an external provider, missing facts.

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/docs"
)

// Entries of the annex used by more than one test.
const (
	separationPrincipal = "Separazione Dominio A (registro) / Dominio B (Sistema IA) verificata"
	separationTechnical = "Separazione strutturale Dominio A / Dominio B verificata e attestata"
	noRejoining         = "Assenza API/query/vista/export/job di ricongiungimento verso il Dominio B (test negativo)"
	purposeEntry        = "Finalità dell'iniziativa IA definita e documentata"
	dpiaEntry           = "DPIA effettuata (con RPD/DPO)"
	partnerEntry        = "Dichiarazione del partner tecnologico IA acquisita"
	schoolPartnerEntry  = "Dichiarazione del partner tecnologico della scuola acquisita"
	suppliersEntry      = "Gestione sub-responsabili e conformità art. 28 GDPR"
	accessEntry         = "Accessi limitati a Dirigente Scolastico e Docenti interessati (ACL nominative)"
	informedEntry       = "Docenti informati sui prompt non identificativi"
	endEntry            = "Cancellazione irreversibile pianificata a fine anno scolastico"
	logPrincipal        = "Log accessi alla tabella attivi e verificabili"
	logTechnical        = "Logging completo, immodificabile, di accessi/modifiche/export/cancellazioni"
	aclEntry            = "ACL nominative e segregazione accessi per ruolo"
	mfaEntry            = "MFA obbligatoria o misura equivalente per profili abilitati"
	encryptionEntry     = "Cifratura a riposo o misure equivalenti per tabella e backup"
	deletionEntry       = "Funzione di cancellazione irreversibile con report finale"
)

// byHand are the entries that Scrinium can never answer.
var byHand = []string{
	"Valutazione di maturità del deployer",
	"Verifica esclusione pratiche vietate e usi ad alto rischio non autorizzati",
	dpiaEntry,
	"Tabella di transcodifica collocata nel registro/anagrafica (Dominio A)",
	schoolPartnerEntry,
	partnerEntry,
	informedEntry,
	"Studenti sensibilizzati sul divieto di inserire dati personali",
	"Tabella di transcodifica in area protetta del registro/anagrafica (Dominio A)",
	suppliersEntry,
}

// goodFacts is an installation where every check passes, managed by the school.
func goodFacts() facts {
	backup := time.Date(2027, 1, 14, 23, 30, 0, 0, time.UTC) // the 15th in Rome
	return facts{
		version: "1.2.3", principals: 1, teachers: 3,
		log:       audit.Report{OK: true, RowsChecked: 42},
		anchoring: true, lastBackup: &backup, deletions: 5,
		routes:    []string{"GET /api/v1/health", "* /*"},
		managedBy: "school",
	}
}

// partnerFacts is the same installation, managed by a partner.
func partnerFacts() facts {
	f := goodFacts()
	f.managedBy, f.partner = "partner", docs.Partner{Name: "Assistenza Fittizia Srl", TaxCode: "IT00000000000",
		Address: "Via Inventata 1, 00100 Roma", Representative: "Ildefonso Perlotti", Email: "pec@assistenza.example"}
	return f
}

func goodInitiative() initiativeFacts {
	return initiativeFacts{aiPartner: "Fornitore Fittizio Srl", expiresOn: "30/06/2027", yearEndsOn: "31/08/2027",
		teachers: 4, dpoOpinion: true, trainingNotes: true}
}

// allChecks joins the two checklists that Scrinium fills in.
func allChecks(f facts, i initiativeFacts) []docs.Check {
	return slices.Concat(principalChecks(f, i), technicalChecks(f))
}

// plain makes texts comparable whatever the apostrophe.
func plain(s string) string { return strings.ReplaceAll(s, "’", "'") }

// find returns the only entry with this text.
func find(t *testing.T, checks []docs.Check, text string) docs.Check {
	t.Helper()
	var found []docs.Check
	for _, c := range checks {
		if plain(c.Text) == text {
			found = append(found, c)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d entries %q, want 1", len(found), text)
	}
	return found[0]
}

// wantCheck checks the answer and the whole evidence of an entry.
func wantCheck(t *testing.T, checks []docs.Check, text string, answer docs.Answer, evidence string) {
	t.Helper()
	c := find(t, checks, text)
	if c.Answer != answer || plain(c.Evidence) != evidence {
		t.Errorf("%q = %v, %q; want %v, %q", text, c.Answer, c.Evidence, answer, evidence)
	}
}

// Evidence with a variable end.
const (
	encryptionText = "Nomi degli studenti, pseudonimi e password iniziali sono cifrati con AES-256-GCM. Le chiavi si aprono con la password degli utenti abilitati o con il foglio di recupero. Gli altri dati, anche nei backup, non sono cifrati da Scrinium. "
	logText        = "Registra ricerche, export, stampe, modifiche e cancellazioni, non gli elenchi solo visualizzati. Catena di impronte SHA-256 con firma Ed25519: rileva le righe alterate, ma non impedisce di alterarle né si accorge se mancano le ultime (sezione 3). Da valutare con l'RPD. "
	anchoringOn    = "Ancoraggio OpenTimestamps attivo."
	anchoringOff   = "Ancoraggio OpenTimestamps non attivo."
	accountsEnd    = ". Scrinium non prevede un ruolo ATA. Il docente usa le credenziali delle sole iniziative per cui è abilitato, nel periodo indicato."
)

func TestChecklists_EverythingInOrder(t *testing.T) {
	f, i := goodFacts(), goodInitiative()
	if p, q := len(principalChecks(f, i)), len(technicalChecks(f)); p != 13 || q != 10 {
		t.Fatalf("entries = %d and %d, want 13 and 10", p, q)
	}
	for _, c := range []struct {
		text     string
		answer   docs.Answer
		evidence string
	}{
		{purposeEntry, docs.Yes, "La finalità è indicata all'inizio di questo fascicolo e nel verbale di autorizzazione."},
		{dpiaEntry, docs.ToFill, "Nel verbale di autorizzazione è annotato il parere dell'RPD/DPO."},
		{separationPrincipal, docs.Yes, "Scrinium non ha collegamenti con sistemi IA: verso di loro esce solo un file di pseudonimi scaricato da una persona."},
		{partnerEntry, docs.ToFill, "Partner: Fornitore Fittizio Srl."},
		{accessEntry, docs.Yes, "Docenti abilitati: 4. Nomi e periodi nella sezione 3."},
		{logPrincipal, docs.Yes, "Righe del registro controllate: 42, nessuna alterazione rilevata."},
		{informedEntry, docs.ToFill, "Nel verbale di autorizzazione sono annotate date e note su informativa e formazione."},
		{endEntry, docs.Yes, "L'iniziativa scade il 30/06/2027, l'anno scolastico finisce il 31/08/2027. La chiusura dell'anno distrugge la chiave di epoca e produce il verbale di cancellazione. Distrutto anche il foglio di recupero, pseudonimi e password non si aprono più, nemmeno dai backup."},
		{separationTechnical, docs.Yes, "Le rotte esposte coincidono con l'elenco approvato, che non ne prevede per sistemi IA."},
		{noRejoining, docs.Yes, "Rotte controllate: 2, tutte nell'elenco approvato della versione 1.2.3."},
		{encryptionEntry, docs.Yes, encryptionText + "Ultimo backup: 15/01/2027."},
		{logTechnical, docs.ToFill, logText + anchoringOn},
		{deletionEntry, docs.Yes, "La chiusura dell'anno distrugge la chiave di epoca. Distrutto anche il foglio di recupero, pseudonimi e password dell'anno non si aprono più, nemmeno dai backup. I nomi degli studenti restano fino alla pulizia degli studenti. Verbali di cancellazione prodotti: 5."},
	} {
		wantCheck(t, allChecks(f, i), c.text, c.answer, c.evidence)
	}
}

// Two entries depend on who manages Scrinium. The technical sheet, and so the
// entry on the suppliers, does not exist until somebody says it.
func TestChecklists_Management(t *testing.T) {
	const noSupplier = "Scrinium non invia dati personali a fornitori: il file degli pseudonimi lo trasmette la scuola. "
	unset := goodFacts()
	unset.managedBy = ""
	for _, c := range []struct {
		name                   string
		f                      facts
		declaration, suppliers string
	}{
		{"unset", unset, "Indica chi gestisce Scrinium in «Anno scolastico», «Scheda tecnica».", ""},
		{"school", goodFacts(), "La scuola gestisce Scrinium direttamente: firma un'auto-attestazione, acquisito il parere dell'RPD.",
			noSupplier + "La scuola gestisce Scrinium direttamente, senza un responsabile esterno."},
		{"partner", partnerFacts(), "Partner: Assistenza Fittizia Srl.",
			noSupplier + "Partner tecnologico della scuola: Assistenza Fittizia Srl. La designazione a responsabile del trattamento (art. 28) e gli eventuali sub-responsabili vanno verificati dalla scuola."},
	} {
		t.Run(c.name, func(t *testing.T) {
			wantCheck(t, principalChecks(c.f, goodInitiative()), schoolPartnerEntry, docs.ToFill, c.declaration)
			if c.suppliers != "" {
				wantCheck(t, technicalChecks(c.f), suppliersEntry, docs.ToFill, c.suppliers)
			}
		})
	}
}

// Without the texts of the authorization there is nothing to point to, and
// each text counts only for its own entry.
func TestChecklists_AuthorizationTexts(t *testing.T) {
	for _, opinion := range []bool{false, true} {
		i := goodInitiative()
		i.dpoOpinion, i.trainingNotes = opinion, !opinion
		checks := principalChecks(goodFacts(), i)
		if got := find(t, checks, dpiaEntry).Evidence != ""; got != opinion {
			t.Errorf("opinion %v: evidence of the DPIA = %v", opinion, got)
		}
		if got := find(t, checks, informedEntry).Evidence != ""; got == opinion {
			t.Errorf("notes %v: evidence of the training = %v", !opinion, got)
		}
	}
}

// A route out of the approved list turns the three entries that depend on the
// check into «No», with the routes and without the text of the good outcome.
func TestChecklists_UnapprovedRoutes(t *testing.T) {
	f := goodFacts()
	f.unapproved = []string{"GET /a", "POST /b"}
	f.routes = append(f.routes, f.unapproved...)
	checks := allChecks(f, goodInitiative())
	entries := []string{separationPrincipal, separationTechnical, noRejoining}
	for _, text := range entries {
		wantCheck(t, checks, text, docs.No, "Rotte fuori dall'elenco approvato: 2 (GET /a, POST /b).")
	}
	for _, c := range checks {
		if !slices.Contains(entries, plain(c.Text)) && c.Answer == docs.No {
			t.Errorf("%q = No, but it does not depend on the routes", c.Text)
		}
	}
}

func TestChecklists_SecondFactor(t *testing.T) {
	f := goodFacts()
	wantCheck(t, technicalChecks(f), mfaEntry, docs.Yes, "Codice a tempo (TOTP) a ogni accesso. Dopo 15 minuti è richiesto di nuovo per ricerche, export, stampe, revoche, cambio delle chiavi, registro e chiusura dell'anno.")
	f.externalIdP = true
	wantCheck(t, technicalChecks(f), mfaEntry, docs.Yes, "Il secondo fattore è del provider di accesso della scuola; Scrinium rifiuta gli accessi senza.")
}

func TestChecklists_BrokenLog(t *testing.T) {
	f := goodFacts()
	f.log = audit.Report{RowsChecked: 42, FirstBrokenSeq: 17}
	checks := allChecks(f, goodInitiative())
	wantCheck(t, checks, logPrincipal, docs.No, "Alterazione rilevata alla riga n. 17 del registro.")
	wantCheck(t, checks, logTechnical, docs.No, logText+anchoringOn)
}

func TestChecklists_Accounts(t *testing.T) {
	f := goodFacts()
	for n, want := range map[int64]string{0: "1 DS, 0 docenti", 1: "1 DS, 1 docente", 2: "1 DS, 2 docenti"} {
		f.teachers = n
		wantCheck(t, technicalChecks(f), aclEntry, docs.Yes, "Account attivi: "+want+accountsEnd)
	}
}

// Whatever Scrinium knows, or does not, some entries are answered by hand.
func TestChecklists_EntriesByHandAreNeverAnswered(t *testing.T) {
	bad := goodFacts()
	bad.unapproved = []string{"GET /x"}
	bad.log = audit.Report{FirstBrokenSeq: 1}
	external := goodFacts()
	external.externalIdP, external.desktop = true, true
	for name, f := range map[string]facts{"zero": {}, "good": goodFacts(), "partner": partnerFacts(), "bad": bad, "external": external} {
		for _, i := range []initiativeFacts{{}, goodInitiative()} {
			for _, text := range byHand {
				if c := find(t, allChecks(f, i), text); c.Answer != docs.ToFill {
					t.Errorf("%s facts: %q = %v, want it to fill in", name, text, c.Answer)
				}
			}
		}
	}
}

// Without facts nothing that needs a check is a «Sì».
func TestChecklists_ZeroFacts(t *testing.T) {
	checks := allChecks(facts{}, initiativeFacts{})
	for _, text := range []string{logPrincipal, logTechnical} {
		if c := find(t, checks, text); c.Answer != docs.No {
			t.Errorf("%q = %v without a verification, want No", text, c.Answer)
		}
	}
	wantCheck(t, checks, accessEntry, docs.Yes, "Docenti abilitati: 0. Nomi e periodi nella sezione 3.")
	wantCheck(t, checks, encryptionEntry, docs.Yes, encryptionText+"Nessun backup eseguito.")
	if e := find(t, checks, logTechnical).Evidence; !strings.HasSuffix(e, anchoringOff) {
		t.Errorf("evidence = %q, want %q", e, anchoringOff)
	}
}

// Scrinium does not know what the school has signed and filed.
func TestDossierDocuments(t *testing.T) {
	list := dossierDocuments(goodFacts(), "Fornitore Fittizio Srl")
	want := []string{
		"Verbale di autorizzazione dell'iniziativa IA", "Valutazione di maturità del deployer", "Formazione e informativa agli utenti",
		"DPIA", "Elenco docenti autorizzati", "Dichiarazione del partner tecnologico della scuola",
		"Dichiarazione del partner tecnologico IA", "Log e report di audit", "Verbale di cancellazione",
	}
	if len(list) != len(want) {
		t.Fatalf("%d documents, want %d", len(list), len(want))
	}
	for i, c := range list {
		if plain(c.Text) != want[i] || c.Answer != docs.ToFill || c.Evidence == "" {
			t.Errorf("document %d = %+v, want %q to fill in, with its origin", i+1, c, want[i])
		}
	}
	wantCheck(t, list, "Dichiarazione del partner tecnologico IA", docs.ToFill,
		"Partner tecnologico IA: Fornitore Fittizio Srl (All. §14). Con la checklist allegata a questo fascicolo.")
}

// The declaration to keep depends on who manages Scrinium.
func TestDossierDocuments_Management(t *testing.T) {
	const draft = "Bozza da Scrinium: «Anno scolastico», «Scheda tecnica»."
	for _, c := range []struct {
		name     string
		f        facts
		evidence string
	}{
		{"unset", facts{}, "Partner tecnologico della scuola. " + draft},
		{"school", goodFacts(), "La scuola gestisce Scrinium direttamente: al suo posto, l'auto-attestazione firmata dal Dirigente Scolastico. " + draft},
		{"partner", partnerFacts(), "Assistenza Fittizia Srl. " + draft},
	} {
		t.Run(c.name, func(t *testing.T) {
			wantCheck(t, dossierDocuments(c.f, "Fornitore Fittizio Srl"), "Dichiarazione del partner tecnologico della scuola", docs.ToFill, c.evidence)
		})
	}
}

// The checklist of the supplier is blank: the wording is tested in test/api.
func TestSupplierChecks(t *testing.T) {
	list := supplierChecks()
	if len(list) != 14 {
		t.Fatalf("%d requirements, want 14", len(list))
	}
	for _, c := range list {
		if c.Text == "" || c.Answer != docs.ToFill || c.Evidence != "" {
			t.Errorf("%+v, want a requirement to fill in without evidence", c)
		}
	}
}
