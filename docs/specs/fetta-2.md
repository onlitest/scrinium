# Specifica · Fetta 2: iniziative IA e credenziali

Stesse regole della [fetta 1](fetta-1.md): questa specifica è il riferimento
comune per chi scrive i test e per chi implementa; i test si scrivono da qui,
dalla specifica della fetta 1 (che resta valida), da
[`api/openapi.yaml`](../../api/openapi.yaml) e dalle
[user story](../user-stories.md), senza guardare il codice. Identificatori,
API, schema e commenti in inglese; testi dell'interfaccia in italiano.

## 1. Ambito

| User story | Cosa copre la fetta 2 |
|---|---|
| US-16 | Creazione e modifica di un'iniziativa, con la sua chiave |
| US-18 | Sospensione e riattivazione dell'iniziativa e delle sue credenziali |
| US-19 | Scadenza automatica di iniziative e credenziali, avvisi al DS |
| US-20 | Generazione delle credenziali (pseudonimo e password iniziale) |
| US-21 | Export CSV verso la piattaforma IA, con causale e consultazione registrata |
| US-22 | Stampa dei tagliandi di consegna, una classe per blocco di fogli |
| US-23 | Nuova password iniziale |
| US-24 | Revoca di una credenziale con motivo |
| US-25 | Sostituzione di una credenziale (revoca «sostituzione» + nuova) |

In più: **step-up** (riautenticazione entro 15 minuti) per le operazioni
sensibili e tabella `consultation` per le operazioni che mostrano o esportano
pseudonimi.

Fuori dalla fetta 2: docenti e abilitazioni (US-04, US-06, US-07, US-08: per
ora **tutte le rotte di questa fetta sono solo per il DS**, un docente riceve
`403 forbidden`), verbale PDF (US-17), ricerca e reidentificazione (US-26,
US-27, US-28), elenco e filtri delle consultazioni (US-29), QR di login sui
tagliandi. Docenti, abilitazioni e ricerca arrivano con la
[fetta 3](fetta-3.md), che apre ai docenti abilitati le rotte sulle
credenziali.

## 2. Moduli

Backend, nuovi package:

```
internal/
  initiatives/   initiatives, grants (only the creator for now), expiry check
  credentials/   credentials, export, print, password, revoke, replace
  consultations/ consultation records (written before data is returned)
  stepup/        middleware: requires a recent authentication
```

`app` collega i nuovi moduli come nella fetta 1. Ogni scrittura, la sua riga
di audit e l'eventuale riga di `consultation` stanno **nella stessa
transazione**, che si conclude **prima** di scrivere la risposta.

Frontend:

```
web/src/app/
  core/crypto/          + initiative key helpers, pseudonyms, passwords (§5)
  core/api/             + initiatives.api.ts, credentials.api.ts
  core/session/         + step-up (§5.4)
  core/download/        + DownloadService.saveContent (§5.5)
  features/initiatives/ list, create/edit, detail with credentials
  features/initiatives/export/   CSV build and check (pure)
  features/initiatives/print/    delivery sheets (pure layout + component)
```

## 3. Dati

Migrazione `00007_initiatives.sql`. Convenzioni della fetta 1 (UUID testo,
`school_id` ovunque, istanti in ms Unix, date `YYYY-MM-DD`).

