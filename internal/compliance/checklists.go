package compliance

import (
	"fmt"
	"strings"

	"github.com/onlitest/scrinium/internal/docs"
)

// The entries repeat the annex to DM 215/2026 word for word. docs.Yes is only
// for what the application guarantees or has just checked; what only the school
// can know stays docs.ToFill (docs/specs/fetta-8.md §2.2).

const tableEvidence = "La tabella è in Scrinium, su un'installazione della scuola, in un archivio cifrato " +
	"(DM 215/2026, art. 6, c. 14). Collocazione da confermare con l'RPD."

// dossierDocuments are the documents of the minimum dossier (§6), with the
// declaration of the AI partner that §5, §14 and §15.3 ask for. The application
// cannot know what the school has signed and filed.
func dossierDocuments(f facts, aiPartner string) []docs.Check {
	return []docs.Check{
		{Text: "Verbale di autorizzazione dell'iniziativa IA", Evidence: "Dirigente Scolastico. Da Scrinium: iniziativa, scheda «Verbale». Va firmato."},
		{Text: "Valutazione di maturità del deployer", Evidence: "Dirigente Scolastico. Riguarda dati, competenze, consapevolezza e coinvolgimento del personale."},
		{Text: "Formazione e informativa agli utenti", Evidence: "Istituzione scolastica. Interazione con l'IA, regole d'uso, divieto di inserire dati personali, canali di segnalazione."},
		{Text: "DPIA", Evidence: "Dirigente Scolastico, acquisite le valutazioni del DPO (art. 35 GDPR)."},
		{Text: "Elenco docenti autorizzati", Evidence: "Dirigente Scolastico. Sezione 3 di questo fascicolo."},
		{Text: "Dichiarazione del partner tecnologico della scuola", Evidence: f.byManager(
			"Partner tecnologico della scuola.",
			"La scuola gestisce Scrinium direttamente: al suo posto, l'auto-attestazione firmata dal Dirigente Scolastico.",
			f.partner.Name+".",
		) + " Bozza da Scrinium: «Anno scolastico», «Scheda tecnica»."},
		{Text: "Dichiarazione del partner tecnologico IA", Evidence: fmt.Sprintf("Partner tecnologico IA: %s (All. §14). Con la checklist allegata a questo fascicolo.", aiPartner)},
		{Text: "Log e report di audit", Evidence: "Da Scrinium: «Registro», PDF delle consultazioni e report di integrità."},
		{Text: "Verbale di cancellazione", Evidence: "Da Scrinium, alla chiusura dell'anno scolastico."},
	}
}

// principalChecks is the final checklist for the principal (§15.3).
func principalChecks(f facts, i initiativeFacts) []docs.Check {
	return []docs.Check{
		{
			Text: "Finalità dell'iniziativa IA definita e documentata", Answer: docs.Yes,
			Evidence: "La finalità è indicata all'inizio di questo fascicolo e nel verbale di autorizzazione.",
		},
		{Text: "Valutazione di maturità del deployer"},
		{Text: "Verifica esclusione pratiche vietate e usi ad alto rischio non autorizzati"},
		{Text: "DPIA effettuata (con RPD/DPO)", Evidence: when(i.dpoOpinion, "Nel verbale di autorizzazione è annotato il parere dell'RPD/DPO.")},
		{
			Text: "Separazione Dominio A (registro) / Dominio B (Sistema IA) verificata", Answer: docs.AnswerOf(f.routesOK()),
			Evidence: f.routesEvidence("Scrinium non ha collegamenti con sistemi IA: verso di loro esce solo un file di pseudonimi scaricato da una persona."),
		},
		{Text: "Tabella di transcodifica collocata nel registro/anagrafica (Dominio A)", Evidence: tableEvidence},
		{
			Text: "Dichiarazione del partner tecnologico della scuola acquisita",
			Evidence: f.byManager(
				"Indica chi gestisce Scrinium in «Anno scolastico», «Scheda tecnica».",
				"La scuola gestisce Scrinium direttamente: firma un'auto-attestazione, acquisito il parere dell'RPD.",
				"Partner: "+f.partner.Name+".",
			),
		},
		{Text: "Dichiarazione del partner tecnologico IA acquisita", Evidence: fmt.Sprintf("Partner: %s.", i.aiPartner)},
		{
			Text: "Accessi limitati a Dirigente Scolastico e Docenti interessati (ACL nominative)", Answer: docs.Yes,
			Evidence: fmt.Sprintf("Docenti abilitati: %d. Nomi e periodi nella sezione 3.", i.teachers),
		},
		{Text: "Log accessi alla tabella attivi e verificabili", Answer: docs.AnswerOf(f.log.OK), Evidence: f.logEvidence()},
		{
			Text:     "Docenti informati sui prompt non identificativi",
			Evidence: when(i.trainingNotes, "Nel verbale di autorizzazione sono annotate date e note su informativa e formazione."),
		},
		{
			Text:     "Studenti sensibilizzati sul divieto di inserire dati personali",
			Evidence: "Il foglio di consegna delle credenziali riporta il divieto.",
		},
		{
			Text: "Cancellazione irreversibile pianificata a fine anno scolastico", Answer: docs.Yes,
			Evidence: fmt.Sprintf("L'iniziativa scade il %s, l'anno scolastico finisce il %s. La chiusura dell'anno distrugge la chiave di epoca e produce il verbale di cancellazione. Distrutto anche il foglio di recupero, pseudonimi e password non si aprono più, nemmeno dai backup.", i.expiresOn, i.yearEndsOn),
		},
	}
}

