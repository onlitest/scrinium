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
| US-40 | Scheda tecnica della scuola: checklist §15.4, dichiarazione §13, limiti |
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
| Dichiarazione del partner tecnologico della scuola | secondo chi gestisce Scrinium (§2.8). Non indicato: «Partner tecnologico della scuola. Da Scrinium: «Anno scolastico», «Scheda tecnica».» Partner: «<denominazione>. Da Scrinium: «Anno scolastico», «Scheda tecnica».» Scuola: «La scuola gestisce Scrinium direttamente: al suo posto, l'auto-attestazione firmata dal Dirigente Scolastico. Da Scrinium: «Anno scolastico», «Scheda tecnica».» |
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
| Dichiarazione del partner tecnologico della scuola acquisita | Da compilare | secondo chi gestisce Scrinium (§2.8). Non indicato: «Indica chi gestisce Scrinium in «Anno scolastico», «Scheda tecnica».» Partner: «Partner: <denominazione>.» Scuola: «La scuola gestisce Scrinium direttamente: firma un'auto-attestazione, acquisito il parere dell'RPD.» |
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
| Gestione sub-responsabili e conformità art. 28 GDPR | Da compilare | «Scrinium non invia dati personali a fornitori: il file degli pseudonimi lo trasmette la scuola.» seguito, con un partner, da «Partner tecnologico della scuola: <denominazione>. La designazione a responsabile del trattamento (art. 28) e gli eventuali sub-responsabili vanno verificati dalla scuola.» e, se gestisce la scuola, da «La scuola gestisce Scrinium direttamente, senza un responsabile esterno.» |

**Sezione 2: dichiarazione o auto-attestazione.** L'Allegato (§13) chiede la
dichiarazione al partner tecnologico della scuola; non dice che cosa fare quando
la scuola gestisce il programma da sola. La sezione 2 dipende quindi da **chi
gestisce Scrinium** (§2.8), che va indicato prima di scaricare la scheda.

*Un partner tecnologico.* Titolo «2. Dichiarazione del partner tecnologico della
scuola (All. §13)». Nell'ordine:

1. le righe «Partner tecnologico» (denominazione), «Codice fiscale o partita IVA»,
   «Sede», «Rappresentante», «Email o PEC»;
2. «La presente dichiarazione è efficace solo se firmata dal partner tecnologico
   della scuola. Riguarda solo Scrinium, non il registro elettronico né il Sistema di
   IA. Per il registro delle operazioni valgono i limiti della sezione 3.»;
3. la tabella «Oggetto», «Impegno minimo» con i sei oggetti dell'Allegato e il loro
   testo: «Ruolo privacy», «Separazione dei domini», «Misure di sicurezza»,
   «Sub-responsabili», «Cancellazione / restituzione», «Audit e ispezioni»;
4. la formula di chiusura dell'Allegato, con il nome del partner e il riferimento
   per esteso al posto di «presente Allegato»: «<denominazione>, in qualità di
   partner tecnologico della scuola, dichiara che le misure tecniche e organizzative
   implementate per la gestione delle utenze pseudonimizzate e della tabella di
   transcodifica, inclusa la separazione strutturale tra il dominio del registro
   elettronico (Dominio A) e il dominio del Sistema di IA (Dominio B), sono conformi
   all'Allegato tecnico al decreto del Ministro dell'istruzione e del merito 6
   novembre 2026, n. 215, alle istruzioni documentate dell'Istituzione Scolastica e
   agli obblighi applicabili in qualità di responsabile del trattamento ai sensi
   dell'articolo 28 del Regolamento (UE) 2016/679.»;
5. «Dichiarazione», «Per il partner tecnologico della scuola: <rappresentante>»,
   data e firma.

*La scuola.* Titolo «2. Auto-attestazione dell'Istituzione scolastica». Nell'ordine:

1. «L'Istituzione Scolastica gestisce Scrinium direttamente. La presente
   dichiarazione è efficace solo se firmata dal Dirigente Scolastico, acquisito il
   parere dell'RPD, e auto-attesta le misure adottate dalla scuola. Riguarda solo
   Scrinium, non il registro elettronico né il Sistema di IA.»;
2. la tabella «Oggetto», «Che cosa attesta la scuola»:

