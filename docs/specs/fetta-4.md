# Specifica · Fetta 4: backup, ripristino, recupero e rotazione

Stesse regole della [fetta 1](fetta-1.md), della [fetta 2](fetta-2.md) e della
[fetta 3](fetta-3.md), che restano valide salvo dove questa specifica le
cambia. I test si scrivono da qui, da
[`api/openapi.yaml`](../../api/openapi.yaml) e dalle
[user story](../user-stories.md), senza guardare il codice. Identificatori,
API, schema e commenti in inglese; testi dell'interfaccia in italiano.

## 1. Ambito

| User story | Cosa copre la fetta 4 |
|---|---|
| US-32 | Backup manuale e automatico in una cartella scelta, verifica, conservazione, promemoria |
| US-33 | Ripristino su un'installazione nuova con la chiave di epoca |
| US-34 | Recupero dell'account e subentro di un nuovo DS con il foglio di recupero; nuovo foglio |
| US-11 | Rotazione della chiave anagrafica e di quella di un'iniziativa |
| US-08 | Proposta di rotazione dopo una revoca |

Fuori dalla fetta 4: scansione dei QR (il foglio si inserisce a parole),
ripristino sopra un'installazione già configurata (riporterebbe indietro anche
il registro), backup di un database PostgreSQL (si usano i suoi strumenti),
recupero con un IdP esterno, pulizia degli studenti (US-15).

## 2. Moduli

```
internal/
  backup/     file format, snapshot, retention, schedule, folder
  restore/    staging, checks and swap of the database (with internal/app)
  recovery/   recovery with the sheet, new sheet
  rotation/   snapshots and rotation of the registry and initiative keys, notices
  envelope/   + Wrap (ECIES, same format as the client)
web/src/app/
  core/crypto/          + rotation helpers
  core/api/             + backups, restore, recovery, keys
  shared/               + word entry (24 words)
  features/backup/      page /backup
  features/restore/     page /ripristino
  features/recovery/    page /recupero
```

Migrazione `00010_backup.sql`: `backup_state` (una riga: cartella, ultimo
backup riuscito, ultimo errore) e `rotation_notice` (utente revocato che aveva
una chiave: `kind` ∈ {`registry`, `initiative`}, `initiative_id`, `user_id`,
`created_at`).

Configurazione: `config.BackupDir` / `SCRINIUM_BACKUP_DIR`. Se impostata è la
cartella dei backup e l'interfaccia non può cambiarla.

## 3. Backup (US-32)

### 3.1 Formato del file

Nome `scrinium-<codice scuola>-<AAAAMMGG>-<HHMMSS>.scrinium-backup` (UTC; se
esiste già si aggiunge `-2`, `-3`…). Contenuto:

```
"SCRINIUM-BACKUP\n"                16 byte
lunghezza dell'intestazione        4 byte, big-endian
intestazione                       JSON UTF-8
database SQLite                    header.db_size byte
firma Ed25519                      64 byte, su SHA-256 di tutto ciò che precede
```

Intestazione: `{version: 1, created_at, app_version, schema_version, school_id,
school_code, school_name, db_size, signing_public_key, school_years: [{id,
label, app_keys_enc}]}`, con gli anni `open`.

- Il database è una copia coerente (`VACUUM INTO`) senza le righe di
  `user_session`.
