package compliance

import "github.com/onlitest/scrinium/internal/docs"

// declaration is what the school's technology partner commits to (annex §13),
// word for word.
var declaration = []docs.Statement{
	{Label: "Ruolo privacy", Text: "Il partner tecnologico è designato responsabile del trattamento, secondo istruzioni " +
		"documentate dell'Istituzione Scolastica, ai sensi dell'art. 28 GDPR."},
	{Label: "Separazione dei domini", Text: "Attesta che la tabella di transcodifica è custodita esclusivamente nel " +
		"Dominio A e che non esistono percorsi tecnici — API, query, viste, export, job ETL — attraverso i quali il " +
		"Dominio B possa accedere ai dati identificativi. Qualora il medesimo soggetto operi su entrambi i Domini, " +
		"quale ipotesi residuale, attesta altresì la separazione delle strutture organizzative, la segregazione degli " +
		"ambienti e dei privilegi di accesso, il divieto di accessi incrociati e il tracciamento rafforzato delle " +
		"relative operazioni, allegando evidenza documentale delle misure adottate."},
	{Label: "Misure di sicurezza", Text: "Attesta l'adozione di misure tecniche e organizzative ai sensi dell'art. 32 " +
		"GDPR. In particolare, segregazione accessi, cifratura o misure equivalenti, logging immodificabile, backup " +
		"protetti, procedure di cancellazione irreversibile."},
	{Label: "Sub-responsabili", Text: "Dichiara l'eventuale ricorso a sub-responsabili e garantisce che siano vincolati " +
		"da obblighi equivalenti."},
	{Label: "Cancellazione / restituzione", Text: "Si impegna alla cancellazione o restituzione dei dati al termine del " +
		"trattamento, inclusa la tabella di transcodifica, con produzione di attestazione."},
	{Label: "Audit e ispezioni", Text: "Mette a disposizione le informazioni necessarie a dimostrare il rispetto degli " +
		"obblighi e consente audit secondo modalità concordate."},
}

// selfAttestation is what the school states when it manages Scrinium itself: a
// case that annex §13 does not cover, so these are our words
// (docs/specs/fetta-8.md §2.5).
var selfAttestation = []docs.Statement{
	{Label: "Ruolo privacy", Text: "L'Istituzione scolastica, titolare del trattamento, installa e gestisce Scrinium " +
		"direttamente. Nessun soggetto esterno accede alla tabella di transcodifica per configurazione o manutenzione."},
	{Label: "Separazione dei domini", Text: "Attesta che la tabella di transcodifica è custodita esclusivamente nel " +
		"Dominio A e che non esistono percorsi tecnici — API, query, viste, export, job ETL — attraverso i quali il " +
		"Dominio B possa accedere ai dati identificativi."},
	{Label: "Misure di sicurezza", Text: "Attesta l'adozione di misure tecniche e organizzative ai sensi dell'art. 32 " +
		"GDPR. In particolare, segregazione degli accessi, cifratura dei dati identificativi, registro delle operazioni " +
		"che rende rilevabili le alterazioni nei limiti della sezione 3, custodia protetta dei backup, procedure di " +
		"cancellazione irreversibile."},
	{Label: "Affidamento a terzi", Text: "Se affiderà installazione o assistenza a un soggetto esterno che può accedere " +
		"ai dati, si impegna a designarlo responsabile del trattamento ai sensi dell'art. 28 GDPR e ad acquisirne la " +
		"dichiarazione (All. §13)."},
	{Label: "Cancellazione", Text: "Si impegna alla cancellazione irreversibile della tabella di transcodifica al " +
		"termine dell'anno scolastico, con produzione del verbale."},
	{Label: "Verifiche", Text: "Conserva le informazioni necessarie a dimostrare il rispetto degli obblighi e le mette " +
		"a disposizione dell'RPD e delle autorità competenti."},
}

// limits are the declared limits of docs/09-sicurezza-e-conformita.md. Who reads
// the sheet may not know Scrinium: each entry explains the terms it uses.
var limits = []docs.Statement{
	{Label: "Registro delle operazioni", Text: "Scrinium annota in un registro ricerche, export, stampe, modifiche e cancellazioni. Chi dispone dei " +
		"privilegi di amministratore sul computer può modificarne i file. La verifica di integrità rileva " +
		"l'alterazione delle singole righe, ma non la impedisce, e non rileva la rimozione delle righe finali " +
		"né la riscrittura completa del registro. Per rilevarle occorre il confronto con i report di " +
		"integrità e le prove di data conservati su un supporto separato."},
	{Label: "Password e foglio di recupero", Text: "Il foglio di recupero è un documento cartaceo che la scuola stampa all'apertura di ogni anno " +
		"scolastico. Contiene il codice con cui il Dirigente Scolastico può riottenere l'accesso ai dati se " +
		"perde la password, o con cui può subentrare un nuovo Dirigente. La protezione dei dati dipende dalla " +
		"robustezza delle password e dalla custodia del foglio: chiunque ne sia in possesso può subentrare al " +
		"Dirigente Scolastico, anche senza autorizzazione. L'uso del foglio in Scrinium è annotato nel " +
		"registro."},
	{Label: "Computer compromesso", Text: "Un programma malevolo in esecuzione sul computer può acquisire i dati visualizzati dall'utente " +
		"durante la sessione. La protezione del computer è a carico della scuola."},
	{Label: "Docente revocato", Text: "La revoca di un docente ne impedisce l'accesso tramite Scrinium. Un docente che abbia conservato " +
		"copia di una chiave di cifratura potrebbe utilizzarla su dati ottenuti con altri mezzi, per esempio " +
		"un backup precedente. Dopo una revoca si raccomanda di sostituire le chiavi e cancellare i backup " +
		"precedenti."},
	{Label: "Backup precedenti", Text: "Un backup è una copia dei dati a una certa data: le cancellazioni successive in Scrinium non lo " +
		"modificano. Con la password che un utente abilitato usava a quella data, un backup consente di " +
		"leggere i nomi degli studenti anche dopo la loro cancellazione. Dopo la chiusura dell'anno, " +
		"pseudonimi e password iniziali restano leggibili solo con il foglio di recupero di quell'anno, " +
		"finché non viene distrutto. I backup non più necessari vanno cancellati."},
	{Label: "Blocco temporaneo dell'account", Text: "L'account di un utente si blocca per 30 minuti dopo 5 accessi falliti in 10 minuti (password o " +
		"codice di verifica errati) o dopo 5 ricerche non consentite in 10 minuti. Al termine sono possibili " +
		"nuovi tentativi: il blocco rallenta chi prova a indovinare le credenziali, ma non lo esclude " +
		"definitivamente. Ogni tentativo è annotato nel registro e ogni blocco è segnalato al Dirigente " +
		"Scolastico."},
	{Label: "Chiave di epoca", Text: "La chiave di epoca è una delle chiavi che proteggono i dati di un anno scolastico. È conservata sul " +
		"computer o sul server in cui è installato Scrinium e viene distrutta alla chiusura dell'anno. Da " +
		"sola non consente di leggere nomi e pseudonimi, ma consente di leggere note e dettagli del registro."},
}