func when(ok bool, evidence string) string {
	if ok {
		return evidence
	}
	return ""
}

// technicalChecks is the checklist for the school's technology partner (§15.4).
func technicalChecks(f facts) []docs.Check {
	// The log reveals an alteration but cannot prevent it: whether that is
	// enough is for the school to say.
	logging := docs.ToFill
	if !f.log.OK {
		logging = docs.No
	}
	return []docs.Check{
		{
			Text: "Generazione pseudonimi casuali (CSPRNG, almeno 128 bit) non derivati da dati personali", Answer: docs.Yes,
			Evidence: "128 bit dal generatore crittografico del sistema; nessun dato personale entra nel calcolo.",
		},
		{Text: "Tabella di transcodifica in area protetta del registro/anagrafica (Dominio A)", Evidence: tableEvidence},
		{
			Text: "Separazione strutturale Dominio A / Dominio B verificata e attestata", Answer: docs.AnswerOf(f.routesOK()),
			Evidence: f.routesEvidence("Le rotte esposte coincidono con l'elenco approvato, che non ne prevede per sistemi IA."),
		},
		{
			Text: "ACL nominative e segregazione accessi per ruolo", Answer: docs.Yes,
			Evidence: f.accountsEvidence(),
		},
		{Text: "MFA obbligatoria o misura equivalente per profili abilitati", Answer: docs.Yes, Evidence: f.mfaEvidence()},
		{
			Text:     "Assenza API/query/vista/export/job di ricongiungimento verso il Dominio B (test negativo)",
			Answer:   docs.AnswerOf(f.routesOK()),
			Evidence: f.routesEvidence(fmt.Sprintf("Rotte controllate: %d, tutte nell'elenco approvato della versione %s.", len(f.routes), f.version)),
		},
		{
			Text: "Cifratura a riposo o misure equivalenti per tabella e backup", Answer: docs.Yes,
			Evidence: "Nomi degli studenti, pseudonimi e password iniziali sono cifrati con AES-256-GCM. " +
				"Le chiavi si aprono con la password degli utenti abilitati o con il foglio di recupero. " +
				"Gli altri dati, anche nei backup, non sono cifrati da Scrinium. " + f.backupEvidence(),
		},
		{
			Text: "Logging completo, immodificabile, di accessi/modifiche/export/cancellazioni", Answer: logging,
			Evidence: "Registra ricerche, export, stampe, modifiche e cancellazioni, non gli elenchi solo visualizzati. " +
				"Catena di impronte SHA-256 con firma Ed25519: rileva le righe alterate, ma non impedisce di alterarle " +
				"né si accorge se mancano le ultime (sezione 3). Da valutare con l'RPD. " + f.anchoringEvidence(),
		},
		{
			Text: "Funzione di cancellazione irreversibile con report finale", Answer: docs.Yes,
			Evidence: fmt.Sprintf("La chiusura dell'anno distrugge la chiave di epoca. Distrutto anche il foglio di recupero, pseudonimi e password dell'anno non si aprono più, nemmeno dai backup. I nomi degli studenti restano fino alla pulizia degli studenti. Verbali di cancellazione prodotti: %d.", f.deletions),
		},
		{
			Text: "Gestione sub-responsabili e conformità art. 28 GDPR",
			Evidence: "Scrinium non invia dati personali a fornitori: il file degli pseudonimi lo trasmette la scuola." + f.byManager(
				"",
				" La scuola gestisce Scrinium direttamente, senza un responsabile esterno.",
				" Partner tecnologico della scuola: "+f.partner.Name+". La designazione a responsabile del trattamento (art. 28) e gli eventuali sub-responsabili vanno verificati dalla scuola.",
			),
		},
	}
}

