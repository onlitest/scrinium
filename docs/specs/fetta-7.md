# Specifica · Fetta 7: registro, integrità e ancoraggio

Stesse regole delle fette [1](fetta-1.md)–[6](fetta-6.md), che restano valide
salvo dove questa specifica le cambia. I test si scrivono da qui, da
[`api/openapi.yaml`](../../api/openapi.yaml) e dalle
[user story](../user-stories.md), senza guardare il codice. Identificatori,
API, schema e commenti in inglese; testi dell'interfaccia in italiano.

## 1. Ambito

| User story | Cosa copre la fetta 7 |
|---|---|
| US-29 | Elenco e filtri delle consultazioni e delle operazioni, PDF del registro |
| US-30 | Verifica estesa a consultazioni e prove OpenTimestamps, report PDF firmato |
| US-31 | Ancoraggio giornaliero con OpenTimestamps; prova nel verbale di cancellazione |

Fuori dalla fetta 7: marca temporale qualificata (fase 2).

Tutto è riservato al DS (`403 forbidden` per un docente).

## 2. Moduli e dati

```
internal/ots/          OpenTimestamps codec and clients (calendar, block explorer); no database
internal/anchoring/    daily anchor, queue, upgrade of the proofs, settings
internal/register/     lists, filters, PDF of the consultations
internal/integrity/    full verification and signed reports
internal/docs/         + register and integrity report
web/src/app/features/register/   page /registro
```

Migrazione `00013_register.sql`:

- `consultation.device` TEXT NULL: dispositivo da cui è partita la richiesta
  (§3.1). NULL per le righe precedenti.
- `audit_anchor`: `id` TEXT PK, `school_id`, `day` TEXT (data Europe/Rome,
  unica per scuola), `seq` BIGINT, `row_hash` BLOB (32), `status` TEXT (`queued` |
  `submitted` | `confirmed`), `proof` BLOB NULL, `created_at`, `submitted_at`
  NULL, `confirmed_at` NULL, `block_height` BIGINT NULL. Trigger: niente
  `DELETE`; un `UPDATE` non cambia `id`, `school_id`, `day`, `seq`, `row_hash`,
  `created_at`.
- `anchoring_state`: una sola riga (`id` = 1), `enabled` BOOLEAN default vero,
  `last_error_at` BIGINT NULL.
- `integrity_report`: `id` TEXT PK, `school_id`, `occurred_at`, `actor_id`, `data`
  TEXT (JSON), `signature` BLOB (64). Append-only, con trigger.

Configurazione:

| Variabile | Campo di `config.Config` | Predefinito (solo in `Load`) |
|---|---|---|
| `SCRINIUM_OTS_CALENDARS` | `OTSCalendars []string` | `https://a.pool.opentimestamps.org`, `https://b.pool.opentimestamps.org`, `https://a.pool.eternitywall.com` |
| `SCRINIUM_BITCOIN_EXPLORERS` | `BitcoinExplorers []string` | `https://blockstream.info/api`, `https://mempool.space/api` |

Valori separati da virgole; `off` = elenco vuoto. Con `OTSCalendars` vuoto
l'ancoraggio **non è disponibile** e l'app non fa richieste esterne. Un `Config`
costruito a mano (test) ha gli elenchi vuoti.

## 3. Consultare il registro (US-29)

### 3.1 Dispositivo

Ogni nuova riga di `consultation` riporta il dispositivo, anche per i tentativi
negati e le ricerche senza esito. In modalità desktop è il nome del computer. In
modalità server: browser, sistema operativo e indirizzo di rete, separati da
`, ` (per esempio `Chrome, Windows, 192.0.2.10`), ricavati da `User-Agent` e
dall'indirizzo della connessione; le parti ignote si omettono. Se la connessione
arriva da un proxy elencato in `SCRINIUM_TRUSTED_PROXIES`, l'indirizzo è quello
in `X-Forwarded-For`: si legge l'elenco da destra e ci si ferma al primo
indirizzo che non è un proxy fidato, o prima di un valore non valido. Da ogni
altra connessione l'intestazione è ignorata. Browser: `Edge`,
`Firefox`, `Chrome`, `Safari`; sistemi: `Windows`, `macOS`, `Linux`, `Android`,
`iOS`, `ChromeOS`. Al massimo 200 caratteri. Anche `after_data` degli eventi
`consultation.recorded` e `consultation.denied` ha in più `device`.