| Oggetto | Testo |
|---|---|
| Ruolo privacy | «L'Istituzione scolastica, titolare del trattamento, installa e gestisce Scrinium direttamente. Nessun soggetto esterno accede alla tabella di transcodifica per configurazione o manutenzione.» |
| Separazione dei domini | «Attesta che la tabella di transcodifica è custodita esclusivamente nel Dominio A e che non esistono percorsi tecnici — API, query, viste, export, job ETL — attraverso i quali il Dominio B possa accedere ai dati identificativi.» |
| Misure di sicurezza | «Attesta l'adozione di misure tecniche e organizzative ai sensi dell'art. 32 GDPR. In particolare, segregazione degli accessi, cifratura dei dati identificativi, registro delle operazioni che rende rilevabili le alterazioni nei limiti della sezione 3, custodia protetta dei backup, procedure di cancellazione irreversibile.» |
| Affidamento a terzi | «Se affiderà installazione o assistenza a un soggetto esterno che può accedere ai dati, si impegna a designarlo responsabile del trattamento ai sensi dell'art. 28 GDPR e ad acquisirne la dichiarazione (All. §13).» |
| Cancellazione | «Si impegna alla cancellazione irreversibile della tabella di transcodifica al termine dell'anno scolastico, con produzione del verbale.» |
| Verifiche | «Conserva le informazioni necessarie a dimostrare il rispetto degli obblighi e le mette a disposizione dell'RPD e delle autorità competenti.» |

3. «L'Istituzione scolastica attesta che le misure tecniche e organizzative
   implementate per la gestione delle utenze pseudonimizzate e della tabella di
   transcodifica in Scrinium, inclusa la separazione strutturale tra il Dominio A e
   il dominio del Sistema di IA (Dominio B), sono conformi all'Allegato tecnico al
   decreto del Ministro dell'istruzione e del merito 6 novembre 2026, n. 215, e agli
   obblighi applicabili in qualità di titolare del trattamento ai sensi degli
   articoli 24 e 32 del Regolamento (UE) 2016/679.»;
4. «Attestazione», «Il Dirigente Scolastico», data e firma.

**«3. Limiti dichiarati».** Tabella «Limite», «Che cosa significa», dai
[limiti dichiarati](../09-sicurezza-e-conformita.md#limiti-dichiarati). Il decreto
non li chiede: servono a chi firma. Chi legge può non conoscere Scrinium, quindi
ogni voce spiega i termini che usa:

| Limite | Testo |
|---|---|
| Registro delle operazioni | «Scrinium annota in un registro ricerche, export, stampe, modifiche e cancellazioni. Chi dispone dei privilegi di amministratore sul computer può modificarne i file. La verifica di integrità rileva l'alterazione delle singole righe, ma non la impedisce, e non rileva la rimozione delle righe finali né la riscrittura completa del registro. Per rilevarle occorre il confronto con i report di integrità e le prove di data conservati su un supporto separato.» |
| Password e foglio di recupero | «Il foglio di recupero è un documento cartaceo che la scuola stampa all'apertura di ogni anno scolastico. Contiene il codice con cui il Dirigente Scolastico può riottenere l'accesso ai dati se perde la password, o con cui può subentrare un nuovo Dirigente. La protezione dei dati dipende dalla robustezza delle password e dalla custodia del foglio: chiunque ne sia in possesso può subentrare al Dirigente Scolastico, anche senza autorizzazione. L'uso del foglio in Scrinium è annotato nel registro.» |
| Computer compromesso | «Un programma malevolo in esecuzione sul computer può acquisire i dati visualizzati dall'utente durante la sessione. La protezione del computer è a carico della scuola.» |
| Docente revocato | «La revoca di un docente ne impedisce l'accesso tramite Scrinium. Un docente che abbia conservato copia di una chiave di cifratura potrebbe utilizzarla su dati ottenuti con altri mezzi, per esempio un backup precedente. Dopo una revoca si raccomanda di sostituire le chiavi e cancellare i backup precedenti.» |
| Backup precedenti | «Un backup è una copia dei dati a una certa data: le cancellazioni successive in Scrinium non lo modificano. Con la password che un utente abilitato usava a quella data, un backup consente di leggere i nomi degli studenti anche dopo la loro cancellazione. Dopo la chiusura dell'anno, pseudonimi e password iniziali restano leggibili solo con il foglio di recupero di quell'anno, finché non viene distrutto. I backup non più necessari vanno cancellati.» |
| Blocco temporaneo dell'account | «L'account di un utente si blocca per 30 minuti dopo 5 accessi falliti in 10 minuti (password o codice di verifica errati) o dopo 5 ricerche non consentite in 10 minuti. Al termine sono possibili nuovi tentativi: il blocco rallenta chi prova a indovinare le credenziali, ma non lo esclude definitivamente. Ogni tentativo è annotato nel registro e ogni blocco è segnalato al Dirigente Scolastico.» |
| Chiave di epoca | «La chiave di epoca è una delle chiavi che proteggono i dati di un anno scolastico. È conservata sul computer o sul server in cui è installato Scrinium e viene distrutta alla chiusura dell'anno. Da sola non consente di leggere nomi e pseudonimi, ma consente di leggere note e dettagli del registro.» |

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
«Un PDF che vale per tutte le iniziative: la checklist tecnica (§15.4), la
dichiarazione da firmare (§13) e i limiti dichiarati. Allegalo al fascicolo di ogni
iniziativa.» Pulsante «Scarica la scheda tecnica». Prima va indicato chi gestisce
Scrinium: §2.8.

In entrambe, sotto: «Il download viene registrato.» Errore, con `role="alert"`:
«Non è stato possibile scaricare il PDF: riprova tra poco.» Nel Registro le
operazioni si chiamano «Fascicolo dell'iniziativa scaricato» (tipo «Iniziative
IA») e «Scheda tecnica scaricata» (tipo «Scheda tecnica»). Le righe già scritte
del vecchio kit restano «Kit di conformità scaricato».