func (f facts) accountsEvidence() string {
	teachers := "docenti"
	if f.teachers == 1 {
		teachers = "docente"
	}
	return fmt.Sprintf("Account attivi: %d DS, %d %s. Scrinium non prevede un ruolo ATA. Il docente usa le credenziali delle sole iniziative per cui è abilitato, nel periodo indicato.", f.principals, f.teachers, teachers)
}

// routesEvidence is ok unless the check of the routes contradicts it.
func (f facts) routesEvidence(ok string) string {
	if f.routesOK() {
		return ok
	}
	return fmt.Sprintf("Rotte fuori dall'elenco approvato: %d (%s).", len(f.unapproved), strings.Join(f.unapproved, ", "))
}

func (f facts) logEvidence() string {
	if f.log.OK {
		return fmt.Sprintf("Righe del registro controllate: %d, nessuna alterazione rilevata.", f.log.RowsChecked)
	}
	return fmt.Sprintf("Alterazione rilevata alla riga n. %d del registro.", f.log.FirstBrokenSeq)
}

func (f facts) mfaEvidence() string {
	if f.externalIdP {
		return "Il secondo fattore è del provider di accesso della scuola; Scrinium rifiuta gli accessi senza."
	}
	return "Codice a tempo (TOTP) a ogni accesso. Dopo 15 minuti è richiesto di nuovo per ricerche, export, stampe, " +
		"revoche, cambio delle chiavi, registro e chiusura dell'anno."
}

func (f facts) backupEvidence() string {
	if f.lastBackup == nil {
		return "Nessun backup eseguito."
	}
	return "Ultimo backup: " + docs.Date(*f.lastBackup) + "."
}

func (f facts) anchoringEvidence() string {
	if f.anchoring {
		return "Ancoraggio OpenTimestamps attivo."
	}
	return "Ancoraggio OpenTimestamps non attivo."
}

// supplierChecks is the checklist for the AI partner (§15.5), who fills it in.
func supplierChecks() []docs.Check {
	return []docs.Check{
		{Text: "Provisioning delle utenze con il solo ID pseudonimo e gli attributi tecnici/didattici minimi privi di elementi che consentano l'identificazione diretta o indiretta del soggetto interessato (elenco dei campi ricevuti)"},
		{Text: "Assenza di raccolta o richiesta di elementi identificativi in fase di attivazione, autenticazione, erogazione e assistenza"},
		{Text: "Assenza di API, integrazioni o funzioni di ricongiungimento verso il Dominio A (test negativo documentato)"},
		{Text: "Esclusione dell'addestramento, affinamento o miglioramento del Sistema di IA con informazioni conferite, prompt e output"},
		{Text: "Nessun utilizzo di informazioni conferite, prompt e output al di fuori del perimetro del servizio affidato"},
		{Text: "Adozione di adeguate misure di sicurezza e procedure di gestione degli incidenti"},
		{Text: "Log con contenuti minimizzati, protetti da alterazioni e accessi non autorizzati; accessi tracciati e report disponibili per le verifiche"},
		{Text: "Politica di conservazione documentata per prompt, output, file e log; restituzione ove richiesta e cancellazione irreversibile a fine anno scolastico, con report"},
		{Text: "Elenco aggiornato di componenti di terze parti e subfornitori, con obblighi equivalenti e comunicazione preventiva delle variazioni"},
		{Text: "Infrastrutture di erogazione e conservazione localizzate nell'UE/SEE; qualificazioni per i servizi cloud della PA ove applicabili"},
		{Text: "Procedure di gestione degli incidenti con segnalazione tempestiva all'Istituzione Scolastica, inclusi gli eventi che interessino la separazione dei domini"},
		{Text: "Informazione agli utenti dell'interazione con il Sistema di IA"},
		{Text: "Valutazione del Sistema di IA ai sensi dell'AI Act e relativa dichiarazione [anche ai sensi dell'art. 6 (4) AI Act ove ne ricorrano i presupposti]"},
		{Text: "Documentazione tecnica e funzionale disponibile e aggiornata; dichiarazione di conformità sottoscritta"},
	}
}