### 3.2 Elenchi

`GET /api/v1/consultations` e `GET /api/v1/audit` → `{items, total}`, dal più
recente. Parametri comuni: `page` (da 1), `per_page` (10–200, predefinito 50),
`user_id`, `from`, `to` (date `YYYY-MM-DD`, Europe/Rome, estremi compresi).
Parametri non validi, o `from` dopo `to` → `400 invalid_request` con `fields`. Un
id che non esiste dà un elenco vuoto. Leggere gli elenchi non si registra.

- `consultations`: `school_year_id` obbligatorio (`404` se non esiste);
  `initiative_id`, `operation`, `outcome`, `reason` facoltativi. Ogni voce: `id`,
  `occurred_at`, `user {id, first_name, last_name, role}`, `initiative {id, name}` o
  null, `operation`, `reason`, `outcome`, `denial_cause`, `credential_count`,
  `device`, `has_note`, `note_enc` (busta; null senza nota o se l'anno non è
  `open`).
- `audit`: `school_year_id` ed `entity` facoltativi. Ogni voce: `seq`,
  `occurred_at`, `actor {id, first_name, last_name}` o null, `actor_role`,
  `entity`, `action`, `school_year_id`, `content`, `before_data`, `after_data`.
  `content` ∈ {`none`, `clear`, `sealed`, `destroyed`}: senza dati; JSON in
  chiaro (prima del primo anno); busta da aprire con la chiave di audit
  dell'anno; dati di un anno non più `open`, che non si leggono più. I due campi
  sono base64url, null se assenti o `destroyed`.

### 3.3 Chiave di audit

I valori si decifrano **solo nel browser del DS**. `GET
/api/v1/school-years/{id}/audit-key` 🔐 → `{key}` (32 byte, base64url); `404` se
l'anno non esiste, `409 year_not_open` se non è `open`. La chiave apre soltanto i
dati di audit e le note: né le chiavi dei dati né i backup. Il client la tiene in
memoria finché resta sulla pagina.

### 3.4 PDF del registro

`POST /api/v1/consultations/export` 🔐, corpo con gli stessi filtri di
`GET /consultations` (senza `page` e `per_page`) più `include_notes` (booleano)
→ `200` PDF, `registro-consultazioni-AAAA-AAAA.pdf`. Se l'anno non è `open`,
`include_notes` → `409 year_not_open`. Oltre 5000 righe → `409 too_many_rows`; con
nessuna riga il PDF dice «Nessuna consultazione con questi filtri.». Prima di
rispondere scrive l'audit `consultations.exported`, `after_data` = filtri usati,
`rows`, `include_notes`.

A4 orizzontale, titolo «Registro delle consultazioni»; istituzione, anno
scolastico, periodo, filtri, data, chi lo ha generato, numero di righe. Tabella
dal meno recente: «Data e ora», «Utente», «Ruolo», «Iniziativa», «Operazione»,
«Causale», «Esito», «Credenziali coinvolte» (il numero), «Dispositivo». Intestazione
ripetuta a ogni pagina. Senza note, una riga che ne ha una riporta «Nota
presente»; con le note, «Nota: …» sotto la riga e in testa «Contiene le note
scritte dagli utenti durante le consultazioni: possono contenere dati personali.». Mai pseudonimi. Piè di pagina con
l'impronta dell'ultima riga del registro.

## 4. Ancoraggio (US-31)

### 4.1 Che cosa si ancora

L'impronta inviata è `SHA-256` di questo testo ASCII, detto **attestato**, con
`\n` alla fine di ogni riga:

```
Scrinium audit log anchor v1
seq: <seq>
sha256: <hash della riga, esadecimale minuscolo>
```

L'hash di una riga dipende da tutte le precedenti: una prova copre l'intero
registro fino a `seq`. **Esce solo l'impronta**; come in ogni collegamento, i
server vedono l'indirizzo di rete della scuola.