**`initiative`**: `id`, `school_id`, `school_year_id`, `name`, `ai_system`,
`ai_partner`, `purpose`, `cohorts`, `description` (stringa vuota se assente),
`requires_initial_password` (0/1), `id_format` (`hex` | `base32` |
`syllables`),
`id_prefix` e `id_suffix` (stringhe, anche vuote; il suffisso dalla migrazione
`00012_id_suffix.sql`), `student_instructions` (stringa vuota = testo
predefinito; dalla migrazione `00014_student_instructions.sql`),
`activated_on`, `expires_on`,
`expiry_override_reason` (NULL se non c'è forzatura), `status`
(`active` | `suspended` | `expired` | `closed`), `key_id` (16 byte),
`wrapped_key_recovery` (con strato di epoca), `expiry_acknowledged` (0/1),
`created_by`, `created_at`, `updated_at`.

**`initiative_grant`**: `initiative_id`, `user_id`, `school_id`,
`wrapped_key` (con strato di epoca), `starts_on`, `ends_on`,
`authorized_by`, `last_reviewed_on`; PK (`initiative_id`, `user_id`). In
questa fetta si crea solo quella del DS che crea l'iniziativa
(`ends_on` = `expires_on`, `authorized_by` = il DS stesso).

**`credential`** (la tabella di transcodifica): `id`, `school_id`,
`initiative_id`, `student_id`, `ai_id_enc` (busta con la chiave
dell'iniziativa: i 16 byte grezzi dello pseudonimo), `ai_id_index` (32 byte,
`UNIQUE`), `initial_password_enc` (busta o NULL), `status`
(`active` | `suspended` | `revoked` | `expired`), `revocation_reason` (NULL
se non revocata), `revoked_at`, `printed_at` (NULL finché non è stampata),
`created_by`, `created_at`, `updated_at`. Indice univoco parziale: al più una
credenziale in stato `active` o `suspended` per (`initiative_id`,
`student_id`).

**`consultation`**: `id`, `school_id`, `school_year_id`, `initiative_id`,
`user_id`, `operation` (`export` | `print` | `password`), `reason`, `note_enc`
(nota cifrata con la chiave di audit dell'anno, NULL se assente), `outcome`
(`allowed`; `denied` arriverà con US-28), `credential_count`, `occurred_at`.

**`consultation_credential`**: `consultation_id`, `credential_hmac`
(HMAC-SHA-256 con la chiave di audit dell'anno dell'id della credenziale,
32 byte).

`reason` ∈ {`platform_provisioning`, `credential_delivery`,
`teaching_support`, `security`, `audit`}. Etichette: «Creazione delle utenze
sulla piattaforma IA», «Consegna delle credenziali», «Supporto didattico»,
«Sicurezza», «Verifica (audit)».

## 4. Regole del backend

### 4.1 Errori nuovi

| HTTP | `code` | Quando |
|---|---|---|
| 401 | `step_up_required` | Rotta 🔐 con `auth_time` della sessione più vecchio di 15 minuti |
| 409 | `year_not_open` | L'anno indicato non è `open` |
| 409 | `initiative_not_active` | Operazione che richiede l'iniziativa `active` (generazione, export, stampa, nuova password, sostituzione, modifica di un'iniziativa scaduta o chiusa) |
| 409 | `invalid_transition` | Sospensione di un'iniziativa non `active`; riattivazione di una non `suspended` o già oltre la scadenza; revoca di una credenziale già `revoked` o `expired` |
| 409 | `credential_exists` | Studente con una credenziale `active` o `suspended` nell'iniziativa; `fields` indica `credentials[i].student_id` |
| 409 | `ai_id_collision` | `ai_id_index` già presente (il client rigenera) |
| 400 | `invalid_request` | Come nella fetta 1; in più `key_id` delle buste diverso da `initiative.key_id`, password presente o assente in modo incoerente con `requires_initial_password` |

Ordine dei controlli: sessione → ruolo → step-up → validazione → stato →
logica. Una risorsa di un'altra scuola o inesistente → `404 not_found`.

### 4.2 Step-up

- Rotte 🔐: export, stampa, nuova password, revoca, sostituzione.
- Richiedono `now − session.auth_time ≤ 15 minuti` (`clock`); altrimenti
  `401 step_up_required`. La sessione **resta valida**.
- Il client ripete il login con `POST /auth/login {step_up: true}` (§3.4 della
  fetta 1; l'OP chiede di nuovo password e TOTP). Se `POST /auth/callback`
  arriva con un `Authorization: Bearer` valido **dello stesso utente**, quella
  sessione viene chiusa e sostituita dalla nuova; con un bearer di un altro
  utente o non valido la richiesta procede come senza bearer.
- `GET /auth/session` continua a riportare `auth_time`.

### 4.3 Iniziative

- `POST /api/v1/initiatives` (DS):
  `{school_year_id, name, ai_system, ai_partner, purpose, cohorts,
  description?, student_instructions?, requires_initial_password, id_format,
  id_prefix?, id_suffix?,
  expires_on,
  expiry_override_reason?, key_id, wrapped_key_for_user,
  wrapped_key_for_recovery}` → `201` iniziativa.
  - Testi: `name`, `ai_system`, `ai_partner` 1–120 caratteri dopo trim;
    `purpose`, `cohorts` 1–2000; `description` 0–4000.
  - `student_instructions`: le istruzioni per lo studente stampate sul
    [tagliando](#tagliando-anteprima-e-stampa), un punto per riga. Il server
    normalizza: `\r\n` → `\n`, spazi tolti ai lati di ogni riga, righe vuote
    eliminate. Dopo la normalizzazione al massimo **4 righe di 60 caratteri**
    ciascuna, altrimenti `400` con `fields.student_instructions`. Assente o
    vuoto: `""`, cioè il testo predefinito, che sta nel client.
  - `id_format` ∈ {`hex`, `base32`, `syllables`}; `id_prefix` `^[A-Za-z0-9_.-]{0,16}$`,
    default `""`.
  - `id_suffix`: al massimo 64 caratteri e
    `^[A-Za-z0-9_.-]*(@[A-Za-z0-9.-]+)?$`, default `""`. Una sola `@`, seguita
    dal dominio: serve alle piattaforme che vogliono un'email come nome utente
    (`@scuola.edu.it`). Errore: `400` con `fields.id_suffix`.
  - `expires_on`: data valida, ≥ oggi e ≥ `starts_on` dell'anno. Se supera
    `ends_on` dell'anno serve `expiry_override_reason` (1–500 caratteri dopo
    trim), altrimenti `400` con `fields.expires_on`; se non la supera,
    `expiry_override_reason` è ignorato e salvato NULL.
  - `key_id`: base64url di 16 byte; `wrapped_key_for_user` e
    `wrapped_key_for_recovery`: `WrappedKey` (126 byte).
  - L'anno deve essere `open` (`409 year_not_open`).
  - `activated_on` = oggi. Il server applica lo strato di epoca dell'anno alle
    due chiavi avvolte (come per la chiave dell'anno) e crea il grant del DS.
  - Audit `initiative.created`; se c'è forzatura anche
    `initiative.expiry_overridden` con il motivo in `after_data`.
- `GET /api/v1/initiatives?school_year_id=` → iniziative dell'anno, ordinate
  per `created_at`. Ogni elemento ha anche `credential_counts` con le chiavi
  `active`, `suspended`, `revoked`, `expired` (sempre presenti, anche 0).
- `GET /api/v1/initiatives/{id}` → l'iniziativa con `credential_counts`.
- `PUT /api/v1/initiatives/{id}`: stessi campi testuali (compreso
  `student_instructions`: assente = `""`), `expires_on`,
  `expiry_override_reason`; **non** cambiano `id_format`, `id_prefix`, `id_suffix`,
  `requires_initial_password`, la chiave. Ammesso se `active` o
  `suspended`. Audit `initiative.updated` (e `initiative.expiry_overridden`
  se la nuova data supera `ends_on`).
- `POST /api/v1/initiatives/{id}/suspend`: `active` → `suspended`, e tutte le
  sue credenziali `active` → `suspended`. Audit `initiative.suspended`.
- `POST /api/v1/initiatives/{id}/resume`: `suspended` → `active` se
  `expires_on` ≥ oggi, e le credenziali `suspended` → `active`. Audit
  `initiative.resumed`.
- Formato dell'iniziativa nelle risposte: tutti i campi di §3 tranne
  `wrapped_key_recovery`, con `key_id` in base64url.

### 4.4 Scadenza (US-19)

- «Oggi» = data di `clock.Now()` nel fuso `Europe/Rome`.
- Controllo idempotente: iniziative `active` o `suspended` con
  `expires_on < oggi` → `expired`, e le loro credenziali `active` o
  `suspended` → `expired`. Una riga di audit `initiative.expired` per
  iniziativa, con `actor_id` NULL. Le credenziali già `revoked` restano così.
- Gira all'avvio (`app.New`) e **all'inizio di ogni richiesta** sotto
  `/api/v1/initiatives` e `/api/v1/credentials`, così recupera ciò che è
  maturato mentre l'app era chiusa e non serve un timer.
- `GET /api/v1/initiatives/notices` (DS) →
  `{expired: [{id, name, expires_on}], expiring: [{id, name, expires_on,
  days_left}]}`: `expired` = iniziative `expired` con `expiry_acknowledged`
  = 0; `expiring` = iniziative `active` con `0 ≤ expires_on − oggi ≤ 30`
  giorni. `POST /api/v1/initiatives/notices/ack` porta
  `expiry_acknowledged` = 1 per tutte quelle in `expired` → `204`.

### 4.5 Credenziali

- `GET /api/v1/initiatives/{id}/credentials` → `[{id, student_id, status,
  created_at, revoked_at, revocation_reason, printed}]`, ordinate per
  `created_at`. **Mai** `ai_id_enc`, `ai_id_index` né password: l'elenco
  non è una consultazione.
- `POST /api/v1/initiatives/{id}/credentials` (generazione, senza step-up):
  `{credentials: [{student_id, ai_id_enc, ai_id_index,
  initial_password_enc?}]}`, da 1 a 2000 elementi → `201 {created: N}`.
  Tutto o niente. Controlli: iniziativa `active`; ogni `student_id` esiste
  nella scuola; nessuno studente ripetuto nella richiesta (`400`); nessuna
  credenziale `active`/`suspended` esistente per lo studente (`409
  credential_exists`); `ai_id_index` 32 byte, unici nella richiesta (`400`) e
  nel DB (`409 ai_id_collision`); le buste hanno `key_id` =
  `initiative.key_id`; `initial_password_enc` presente se e solo se
  `requires_initial_password`. Audit `credentials.generated` con il conteggio.
- `POST /api/v1/initiatives/{id}/export` 🔐: `{reason, note?}` →
  `200 {consultation_id, rows: [{credential_id, ai_id_enc,
  initial_password_enc}]}` con **tutte** le credenziali `active`
  dell'iniziativa (`initial_password_enc` null se l'iniziativa non usa
  password). `reason` ∈ {`platform_provisioning`, `security`, `audit`};
  `note` 0–500 caratteri. Iniziativa `active`. Scrive `consultation`
  (`operation` `export`) e le righe `consultation_credential`, più l'audit
  `consultation.recorded`, poi risponde. Zero credenziali: `200` con `rows`
  vuoto e nessuna consultazione.
- `POST /api/v1/initiatives/{id}/print` 🔐: `{credential_ids, note?}` (1–2000
  id) → `200 {consultation_id, rows: [{credential_id, student_id, ai_id_enc,
  initial_password_enc}]}` nell'ordine richiesto. Ogni credenziale deve essere
  dell'iniziativa e `active` (`400` con `fields.credential_ids[i]`
  altrimenti). `reason` = `credential_delivery`. Se almeno una era già
  stampata (`printed_at` non NULL) è una **ristampa**: `note` obbligatoria
  (1–500 caratteri dopo trim), altrimenti `400` con `fields.note`. Imposta
  `printed_at` dove è NULL. Consultazione `print`.
- `POST /api/v1/credentials/{id}/password` 🔐: `{initial_password_enc}` →
  `204`. Iniziativa `active` che usa password, credenziale `active`. La
  vecchia busta è sovrascritta. Consultazione `password` con reason
  `credential_delivery` e audit `credential.password_reset`.
- `POST /api/v1/credentials/{id}/revoke` 🔐: `{reason}` (1–500 caratteri
  dopo trim) → `204`. Da `active` o `suspended` → `revoked`, con
  `revocation_reason` e `revoked_at`. Audit `credential.revoked` (motivo in
  `after_data`, che è cifrato).
- `POST /api/v1/credentials/{id}/replace` 🔐: `{ai_id_enc, ai_id_index,
  initial_password_enc?}` → `201 {id}` della nuova. Iniziativa `active`,
  credenziale `active`. Nella stessa transazione: la vecchia → `revoked` con
  `revocation_reason` = `replaced`, la nuova creata con gli stessi controlli
  della generazione. Nessuna colonna collega le due. Audit
  `credential.revoked` e `credentials.generated`.

### 4.6 Altre modifiche

- `SchoolYear` nelle risposte riporta anche `recovery_public_key`
  (base64url, 65 byte): serve al client per avvolgere le chiavi per il
  recupero.
- `GET /api/v1/me/keys` aggiunge `initiatives: [{initiative_id,
  wrapped_key}]` con i grant dell'utente il cui stato dell'iniziativa non è
  `closed` (strato interno, come le chiavi dell'anno).
- Nuovi eventi di audit (`entity`.`action`): `initiative`.`created`,
  `updated`, `expiry_overridden`, `suspended`, `resumed`, `expired`;
  `credentials`.`generated`; `credential`.`revoked`, `password_reset`;
  `consultation`.`recorded`. `record_hmac` = HMAC dell'id
  dell'iniziativa, della credenziale o della consultazione. Mai pseudonimi,
  password o nomi in `after_data`.
- Rotte nuove in `api/allowed_routes.txt` e in `api/openapi.yaml`.

### 4.7 Precisazioni

- `school_year_id` sconosciuto in creazione → `404 not_found`; malformato →
  `400` con `fields.school_year_id`. `student_id` sconosciuto nella
  generazione → `400` con `fields["credentials[i].student_id"]`.
- Gli elenchi hanno la stessa forma degli elenchi della fetta 1.
- `suspend` e `resume` rispondono `200` con l'iniziativa aggiornata; `PUT`
  risponde `200` e ignora i campi che non si possono cambiare.
- Motivo della proroga mancante, vuoto o oltre 500 caratteri → `400` con
  `fields.expires_on`. Le lunghezze si contano in caratteri Unicode.
- Nuova password o sostituzione su una credenziale non `active` → `409
  invalid_transition`; nuova password su un'iniziativa senza password → `400`.
- Ogni consultazione (export, stampa, nuova password) scrive anche l'audit
  `consultation.recorded`. `credential_hmac` e `record_hmac` usano lo stesso
  input della fetta 1 (l'id in forma testuale).
- `revocation_reason` nell'elenco delle credenziali è il testo inviato.
- `requires_initial_password` è obbligatorio nella richiesta di creazione
  (booleano).

## 5. Client

### 5.1 Pseudonimi (`core/crypto`)

```ts
export type AiIdFormat = 'hex' | 'base32' | 'syllables';
export function generateAiId(): Bytes;                      // 16 random bytes (CSPRNG)
export function formatAiId(raw: Bytes, format: AiIdFormat, prefix: string, suffix?: string): string;
//   suffix (default '') follows the digits, with no separator of its own
//   hex:    prefix + 32 lowercase hex digits grouped 8-4-4-4-12 with '-'
//   base32: prefix + Crockford base32 of the 128 bits as an unsigned big-endian
//           integer, left-padded to 26 chars, grouped 5-5-5-5-6 with '-'
//           (alphabet 0123456789ABCDEFGHJKMNPQRSTVWXYZ)
//   syllables: prefix + 8 lowercase groups of 5 letters joined by '-' (47
//           characters), one per 16-bit big-endian word of raw (Proquint).
//           Each group is consonant-vowel-consonant-vowel-consonant, from the
//           most significant bit: 4, 2, 4, 2 and 4 bits; consonants
//           bdfghjklmnprstvz (b = 0 … z = 15), vowels aiou (a = 0 … u = 3).
//           E.g. the word 0x7F00 is "lusab", 0x0001 is "babad"
//   raw must be 16 bytes (CryptoError 'malformed')
export function aiIdIndex(initiativeKey: Bytes, raw: Bytes): Promise<Bytes>;
//   HMAC-SHA-256(HKDF-SHA-256(initiativeKey, salt empty, info "scrinium/ai-id", 32), raw)
```

Prefisso e suffisso non sono fissi: sono facoltativi e scelti per iniziativa
(default vuoti). Lo pseudonimo non è un UUID e non si valida come tale.

### 5.2 Password iniziali (`core/crypto`)

```ts
export const PASSWORD_ALPHABET: string;
//   digits 23456789, uppercase ABCDEFGHJKLMNPQRSTUVWXYZ, lowercase abdefghjmnqrty
//   (46 symbols: no 0/O, 1/I/l, and no lowercase letter that looks like its
//   uppercase: c k o p s u v w x z, nor i)
export function generateInitialPassword(): string;
//   12 symbols drawn uniformly (rejection sampling, CSPRNG); redrawn until it
//   contains at least one uppercase letter, one lowercase letter and one digit
export function passwordGroups(password: string): string[];   // groups of 4
```

La password non contiene separatori: i gruppi sono solo di presentazione.
Entropia: 12 × log₂46 ≈ 66 bit, oltre i 60 richiesti anche con il vincolo
sulle classi di caratteri.

### 5.3 Chiave dell'iniziativa

Alla creazione il browser genera la chiave (`generateDataKey`), calcola
`key_id` (`keyIdOf`), la avvolge per la chiave pubblica del DS e per
`recovery_public_key` dell'anno, e dopo il `201` la aggiunge al keyring.

```ts
// KeyringService (addition)
initiativeKey(initiativeId: string): Bytes;   // throws if locked or missing
// unlock()/unlockWith() also unwrap me/keys.initiatives
```

Generazione di una credenziale: `raw = generateAiId()`, `ai_id_enc =
seal(initiativeKey, raw)`, `ai_id_index = aiIdIndex(initiativeKey, raw)`,
`initial_password_enc = seal(initiativeKey, UTF-8(password))` se serve. Su
`409 ai_id_collision` il client rigenera gli pseudonimi e riprova una volta.

### 5.4 Step-up

```ts
// web/src/app/core/session/step-up.service.ts
@Injectable({ providedIn: 'root' })
export class StepUpService {
  /** Runs request(); on 401 step_up_required asks to re-authenticate, then retries once. */
  run<T>(request: () => Promise<T>): Promise<T>;
}
```

- L'interceptor della fetta 1 **non** tratta come sessione persa un `401`
  con `code` `step_up_required`: lo lascia al chiamante.
- `run`: se la richiesta fallisce con `step_up_required`, apre il dialogo
  «Conferma la tua identità» (campi «Password», «Codice a 6 cifre»,
  pulsanti «Conferma» e «Annulla»; errore come al login,
  «Credenziali non valide. Se hai già usato questo codice, aspetta 30 secondi e
  inserisci quello nuovo.»), esegue i
  passi 1–6 di §3.4 della fetta 1 con `step_up: true` e lo username
  dell'utente corrente, salva il nuovo token e ripete la richiesta una volta.
  «Annulla» rigetta con un errore riconoscibile (`StepUpCancelled`, sottoclasse
  di `Error` esportata da `step-up.service.ts`) e non mostra altri messaggi.
- Punto di aggancio del dialogo: metodo pubblico `askCredentials(error?:
  string): Promise<{ password: string; totpCode: string } | null>` che apre
  il dialogo (con l'eventuale errore) e risolve `null` su «Annulla». Con
  credenziali errate (`401 invalid_credentials`) lo si richiama con
  lo stesso errore. Un secondo `step_up_required` dopo il nuovo login
  si rilancia senza chiedere di nuovo.

### 5.5 Download di contenuti generati

```ts
// DownloadService (addition)
saveContent(content: Uint8Array, filename: string, mime: string): Promise<'saved' | 'cancelled'>;
//   native: base64 + Desktop.SaveFile as in save(); otherwise a Blob of type mime
//   and a temporary <a download>, as in save(). No network request.
```

### 5.6 Export CSV (`features/initiatives/export/`)

```ts
export interface ExportOptions { format: AiIdFormat; prefix: string; suffix: string; withPassword: boolean; }
export function buildExportCsv(rows: { aiId: string; password?: string }[], o: ExportOptions): string;
//   header "NOME_UTENTE_IA" or "NOME_UTENTE_IA,PASSWORD_INIZIALE"; one line per row; CRLF line ends;
//   no quoting needed (values never contain , " or newlines); trailing CRLF
export function checkExportCsv(csv: string, o: ExportOptions): { ok: boolean; problems: string[] };
//   ok only if the header is exactly the expected one, every line has exactly the
//   expected number of fields, every username matches the pseudonym pattern of
//   (format, prefix, suffix), every password (if expected) is 12 symbols of
//   PASSWORD_ALPHABET, and there are no empty lines except the final one
export function exportFilename(initiativeName: string, today: string): string;
//   "utenze-" + slug + "-" + today + ".csv"; slug = lowercase ASCII letters and
//   digits of the name (accents removed), runs of anything else → '-', trimmed,
//   max 40 chars, "iniziativa" if empty
```

Il client compone il CSV, lo passa a `checkExportCsv` e **blocca il
salvataggio** se il controllo fallisce. Il CSV non contiene mai nomi, classi,
email o identificativi del registro.

### 5.7 Tagliandi (`features/initiatives/print/`)

```ts
export interface DeliveryItem {
  studentName: string;            // displayName(profile)
  className: string | null;       // e.g. "3A", with track: "3A · Liceo"; null without class
  aiId: string;                   // formatted
  password: string | null;
}
export interface DeliveryBlock { className: string | null; count: number; pages: (DeliveryItem | 'instructions')[][]; }
export function layoutDeliveryBlocks(items: DeliveryItem[], perPage: number): DeliveryBlock[];
//   one block per class, ordered by class name with Italian collation, students
//   without class last; inside a block by studentName (Italian collation);
//   the first slot of every block is 'instructions'; pages of perPage slots;
//   a block never shares a page with another block
export function markDigits(text: string): { text: string; digit: boolean }[];
//   splits text into runs of digits and non-digits, to print digits in bold

// student-instructions.ts
export const DEFAULT_STUDENT_INSTRUCTIONS: readonly string[];  // the default points, §6 «Tagliando»
export const MAX_INSTRUCTION_LINES = 4;
export const MAX_INSTRUCTION_LENGTH = 60;                      // Unicode characters per line
export function instructionLines(text: string): string[];
//   the points of a text: split on \n or \r\n, trimmed, empty lines dropped
export function printedInstructions(stored: string): readonly string[];
//   instructionLines(stored), or the default points when there are none
export function instructionsToStore(text: string): string;
//   normalized text joined by \n; '' when it equals the default points
export function instructionsError(text: string): string | null;
//   the UI message of §6 «Nuova iniziativa e modifica», null when valid
```

`perPage` = 5 (A4 verticale). Ogni pagina della stampa, tranne l'ultima, ha la
regola CSS `break-after: page`: ogni blocco inizia su una pagina nuova e in
fondo non esce un foglio bianco.

## 6. Interfaccia

Navigazione: nuovo link «Iniziative IA» nella `nav` «Sezioni», tra «Studenti e
classi» e il resto. Le date si mostrano come `GG/MM/AAAA`.

### Elenco (`/iniziative`)

- `h1` «Iniziative IA»; pulsante «Nuova iniziativa».
- Tabella con colonne «Nome», «Sistema IA», «Scadenza», «Stato»,
  «Credenziali attive»; il nome è un link al dettaglio. Stati: «Attiva»,
  «Sospesa», «Scaduta», «Chiusa». Senza iniziative: «Nessuna iniziativa per
  questo anno».

### Nuova iniziativa e modifica

- `h1` «Nuova iniziativa» (`/iniziative/nuova`) o «Modifica iniziativa»
  (`/iniziative/:id/modifica`).
- Campi: «Nome», «Sistema IA», «Partner IA», «Finalità», «Coorti»,
  «Descrizione (facoltativa)», «Scadenza» (data, precompilata al 31/08
  dell'anno), «Motivo della proroga» (visibile e obbligatorio solo se la
  scadenza supera il 31/08). Solo in creazione: casella «Serve una password
  iniziale», select «Formato del nome utente IA» (opzioni «Esadecimale, 32
  caratteri», «Base32, 26 caratteri» e «Sillabe, 47 caratteri»; il dettaglio
  dell'iniziativa mostra lo stesso testo), «Prefisso (facoltativo)» e
  «Suffisso (facoltativo)», quest'ultimo con il suggerimento «Per esempio
  @scuola.edu.it, se la piattaforma vuole un indirizzo mail.», e l'anteprima
  «Esempio: …» di uno pseudonimo con il formato, il prefisso e il suffisso
  scelti. Errore del suffisso: «Solo lettere, cifre e i simboli _ . -, con al
  massimo una @ seguita dal dominio; al massimo 64 caratteri.»
- Sotto ciascuno dei campi «Finalità», «Coorti» e «Descrizione» l'avviso «Non
  inserire nomi o altri dati personali: questo testo viene riportato nel verbale.»
- «Istruzioni per lo studente»: area di testo, in creazione e in modifica, già
  compilata con il testo salvato o, se non c'è, con quello predefinito. Il testo
  [predefinito](#tagliando-anteprima-e-stampa) dipende dall'uso della password
  iniziale: cambiando la casella «Serve una password iniziale», il campo passa
  all'altro testo predefinito, se è vuoto o ancora uguale a quello di prima; un
  testo scritto a mano resta com'è.
  Suggerimento: «Stampate sul tagliando, un punto per riga: al massimo 4 righe
  di 60 caratteri. Se lasci vuoto si usa il testo predefinito.» Errori: «Al
  massimo 4 righe.» e «Riga N: al massimo 60 caratteri.» (la prima riga troppo
  lunga; N conta solo le righe non vuote). Se il testo è uguale a quello
  predefinito si salva `""`.
- Sotto, l'«Anteprima del tagliando» (`role="region"` con quel nome): il
  tagliando con dati di esempio («Cognome Nome», classe 3A) che segue mentre si
  scrive nome dell'iniziativa, scadenza, istruzioni, uso della password e
  formato del nome utente. Non genera né mostra credenziali vere.
- Pulsanti «Crea iniziativa» / «Salva» e «Annulla». Errori accanto ai campi
  con `aria-invalid="true"`. Dopo «Crea iniziativa» o «Salva» riusciti si va
  al dettaglio dell'iniziativa; «Annulla» torna alla pagina precedente.

### Dettaglio (`/iniziative/:id`)

- `h1` con il nome; stato, sistema e partner IA, scadenza, «Nome utente IA» (formato,
  prefisso e suffisso); pulsanti
  «Modifica», «Sospendi» (se attiva) o «Riattiva» (se sospesa), con la
  [conferma](#conferme). Dopo la sospensione: avviso `role="status"` «Iniziativa sospesa. Sospendi le utenze
  anche sulla piattaforma IA.»; dopo la riattivazione «Iniziativa riattivata.
  Riattiva le utenze anche sulla piattaforma IA.»
- Sezione `h2` «Studenti e credenziali»: gli stessi filtri della pagina
  Studenti (fetta 1 §6: «Anno di corso», «Sezione», «Indirizzo»,
  «Cognome», «Azzera filtri»), indipendenti da quelli di quella pagina; tabella con colonne «Seleziona», «Cognome e nome», «Classe»,
  «Credenziale» e «Azioni». «Credenziale»: «Attiva», «Sospesa», «Scaduta»,
  «Revocata» (dell'ultima credenziale) o «Nessuna». Casella «Seleziona tutti»
  per tutte le righe filtrate, anche nelle altre pagine; accanto, «Selezionati:
  M di N», con N le righe filtrate. Genera e stampa valgono solo per i
  selezionati che rispettano i filtri. La tabella mostra gli studenti dell'anno,
  [a pagine](fetta-1.md#elenchi-a-pagine); senza corrispondenze «Nessuno
  studente corrisponde ai filtri».
- Pulsanti (attivi solo con l'iniziativa attiva):
  - «Genera credenziali (N)»: per gli studenti selezionati senza credenziale
    attiva o sospesa; [conferma](#conferme), poi esito «Credenziali generate:
    N».
  - «Esporta CSV per la piattaforma»: dialogo «Esporta le utenze» con il testo «Il
    file contiene solo i nomi utente IA e le password iniziali delle credenziali
    attive. L'esportazione viene registrata.» (senza «e le password iniziali» se l'iniziativa non le usa), select
    «Causale» (le tre causali ammesse, prima «Creazione delle utenze sulla
    piattaforma IA»), «Nota (facoltativa)», pulsanti «Esporta» e «Annulla»;
    poi step-up se serve, controllo del file e salvataggio; esito «File
    salvato. Cancellalo dopo averlo caricato sulla piattaforma IA.» Se il
    controllo fallisce: `role="alert"` «Il file non è stato salvato: il
    contenuto non è quello atteso.»
  - «Stampa tagliandi (N)»: per gli studenti selezionati con credenziale
    attiva. Se qualcuno è già stato stampato, dialogo «Ristampa» con campo
    «Motivo della ristampa» (obbligatorio) e pulsanti «Ristampa» e «Annulla»; altrimenti la
    [conferma](#conferme). Poi step-up se serve e
    l'anteprima `h2` «Tagliandi da consegnare» con pulsanti «Stampa» (via
    `PrintService`) e «Chiudi»; «Chiudi» toglie i dati dalla pagina.
- Azioni per riga (credenziale attiva): «Nuova password» (solo se
  l'iniziativa usa password; [conferma](#conferme), poi dopo lo step-up un `dialog` «Nuova password»
  mostra il nome dello studente, la password a gruppi (elemento con nome
  accessibile «Password iniziale») e l'avviso «Aggiorna la
  password anche sulla piattaforma IA.»; pulsante «Chiudi»), «Revoca»
  (`dialog` «Revoca la credenziale» con «Motivo della revoca» obbligatorio,
  pulsanti «Revoca» e «Annulla»; esito «Credenziale revocata. Disattiva
  l'utenza anche sulla piattaforma IA.»), «Sostituisci» (`dialog`
  «Sostituisci la credenziale» con pulsanti «Sostituisci» e «Annulla»; esito
  «Nuova credenziale creata. Disattiva la vecchia utenza sulla piattaforma IA
  e crea la nuova.»).

### Schede

Per il DS il dettaglio è diviso in quattro schede (`tablist` «Sezioni
dell'iniziativa»), sotto intestazione, dati ed esiti: «Studenti» («Studenti e
credenziali», la prima), «Docenti» («Docenti abilitati»,
[fetta 3](fetta-3.md)), «Verbale» («Verbale di autorizzazione»,
[fetta 5](fetta-5.md#83-verbale-nelliniziativa-ds)) e «Fascicolo»
(«Fascicolo dell'iniziativa», [fetta 8](fetta-8.md#27-interfaccia)). La scheda aperta sta
nell'indirizzo (`?scheda=docenti`, `?scheda=verbale`,
`?scheda=fascicolo`; senza parametro o con un
valore ignoto «Studenti»), quindi resta dopo un ricaricamento; cambiarla non
aggiunge voci alla cronologia. Frecce, Home e Fine cambiano scheda dalla
tastiera. Selezione e filtri degli studenti restano passando da una scheda
all'altra. Il docente vede solo gli studenti, senza schede.

### Conferme

Le azioni registrate nell'audit che non hanno già un dialogo o un modulo
chiedono conferma: `dialog` con titolo, testo, «L'operazione viene
registrata.», «Annulla» e il pulsante di conferma. Annullare (anche con Esc)
non chiama l'API. Se l'operazione fallisce il dialogo resta aperto con
l'errore in `role="alert"`; lo step-up, se serve, viene dopo la conferma.

| Azione | Titolo | Testo | Pulsante |
|---|---|---|---|
| «Sospendi» | Sospendi l'iniziativa | Finché è sospesa nessuno può generare, consultare, esportare o stampare le sue credenziali. | Sospendi |
| «Riattiva» | Riattiva l'iniziativa | Le sue credenziali si potranno di nuovo generare, consultare, esportare e stampare. | Riattiva |
| «Genera credenziali (N)» | Genera le credenziali | Studenti selezionati senza credenziale attiva: N. Ognuno ne riceve una nuova. | Genera |
| «Stampa tagliandi (N)», prima stampa | Stampa i tagliandi | Tagliandi: N. L'anteprima mostra in chiaro nomi utente IA e password. | Mostra i tagliandi |
| «Nuova password» | Crea una nuova password | Studente: Cognome Nome. La password attuale viene sostituita: andrà aggiornata anche sulla piattaforma IA. | Crea la password |
| «Sostituisci» | Sostituisci la credenziale | Studente: Cognome Nome. La credenziale attuale viene revocata e ne viene creata una nuova, con un nuovo nome utente IA. | Sostituisci |
| «Nuovo codice» ([fetta 3](fetta-3.md)) | Nuovo codice di attivazione | Il codice dato prima a Cognome Nome non funzionerà più. | Crea il codice |
| «Ho riesaminato le abilitazioni» ([fetta 3](fetta-3.md)) | Riesame delle abilitazioni | Confermi di aver controllato chi può lavorare su questa iniziativa e fino a quando? | Registra il riesame |
| «Ho distrutto il foglio» ([fetta 5](fetta-5.md)) | Distruzione del foglio di recupero | Confermi che il foglio dell'anno AAAA/AAAA e ogni sua copia sono stati distrutti? La dichiarazione non si può annullare. | Conferma la distruzione |

### Tagliando (anteprima e stampa)

Cinque posti alti 49 mm per foglio A4 verticale, con margini di stampa di 15 mm.
Tre pannelli con larghezze **1 : 1,25 : 1**: il foglio si taglia solo in
orizzontale, quindi i margini restano attaccati ai pannelli esterni e i tre
pannelli di carta sono larghi circa 70 mm ciascuno. Tra il primo e il secondo
c'è una linea tratteggiata (piega e taglio); tra il secondo e il terzo, che
sono un'area unica, solo un segno di piega in alto e in basso.

- **Matrice** (sinistra): nome della scuola, classe, nome dello studente,
  «Taglia questa parte e restituiscila».
- **Riquadro del nome utente** (centro e destra): «Nome utente», «Valida fino al
  GG/MM/AAAA» (la scadenza dell'iniziativa) e lo pseudonimo a tutta larghezza;
  oltre 47 caratteri il carattere si riduce per restare su una riga, fino a
  8 pt; poi va su due righe.
- **Centro**, sotto: «Password iniziale» e la password a gruppi (se c'è), il
  nome dell'iniziativa (al massimo due righe) e l'avviso fisso «Stai usando un
  sistema di intelligenza artificiale. Non inserire nomi, foto, dati sulla
  salute o sulla famiglia.»
- **Destra**, sotto: le istruzioni per lo studente dell'iniziativa, in elenco.
  Predefinite con la password iniziale: «Accedi con le credenziali di questo
  tagliando.», «Non condividere la password e cambiala al primo accesso.», «Se
  qualcosa non funziona, avvisa il docente.» Senza: «Accedi con il nome utente di
  questo tagliando.», «Se qualcosa non funziona, avvisa il docente.» Vale anche
  per le iniziative già create.

L'avviso fisso non si può togliere né modificare. Il testo resta ad almeno
4 mm dal bordo superiore e da quello inferiore, dove passano i punti metallici;
nessun contenuto esce dal posto o è tagliato, anche con lo pseudonimo e le
istruzioni più lunghi ammessi.

Contratto in `features/initiatives/print/student-instructions.ts`:
`defaultInstructions(withPassword: boolean): readonly string[]`,
`printedInstructions(stored: string, withPassword: boolean)`,
`instructionsToStore(text: string, withPassword: boolean)`.

Il posto delle istruzioni, all'inizio di ogni blocco:

- su una riga «Istruzioni per la consegna», la classe («Classe 3A» o «Studenti
  senza classe») con il numero («22 tagliandi», «1 tagliando»: gli studenti del
  blocco, senza questo posto) e il nome dell'iniziativa;
- un'infografica in due passi: «1 · Piega a Z», il foglio visto mentre si
  piega, con il nome davanti; «2 · Pinza i 4 angoli», con i punti paralleli ai
  bordi. È un'immagine (`role="img"`) con nome accessibile «Piega il tagliando a
  Z con il nome all'esterno e pinza i quattro angoli»;
- «Prima: responsabile dell'iniziativa»: 1. taglia i tagliandi lungo le linee
  orizzontali; 2. piega a Z sulla linea e sui segni, il nome resta fuori;
  3. pinza i 4 angoli con i punti dritti e vicini ai bordi; 4. dai i tagliandi
  chiusi a chi li consegna;
- «In classe: chi consegna»: 5. consegna il tagliando allo studente indicato;
  6. chiedi allo studente di tagliare la matrice (la parte a sinistra, con i suoi
  dati); 7. ritira la matrice e distruggila,
  il resto rimane allo studente; 8. assenti: restituisci il tagliando completo
  al responsabile dell'iniziativa.

Pseudonimo e password in carattere monospaziato; **le cifre in grassetto**
(`markDigits`), così si distinguono dalle lettere. Nome utente e password
hanno i nomi accessibili «Nome utente» e «Password iniziale».

Per i controlli di impaginazione il DOM espone `data-slot="instructions"` o
`data-slot="slip"` su ogni posto e, dentro il tagliando, `data-panel="stub"`,
`"username"`, `"access"` e `"notes"`; ogni foglio ha `data-page`.

### Dashboard

Se `notices` non è vuoto: `role="status"` con «Iniziative scadute» (elenco
dei nomi e pulsante «Ho preso nota», che chiama `notices/ack`) e «In scadenza
entro 30 giorni» (nome e «scade il GG/MM/AAAA»).

## 7. Test

Come nella fetta 1 (§7), con in più:

| Livello | Dove |
|---|---|
| API | `test/api/initiatives_*_test.go`, `credentials_*_test.go`, `stepup_test.go` |
| Pure | `core/crypto` (pseudonimi, password), `features/initiatives/export/*.spec.ts`, `features/initiatives/print/*.spec.ts` |
| Servizi | `core/session/step-up.service.spec.ts`, `core/download/download.service.spec.ts` (aggiunte per `saveContent`) |
| e2e | `web/e2e/04-initiatives.spec.ts` |

I test API possono leggere il file SQLite (oltre ad `audit_log`) **solo** per
verificare che `credential`, `consultation` e `consultation_credential` non
contengano pseudonimi o password in chiaro e che la riga di consultazione
esista dopo un export o una stampa. Lo step-up si prova col `clock` finto
(sessione con `auth_time` più vecchio di 15 minuti, ma senza superare i 30
minuti di inattività).
