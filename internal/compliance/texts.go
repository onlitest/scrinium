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

// limits are the declared limits of docs/09-sicurezza-e-conformita.md.
var limits = []docs.Statement{
	{Label: "Registro in locale", Text: "Chi amministra il computer può alterare i file: Scrinium permette di " +
		"accorgersene, non lo impedisce. Se mancano le ultime righe la verifica non se ne accorge: conserva altrove i " +
		"report di integrità e le prove."},
	{Label: "Password e foglio", Text: "La protezione dipende dalla robustezza delle password e dalla custodia del " +
		"foglio di recupero. Chi ha il foglio può subentrare al DS senza autorizzazione; l'uso dentro Scrinium resta nel registro."},
	{Label: "Computer compromesso", Text: "Un programma malevolo sul computer di un utente collegato può leggere ciò che " +
		"l'utente vede."},
	{Label: "Docente revocato", Text: "Chi avesse conservato una copia di una chiave potrebbe usarla su dati ottenuti " +
		"per altra via, per esempio un vecchio backup. Dopo una revoca conviene cambiare le chiavi e cancellare i " +
		"backup precedenti."},
	{Label: "Blocco temporaneo", Text: "Dopo 30 minuti i tentativi di accesso possono riprendere. Ogni tentativo resta " +
		"registrato e ogni blocco è segnalato al DS."},
	{Label: "Chiave di epoca", Text: "Il computer o il server su cui è in esecuzione Scrinium conosce la chiave di epoca finché " +
		"l'anno è aperto. Da sola non basta a leggere nomi e pseudonimi."},
}