### 4.2 Il job

Parte in background all'avvio, dopo un ripristino, ogni ora e quando il DS
riattiva l'ancoraggio. Se l'ancoraggio non è disponibile o è disattivato non fa
nulla. Altrimenti, nell'ordine:

1. se esiste la scuola, oggi non ha un'ancora e l'ultima riga del registro ha
   `seq` maggiore di quello dell'ultima ancora, ne crea una `queued`;
2. invia tutte le `queued`, dalla più vecchia: `POST {calendario}/digest`, corpo i
   32 byte dell'impronta, `Accept: application/vnd.opentimestamps.v1`, a tutti i
   calendari in parallelo. Basta una risposta valida: le unisce in una sola prova,
   `submitted`. Se nessuno risponde, l'ancora resta in coda, `last_error_at` si
   aggiorna e il job smette di inviare;
3. per ogni `submitted`, `GET {uri}/timestamp/{commitment esadecimale}` ai
   calendari indicati nella prova. Se la risposta contiene un'attestazione Bitcoin
   la aggiunge: `confirmed`, con `block_height` (il più basso). `404` = non ancora.

Un invio riuscito azzera `last_error_at`. Nessuna transazione resta aperta durante
le richieste. Tempo massimo di una richiesta 15 secondi, risposta al massimo 64
KiB, nessun redirect. Si contattano solo i calendari configurati e, con `https`, i
sottodomini di `calendar.opentimestamps.org`, `calendar.eternitywall.com` e
`calendar.catallaxy.com`: un altro indirizzo nella prova si ignora. Una risposta
non valida vale come nessuna risposta. Un ancoraggio non scrive righe nel
registro.

### 4.3 Formato della prova

File `.ots` standard: intestazione `00 "OpenTimestamps" 00 00 "Proof" 00
bf89e2e884e89294`, versione `01`, operazione `08` (SHA-256), i 32 byte
dell'impronta, poi l'albero. Operazioni riconosciute: `f0` append, `f1` prepend,
`08` SHA-256, `02` SHA-1, `03` RIPEMD-160. Attestazioni: Bitcoin
`0588960d73d71901` (altezza varuint), in attesa `83dfe30d2ef90c8e` (URI); le altre
si conservano.

### 4.4 Rotte

- `GET /api/v1/audit/anchoring` → `{available, enabled, queued, submitted,
  confirmed, last_error_at}` (conteggi per stato; `last_error_at` null se l'ultimo
  invio è riuscito).
- `PUT /api/v1/audit/anchoring` `{enabled}` → `200` con lo stesso oggetto; `409
  anchoring_unavailable` se non è disponibile. Audit `anchoring.enabled` o
  `anchoring.disabled`, solo se cambia.
- `GET /api/v1/audit/anchors?page&per_page` → `{items, total}`, dalla più recente:
  `{id, day, seq, hash (esadecimale), status, submitted_at, block_height}`.
