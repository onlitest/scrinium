# 08 · Documenti e stampe

Questo documento descrive anche il **modello Excel per l'import** degli
studenti, l'unico file che l'app mette a disposizione nella fetta 1 (vedi
[sotto](#modello-excel-per-limport-degli-studenti)).

Tutti i PDF sono generati **lato server da template** (identici in tutte le
modalità), in memoria, e inviati al client senza salvare file su disco. Nessun
documento contiene nomi di studenti o pseudonimi, salvo il foglio di consegna
delle credenziali.

## Documenti prodotti

| Documento | Modello | Contenuto | Generato da | US |
|---|---|---|---|---|
| Verbale di autorizzazione dell'iniziativa | All. §15.1 | Dati dell'iniziativa (nome, sistema e partner IA, finalità, coorti senza dettagli identificativi, periodo) ed elenco dei docenti abilitati; RPD/DPO, informativa e riesame facoltativi: se vuoti, righe da compilare a mano | DS | US-17 |
| Registro delle consultazioni | All. §15.2 | Righe di `consultation` filtrate, in orizzontale, al massimo 5000; mai nomi di studenti né pseudonimi. Le note solo a scelta del DS, con avviso | DS | US-29 |
| Elenco dei docenti autorizzati | All. §6 | Sezione del fascicolo dell'iniziativa, da `initiative_grant`: docente, periodo, autorizzato da, ultimo riesame | DS | US-07, US-39 |
| Report di integrità dei log | — | Esito della verifica, prima riga alterata, prove OTS; impronta dei dati, firma Ed25519 dell'app e chiave pubblica | DS | US-30 |
| Verbale di pulizia studenti | — | Numero di studenti, data, esecutore; senza nomi | DS | US-15 |
| Verbale di cancellazione | All. §12 | Data, oggetto, numero di credenziali distrutte, esito, esecutore, digest dei log e prova OpenTimestamps; senza nomi né pseudonimi | DS | US-36 |
| Foglio di recupero | — | QR e parole BIP-39 della chiave di recupero e della chiave di epoca, codice di controllo, istruzioni di custodia. Nella fetta 1 è un'anteprima HTML stampata con `window.print()`, non un PDF del server | DS | US-10 |
| Modello di import degli studenti | — | File Excel da compilare: vedi sotto | DS, Doc | US-12 |
| Fogli di consegna delle credenziali | — | Vedi sotto | DS, Doc | US-22 |
| Fascicolo dell'iniziativa | All. §6, §15.3, §15.5 | Documenti da conservare, checklist precompilata, docenti autorizzati, checklist in bianco per il fornitore dell'IA | DS | US-39 |
| Scheda tecnica della scuola | All. §13, §15.4 | Checklist precompilata, bozza della dichiarazione del partner tecnologico o dell'auto-attestazione della scuola, limiti dichiarati | DS | US-40 |

I verbali hanno in testa il logo a sinistra e la scuola a destra; nel piè di
pagina titolo, numero di pagina, «Generato con Scrinium · un progetto di
Onlitest APS», data e, se il verbale cita una riga del registro, la sua impronta
SHA-256. Margini di 15 mm, fondo bianco. Colori e caratteri sono in
[13 · Stile](13-stile.md).

## Foglio di consegna delle credenziali

Il foglio, se perso, lega nome e pseudonimo: è un **pezzo della tabella di
transcodifica su carta**. La stampa è quindi una reidentificazione tracciata.

Tre pannelli larghi 1 : 1,25 : 1, che con i margini di stampa fanno tre parti di
carta uguali. Il tagliando si piega **a Z** e si pinza ai quattro angoli: fuori
restano solo la matrice con scuola, classe e nome, e il retro bianco.

| Parte | Contenuto |
|---|---|
| Sinistra – **matrice staccabile** | Intestazione della scuola, classe (se disponibile), cognome e nome (oppure mail, oppure codice registro); «Taglia questa parte e restituiscila» |
| Centro e destra, in alto | Nome utente (pseudonimo) su tutta la larghezza e validità della credenziale (al massimo il 31/08) |
| Centro | Password iniziale; nome dell'iniziativa; avviso fisso: si usa un sistema di IA (AI Act art. 50), non inserire nomi, immagini, dati sulla salute o sulla famiglia (All. §8.2) |
| Destra | **Istruzioni per lo studente**, diverse per ogni iniziativa: le scrive il DS (al massimo 4 righe di 60 caratteri), con un testo predefinito |

Chi fa che cosa:

1. Il responsabile dell'iniziativa taglia, piega e pinza i tagliandi, poi li dà
   chiusi ai docenti che li consegnano.
2. Chi consegna dà il tagliando allo studente, gli chiede di tagliare la matrice, la
   ritira e la distrugge. Il resto rimane allo studente.
3. I tagliandi degli assenti tornano completi al responsabile dell'iniziativa.

Regole:
- Password senza caratteri ambigui, con almeno una maiuscola, a gruppi di 4,
  ≥ 60 bit.
- Pseudonimo nel formato scelto per l'iniziativa (esadecimale 8-4-4-4-12,
  base32 a 26 caratteri o sillabe a 47), con il prefisso e il suffisso facoltativi.
- Pseudonimo e password in carattere monospaziato con **le cifre in
  grassetto**, per distinguerle dalle lettere.
- **Nessun QR che contenga il nome.** Il QR di login (solo indirizzo della
  piattaforma e nome utente) è previsto in fase 2.
- **Una classe per foglio.** Ogni classe inizia su un foglio nuovo e studenti
  di classi diverse non stanno mai sullo stesso foglio, così un fascicolo si
  consegna a una sola classe senza ritagliare o smistare tagliandi. Se la
  selezione comprende più classi, la stampa produce un blocco di fogli per
  ciascuna, nell'ordine classe e sezione; gli studenti senza classe formano un
  blocco a parte.
- Le istruzioni per chi consegna occupano il posto del primo tagliando di **ogni
  blocco di classe**, con un'infografica su piega e pinzatura, la classe e il
  numero di tagliandi del blocco, così ogni fascicolo è autosufficiente.
- Pagina generata in memoria e mandata alla stampante (finestra di stampa del
  sistema), senza file nella cartella Download; riga in `consultation` con tipo `print` e causale «consegna
  credenziali»; una ristampa richiede una causale scritta.

## Modello Excel per l'import degli studenti

Il modello è `/assets/modello-import-studenti.xlsx` (sorgente
`web/public/assets/modello-import-studenti.xlsx`), scaricabile dalla pagina
«Studenti e classi» con il link «Scarica il modello Excel», nel menu accanto a
«Importa da Excel». Il foglio «ISTRUZIONI» lo spiega alla scuola.

- Il file si legge **solo nel browser**: non arriva al server e non viene
  salvato. Il server riceve solo righe già cifrate
  (`POST /api/v1/students/import`), tutto o niente.
- Si leggono solo i fogli `DATI_CLASSI` e `DATI_STUDENTI`; le intestazioni si
  cercano per nome in qualunque ordine e le colonne in più si ignorano (né
  cifrate né inviate).
- `DATI_CLASSI`: `ANNO_SCOLASTICO` (primo anno dell'anno selezionato),
  `INDIRIZZO`, `CLASSE` (1–5), `SEZIONE` (1–3 lettere),
  `IDENTIFICATIVO_UNIVOCO` (serve solo a collegare gli studenti).
- `DATI_STUDENTI`: `IDENTIFICATIVO_CLASSE`, `COGNOME`, `NOME`, `MAIL`,
  `CODICE_REGISTRO` (codice del registro elettronico); almeno uno dei
  quattro campi anagrafici è compilato.
- Gli studenti già presenti si riconoscono dall'indice cieco `lookup_hmac`
  (identificativo esterno, altrimenti mail) e si aggiornano.
- Le righe non valide si mostrano nell'anteprima con foglio, riga e motivo, e
  si escludono; se nessuna riga è valida non si invia nulla.

Regole complete (limiti, duplicati, messaggi) nella
[specifica della fetta 1, §8](specs/fetta-1.md#8-import-da-excel).

## Fascicolo dell'iniziativa e scheda tecnica

L'Allegato (§6) chiede al DS un **fascicolo documentale minimo prima dell'avvio
di ogni iniziativa**. Scrinium genera ciò che può:

- il **fascicolo**, uno per iniziativa, dalla scheda «Fascicolo» (US-39): elenco
  dei documenti da conservare, checklist §15.3, docenti autorizzati, spazio per la
  firma e, su pagine da staccare, la checklist §15.5 in bianco per il fornitore
  dell'IA;
- la **scheda tecnica**, una per installazione, da «Anno scolastico» (US-40):
  checklist §15.4, bozza della dichiarazione del partner tecnologico della scuola
  (§13) o dell'auto-attestazione della scuola, e **limiti dichiarati**. Va allegata a ogni fascicolo.

«Sì» compare solo per ciò che Scrinium garantisce o controlla in quel momento; il
resto è «Sì / No» da cerchiare. Le rotte esposte si confrontano con l'elenco
approvato (`api/allowed_routes.txt`) e si elencano solo se il controllo fallisce.

> Se la scuola gestisce Scrinium da sola non c'è un partner tecnologico, e il decreto
> non disciplina il caso. Il DS indica chi gestisce Scrinium: con un partner la scheda
> contiene la sua dichiarazione, altrimenti un'auto-attestazione della scuola, da
> firmare acquisito il parere dell'RPD
> ([fetta 8, §2.8](specs/fetta-8.md#28-chi-gestisce-scrinium)).

Restano alla scuola la valutazione di maturità del deployer, la DPIA e
l'informativa agli utenti. I PDF non si conservano nell'app: si rigenerano quando
serve e ogni download viene riportato nel registro. Il report del test di
non-ricongiungimento e la SBOM restano artefatti della pipeline
([11](11-repository-ci-e-rilascio.md)). Regole complete nella
[specifica della fetta 8](specs/fetta-8.md).
