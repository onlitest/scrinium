# Specifica · Fetta 8: fascicolo dell'iniziativa e accessibilità

Stesse regole delle fette [1](fetta-1.md)–[7](fetta-7.md), che restano valide
salvo dove questa specifica le cambia. I test si scrivono da qui, da
[`api/openapi.yaml`](../../api/openapi.yaml) e dalle
[user story](../user-stories.md), senza guardare il codice. Identificatori,
API, schema e commenti in inglese; testi dell'interfaccia in italiano.

## 1. Ambito

| Parte | Cosa copre |
|---|---|
| US-39 | Fascicolo dell'iniziativa (All. §6): documenti da conservare, checklist §15.3, docenti autorizzati, checklist §15.5 per il fornitore |
| US-40 | Scheda tecnica della scuola: checklist §15.4, bozza della dichiarazione §13, limiti |
| Accessibilità | Controllo automatico WCAG 2.1 AA delle schermate, focus dopo la chiusura dei dialoghi |

Nessuna migrazione: i documenti si generano ogni volta e non si conservano.

```
api/                          allowed_routes.txt + package api, which embeds it
internal/compliance/          facts of the installation, checklists, handler
internal/docs/                dossier.go, technical_sheet.go: the PDFs
web/src/app/features/initiatives/dossier/   tab «Fascicolo»
web/src/app/features/year/    section «Scheda tecnica» on /anno
web/e2e/15-accessibility.spec.ts
```

`allowed_routes.txt` passa da `test/nonrejoin/` ad `api/`, perché il programma lo
contiene e lo confronta con le proprie rotte (§2.6).

## 2. Fascicolo dell'iniziativa e scheda tecnica (US-39, US-40)

Il decreto non prevede un «kit di conformità». L'Allegato chiede (§6) un
**fascicolo documentale minimo prima dell'avvio di ogni iniziativa**, e tre
checklist (§15.3 per il DS, §15.4 per il partner della scuola, §15.5 per il
partner IA). Fornitore, DPIA e finalità cambiano da un'iniziativa all'altra;
l'installazione di Scrinium è una sola. Perciò i documenti sono due.

### 2.1 Rotte