### 2.8 Chi gestisce Scrinium

Il DS indica chi installa e gestisce Scrinium: la scuola o un partner tecnologico.
La scelta è **esplicita**: senza una risposta la scheda non si scarica, perché un
campo dimenticato farebbe attestare alla scuola misure gestite da altri. È un dato
della scuola, si può cambiare quando serve e non riguarda i PDF già scaricati.

**API** (solo DS). `GET /api/v1/school/management` risponde
`{"managed_by": null, "partner": null}` finché non si è scelto. `PUT` sullo stesso
percorso vuole `managed_by` (`"school"` o `"partner"`) e `partner`:

- con `"school"`, `partner` è `null` o assente (altrimenti 400 su `partner`); i dati
  di un partner precedente si cancellano;
- con `"partner"`, `partner` è un oggetto con cinque testi obbligatori, senza spazi
  ai bordi: `name` (1–200 caratteri), `tax_code` (tolti gli spazi e reso maiuscolo,
  8–16 lettere o cifre: vale anche per una partita IVA estera), `address` (1–300),
  `representative` (1–200), `email` (al massimo 254, un solo `@` con testo prima e
  dopo, senza spazi).

Un valore mancante o non valido dà 400 `invalid_request` con il nome del campo:
`managed_by`, `partner`, `partner.name`, `partner.tax_code`, `partner.address`,
`partner.representative`, `partner.email`. `PUT` risponde 200 con i dati salvati e
scrive `school.management_updated` nel registro, con il solo `managed_by` e senza i
dati del partner. `POST /api/v1/technical-sheet` senza una scelta risponde 409
`management_not_set` e non scrive nel registro. Il fascicolo si scarica comunque.

**Pagina «Anno scolastico», riquadro «Scheda tecnica».** Testo: «Un PDF che vale
per tutte le iniziative: la checklist tecnica (§15.4), la dichiarazione da firmare
(§13) e i limiti dichiarati. Allegalo al fascicolo di ogni iniziativa.» Poi:

- gruppo di scelte «Chi installa e gestisce Scrinium?», con «La scuola» e «Un
  partner tecnologico» e la nota «È un partner tecnologico anche chi fa solo
  assistenza, se può accedere ai dati.» All'inizio nessuna è selezionata;
- con «La scuola»: «La scheda conterrà un'auto-attestazione della scuola, che firma
  il Dirigente Scolastico. Chiedi prima il parere
  dell'RPD.»;
- con «Un partner tecnologico»: «La scheda conterrà la dichiarazione del partner, che
  la firma.» e i campi «Denominazione», «Codice fiscale o partita IVA», «Sede»,
  «Rappresentante che firma», «Email o PEC», tutti obbligatori;
- «Salva», attivo solo se c'è qualcosa da salvare; poi «Dati salvati.». Un campo non
  valido mostra il suo messaggio: «Campo obbligatorio.», «Scrivi da 8 a 16 lettere o
  cifre.», «Scrivi un indirizzo email valido.»;
- «Scarica la scheda tecnica», disattivato finché la scelta non è salvata o ci sono
  modifiche, con la nota «Salva chi gestisce Scrinium per scaricare la scheda.»

Se il caricamento fallisce: «Non è stato possibile caricare i dati.» e «Riprova».
Nel «Registro» l'operazione si chiama «Gestione di Scrinium indicata».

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