- **Chiavi dell'applicazione.** Senza `users/totp` nessuno potrebbe entrare su
  un PC nuovo. Per ogni anno aperto `app_keys_enc = seal(k, JSON)` con `k =
  HKDF-SHA-256(epoch_key, info "scrinium/backup", 32)`, `key_id` = UUID
  dell'anno, JSON = `{"users/totp", "audit/signing", "oidc/signing",
  "oidc/fake-salt"}` in base64url. **Nessuna chiave di epoca è nel file**, in
  nessuna forma. Distrutta la chiave di epoca, anche queste non si aprono.
- La firma usa `audit/signing`. `signing_public_key` rileva i file danneggiati;
  l'autenticità si verifica al ripristino, confrontandola con la chiave privata
  aperta da `app_keys_enc`.

### 3.2 Scrittura

Copia → controllo di integrità della copia (`PRAGMA quick_check`) → scrittura
nella cartella con suffisso `.partial` → rilettura e verifica di firma,
dimensione e `app_keys_enc` → nome definitivo. Se un passo fallisce il file
parziale si cancella. Un solo backup alla volta. File con permessi `0600`.
I file `.partial` rimasti dopo un crash si cancellano prima del backup
successivo e con `cleanup`, senza contarli in `deleted`: solo quelli con il nome
di §3.1 e intestazione valida con lo stesso `school_id`.

**Conservazione**, dopo ogni backup riuscito: si cancella un file solo se non è
tra i **10 più recenti** e ha **più di 30 giorni** (`created_at`
dell'intestazione). Si toccano solo i file con il nome di §3.1 e intestazione
valida con lo stesso `school_id`; tutto il resto della cartella non si tocca.

**Automatico.** All'avvio e poi ogni ora, in background: se la cartella è
raggiungibile, c'è un anno `open` e oggi (Europe/Rome) non c'è ancora un backup
riuscito, se ne fa uno. Non rallenta l'avvio.

### 3.3 Rotte (solo DS)

- `GET /api/v1/backups` → `{folder, folder_managed, folder_available,
  last_backup: {file_name, created_at, size} | null, last_error: {code,
  occurred_at} | null, reminder, backup_count}`. `folder_managed` è `true` in
  modalità server o con `BackupDir`. `reminder` è `true` se c'è un anno `open`
  e non c'è un backup riuscito negli ultimi 7 giorni (anche se non ce n'è mai
  stato uno). `last_error` si azzera al primo backup riuscito.
- `PUT /api/v1/backups/folder` `{folder}` → `200` come sopra. Percorso assoluto
  di una cartella esistente e scrivibile (`400` con `fields.folder`). `409
  backup_folder_managed` se `folder_managed`. Audit `backup.folder_changed`,
  senza il percorso.
- `POST /api/v1/backups` → `201 {file_name, created_at, size, deleted}`. Audit
  `backup.created` (dopo la scrittura, quindi non è nel file stesso).
- `POST /api/v1/backups/cleanup` 🔐 → `200 {deleted}`: cancella i backup più
  vecchi dell'ultimo, che prima viene riverificato. Audit `backup.cleaned`.

| HTTP | `code` | Quando |
|---|---|---|
| 409 | `backup_folder_missing` | Nessuna cartella configurata |
| 409 | `backup_folder_unavailable` | La cartella non è raggiungibile o scrivibile |
| 409 | `no_open_year` | Nessun anno `open`: non c'è una chiave di epoca con cui proteggere il file |
| 409 | `backup_missing` | `cleanup` senza un backup valido |
| 503 | `backup_failed` | Scrittura o verifica fallita |

## 4. Ripristino (US-33)

Senza sessione, solo se non esiste una scuola (`409 already_configured`).

- `POST /api/v1/restore`, corpo = il file (`application/octet-stream`, massimo
  1 GiB) → `201 {restore_id, created_at, school_code, school_name,
  school_years: [{id, label}]}`. Il file resta in una cartella privata dentro
  `DataDir` per 30 minuti. File illeggibile, troncato o con firma errata → `422
  backup_invalid`; versione del formato o dello schema più recente dell'app →
  `422 backup_too_new`.
- `POST /api/v1/restore/{restore_id}` `{epoch_keys: [{school_year_id,
  epoch_key}]}` → `204`. Serve la chiave di epoca di **ogni** anno elencato
  (`400` con `fields.epoch_keys`). Chiave che non apre `app_keys_enc` → `422
  epoch_key_mismatch` con `fields["epoch_keys[<i>].epoch_key"]`; chiave di firma
  aperta diversa da `signing_public_key` → `422 backup_invalid`. `404
  not_found` per un `restore_id` sconosciuto o scaduto. Dopo un errore si può
  riprovare.

Effetti: il database ripristinato prende il posto di quello vuoto, con le
migrazioni applicate; le chiavi vanno nel keystore **di questa** installazione e
il legame (fetta 1 §3.1) si aggiorna; `backup_state` si svuota. L'app riparte
da sola con i nuovi dati, senza riavvio: la richiesta successiva li vede già.
Audit `backup.restored`, senza attore, con la data del backup. Gli utenti
entrano con username, password e TOTP di sempre.

Un errore non modifica né il database né il keystore. Se il processo si
interrompe a metà, al successivo avvio il ripristino si completa oppure
l'installazione torna vuota e utilizzabile.

## 5. Recupero dell'accesso (US-34)

Prova di possesso della chiave privata di recupero; la chiave non lascia mai il
browser. Senza sessione. Un recupero vale 30 minuti, vive solo in memoria e si
usa una volta.

- `POST /api/v1/recovery` `{recovery_public_keys: [1–5]}` → `201 {recovery_id,
  challenges: [{school_year_id, challenge}]}`. Le chiavi sono quelle calcolate
  dai fogli. `challenge` = 32 byte casuali avvolti (ECIES, 126 byte) per la
  chiave di recupero dell'anno. Se una chiave non è di un anno `open` → `404
  unknown_recovery_key`.
- `POST /api/v1/recovery/{id}/prove` `{answers: [{school_year_id, answer}]}` →
  `200`. Una risposta mancante o errata → `403 recovery_failed` e il recupero
  si annulla. Risposta:
  `{argon2, principals: [{id, first_name, last_name, username}], school_years:
  [{id, label, wrapped_year_key, wrapped_registry_key, initiatives: [{id,
  name, wrapped_key}]}], missing_years: [label]}`. `principals` sono i DS
  `active` o `locked`; le chiavi avvolte sono lo strato interno, per il
  recupero; le iniziative sono quelle non `closed`; `missing_years` sono gli
  anni `open` di cui non si è dato il foglio.
- `POST /api/v1/recovery/{id}/totp` `{username}` → `200 {otpauth_uri, secret}`,
  come all'attivazione (fetta 1 §3.3).
- `POST /api/v1/recovery/{id}/complete` → `204`:
  `{mode, user_id, first_name?, last_name?, username?, auth_secret, public_key,
  encrypted_private_key, totp_code, wrapped_registry_key, school_years: [{id,
  wrapped_year_key}], initiatives: [{id, wrapped_key}]}`. `school_years` e
  `initiatives` devono essere esattamente quelli provati (`400` altrimenti; `409
  stale_snapshot` se nel frattempo le iniziative sono cambiate).
  Prima di `prove`, `totp` e `complete` danno `403 recovery_failed`.

`mode`:

- **`reset`** — `user_id` recupera il **proprio account**: stesso nome e stesso
  username, password, TOTP e coppia di chiavi nuovi; torna `active` se era
  bloccato; le sue sessioni si chiudono; `key_attestation` diventa NULL.
- **`takeover`** — un **nuovo DS** (`first_name`, `last_name`, `username`)
  prende il posto di `user_id`, che è **revocato subito** come in fetta 3
  §4.2, senza il controllo `last_key_holder`. Lo username resta occupato (`409
  username_taken`). Le iniziative e il registro restano com'erano.

In entrambi i casi l'utente riceve la chiave anagrafica, le chiavi degli anni
provati e un'abilitazione da DS a tutte le loro iniziative non `closed`; le sue
chiavi degli anni non provati si cancellano (restano recuperabili con il foglio
di quell'anno). Tutto in una transazione. Audit `recovery.completed`, con
`mode` e id utente; per `takeover` anche `user.revoked` e `user.activated`.
Ogni prova fallita: audit `recovery.failed`.

**Nuovo foglio** (DS, anno `open`): dopo un recupero il vecchio va sostituito.

- `POST /api/v1/school-years/{id}/recovery/prepare` 🔐 → `200 {epoch_key,
  initiatives: [{id, name}]}`: la chiave di epoca, che non cambia, va ristampata
  sul foglio. Audit `school_year.recovery_prepared`.
- `PUT /api/v1/school-years/{id}/recovery` 🔐 `{recovery_public_key,
  recovery_check_hash, wrapped_year_key, wrapped_registry_key, initiatives:
  [{id, wrapped_key}]}` → `204`. Iniziative = tutte quelle non `closed`
  dell'anno, altrimenti `409 stale_snapshot`. `recovery_verified` torna
  `false`: si verifica con la rotta della fetta 1. Da qui il vecchio foglio non
  vale più per il recupero. Audit `school_year.recovery_replaced`.

## 6. Rotazione (US-11, solo DS)

Il browser riceve un'istantanea, ricifra tutto e la rimanda. `revision` è
un'impronta di ciò che l'istantanea contiene: se qualcosa è cambiato la
rotazione è rifiutata con `409 stale_snapshot` e si ricomincia.

- `POST /api/v1/keys/registry/snapshot` 🔐 → `{revision, students: [{id,
  encrypted_profile}], holders: [{user_id, first_name, last_name, role,
  public_key, key_attestation}], school_years: [{id, label,
  recovery_public_key}]}`: tutti gli studenti della scuola, tutti gli utenti con
  la chiave, gli anni `open`.
- `POST /api/v1/keys/registry/rotate` 🔐 `{revision, students: [{id,
  encrypted_profile, lookup_hmac}], holders: [{user_id, wrapped_key,
  key_attestation}], school_years: [{id, wrapped_registry_key}]}`.
- `POST /api/v1/keys/initiatives/{id}/snapshot` 🔐 → `{revision, key_id,
  credentials: [{id, ai_id_enc, initial_password_enc}], holders: […come sopra],
  recovery_public_key}`. Iniziativa non `closed` (`409 initiative_not_active`).
- `POST /api/v1/keys/initiatives/{id}/rotate` 🔐 `{revision, key_id,
  credentials: [{id, ai_id_enc, ai_id_index, initial_password_enc}], holders:
  [{user_id, wrapped_key}], wrapped_key_recovery}`. `key_id` diverso dal
  precedente; ogni busta porta il nuovo `key_id`. Pseudonimi e password non
  cambiano.
- Chi chiede l'istantanea deve avere la chiave: `409 key_not_held`. L'istantanea
  contiene tutti gli pseudonimi cifrati, quindi si registra **prima** di
  rispondere: audit `registry_key.snapshot` / `initiative_key.snapshot` con il
  numero di record.
- Gli elenchi della richiesta devono coincidere con l'istantanea (`400`
  altrimenti). Corpo fino a 64 MiB.

Sequenza di `rotate`: controlli → **backup verificato** (errori di §3.3: la
rotazione non parte) → transazione → **secondo backup**. Risposta `200
{records, backup: {file_name, created_at, size} | null}`: `null` se il secondo
backup è fallito; la rotazione resta valida e il primo backup, fatto con la
chiave vecchia, è utilizzabile. Audit `registry_key.rotated` o
`initiative_key.rotated`. Si cancellano gli avvisi di quella chiave.

**Altre sessioni.** Chi ha una sessione aperta tiene in memoria la chiave
vecchia e potrebbe salvare dati che nessuno leggerebbe più. Nella stessa
transazione la rotazione chiude tutte le sessioni della scuola tranne quella
che la esegue: gli altri rientrano con le credenziali di sempre e ricevono la
chiave nuova. Lo stesso vale per un nuovo foglio di recupero (§5) e per
`recovery/complete`, che le chiude tutte.

**Avvisi.** Revocare un utente che ha la chiave anagrafica, revocare un grant o
sostituire un DS crea un avviso per ogni chiave che l'utente aveva (iniziative
non `closed`). Un utente `invited` non ha chiavi e non ne crea.
`GET /api/v1/keys` → `{registry: {suggested_by: [{first_name, last_name,
revoked_at}]}, initiatives: [{id, name, held, suggested_by: […]}]}` con le
iniziative non `closed` degli anni `open`; `held` dice se il DS ha la chiave.

**Limite dichiarato.** Chi aveva copiato la vecchia chiave può ancora leggere i
backup precedenti: per questo dopo la rotazione si propone di cancellarli.

## 7. Crittografia nel client

```ts
// core/crypto/rotation.ts — pure functions
export interface RegistryRecord { id: string; encryptedProfile: Bytes }
export interface RotatedRegistryRecord { id: string; encryptedProfile: Bytes; lookupHmac: Bytes | null }
export function rotateRegistryRecord(r: RegistryRecord, oldKey: Bytes, newKey: Bytes): Promise<RotatedRegistryRecord>;
//   the profile JSON is unchanged; lookupHmac from external_id, else email, else null (docs/03)
export interface CredentialRecord { id: string; aiIdEnc: Bytes; initialPasswordEnc: Bytes | null }
export interface RotatedCredential extends CredentialRecord { aiIdIndex: Bytes }
export function rotateCredential(c: CredentialRecord, oldKey: Bytes, newKey: Bytes): Promise<RotatedCredential>;
```

Se un solo record non si apre, la rotazione si ferma e non si invia nulla.

Prima di avvolgere la nuova chiave per gli altri possessori il client controlla
l'attestazione con la chiave anagrafica **vecchia**; per chi non ce l'ha valida
serve il confronto dell'impronta (come in fetta 3). Per sé il DS usa la chiave
pubblica calcolata dalla propria privata. Con la nuova chiave anagrafica si
ricalcolano tutte le attestazioni.

## 8. Interfaccia

**Inserimento delle parole** (comune a `/ripristino` e `/recupero`): `group` con
il nome del foglio e 24 campi «Parola 1»…«Parola 24», con suggerimenti
dall'elenco. Incollando più parole in un campo si riempiono anche i successivi.
Parola non in elenco, all'uscita dal campo: `aria-invalid="true"` e «Parola non
presente nell'elenco». Con 24 parole valide ma controllo errato: `role="alert"`
«Le parole non corrispondono: controlla di averle scritte tutte e nell'ordine
giusto.»

### 8.1 `/backup` (DS; voce «Backup e chiavi» in «Sezioni»)

`h1` «Backup e chiavi». Un docente non vede la voce e la pagina lo rimanda al
dashboard.

- `h2` «Backup»: «Cartella» con il percorso o «Nessuna cartella scelta»;
  «Ultimo backup» con data e ora o «Mai»; un solo pulsante principale. Senza
  cartella, nell'app desktop: «Scegli una cartella» (finestra di sistema). Con
  una cartella: «Fai un backup ora», esito `role="status"` «Backup salvato e
  verificato.», e nell'app desktop, accanto al percorso, il pulsante piccolo
  «Modifica» (nome accessibile «Modifica la cartella»). Con `folder_managed`: «La cartella è
  impostata da chi gestisce il server.» Testo: «Ogni giorno in cui usi l'app
  viene salvato un backup, se la cartella è raggiungibile. Scrinium conserva i
  backup degli ultimi 30 giorni e cancella quelli più vecchi, ma ne tiene sempre
  almeno 10.» e «Per ripristinarlo su un
  altro PC serve il foglio di recupero.»
- Errori (`role="alert"`): «Scegli prima una cartella per i backup.», «La
  cartella non è raggiungibile. Collega la chiavetta o controlla la rete.», «Il
  backup non è riuscito. Controlla lo spazio disponibile e riprova.», «Apri un
  anno scolastico prima di fare un backup.»
- `h2` «Rotazione delle chiavi»: «Cambia una chiave quando chi l'aveva non deve
  più leggere i dati. Gli altri continuano a entrare come sempre.» Tabella
  «Chiave», «Motivo», «Azioni»: «Anagrafica degli studenti» e ogni iniziativa;
  motivo «Consigliata: revocato Cognome Nome» oppure «—»; pulsante «Cambia
  chiave» (disattivato con «Non hai questa chiave» se `held` è falso). Dialogo
  «Cambia la chiave»: spiegazione, eventuale confronto delle impronte, «Cambia
  chiave» e «Annulla»; durante il lavoro «Ricifratura in corso: non chiudere
  l'app.» Esito «Chiave cambiata. Backup aggiornato.» oppure, senza secondo
  backup, `role="alert"` «Chiave cambiata, ma il nuovo backup non è riuscito:
  fanne uno appena possibile.» Con il backup riuscito il dialogo prosegue: «I
  backup precedenti si aprono ancora con la vecchia chiave. Vuoi cancellarli
  dalla cartella? Le copie salvate altrove vanno cancellate a mano.», pulsanti
  «Cancella i backup precedenti» e «Conserva i backup». Con `stale_snapshot`: «I dati sono
  cambiati nel frattempo. Riprova.»
- `h2` «Foglio di recupero»: per ogni anno aperto pulsante «Crea un nuovo foglio
  per l'anno AAAA/AAAA» → dialogo di conferma «Il foglio precedente non servirà
  più a recuperare l'accesso: distruggilo dopo aver stampato quello nuovo.» →
  anteprima, stampa e verifica come al primo avvio. Se manca la chiave di
  un'iniziativa: «Ti manca la chiave di: …. Fattela dare da un altro DS.» Il
  nuovo foglio riporta la stessa chiave di epoca, quindi vale anche per
  aprire i backup già fatti. Dentro quei backup però il recupero dell'accesso
  accetta ancora la «Chiave di recupero» del foglio vecchio. Perciò, a verifica
  riuscita, `role="status"` «Nuovo foglio verificato. Fai subito un backup, poi
  distruggi il foglio precedente: serve ancora per recuperare l'accesso dai backup
  già fatti.»

#### Uscire prima di aver verificato il foglio

Scrinium non salva il foglio: chi esce prima di averlo stampato lo perde, e quello
vecchio non vale già più. Finché un foglio è sullo schermo e non è verificato
(`/backup`, `/anno` e primo avvio) si chiede conferma prima di uscire.

- **Un'altra pagina** (menu, indietro, «Esci e richiudi le chiavi»): `dialog` «Il
  foglio non è ancora verificato», testo «Scrinium non lo salva e non potrà
  mostrarlo di nuovo. Se esci senza averlo stampato e verificato, dovrai crearne un
  altro da «Backup e chiavi».», pulsanti «Resta qui» e «Esci comunque». «Resta qui»
  ed Esc lasciano tutto com'è, foglio compreso; con «Esci comunque» si prosegue
  verso la pagina scelta (o si esce). Se la sessione è già finita non si chiede
  nulla.
- **Chiudere o ricaricare la scheda del browser**: l'avviso del browser
  (`beforeunload`), con il testo del browser.
- **Chiudere la finestra o l'app desktop**: finestra di dialogo del sistema con lo
  stesso titolo, testo «Scrinium non lo salva e non potrà mostrarlo di nuovo. Se
  chiudi senza averlo stampato e verificato, dovrai crearne un altro da «Backup e
  chiavi».» e pulsanti «Resta qui» e «Chiudi comunque».

Dopo la verifica non si chiede più nulla. Contratti:

- `web/src/app/core/leave/leave-guard.service.ts`: `LeaveGuardService`
  (`providedIn: 'root'`). `hold(): () => void` avvia la protezione e restituisce la
  funzione che la toglie, innocua se richiamata; più protezioni si sommano.
  `held: Signal<boolean>`. `confirmLeave(): Promise<boolean>`: `true` subito se non
  c'è protezione, altrimenti mette `asking: Signal<boolean>` a `true` e si risolve
  con `answer(leave: boolean)`; una seconda chiamata mentre si chiede aspetta la
  stessa risposta. Finché `held`, un `beforeunload` è annullato. Nell'app desktop
  ogni cambio chiama `window.go.main.Desktop.HoldClose(held)`; alla creazione del
  servizio `HoldClose(false)`.
- `web/src/app/core/desktop/desktop-bridge.ts`: `HoldClose(held)` →
  `Call.ByName('main.Desktop.HoldClose', held)`.
- `internal/closeguard`: `New(ask func()) *Guard`; `Hold(held bool)`;
  `MayClose() bool`: vero se non c'è protezione, altrimenti falso e chiama `ask`,
  una volta sola finché non arriva la risposta; `Answer(leave bool)`: con `true` la
  protezione cade, con `false` resta e la prossima chiusura chiede di nuovo.
  Sicuro tra goroutine; `ask` è chiamata senza lock.

**Dashboard (DS)**: avviso con link a `/backup`: «Nessun backup negli ultimi 7
giorni» (`reminder`), «L'ultimo backup non è riuscito» (`last_error`),
«Consigliato cambiare una chiave: revocato Cognome Nome».

### 8.2 `/ripristino`

Dal primo passo di `/primo-avvio`, link «Ho già un backup da ripristinare».
`h1` «Ripristina un backup»; campo «File di backup», pulsante «Avanti»; poi
«Backup del GG/MM/AAAA, HH:MM · Denominazione» e per ogni anno il gruppo «Chiave
dei backup dell'anno AAAA/AAAA» (nei fogli meno recenti «Chiave di epoca», e la
pagina lo dice); pulsante «Ripristina». Errori: «Il file non è un
backup valido o è danneggiato.», «Il backup è stato fatto con una versione più
recente di Scrinium: aggiorna l'app.», «La chiave dei backup non è quella
di questo file.» Alla fine `h1` «Backup ripristinato»: «Entra con lo username,
la password e il codice di sempre.», «Scegli di nuovo la cartella dei
backup.», pulsante «Accedi». Con la scuola già configurata porta a `/dashboard`.

### 8.3 `/recupero`

Da `/login`, link «Non riesci a entrare?». Un passo alla volta. Sopra il
riquadro, in ogni passo tranne l'ultimo, il pulsante «Torna all'accesso» riporta
al login e abbandona quanto scritto.

1. `h1` «Usa il foglio di recupero»: «Serve il foglio conservato in cassaforte.
   Lo può usare solo il dirigente. Se sei un docente, chiedi al dirigente un
   nuovo invito.» Gruppo «Chiave di recupero», pulsante «Avanti». Errore: «Questo
   foglio non è valido per nessun anno aperto.» Se mancano altri anni aperti:
   «Per recuperare anche l'anno AAAA/AAAA aggiungi il suo foglio.», pulsanti
   «Aggiungi un foglio» e «Continua senza».
2. `h1` «Che cosa devi fare?», due `radio` con la spiegazione sempre visibile:
   - «Recuperare il mio account» — «Hai perso la password o il telefono.
     Scegli una nuova password e registri un nuovo telefono. Username,
     iniziative e registro restano gli stessi. Nessun account viene revocato.»
   - «Subentrare come nuovo dirigente» — «Prendi servizio al posto di un altro
     DS. Crei un account tuo e quello del DS precedente viene revocato subito.»

   Select «Il tuo account» oppure «DS da sostituire», con «Cognome Nome (nome
   utente)». Con un solo DS è già scelto. Per il subentro compare un riquadro
   con titolo «Che cosa succede all'account di Cognome Nome» e l'elenco:
   «Viene revocato subito, appena completi il subentro.», «Non potrà più entrare
   e perde tutte le chiavi.», «Non si può annullare: per farlo rientrare servirà
   un nuovo invito.», «Il registro conserva le operazioni di entrambi, ciascuna
   con il suo nome.», «Studenti, iniziative, credenziali e docenti abilitati
   restano come sono.»
3. `h1` «Il tuo account»: campi del primo avvio; per il recupero solo password
   e ripetizione, con lo username in sola lettura.
4. `h1` «Secondo fattore di sicurezza (MFA)»: come al primo avvio. Pulsante «Recupera l'account»
   oppure, per il subentro, casella obbligatoria «Ho capito: l'account di
   Cognome Nome viene revocato subito e non potrà più entrare» e pulsante
   «Subentra e revoca Cognome Nome».
5. `h1` «Accesso recuperato» o «Subentro completato» (con «L'account di Cognome
   Nome è stato revocato.»): «Il foglio che hai usato è stato aperto: creane uno
   nuovo da «Backup e chiavi» e distruggi il vecchio.», pulsante «Accedi» che
   dopo il login porta a `/backup`.

## 9. Test

Come nelle fette precedenti: test API (`test/api`), unitari di `rotation.ts` e
dell'inserimento delle parole, e2e. I test API possono leggere il file di
backup e, nel database, `backup_state` e `rotation_notice`. Il ripristino si
prova con una seconda `app.New` (o un secondo server) su una cartella vuota. Un
test verifica che nel file di backup non compaia nessuna chiave di epoca.