| Rotta | Risposta | Audit, prima di rispondere |
|---|---|---|
| `POST /api/v1/initiatives/{initiative_id}/dossier` | PDF `fascicolo-<nome dell'iniziativa>.pdf` | entità `initiative` (id dell'iniziativa), azione `dossier_created` |
| `POST /api/v1/technical-sheet` | PDF `scheda-tecnica-AAAA-MM-GG.pdf` (giorno a Roma) | entità `technical_sheet`, azione `created` |

Senza corpo. Solo DS (`403 forbidden`), senza step-up; `404 not_found` se
l'iniziativa non esiste. Il fascicolo si genera in qualunque stato
dell'iniziativa, la scheda anche senza anni aperti. `after_data` =
`{"routes_ok": …, "log_ok": …}` in entrambi. Contengono nomi del personale, mai
di studenti, né pseudonimi. Nessuna richiesta a Internet. Non si conservano.

### 2.2 Regola delle risposte

La colonna della risposta vale:

- **«Sì»** solo se il programma lo garantisce o lo ha controllato in quel momento;
- **«No»** se un controllo è fallito;
- **«Sì / No»** in tutti gli altri casi: si cerchia a mano. Nella colonna
  dell'evidenza c'è una riga vuota da compilare, preceduta dal testo indicato
  sotto, se c'è.

Mai «Sì» per ciò che Scrinium non può sapere.

### 2.3 Forma

A4 verticale, testata e piè di pagina come gli altri verbali, con l'impronta
dell'ultima riga del registro **prima** di quella del documento. **Tutte le
tabelle usano lo stesso carattere.** I testi dell'Allegato sono riportati parola
per parola.

**«Riferimenti».** Fascicolo e scheda tecnica hanno, subito dopo «Come si usa»,
la riga «Riferimenti»: «All. = Allegato tecnico al DM 215/2026; § indica il
paragrafo.» La stessa riga è nel modulo per il fornitore, che viaggia da solo.

### 2.4 Fascicolo: titolo «Fascicolo dell'iniziativa IA»

**Dati.** «Istituzione scolastica», «Iniziativa IA», «Finalità didattica»,
«Sistema di IA», «Partner tecnologico IA», «Periodo» («dal GG/MM/AAAA al
GG/MM/AAAA»), «Data e ora», «Generato da», «Come si usa»: «L'Allegato tecnico
(§6) chiede questo fascicolo prima dell'avvio dell'iniziativa. Le risposte «Sì» e
«No» sono di Scrinium. Dove si legge «Sì / No» la risposta spetta alla scuola:
cerchiala e scrivi l'evidenza. Il fascicolo non sostituisce il parere dell'RPD.»
Poi «Riferimenti» (§2.3).

**«1. Documenti da conservare (All. §6)».** Colonne «Documento», «Presente»,
«Chi lo prepara e dove si trova». Tutte le risposte sono da compilare: Scrinium
non sa che cosa la scuola ha firmato e archiviato.

| Documento | Testo |
|---|---|
| Verbale di autorizzazione dell'iniziativa IA | «Dirigente Scolastico. Da Scrinium: iniziativa, scheda «Verbale». Va firmato.» |
| Valutazione di maturità del deployer | «Dirigente Scolastico. Riguarda dati, competenze, consapevolezza e coinvolgimento del personale.» |
| Formazione e informativa agli utenti | «Istituzione scolastica. Interazione con l'IA, regole d'uso, divieto di inserire dati personali, canali di segnalazione.» |
| DPIA | «Dirigente Scolastico, acquisite le valutazioni del DPO (art. 35 GDPR).» |
| Elenco docenti autorizzati | «Dirigente Scolastico. Sezione 3 di questo fascicolo.» |
| Dichiarazione del partner tecnologico della scuola | «Partner tecnologico della scuola. Bozza da Scrinium: «Anno scolastico», «Scheda tecnica».» |
| Dichiarazione del partner tecnologico IA | «Partner tecnologico IA: <partner> (All. §14). Con la checklist allegata a questo fascicolo.» |
| Log e report di audit | «Da Scrinium: «Registro», PDF delle consultazioni e report di integrità.» |
| Verbale di cancellazione | «Da Scrinium, alla chiusura dell'anno scolastico.» |

La dichiarazione del partner IA non è nella tabella del §6, ma la chiedono i §5,
§14 e §15.3.

**«2. Checklist finale per il Dirigente Scolastico (All. §15.3)».** Colonne
«Controllo», «Sì / No», «Evidenza»; 13 voci:

| Controllo | Risposta | Evidenza |
|---|---|---|
| Finalità dell'iniziativa IA definita e documentata | «Sì» (campo obbligatorio) | «La finalità è indicata all'inizio di questo fascicolo e nel verbale di autorizzazione.» |
| Valutazione di maturità del deployer | Da compilare | |
| Verifica esclusione pratiche vietate e usi ad alto rischio non autorizzati | Da compilare | |
| DPIA effettuata (con RPD/DPO) | Da compilare | se il campo «Parere dell'RPD/DPO o DPIA» non è vuoto: «Nel verbale di autorizzazione è annotato il parere dell'RPD/DPO.» |
| Separazione Dominio A (registro) / Dominio B (Sistema IA) verificata | Controllo delle rotte (§2.6) | «Scrinium non ha collegamenti con sistemi IA: verso di loro esce solo un file di pseudonimi scaricato da una persona.»; se fallito il testo del §2.6 |
| Tabella di transcodifica collocata nel registro/anagrafica (Dominio A) | Da compilare | «La tabella è in Scrinium, su un'installazione della scuola, in un archivio cifrato (DM 215/2026, art. 6, c. 14). Collocazione da confermare con l'RPD.» |
| Dichiarazione del partner tecnologico della scuola acquisita | Da compilare | «Se la scuola ha installato Scrinium in autonomia, il decreto non specifica chi la firma: da decidere con l'RPD.» |
| Dichiarazione del partner tecnologico IA acquisita | Da compilare | «Partner: <partner>.» |
| Accessi limitati a Dirigente Scolastico e Docenti interessati (ACL nominative) | «Sì» | «Docenti abilitati: N. Nomi e periodi nella sezione 3.» (N = righe della sezione 3) |
| Log accessi alla tabella attivi e verificabili | Verifica della catena | «Righe del registro controllate: N, nessuna alterazione rilevata.» o «Alterazione rilevata alla riga n. N del registro.» Consultazioni e prove le controlla il report di integrità ([fetta 7, §5](fetta-7.md#5-verifica-dellintegrità-us-30)) |
| Docenti informati sui prompt non identificativi | Da compilare | se il campo «Informativa e formazione: date e note» non è vuoto: «Nel verbale di autorizzazione sono annotate date e note su informativa e formazione.» |
| Studenti sensibilizzati sul divieto di inserire dati personali | Da compilare | «Il foglio di consegna delle credenziali riporta il divieto.» |
| Cancellazione irreversibile pianificata a fine anno scolastico | «Sì» | «L'iniziativa scade il GG/MM/AAAA, l'anno scolastico finisce il GG/MM/AAAA. La chiusura dell'anno distrugge la chiave di epoca e produce il verbale di cancellazione. Distrutto anche il foglio di recupero, pseudonimi e password non si aprono più, nemmeno dai backup.» |

**«3. Docenti autorizzati (All. §6)».** Prima della tabella: «Ogni docente in
elenco può consultare la tabella di transcodifica solo per questa iniziativa e
solo nel periodo indicato.» Colonne «Docente» (Cognome Nome), «Periodo»,
«Autorizzato da», «Ultimo riesame» («—» senza): tutte le abilitazioni di docenti a
questa iniziativa, anche scadute o future, per cognome e nome. Quelle revocate
non ci sono; le abilitazioni del DS non si elencano. Vuota, al posto di frase e
tabella: «Nessun docente autorizzato.»

**Firma.** «Attestazione», con data e firma del DS, come nel verbale di
autorizzazione.

**Modulo per il fornitore, su una pagina nuova**, perché si possa staccare e
mandare: non contiene nomi del personale. Titolo «Modulo per il fornitore.
Checklist tecnica per il partner tecnologico IA (All. §15.5)»: non si chiama
«Allegato», per non confonderlo con quello del decreto. Righe «Istituzione
scolastica» (nome), «Sistema di IA», «Partner tecnologico IA» e «Riferimenti»
(§2.3), poi la frase «Da compilare e firmare a cura del partner
tecnologico IA, insieme alla dichiarazione di conformità (All. §14).» Colonne
«Requisito», «Attuato», «Evidenza tecnica»; tutte le voci sono da compilare,
senza testo nell'evidenza:

1. Provisioning delle utenze con il solo ID pseudonimo e gli attributi tecnici/didattici minimi privi di elementi che consentano l'identificazione diretta o indiretta del soggetto interessato (elenco dei campi ricevuti)
2. Assenza di raccolta o richiesta di elementi identificativi in fase di attivazione, autenticazione, erogazione e assistenza
3. Assenza di API, integrazioni o funzioni di ricongiungimento verso il Dominio A (test negativo documentato)
4. Esclusione dell'addestramento, affinamento o miglioramento del Sistema di IA con informazioni conferite, prompt e output
5. Nessun utilizzo di informazioni conferite, prompt e output al di fuori del perimetro del servizio affidato
6. Adozione di adeguate misure di sicurezza e procedure di gestione degli incidenti
7. Log con contenuti minimizzati, protetti da alterazioni e accessi non autorizzati; accessi tracciati e report disponibili per le verifiche
8. Politica di conservazione documentata per prompt, output, file e log; restituzione ove richiesta e cancellazione irreversibile a fine anno scolastico, con report
9. Elenco aggiornato di componenti di terze parti e subfornitori, con obblighi equivalenti e comunicazione preventiva delle variazioni
10. Infrastrutture di erogazione e conservazione localizzate nell'UE/SEE; qualificazioni per i servizi cloud della PA ove applicabili
11. Procedure di gestione degli incidenti con segnalazione tempestiva all'Istituzione Scolastica, inclusi gli eventi che interessino la separazione dei domini
12. Informazione agli utenti dell'interazione con il Sistema di IA
13. Valutazione del Sistema di IA ai sensi dell'AI Act e relativa dichiarazione [anche ai sensi dell'art. 6 (4) AI Act ove ne ricorrano i presupposti]
14. Documentazione tecnica e funzionale disponibile e aggiornata; dichiarazione di conformità sottoscritta

In fondo «Dichiarazione», «Per il partner tecnologico IA», data e firma.

### 2.5 Scheda tecnica: titolo «Scheda tecnica della scuola»

**Dati.** «Istituzione scolastica», «Data e ora», «Generato da», «Versione di
Scrinium», «Installazione» («App desktop su un computer della scuola» o «Server
d'istituto»), «Come si usa»: «Vale per tutte le iniziative della scuola. Le
risposte «Sì» e «No» sono di Scrinium e riguardano solo questa installazione.
Dove si legge «Sì / No» la risposta va cerchiata a mano, con l'evidenza.» Poi
«Riferimenti» (§2.3).

**«1. Checklist tecnica per il partner tecnologico della scuola (All. §15.4)».**
Colonne «Requisito», «Attuato», «Evidenza tecnica»; 10 voci:

| Requisito | Risposta | Evidenza |
|---|---|---|
| Generazione pseudonimi casuali (CSPRNG, almeno 128 bit) non derivati da dati personali | «Sì» | «128 bit dal generatore crittografico del sistema; nessun dato personale entra nel calcolo.» |
| Tabella di transcodifica in area protetta del registro/anagrafica (Dominio A) | Da compilare | come in §15.3 |
| Separazione strutturale Dominio A / Dominio B verificata e attestata | Controllo delle rotte | «Le rotte esposte coincidono con l'elenco approvato, che non ne prevede per sistemi IA.»; se fallito il testo del §2.6 |
| ACL nominative e segregazione accessi per ruolo | «Sì» | «Account attivi: N DS, N docenti. Scrinium non prevede un ruolo ATA. Il docente usa le credenziali delle sole iniziative per cui è abilitato, nel periodo indicato.» («1 docente») |
| MFA obbligatoria o misura equivalente per profili abilitati | «Sì» | Provider incorporato: «Codice a tempo (TOTP) a ogni accesso. Dopo 15 minuti è richiesto di nuovo per ricerche, export, stampe, revoche, cambio delle chiavi, registro e chiusura dell'anno.» Provider esterno: «Il secondo fattore è del provider di accesso della scuola; Scrinium rifiuta gli accessi senza.» |
| Assenza API/query/vista/export/job di ricongiungimento verso il Dominio B (test negativo) | Controllo delle rotte | «Rotte controllate: N, tutte nell'elenco approvato della versione X.»; se fallito il testo del §2.6 |
| Cifratura a riposo o misure equivalenti per tabella e backup | «Sì» | «Nomi degli studenti, pseudonimi e password iniziali sono cifrati con AES-256-GCM. Le chiavi si aprono con la password degli utenti abilitati o con il foglio di recupero. Gli altri dati, anche nei backup, non sono cifrati da Scrinium. Ultimo backup: GG/MM/AAAA.» (o «Nessun backup eseguito.») |
| Logging completo, immodificabile, di accessi/modifiche/export/cancellazioni | «No» se la verifica della catena fallisce, altrimenti da compilare: in locale il registro non è immodificabile in senso assoluto | «Registra ricerche, export, stampe, modifiche e cancellazioni, non gli elenchi solo visualizzati. Catena di impronte SHA-256 con firma Ed25519: rileva le righe alterate, ma non impedisce di alterarle né si accorge se mancano le ultime (sezione 3). Da valutare con l'RPD.» poi «Ancoraggio OpenTimestamps attivo.» o «Ancoraggio OpenTimestamps non attivo.» |
| Funzione di cancellazione irreversibile con report finale | «Sì» | «La chiusura dell'anno distrugge la chiave di epoca. Distrutto anche il foglio di recupero, pseudonimi e password dell'anno non si aprono più, nemmeno dai backup. I nomi degli studenti restano fino alla pulizia degli studenti. Verbali di cancellazione prodotti: N.» (chiusure e pulizie degli studenti) |
| Gestione sub-responsabili e conformità art. 28 GDPR | Da compilare | «Scrinium non invia dati personali a fornitori: il file degli pseudonimi lo trasmette la scuola. Chi installa o assiste per conto della scuola può essere responsabile del trattamento (art. 28).» |

**«2. Dichiarazione del partner tecnologico della scuola (All. §13)».** Prima:
«Bozza: vale solo se firmata. La rilascia il partner tecnologico della scuola, se
c'è. Se la scuola ha installato Scrinium in autonomia, il decreto non specifica chi la firma:
da decidere con l'RPD.» Poi la tabella «Oggetto», «Impegno minimo», con i sei
oggetti dell'Allegato e il loro testo: «Ruolo privacy», «Separazione dei domini»,
«Misure di sicurezza», «Sub-responsabili», «Cancellazione / restituzione», «Audit
e ispezioni». Poi la formula di chiusura dell'Allegato («Il partner tecnologico
della scuola dichiara che…») e «Dichiarazione», «Per il partner tecnologico della
scuola», data e firma.

**«3. Limiti dichiarati».** Tabella «Limite», «Che cosa significa»: un punto per
ciascuno dei [limiti dichiarati](../09-sicurezza-e-conformita.md#limiti-dichiarati),
in parole semplici (quello sui vecchi backup è già nella checklist, voci sulla
cifratura e sulla cancellazione); più: il server applica lo strato di epoca e ne conosce la
chiave finché l'anno è aperto («Da sola non basta a leggere nomi e pseudonimi.»).
«Registro in locale» dice anche «Se mancano le ultime righe la verifica non se ne
accorge: conserva altrove i report di integrità e le prove.»; «Password e foglio»
che l'uso del foglio «dentro Scrinium resta nel registro». Il decreto non li chiede: servono a chi firma.

**Le rotte non si elencano.** Compaiono solo quelle fuori elenco, se ce ne sono.

### 2.6 Controllo delle rotte

Il programma contiene `api/allowed_routes.txt`. Quando genera un documento
percorre le rotte del proprio router e le confronta con l'elenco: è superato se
**nessuna rotta esposta manca dall'elenco**. Una rotta in elenco ma non esposta
(per esempio quelle di `/oidc` con un provider esterno) non è un errore. Il
catch-all della SPA è una rotta sola, `* /*`. Se il controllo fallisce
l'evidenza è: «Rotte fuori dall'elenco approvato: N (GET /a, POST /b).»

### 2.7 Interfaccia

**Fascicolo.** Nel [dettaglio dell'iniziativa](fetta-2.md#schede), solo per il DS,
quarta scheda «Fascicolo» (`?scheda=fascicolo`) dopo «Verbale». `h2` «Fascicolo
dell'iniziativa». Testo: «L'Allegato tecnico (§6) chiede di avere questi documenti
prima di avviare l'iniziativa. Il PDF contiene l'elenco dei documenti da
conservare, la checklist per il DS (§15.3), i docenti autorizzati e la checklist
da trasmettere al fornitore dell'IA (§15.5). Scrinium compila ciò che può verificare;
il resto lo completi e lo firmi tu, con il parere dell'RPD.» Pulsante «Scarica il
fascicolo».

**Scheda tecnica.** In `/anno`, dopo «Anni aperti», sezione `h2` «Scheda tecnica»,
anche senza anni aperti, assente mentre si mostra il foglio di recupero. Testo:
«Un PDF che vale per tutte le iniziative: la checklist tecnica (§15.4), la bozza
della dichiarazione del partner tecnologico della scuola (§13) e i limiti
dichiarati. Allegalo al fascicolo di ogni iniziativa.» Pulsante «Scarica la scheda
tecnica».

In entrambe, sotto: «Il download viene registrato.» Errore, con `role="alert"`:
«Non è stato possibile scaricare il PDF: riprova tra poco.» Nel Registro le
operazioni si chiamano «Fascicolo dell'iniziativa scaricato» (tipo «Iniziative
IA») e «Scheda tecnica scaricata» (tipo «Scheda tecnica»). Le righe già scritte
del vecchio kit restano «Kit di conformità scaricato».

## 3. Accessibilità

### 3.1 Controllo automatico

`web/e2e/15-accessibility.spec.ts` passa **axe** (tag `wcag2a`, `wcag2aa`,
`wcag21a`, `wcag21aa`) su ogni schermata, in tema chiaro e scuro: primo avvio,
accesso, attivazione, ripristino, recupero, sblocco, dashboard, studenti, scheda
dello studente, iniziative (elenco, creazione, ogni scheda del dettaglio),
ricerca, docenti e scheda del docente, registro (tre schede), anno, chiusura
dell'anno, backup, account; e su almeno un dialogo di conferma, uno con campi e
quello di step-up. **Zero violazioni**, senza regole spente. Gira anche in CI.

### 3.2 Focus

Alla chiusura di un dialogo, con Esc o con un pulsante, il focus torna
all'elemento che l'ha aperto. Se non esiste più o non può ricevere il focus, va al
titolo `h1` della pagina, mai a `body`.

### 3.3 Correzioni alle schermate esistenti

Nella barra laterale il link a `/account` contiene solo «Cognome Nome»; il ruolo
(«· DS» o «· Docente») sta accanto, fuori dal link: così il nome accessibile
«Il tuo account: Cognome Nome» (fetta 6) contiene il testo visibile. I codici con un
nome accessibile hanno `role="group"`.

### 3.4 Limite

Un controllo automatico trova solo una parte dei problemi: resta la prova a mano
con un lettore di schermo prima della 1.0.

## 4. Test

API in `test/api`, unitari di `internal/compliance` e `internal/docs`, unitari
web, e2e. Casi obbligatori: nessun nome di studente né pseudonimo nei PDF;
registro alterato direttamente nel database → «No» e riga indicata; iniziativa
senza docenti, sospesa e chiusa; due iniziative con partner diversi, ognuna con i
soli docenti propri; abilitazione revocata assente; nessun nome del personale
nella pagina dell'allegato; voci da compilare mai con «Sì»; nessun elenco di rotte
quando il controllo è superato; docente → `403`; focus dopo Esc, dopo «Annulla» e
quando l'elemento di partenza sparisce.