- `GET /api/v1/audit/anchors/{id}/proof` → `application/zip`,
  `ancora-registro-<seq>.zip`, con `registro-<seq>.txt` (l'attestato) e
  `registro-<seq>.txt.ots`; `404`; `409 anchor_not_submitted` se `queued`. Con i
  due file la prova si controlla anche su opentimestamps.org.

### 4.5 Verbale di cancellazione

La riga «Prova OpenTimestamps» usa la prima ancora con `seq` maggiore o uguale
alla riga citata nel verbale, al momento in cui si genera il PDF:

- `confirmed`: «Confermata nel blocco Bitcoin n. H. Copre il registro fino alla
  riga n. S.»;
- `submitted`: «Inviata il GG/MM/AAAA, in attesa di conferma. Copre il registro
  fino alla riga n. S.»;
- `queued` o nessuna, con ancoraggio attivo: «In attesa: Scrinium invia
  l'impronta del registro una volta al giorno. Scarica di nuovo il verbale tra
  qualche giorno.»;
- altrimenti: «Non disponibile: l'ancoraggio è disattivato.»

## 5. Verifica dell'integrità (US-30)

`POST /api/v1/audit/verify` fa tutti i controlli e risponde:

```
{status, rows_checked, first_broken_seq,
 consultations: {rows_checked, mismatches},
 anchors: {checked, first_broken_seq, confirmed, verified,
           latest: {seq, block_height, block_time} | null}}
```

`status` è `broken` se fallisce uno qualunque dei tre controlli, altrimenti `ok`.

1. **Catena**: come nella fetta 1; `first_broken_seq` riguarda solo questa.
2. **Consultazioni**: ogni riga di `consultation` ha la sua riga di audit e
   viceversa. Negli anni `open` si abbinano con `record_hmac` e devono coincidere
   utente, operazione, esito, causale, numero di credenziali e dispositivo (quelli
   presenti nell'audit). Negli altri anni si confronta il numero di righe per anno
   e utente, distinguendo i tentativi negati. `mismatches` = righe senza
   corrispondenza o diverse.
3. **Prove**: per ogni ancora la riga `seq` esiste e il suo hash è `row_hash`; la
   prova, se c'è, si legge e parte dall'impronta dell'attestato. `confirmed` =
   ancore con attestazione Bitcoin. Le 30 più recenti si confrontano con
   l'intestazione del blocco: `GET {explorer}/block-height/{altezza}` → hash, `GET
   {explorer}/block/{hash}/header` → 80 byte in esadecimale. Il doppio SHA-256
   dell'intestazione deve dare l'hash e la radice di Merkle dev'essere il valore
   attestato: allora la prova è `verified`; una radice diversa è una rottura. Se un
   explorer non risponde o dà dati incoerenti si prova il successivo; se nessuno
   risponde, entro 20 secondi in tutto, la prova resta confermata ma non
   verificata, e **non** è una rottura. Con l'ancoraggio non disponibile o
   disattivato non si fanno richieste. `latest` = ancora confermata più recente;
   `block_time` solo se verificata.

Funziona anche per gli anni chiusi.

**Report.**

- `POST /api/v1/audit/integrity-reports` (senza corpo): ripete la verifica, salva
  il risultato firmato e scrive l'audit `integrity_report.created`, `after_data` =
  `{status, rows_checked}` → `201 {id, occurred_at, actor_name, status}`. Anche se
  la verifica trova una rottura.
- `GET /api/v1/audit/integrity-reports` → `{items}`, dal più recente.
- `GET /api/v1/audit/integrity-reports/{id}/pdf` → PDF
  `report-integrita-AAAA-MM-GG.pdf`; `404`. Prima ricontrolla la firma: se non
  torna, `409 report_altered`.

La firma è Ed25519, con la chiave `audit/signing`, di
`"scrinium/integrity-report/v1\n" ‖ data`. Il PDF, «Report di integrità del
registro», riporta istituzione, data e ora, chi lo ha richiesto, «Esito»
(«Nessuna alterazione rilevata» o «Alterazione rilevata»), «Registro delle
operazioni» (righe controllate; «Primo punto di rottura: riga n. N»), «Registro
delle consultazioni» (righe controllate, differenze), «Prove OpenTimestamps»,
«Limiti» («La verifica rileva le alterazioni, non le impedisce.»), «Impronta dei
dati» (SHA-256 di `data`), «Firma dell'applicazione» e «Chiave pubblica» in
esadecimale.

**Limite.** Chi ha pieni poteri sul computer può riscrivere registro e ancore
insieme: per questo i file delle prove e i report vanno conservati anche altrove.
L'interfaccia lo dice.

## 6. Interfaccia (`/registro`)

Voce «Registro» nella barra laterale, dopo «Utenti», solo per il DS. `h1`
«Registro» e tre schede: «Consultazioni», «Operazioni», «Integrità». Si apre anche
senza le chiavi dell'anno.

**Consultazioni.** Filtri «Anno scolastico» (tutti gli anni; all'inizio quello
corrente), «Utente», «Iniziativa», «Operazione», «Esito», «Dal», «Al»; pulsante
«Azzera i filtri». Tabella: «Data e ora», «Utente», «Iniziativa», «Operazione»,
«Causale», «Esito», «Credenziali coinvolte», «Dispositivo», «Nota». Senza dispositivo:
«Non registrato». Nota: pulsante «Leggi la nota», che chiede lo step-up se serve e la
mostra nella riga; «Non più leggibile» se l'anno è chiuso. Vuoto: «Nessuna
consultazione con questi filtri.»

Etichette. Operazioni: «Export», «Stampa», «Nuova password»
(`password`), «Recupero dello pseudonimo» (`read`), «Ricerca da pseudonimo»
(`reidentify`). Esiti: «Consentita», «Negata», «Non trovata»; sotto «Negata» la
causa: «Causale mancante», «Non abilitato», «Conferma dell'identità scaduta».
Causali: le etichette già usate nei dialoghi.

Pulsante «Scarica il PDF»: dialogo «Scarica il registro in PDF» con «Righe: N»,
casella «Includi le note scritte dagli utenti» (spenta; assente se l'anno è chiuso)
con la spiegazione, collegata con `aria-describedby`, «Sono i testi del campo «Nota»,
compilato da chi ha fatto la consultazione.» e, se accesa, «Le note possono contenere nomi o altri dati personali: conserva il PDF
con la stessa cura.»; «L'operazione viene registrata.»; pulsanti «Annulla» e
«Scarica».

**Operazioni.** Filtri «Anno scolastico» (con «Tutti»), «Utente», «Tipo», «Dal»,
«Al». Tabella: «N.», «Data e ora», «Utente» («Sistema» senza attore),
«Operazione» (testo in italiano), «Dettagli»: pulsante «Mostra», che decifra nel
browser e mostra «Prima» e «Dopo»; «—» senza dati; «Non più leggibile» se
`destroyed`.

**Integrità.**

- `h2` «Verifica»: «Controlla che nessuno abbia modificato o cancellato righe del
  registro.», pulsante «Verifica adesso», durante il lavoro `role="status"`
  «Verifica in corso…». Esito: «Nessuna alterazione rilevata.» (`role="status"`) o
  «Alterazione rilevata.» (`role="alert"`) con «Primo punto di rottura: riga n.
  N». Sotto: «Righe controllate: N», «Consultazioni controllate: N» (e
  «Differenze: N»), «Prove OpenTimestamps confermate: N, di cui N controllate su
  Bitcoin». Se ce ne sono di confermate non controllate, e nessuna controllata:
  «Le conferme su Bitcoin non sono state controllate: riprova con Internet.»
  Pulsante «Scarica il report PDF», che crea il report e lo scarica.
- `h2` «Report di integrità»: elenco con data, richiedente, esito e «Scarica il
  PDF»; assente se vuoto.
- `h2` «Ancoraggio»: «Ogni giorno Scrinium invia ai server pubblici di
  OpenTimestamps solo l'impronta del registro: nessun nome e nessun dato della
  scuola. Così si può dimostrare a che data esisteva.» Interruttore «Ancora il
  registro ogni giorno». Per spegnerlo, [conferma](fetta-2.md#conferme)
  «Disattiva l'ancoraggio»: «Senza ancoraggio non potrai dimostrare con una prova
  esterna che il registro non è stato riscritto.», pulsante «Disattiva». Con errori:
  «Ultimo invio non riuscito il GG/MM/AAAA, HH:MM: le impronte restano in coda e
  partono appena torna Internet.» Se non disponibile, al posto dell'interruttore:
  «L'ancoraggio non è disponibile in questa installazione.»
- Tabella delle ancore: «Giorno», «Fino alla riga», «Stato» («In coda», «In attesa
  di conferma», «Confermata, blocco n. H»), «Prova» («Scarica la prova»; «—» in
  coda). Sotto: «Conserva le prove e i report anche fuori da questo computer.»

## 7. Test

API in `test/api`, unitari di `internal/ots`, unitari web, e2e. Mai richieste a
Internet: calendari ed explorer finti in locale. Casi obbligatori: più giorni
senza rete e poi invio di tutta la coda; una riga di audit, una consultazione o
un'ancora alterate direttamente nel database vengono rilevate; explorer non
raggiungibile non è una rottura; con l'ancoraggio spento non parte nessuna
richiesta; la verifica funziona dopo la chiusura dell'anno; le note non compaiono
nel PDF se non richieste.
