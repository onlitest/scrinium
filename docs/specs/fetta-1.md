# Specifica · Fetta 1: primo avvio, accesso, anni scolastici, studenti e classi

Questa specifica è il riferimento comune per **chi scrive i test** e per **chi
implementa**. I test si scrivono da qui, da [`api/openapi.yaml`](../../api/openapi.yaml)
e dalle [user story](../user-stories.md), senza guardare il codice. Il codice
deve far passare i test senza modificarli.

Lingue: questa specifica è in italiano; identificatori, API, schema del
database, commenti e documentazione nel codice sono in **inglese**; i testi
dell'interfaccia sono in **italiano**.

## 1. Ambito

| User story | Cosa copre la fetta 1 |
|---|---|
| US-02 | Configurazione della scuola e del primo dirigente (DS) |
| US-03 | Informativa iniziale con conferma registrata nel registro di audit |
| US-05 | Attivazione dell'account: password, TOTP, coppia di chiavi |
| US-09 | Apertura dell'anno scolastico con le sue chiavi |
| US-10 | Foglio di recupero e verifica del codice di controllo |
| US-12 | Import di studenti e classi da Excel (formato in arrivo: vedi §8) |
| US-13 | Aggiunta e modifica di un singolo studente |
| US-14 | Elenco studenti con filtri per anno di corso, sezione, indirizzo, classe, cognome |
| US-30 | Verifica dell'integrità del registro di audit (solo la parte di catena e firme) |

Fuori dalla fetta 1: inviti ai docenti (US-04, US-06), passkey WebAuthn (arriva
subito dopo, il TOTP resta come alternativa), step-up, IdP esterno, iniziative,
credenziali, consultazioni, backup, chiusura dell'anno.

Ruoli nell'API: `principal` (DS) e `teacher` (docente). Nell'interfaccia:
«DS» e «docente».

## 2. Architettura dei moduli

Obiettivo: moduli piccoli, con dipendenze esplicite e senza cicli.

### Backend (Go)

```
internal/
  config/      configuration (env → Config)
  clock/       Clock interface; real and test implementations
  store/       DB open, goose migrations, sqlc code (sqlcdb/), transactions
  keystore/    Keystore interface: os (go-keyring), file, memory
  audit/       append-only log: hash chain, Ed25519 signatures, verification
  school/      school setup and status
  users/       users, activation codes, activation
  idp/         embedded OpenID Provider (zitadel/oidc/v3 op), login with
               auth_secret + TOTP, lockout
  auth/        Relying Party / BFF: login, callback, bearer sessions, middleware
  years/       school years, wrapped keys, epoch layer, recovery check
  students/    classes, students, enrollments, import
  httpapi/     router, common middleware, JSON and error helpers, SPA handler
  app/         wiring of all modules (the only place that knows all of them)
```

Regole:
- Ogni modulo di dominio espone un `Service` con dipendenze passate nel
  costruttore (store, audit, clock…) e un `Handler` HTTP che monta le proprie
  rotte su un `chi.Router`. `httpapi` non conosce i moduli di dominio; li
  collega `app`.
- Accesso al DB solo con sqlc. Ogni scrittura di dominio e la sua riga di audit
  avvengono **nella stessa transazione**.
- Tutto ciò che dipende dall'ora usa `clock.Clock` (codici di attivazione, TOTP,
  blocco account, sessioni, regola di apertura dell'anno). Fa eccezione la
  verifica crittografica di `exp`/`iat` dei token OIDC fatta dalla libreria.
- Log con `slog`, mai dati personali, segreti, ciphertext o pseudonimi.

### Frontend (Angular)

```
web/src/app/
  core/
    crypto/    pure crypto functions (no Angular), see §5
    api/       typed HTTP clients, one per backend area
    session/   SessionService (server session) and KeyringService (unlocked keys)
  features/
    setup/     first-run wizard
    auth/      login (embedded OP page), unlock, login error
    shell/     layout with side navigation
    dashboard/ placeholder dashboard
    students/  list, filters, add/edit dialog, import wizard
  shared/      reusable presentational components
```

- La logica crittografica sta solo in `core/crypto` e non importa Angular.
- I componenti non chiamano `HttpClient` direttamente: usano i client in
  `core/api`.
- La chiave privata, le chiavi dati e `unlock_key` vivono solo in memoria nel
  `KeyringService`; mai in `localStorage`, `sessionStorage` o IndexedDB.

## 3. Regole del backend

### 3.1 Configurazione e harness di test

`config.Config` si arricchisce di questi campi (nomi Go vincolanti, usati dai
test):

| Campo | Variabile | Default | Note |
|---|---|---|---|
| `PublicURL` | `SCRINIUM_PUBLIC_URL` | `http://` + `Addr` | Origine pubblica: issuer dell'OP = `PublicURL + "/oidc"`, redirect = `PublicURL + "/auth/callback"`. |
| `Keystore` | `SCRINIUM_KEYSTORE` | quello registrato nel database; per un database nuovo `os` in desktop, `file` in server | `os`, `file` (cartella `DataDir/keystore`, permessi 0600) o `memory`. Vedi «Database legato al keystore». |
| `Argon2MemoryKiB`, `Argon2Iterations`, `Argon2Parallelism` | `SCRINIUM_ARGON2_MEMORY_KIB`, `…_ITERATIONS`, `…_PARALLELISM` | 65536, 3, 1 | Parametri consegnati al client; minimo memoria 8192 |
| `Clock` | — | orologio reale | `clock.Clock` con metodo `Now() time.Time`; i test ne passano uno controllabile |

**Database legato al keystore.** Le chiavi del keystore (`users/totp`,
`audit/signing`, `oidc/signing`, `oidc/fake-salt`, `epoch/<id>`) valgono solo
per il database con cui sono nate. Regole, verificate da `app.New`:

1. **Database nuovo** (nessun legame registrato): si usa il keystore della
   configurazione (o il default del modo), si creano le chiavi mancanti e si
   registra nel database il tipo di keystore e, per ogni chiave, la sua
   impronta (`SHA-256("scrinium/keystore-check" ‖ chiave)`, mai la chiave).
2. **Database esistente**: se `SCRINIUM_KEYSTORE` è vuota si usa il keystore
   registrato, qualunque sia il modo (così server e app desktop possono aprire
   gli stessi dati). Se è impostata e diversa da quella registrata, l'avvio
   fallisce con un errore che nomina i due tipi.
3. Su un database esistente **nessuna chiave registrata si crea di nuovo**: se
   manca o la sua impronta non corrisponde, l'avvio fallisce con un errore che
   nomina la chiave (senza mostrarla). Lo stesso vale per la chiave di epoca
   di ogni anno aperto. Un errore di avvio non modifica né il database né il
   keystore.
4. Le chiavi di epoca nate dopo l'avvio (apertura di un anno) si registrano
   nella stessa transazione dell'anno.

**Challenge.** `POST /oidc/login/<id>/challenge` legge solo username e
parametri Argon2id: non decifra il segreto TOTP né altro, così risponde nello
stesso modo per utenti noti e sconosciuti anche se una chiave non è
disponibile.

Il package `clock` espone `type Clock interface{ Now() time.Time }`,
`clock.Real()` e `clock.NewFake(t time.Time) *Fake` con `Now()`, `Set(t)` e
`Advance(d)` (sicuro per uso concorrente).

I test di integrazione costruiscono l'app con `app.New(ctx, cfg)` e usano
`App.Handler` e `App.Close()`. **Con l'OP incorporato l'RP raggiunge l'OP
in-process**, senza connessioni di rete: un test può usare un `http.Client`
il cui `Transport` chiama direttamente `App.Handler`.

### 3.2 Errori

| HTTP | `code` | Quando |
|---|---|---|
| 400 | `invalid_request` | JSON malformato, campi mancanti o non validi; `fields` indica il campo (`school.code`, `rows[3].class.section`…) |
| 400 | `invalid_totp` | Codice TOTP errato all'attivazione |
| 401 | `unauthenticated` | `Authorization: Bearer` assente, malformato, sconosciuto, scaduto o chiuso, su `/api/v1/*` protette, `/auth/session` e `/auth/logout` |
| 400 | `invalid_state`, `token_invalid`, `mfa_required`, `unknown_user`, `access_denied` | `POST /auth/callback` fallito (stessi codici di `/login-error?code=`) |
| 401 | `invalid_credentials` | Login fallito |
| 403 | `forbidden` | Ruolo insufficiente |
| 404 | `not_found` | Risorsa inesistente o di un'altra scuola |
| 404 | `invalid_activation_code` | Codice di attivazione sconosciuto, usato o scaduto |
| 404 | `unknown_auth_request` | Richiesta di autorizzazione OIDC sconosciuta o scaduta |
| 409 | `already_configured`, `username_taken`, `year_already_open`, `year_exists`, `registry_key_exists`, `class_exists`, `student_exists` | Conflitti |
| 422 | `check_code_mismatch` | Codice di controllo del foglio di recupero errato |
| 423 | `account_locked` | Account bloccato |
| 503 | `db_unavailable` | Health check fallito |

Ordine dei controlli su una rotta protetta: sessione → ruolo → validazione →
logica. Il server non imposta **mai** cookie (nessun `Set-Cookie` in nessuna
risposta) e non usa token CSRF: la sessione viaggia solo nell'header
`Authorization`, che il browser non allega da solo.

### 3.3 Primo avvio e attivazione

- `GET /api/v1/setup/status` e `POST /api/v1/setup` non richiedono sessione.
  `POST /setup` funziona solo se non esiste una scuola (`409 already_configured`).
- Il codice di attivazione è casuale (almeno 128 bit), valido 72 ore
  dall'emissione, monouso; nel DB se ne salva solo l'hash.
- `activation/start` crea un'attivazione con un salt Argon2id nuovo (16 byte)
  e i parametri della configurazione. Chiamarla di nuovo con lo stesso codice
  è permesso finché il codice è valido.
- `activation/{id}/totp` riceve `{username}` (stessa normalizzazione e stesso
  pattern di `complete`; non valido → 400 `invalid_request` con `fields.username`) e
  lo usa come nome account nell'URI: `otpauth://totp/Scrinium:<username>?…&issuer=Scrinium`.
  L'app di autenticazione mostra quindi il nome scelto dall'utente. Il segreto è
  legato all'attivazione, non allo username: `complete` con uno username diverso
  resta valido.
- `activation/{id}/complete`: valida `username` (dopo trim e minuscole),
  `auth_secret` (32 byte), `public_key` (65 byte, primo byte 0x04),
  `encrypted_private_key` (busta valida), il TOTP sull'ultimo segreto generato
  per quell'attivazione. Salva l'hash di `auth_secret` (SHA-256 con salt per
  utente), il segreto TOTP cifrato con una chiave del keystore, la chiave
  pubblica e la privata cifrata; associa l'identità OIDC (issuer dell'OP
  incorporato, subject = id utente) e porta l'utente a `active`.

- **Identità indipendente dall'indirizzo.** Con l'OP incorporato `oidc_issuer`
  è il valore fisso `scrinium:embedded`, non l'URL dell'OP: lo stesso database
  si apre da indirizzi diversi (`SCRINIUM_PUBLIC_URL`, app desktop, sviluppo) e
  gli account continuano a entrare. Con un IdP esterno resta l'issuer reale.
  Una migrazione porta al valore fisso gli account esistenti dell'OP
  incorporato (quelli con `oidc_subject` = id utente). I token OIDC continuano
  a riportare l'URL come `iss` e l'RP continua a verificarlo.
- `/login-error?code=unknown_user`: «Le credenziali sono giuste, ma nessun
  account di Scrinium è collegato a questo accesso. Rivolgiti al dirigente.»

### 3.4 Accesso con l'OP incorporato

Il login si svolge **tutto via `fetch`**, senza navigazioni né redirect da
seguire: funziona uguale nel browser e nella webview desktop (lo schema
`wails://` non segue i redirect e su macOS non conserva i cookie). Gli endpoint
OIDC dell'OP mantengono il comportamento standard (302); rispondono in JSON
solo se la richiesta porta `Accept: application/json`.

1. `POST /auth/login` `{return_to?, step_up?}` → 200 `{authorize_url}`
   (`/oidc/authorize?…` con `code_challenge_method=S256`, `state`, `nonce`).
2. `GET <authorize_url>` con `Accept: application/json` → 200
   `{auth_request_id, login_url}`; l'SPA va con il router a
   `/login?auth_request=<id>`.
3. `POST /oidc/login/<id>/challenge` `{username}` → 200 con i parametri
   Argon2id (salt fittizio deterministico per username sconosciuti).
4. `POST /oidc/login/<id>` `{username, auth_secret, totp_code}` → 200
   `{redirect_to}` (`/oidc/authorize/callback?id=<id>`).
5. `GET <redirect_to>` con `Accept: application/json` → 200 `{code, state}`.
6. `POST /auth/callback` `{code, state}` → 200 `{session_token, expires_at,
   return_to}`. In caso di errore 400 con uno dei codici di `/login-error`.

Sessione:
- `session_token`: casuale da 256 bit, base64url; nel DB solo il suo SHA-256.
  Ogni richiesta autenticata porta `Authorization: Bearer <session_token>`.
- `state` è monouso e vale 10 minuti, come la richiesta di autorizzazione.
- Il token non compare mai in log, URL o audit.

Regole:
- TOTP: finestra ±1 passo da 30 s; un codice già usato con successo da
  quell'utente non vale una seconda volta (né al login né all'attivazione).
- Blocco: 5 tentativi falliti per lo stesso username in 10 minuti → utente
  `locked` per 30 minuti ([fetta 3 §4.7](fetta-3.md#47-tentativi-negati-e-blocco-us-28));
  durante il blocco, `423 account_locked` anche con credenziali corrette. Le
  risposte per utente sconosciuto, segreto errato e TOTP errato sono identiche
  (`401 invalid_credentials`).
- L'ID token riporta `amr: ["pwd","otp"]`; l'RP rifiuta token senza un valore
  `amr` tra quelli configurati come MFA (`SCRINIUM_OIDC_MFA_AMR`, default
  `mfa,hwk,otp,swk`).
- Sessione: scade dopo 30 minuti senza richieste o dopo 8 ore in assoluto.
  `POST /auth/logout` (con il bearer) la invalida subito sul server; un token
  chiuso o scaduto dà `401 unauthenticated`.
- `GET /auth/session` restituisce l'utente, la scuola, `auth_time` ed
  `expires_at` (la più vicina tra le due scadenze).

### 3.5 Anni scolastici

- Etichetta `AAAA/AAAA` con il secondo anno uguale al primo più uno;
  `starts_on` = 1 settembre del primo anno, `ends_on` = 31 agosto del secondo.
- Si può aprire un anno se nessun anno è `open`, oppure se l'anno aperto
  termina entro 60 giorni dalla data corrente (`clock`). Altrimenti
  `409 year_already_open`. La stessa etichetta due volte: `409 year_exists`.
- La chiave anagrafica della scuola: se la scuola non ne ha, la richiesta deve
  contenere `wrapped_registry_key_for_user`; se ne ha già una, quel campo è
  vietato (`409 registry_key_exists`). `wrapped_registry_key_for_recovery` è
  sempre obbligatorio.
- **Strato di epoca lato server.** La chiave di epoca ricevuta va nel keystore
  con nome `epoch/<school_year_id>` e mai nel DB. Ogni chiave avvolta salvata
  per quell'anno (chiave dell'anno per utente e per il recupero, chiave
  anagrafica per il recupero) è salvata come
  `seal(epoch_key, wrapped)` nel formato busta (§5.2) con `key_id` = i 16 byte
  dell'UUID dell'anno. `GET /me/keys` restituisce lo strato interno. La chiave
  anagrafica per gli utenti non ha strato di epoca (non è legata all'anno).
- `recovery_check_hash` si salva così com'è. La verifica confronta
  `SHA-256(canonico(input))` dove `canonico` = maiuscole, senza spazi e
  trattini, `O→0`, `I→1`, `L→1`; lunghezza diversa da 8 dopo la
  normalizzazione → `422 check_code_mismatch`.

### 3.6 Classi e studenti

- Classe: `grade` 1–5, `section` 1–3 lettere maiuscole dopo normalizzazione,
  `track` facoltativo (stringa vuota se assente). Univocità su
  (`school_year_id`, `grade`, `section`, `track`). `name` = `grade` + `section`.
- Studente: indipendente dall'anno; il profilo è una busta cifrata con la
  chiave anagrafica (il server non la apre). `lookup_hmac`, se presente, è
  unico nella scuola (`409 student_exists` in creazione e modifica).
- `class_ids` devono appartenere a `school_year_id` (`400 invalid_request`
  altrimenti). La modifica sostituisce le iscrizioni di quell'anno e lascia
  intatte le altre.
- `GET /students` filtra sulle classi dell'anno: tutti i filtri sono in AND.
  Ogni elemento riporta solo le classi dell'anno richiesto. Ordine stabile:
  per data di creazione, poi id.
- Import: tutto o niente. Errori di riga in `fields` con chiavi
  `rows[<indice>]…`. Due righe con lo stesso `lookup_hmac` nella stessa
  richiesta → `400`. Righe con `lookup_hmac` già presente aggiornano profilo e
  iscrizione dell'anno.
- Docenti e DS possono leggere e scrivere studenti e classi; solo il DS apre
  anni, verifica il foglio di recupero e verifica il registro.

### 3.7 Registro di audit

Tabella `audit_log` (contratto anche per i test, che possono leggerla e
manometterla aprendo direttamente il file SQLite):

| Colonna | Tipo SQLite | Note |
|---|---|---|
| `seq` | INTEGER PRIMARY KEY | 1, 2, 3… senza buchi |
| `school_id` | TEXT NULL | |
| `occurred_at` | TEXT | RFC 3339 UTC con millisecondi |
| `actor_id`, `actor_role` | TEXT NULL | NULL per il sistema e per le azioni anonime |
| `entity`, `action` | TEXT | Vedi elenco eventi |
| `school_year_id` | TEXT NULL | |
| `record_hmac` | BLOB NULL | HMAC-SHA-256 dell'id del record con la chiave di audit dell'anno |
| `before_data`, `after_data` | BLOB NULL | JSON senza dati personali; cifrato con la chiave di audit dell'anno se c'è un anno aperto |
| `prev_hash`, `hash` | BLOB | 32 byte; il primo `prev_hash` è di 32 zeri |
| `signature` | BLOB | Ed25519 di `hash` |

- Trigger `audit_log_no_update` e `audit_log_no_delete` rifiutano `UPDATE` e
  `DELETE`.
- `hash = SHA-256(prev_hash ‖ seq (8 byte big-endian) ‖ campo₁ ‖ … )` dove
  ogni campo testo o binario (`occurred_at`, `school_id`, `actor_id`,
  `actor_role`, `entity`, `action`, `school_year_id`, `record_hmac`,
  `before_data`, `after_data`) è preceduto dalla sua lunghezza su 4 byte
  big-endian (NULL = lunghezza `0xFFFFFFFF` e nessun byte).
- Chiave di firma Ed25519 dell'applicazione nel keystore (`audit/signing`),
  generata al primo avvio. Chiave di audit dell'anno =
  `HKDF-SHA-256(epoch_key, info "scrinium/audit")`.
- `POST /api/v1/audit/verify`: ricalcola la catena, verifica le firme e la
  continuità di `seq`. `first_broken_seq` è il primo `seq` in cui il controllo
  fallisce; se manca una riga è il `seq` mancante.

Eventi (`entity`.`action` → colonne `entity` e `action`):

| entity | action | Quando |
|---|---|---|
| `setup` | `notice_acknowledged` | `POST /setup` |
| `school` | `created` | `POST /setup` |
| `user` | `invited` | `POST /setup` (il DS) |
| `user` | `activated` | attivazione completata |
| `auth` | `login_succeeded`, `login_failed`, `account_locked`, `logout` | |
| `school_year` | `opened`, `recovery_verified` | |
| `class` | `created` | anche quelle create dall'import |
| `student` | `created`, `updated` | anche quelli dell'import |
| `students` | `imported` | una riga per import, con i conteggi |

### 3.8 Rotte

Ogni nuova rotta va in `api/allowed_routes.txt`; il test di
non-ricongiungimento confronta le rotte esposte dall'app completa con
l'elenco.

## 4. Formati binari

| Formato | Struttura | Lunghezza |
|---|---|---|
| Busta (`Envelope`) | `0x01 ‖ key_id(16) ‖ nonce(12) ‖ ciphertext ‖ tag(16)`; AES-256-GCM, AAD = `0x01 ‖ key_id` | ≥ 45 byte |
| Chiave avvolta (`WrappedKey`) | `0x01 ‖ ephemeral_pub(65) ‖ nonce(12) ‖ ciphertext(32) ‖ tag(16)`; AAD = `0x01 ‖ ephemeral_pub` | 126 byte |
| Chiave pubblica | Punto P-256 non compresso | 65 byte |
| `key_id` di una chiave dati | Primi 16 byte di `SHA-256(chiave)` | 16 byte |

## 5. Crittografia nel client (`web/src/app/core/crypto`)

Librerie ammesse: Web Crypto, `hash-wasm` (Argon2id), `@noble/curves` (P-256),
`@scure/bip39` (con la lista di parole italiana). Nessun'altra crittografia.
Tutte le funzioni sono esportate da `web/src/app/core/crypto/index.ts`.

```ts
export type Bytes = Uint8Array;

export type CryptoErrorCode =
  | 'malformed' | 'key_mismatch' | 'auth_failed'
  | 'invalid_word' | 'invalid_checksum';
export class CryptoError extends Error {
  readonly code: CryptoErrorCode;
}

// encoding
export function toBase64Url(bytes: Bytes): string;          // no padding
export function fromBase64Url(text: string): Bytes;         // CryptoError('malformed')

// data keys and envelopes (§4)
export function generateDataKey(): Bytes;                   // 32 random bytes
export function keyIdOf(key: Bytes): Promise<Bytes>;        // first 16 bytes of SHA-256
export function seal(key: Bytes, plaintext: Bytes): Promise<Bytes>;
export function open(key: Bytes, envelope: Bytes): Promise<Bytes>;
//   malformed: wrong version or too short; key_mismatch: key_id differs;
//   auth_failed: GCM tag check fails
export function sealJson(key: Bytes, value: unknown): Promise<Bytes>;
export function openJson<T>(key: Bytes, envelope: Bytes): Promise<T>;

// password
export interface Argon2Params { salt: string; memory_kib: number; iterations: number; parallelism: number; }
export function derivePasswordSecrets(password: string, params: Argon2Params):
  Promise<{ authSecret: Bytes; unlockKey: Bytes }>;
//   master = Argon2id(NFC(password) as UTF-8, salt, m, t, p, 32 bytes)
//   authSecret = HKDF-SHA-256(master, salt = empty, info "scrinium/auth", 32)
//   unlockKey  = HKDF-SHA-256(master, salt = empty, info "scrinium/unlock", 32)
export type PasswordStrength = 'too_short' | 'fair' | 'strong';
export function passwordStrength(password: string): PasswordStrength;
//   < 14 code points: too_short; >= 20 code points and >= 4 words: strong; else fair

// key pairs (private key = 32-byte P-256 scalar)
export function generateKeyPair(): Promise<{ privateKey: Bytes; publicKey: Bytes }>;
export function publicKeyFromPrivate(privateKey: Bytes): Bytes;
export function encryptPrivateKey(privateKey: Bytes, unlockKey: Bytes): Promise<Bytes>; // = seal
export function decryptPrivateKey(envelope: Bytes, unlockKey: Bytes): Promise<Bytes>;
//   wrong password → CryptoError('key_mismatch')

// key wrapping (ECIES, §4)
export function wrapKey(dataKey: Bytes, recipientPublicKey: Bytes): Promise<Bytes>;
export function unwrapKey(wrapped: Bytes, recipientPrivateKey: Bytes): Promise<Bytes>;
//   kek = HKDF-SHA-256(ECDH x-coordinate, salt = ephemeral_pub ‖ recipient_pub,
//                      info "scrinium/wrap", 32)

// blind index for deduplication
export function lookupHmac(registryKey: Bytes, value: string): Promise<Bytes>;
//   HMAC-SHA-256(HKDF(registryKey, info "scrinium/lookup"), normalize(value))
//   normalize = NFC, trim, lowercase, inner whitespace collapsed to one space

// recovery sheet
export interface RecoveryKit {
  recoveryPrivateKey: Bytes; recoveryPublicKey: Bytes; recoveryWords: string[]; // 24 words
  epochKey: Bytes; epochWords: string[];                                          // 24 words
  checkCode: string;                                                              // 8 chars
}
export function generateRecoveryKit(): Promise<RecoveryKit>;
export function bytesToWords(bytes: Bytes): string[];      // BIP-39 Italian, 32 bytes → 24 words
export function wordsToBytes(words: string[]): Bytes;      // invalid_word, invalid_checksum
export function computeCheckCode(recoveryPrivateKey: Bytes, epochKey: Bytes): Promise<string>;
//   Crockford base32 (0123456789ABCDEFGHJKMNPQRSTVWXYZ) of the first 40 bits of
//   SHA-256("scrinium/check" as UTF-8 ‖ recoveryPrivateKey ‖ epochKey)
export function normalizeCheckCode(input: string): string; // §3.5; malformed if not 8 chars
export function checkCodeHash(code: string): Promise<Bytes>; // SHA-256 of the canonical code
```

### Profilo dello studente (`web/src/app/core/students/profile.ts`)

```ts
export interface StudentProfile {
  first_name?: string; last_name?: string; email?: string; external_id?: string;
}
export type ProfileError = 'empty' | 'invalid_email';
export function validateProfile(p: StudentProfile): { ok: boolean; errors: Partial<Record<keyof StudentProfile | '_', ProfileError>> };
//   at least one of the four fields non-empty after trim ('_': 'empty');
//   email, if present, must contain exactly one '@' with text on both sides and a dot in the domain
export function lookupValue(p: StudentProfile): string | null;
//   'ext:' + external_id if present, else 'email:' + email, else null
export function displayName(p: StudentProfile): string;
//   "Cognome Nome" (last_name first); falls back to email, then external_id
```

I campi aggiuntivi del file Excel (§8) entreranno in `StudentProfile` quando
il formato sarà fissato.

### Servizi con stato (frontend)

```ts
// web/src/app/core/print/print.service.ts
@Injectable({ providedIn: 'root' })
export class PrintService {
  print(): Promise<void>;
}
//   In the desktop app (Wails) window.print() does nothing: the Go side binds a
//   service `Desktop` (package main) whose method `Print()` opens the native
//   print panel, exposed to the page as window.go.main.Desktop.Print() by the
//   desktop bridge below.
//   print(): if window.go?.main?.Desktop?.Print is a function, await it;
//   otherwise call window.print(). If the binding rejects, fall back to
//   window.print(). Components never call window.print() directly.
```

```ts
// web/src/app/core/download/download.service.ts
@Injectable({ providedIn: 'root' })
export class DownloadService {
  /** True when the desktop app offers a native save dialog. */
  readonly native: boolean;
  /** Fetches url (same origin) and saves it as filename. */
  save(url: string, filename: string): Promise<'saved' | 'cancelled'>;
}
//   In the desktop app (Wails) <a download> does nothing. The Go side exposes
//   window.go.main.Desktop.SaveFile(filename: string, contentBase64: string):
//   Promise<boolean>; it opens the native save dialog proposing filename and
//   writes the decoded bytes, resolving false if the user cancels.
//   native: true when window.go?.main?.Desktop?.SaveFile is a function, read
//   when the service is created.
//   save(): GET url (HttpClient, responseType arraybuffer); a non-2xx response
//   rejects. Then:
//     - native: base64-encode the bytes (standard alphabet, with padding),
//       call SaveFile(filename, base64); true -> 'saved', false -> 'cancelled';
//       a rejection of SaveFile rejects save().
//     - otherwise: create an object URL for a Blob of the bytes, click a
//       temporary <a download="filename"> with that href, remove it, revoke
//       the URL, and resolve 'saved'.
//   Download links keep href + download (they still work in a browser and are
//   accessible); their click handler calls preventDefault() and save() only
//   when native is true.
```

```ts
// web/src/app/core/desktop/desktop-bridge.ts
export interface WailsRuntime { Call: { ByName(name: string, ...args: unknown[]): Promise<unknown> } }
export function installDesktopBridge(
  win: Window,
  loadRuntime: () => Promise<WailsRuntime>,   // default: dynamic import of '/wails/runtime.js'
): Promise<boolean>;
//   The desktop app runs on Wails v3, which serves its JS runtime at
//   /wails/runtime.js but defines window._wails.invoke only once the page has
//   finished loading, after main.ts has run. The webview is therefore
//   recognised by the message channel of the native host, which is there from
//   the start of the document: win.webkit.messageHandlers.external (macOS and
//   Linux) or win.chrome.webview (Windows), each with a function postMessage.
//   Bound Go methods are called by name: "main.Desktop.Print",
//   "main.Desktop.SaveFile".
//   installDesktopBridge: with none of the two channels and no function
//   win._wails.invoke, resolve false without loading anything (browser and
//   server mode; Chrome has win.chrome but no webview in it). Otherwise load
//   the runtime once and define win.go.main.Desktop = {
//     Print: () => Call.ByName('main.Desktop.Print'),
//     SaveFile: (filename, base64) => Call.ByName('main.Desktop.SaveFile', filename, base64),
//   } (keeping any other existing win.go keys), then resolve true. If loading
//   fails, resolve false and leave win.go untouched.
//   main.ts awaits it before bootstrapApplication, so PrintService and
//   DownloadService see window.go.main.Desktop as before.
```

```ts
// web/src/app/core/session/session-token.store.ts
// Holds the bearer token: in memory and in sessionStorage under the key
// 'scrinium.session' (so it survives a reload of the same tab, never shared
// across tabs, gone when the tab closes). Never in localStorage or cookies.
export class SessionTokenStore {
  get(): string | null;
  set(token: string): void;
  clear(): void;   // memory and sessionStorage
}
// An HttpInterceptor adds `Authorization: Bearer <token>` to every request to
// a relative URL (same origin) when a token is present, and never to other
// origins. On 401 from /api/v1/* or /auth/session it clears the token, locks
// the keyring and restarts the login. Logout: POST /auth/logout, then clear()
// and lock(), even if the call fails.
```

```ts
// web/src/app/core/session/keyring.service.ts
@Injectable({ providedIn: 'root' })
export class KeyringService {
  readonly unlocked: Signal<boolean>;
  readonly lockedByInactivity: Signal<boolean>; // locked by the timer, not by lock()
  unlock(password: string): Promise<void>;   // fetches /api/v1/me/keys, derives, decrypts, unwraps
  unlockWith(secrets: { unlockKey: Bytes }): Promise<void>; // after login, without retyping
  lock(): void;                                 // wipes every key from memory
  registryKey(): Bytes;                         // throws if locked or missing
  yearKey(schoolYearId: string): Bytes;         // throws if locked or missing
  privateKey(): Bytes;
}
//   lock() is called automatically after 15 minutes without user activity
//   (pointer, keyboard) and on logout. Wrong password → CryptoError('key_mismatch').
//   lockedByInactivity: true only after the automatic lock, until the next
//   successful unlock or an explicit lock() (logout, session lost).
```

```ts
// web/src/app/features/students/student-filters.ts
export interface StudentFilters { grade?: number; section?: string; track?: string; lastName?: string; }
export interface StudentRow { id: string; profile: StudentProfile; classes: { id: string; grade: number; section: string; track: string; name: string }[] }
export function filterStudents(rows: StudentRow[], f: StudentFilters): StudentRow[];
//   empty filters → all rows; grade/section/track match if ONE class of the row
//   satisfies all of them together (same semantics as GET /students);
//   lastName: case- and accent-insensitive prefix match on last_name
export interface StudentSort { key: 'name' | 'class'; direction: 'asc' | 'desc' }
export function sortStudents(rows: StudentRow[], sort?: StudentSort): StudentRow[];
//   default { key: 'name', direction: 'asc' }; returns a new array
//   name: by last_name, then first_name, Italian collation, case-insensitive;
//     'desc' reverses both
//   class: by grade (as a number), section, track (no track first); a student with
//     more classes counts with the first of them in that ascending order; 'desc'
//     reverses the classes; students without a class are last in BOTH directions;
//     students of the same class are always by name ascending
//   equal rows keep their input order in both directions
export interface StudentColumns { classes: boolean; email: boolean; external_id: boolean }
export function filledColumns(rows: StudentRow[]): StudentColumns;
//   each true when at least one row has that datum: a class, a non-blank email,
//   a non-blank external_id; no rows → all false
```

## 6. Contratto dell'interfaccia

**Vincolo di build.** L'app costruita gira sotto la CSP del server
(`script-src 'self'`): `index.html` non contiene script inline né attributi
`on*`, quindi in produzione l'inlining del CSS critico di Angular è disattivato
(`optimization.styles.inlineCritical: false`) e il foglio di stile si carica
con un normale `<link rel="stylesheet">`. In sviluppo (`make dev`, `ng serve`
su :4200 con proxy) il server usa `SCRINIUM_PUBLIC_URL=http://127.0.0.1:4200`,
così i redirect OIDC restano sull'origine di `ng serve`.

I test e2e usano **ruoli e nomi accessibili** qui sotto; il resto della
grafica è libero.

### Instradamento

| Situazione | Pagina |
|---|---|
| Scuola non configurata, o DS non attivo, o nessun anno aperto | `/primo-avvio` (passo corrente in base a `setup/status` e alla sessione) |
| Login in corso (`?auth_request=`) | `/login` |
| Errore di login | `/login-error?code=` |
| Sessione presente, chiavi bloccate | `/sblocca` |
| Sessione e chiavi | `/dashboard` (predefinita), `/studenti` |
| Scuola configurata e DS attivo, nessuna sessione | qualunque pagina dell'app avvia il login (passi 1–2 di §3.4) e va a `/login?auth_request=…` |

Dopo il login si torna alla pagina richiesta già sbloccati; dopo lo sblocco in
`/sblocca` si torna alla pagina richiesta o a `/dashboard`. Se invece le chiavi
si richiudono per inattività mentre una pagina è aperta, la pagina resta dov'è e
lo sblocco avviene [in un dialogo](#sblocco-dopo-linattività).

### Primo avvio (`/primo-avvio`)

Un passo alla volta, intestazione `h1` per passo; pulsanti «Indietro» e
«Avanti» dove servono.

1. **«Prima di iniziare»**: casella «Ho letto e compreso» (obbligatoria).
2. **«La scuola»**: campi «Codice meccanografico», «Denominazione».
3. **«Il tuo account»**: «Cognome», «Nome», «Username», «Password»,
   «Ripeti la password»; regole e indicatore di robustezza in
   [Regole della password](#regole-della-password). Con «Avanti» si inviano `POST /setup` e
   `activation/start`.
4. **«Secondo fattore di sicurezza (MFA)»**: istruzioni in un elenco numerato (`ol`):
   1. «Apri sul telefono un'app di autenticazione. Se non ne hai una, scaricala
      dallo store del telefono: per esempio Google Authenticator, Microsoft
      Authenticator o FreeOTP.»
   2. «Dall'app, aggiungi un account e inquadra il codice QR. Se non riesci,
      scrivi a mano la chiave segreta.»
   3. «Scrivi qui sotto il codice a 6 cifre che l'app mostra.»

   Sotto l'elenco: «Inquadra il codice dall'app, non dalla fotocamera del
   telefono: potresti non ritrovare più i codici. L'app ti servirà a ogni
   accesso.» Poi il QR dell'`otpauth_uri` e la chiave in chiaro in un
   elemento con nome accessibile «Chiave segreta TOTP»; campo «Codice a 6
   cifre»; pulsante «Attiva» (`activation/complete`). Con `invalid_totp`:
   «Codice non valido. Se hai già usato questo codice, aspetta 30 secondi e
   inserisci quello nuovo. Controlla anche che l'ora del telefono sia corretta.» Dopo l'attivazione la
   pagina mostra «Accedi per continuare» e il pulsante «Accedi», che avvia
   `/auth/login?return_to=/primo-avvio`.
5. **«Foglio di recupero dell'anno AAAA/AAAA»**: campo «Anno scolastico»
   precompilato con l'anno corrente (da settembre l'anno che inizia), formato
   AAAA/AAAA con errore «Scrivi l'anno nella forma AAAA/AAAA». Pulsante «Genera
   il foglio» (genera le chiavi e apre l'anno), poi l'anteprima del foglio con
   QR, 24 + 24 parole (due elenchi `ol`, uno per la chiave di recupero e uno per
   la chiave di epoca, intitolato «Chiave dei backup», ciascuno con 24 voci) e il codice di controllo in un elemento con nome
   accessibile «Codice di controllo del foglio»; pulsante «Stampa il foglio»
   (`window.print()`); campo «Codice di controllo», con il
   suggerimento collegato (`aria-describedby`) «8 caratteri. Il trattino è facoltativo, maiuscole e
   minuscole sono uguali.», e pulsante «Verifica» (`recovery/verify`). Il codice
   sul foglio ha il trattino (`XXXX-XXXX`); il campo lo accetta con o senza. Errore: «Il codice non corrisponde al foglio».
6. **«Tutto pronto»**: link «Vai alla dashboard».

### Regole della password

Valgono dove si **sceglie** una password: primo avvio, `/attiva`, `/recupero` e
«Cambia la password», per dirigenti e docenti. Una password già in uso continua a
funzionare per entrare, sbloccare le chiavi e ripristinare un backup, anche se non
le rispetta.

- Almeno 14 caratteri, contati come punti di codice Unicode dopo NFC.
- Almeno una lettera maiuscola, una minuscola e un numero. Contano anche le
  lettere accentate. I simboli e gli spazi sono ammessi, non richiesti.

Le controlla il client: il server non vede mai la password.

Sotto il campo, al primo avvio: «Almeno 14 caratteri, con maiuscole, minuscole e
numeri: è l'unica chiave dei dati, non si può reimpostare.» Mentre si scrive, un
indicatore «Robustezza: …»:

| Caso | Testo |
|---|---|
| Meno di 14 caratteri | «Troppo corta» |
| Lunghezza giusta, manca qualcosa | «Manca una maiuscola», «Manca una maiuscola e un numero», «Manca una maiuscola, una minuscola e un numero»: solo ciò che manca, sempre in quest'ordine |
| Regole rispettate | «Accettabile» |
| Come sopra, con almeno 20 caratteri e 4 parole separate da spazi | «Robusta» |

«Avanti» è attivo solo con le regole rispettate.

Contratto in `web/src/app/core/crypto` (`password.ts`, esportato dall'indice):

- `missingCharacters(password: string): MissingCharacter[]`, con
  `MissingCharacter` = `'uppercase' | 'lowercase' | 'digit'`, in quest'ordine;
- `passwordStrength(password: string)`: `'too_short' | 'incomplete' | 'fair' |
  'strong'`;
- `isAcceptablePassword(password: string): boolean`, vero per `fair` e `strong`.

### Login (`/login?auth_request=…`)

`h1` «Accedi»; campi «Username», «Password», «Codice a 6 cifre»; pulsante
«Accedi». Errori in un `role="alert"`: «Credenziali non valide. Se hai già usato
questo codice, aspetta 30 secondi e inserisci quello nuovo.» (401) e
«Account bloccato per troppi tentativi. Riprova tra 30 minuti.» (423). Dopo il login riuscito la
pagina completa i passi 5–6 di §3.4 via `fetch`, **senza ricaricare la
pagina**, salva il token (`SessionService`), sblocca le chiavi senza ridigitare
la password (`KeyringService.unlockWith`) e naviga con il router a
`return_to`. Un errore del passo 6 porta a `/login-error?code=`. Se
`auth_request` è sconosciuta o scaduta (404) la pagina riavvia il login.

### Sblocco (`/sblocca`)

`h1` «Sblocca le chiavi»; campo «Password»; pulsante «Sblocca»; errore
`role="alert"` «Password errata».

### Sblocco dopo l'inattività

Dopo 15 minuti senza attività le chiavi si richiudono e compare subito, sopra
qualunque pagina aperta (primo avvio compreso), il dialogo modale «Sblocca le
chiavi»: «Le chiavi si sono richiuse dopo 15 minuti di inattività. Inserisci la
password per riaprirle.»; campo «Password»; pulsanti «Sblocca» ed «Esci»; stessi
errori di `/sblocca`.

- La pagina sotto non cambia: moduli, dialoghi aperti e scelte restano, e dopo
  lo sblocco si continua da lì. Così nessuna operazione parte senza chiavi.
- Il dialogo si chiude solo con la password giusta o con «Esci», che fa il
  logout. Esc non lo chiude, nemmeno premuto più volte.
- Non compare quando le chiavi si chiudono per un altro motivo (logout, sessione
  scaduta) né sopra `/sblocca`.
- Se nel frattempo è scaduta anche la sessione (30 minuti), lo sblocco porta al
  login, come ogni altra richiesta.

### Struttura (`shell`)

Il logo in cima alla barra laterale è un link alla dashboard, con nome accessibile
«Scrinium, vai alla dashboard».

Navigazione `nav` con nome «Sezioni» e link «Dashboard», «Studenti e classi»;
anno scolastico corrente in forma AAAA/AAAA (lo stato si mostra solo se non è
«aperto»); nome dell'utente come «Cognome Nome · DS»; pulsante
«Esci e richiudi le chiavi».

### Campi obbligatori

Nei moduli i campi obbligatori si riconoscono prima di salvare:

- dopo l'etichetta c'è un **asterisco rosso**, solo grafico: il nome accessibile
  del campo non cambia («Cognome», non «Cognome *») e il campo ha
  `aria-required="true"`;
- in testa al modulo c'è la riga «I campi con l'asterisco (*) sono obbligatori.»;
- i campi facoltativi restano senza asterisco e, dove già previsto, con
  «(facoltativo)» nell'etichetta.

| Modulo | Campi obbligatori |
|---|---|
| Primo avvio, «La scuola» | «Codice meccanografico», «Denominazione» |
| «Il tuo account» (primo avvio, attivazione, recupero) | «Cognome», «Nome», «Username», «Password», «Ripeti la password»; solo quelli modificabili |
| «Attiva il tuo account» | «Codice di attivazione» |
| «Cambia la password» | tutti e quattro |
| Nuova iniziativa e modifica | «Nome», «Sistema IA», «Partner IA», «Finalità», «Coorti», «Scadenza», «Motivo della proroga» quando compare; con il modello Google anche «Dominio degli account», «Unità organizzativa», «Cognome degli account» |
| «Abilita un docente», «Modifica periodo» | «Docente», «Dal», «Al» |
| «Invita un utente» | «Cognome», «Nome» |
| «Nuova classe» | «Sezione» |
| «Ricerca pseudonimo» e «Recupera pseudonimo» | «Nome utente IA» (solo nella ricerca), «Causale» |
| Revoche e ristampa | «Motivo della revoca», «Motivo della ristampa» |
| Chiusura dell'anno | «Motivazione» |

Non hanno asterisco: i select che partono da un valore valido («Ruolo», «Formato
del nome utente IA»), l'accesso, lo sblocco e la conferma dell'identità, dove serve
sempre tutto, le caselle e i campi di conferma, la scelta di un file.

### Elenchi a pagine

Gli elenchi mostrano **50 righe per pagina**: studenti (`/studenti` e dettaglio
dell'iniziativa), iniziative, docenti, docenti abilitati e abilitazioni di un
docente. I nomi degli studenti sono cifrati, quindi il server non può ordinarli
né cercarli: il client riceve l'elenco dell'anno, lo decifra, filtra, ordina e
poi divide in pagine.

- Sotto la tabella, solo con più di 50 righe: `nav` con nome «Pagine degli
  studenti» (oppure «delle iniziative», «dei docenti», «delle abilitazioni»; per
  i docenti abilitati «dei docenti abilitati») con i pulsanti «Precedente» e
  «Successiva», disattivati agli estremi, e il testo «1–50 di 312 · Pagina 1 di
  7».
- Filtri, conteggi e «Seleziona tutti» valgono per tutte le righe filtrate, non
  solo per la pagina. Cambiare un filtro riporta alla prima pagina. Se le righe
  diminuiscono e la pagina non esiste più, si va all'ultima.
- Al cambio di pagina l'inizio della tabella torna in vista.
- `/studenti` ricorda la pagina insieme ai filtri quando si torna da una scheda.

```ts
// web/src/app/shared/pager.ts
export const PAGE_SIZE = 50;
export interface Pager<T> {
  readonly rows: Signal<T[]>;       // rows of the current page
  readonly total: Signal<number>;   // rows of the source
  readonly page: Signal<number>;    // from 1, never beyond pageCount
  readonly pageCount: Signal<number>; // at least 1
  readonly from: Signal<number>;    // 1-based position of the first row, 0 if empty
  readonly to: Signal<number>;      // position of the last row, 0 if empty
  goTo(page: number): void;         // clamped to 1..pageCount
}
export function createPager<T>(source: Signal<T[]>, page?: WritableSignal<number>): Pager<T>;
//   `page` keeps the position outside the pager (default: a new signal, 1)
```

### Studenti (`/studenti`)

- `h1` «Studenti e classi».
- Filtri: select nativi «Anno di corso», «Sezione», «Indirizzo» (prima
  opzione vuota «Tutti» o «Tutte») e ricerca «Cognome»; pulsante «Azzera
  filtri». Senza filtri si vedono tutti gli studenti dell'anno.
- Intestazione `h2` «Tutti gli studenti · N» oppure «Studenti filtrati · N».
- Tabella con colonne «Cognome e nome», «Classe» (con l'indirizzo, se c'è:
  «1A · Informatico»), «Mail», «Codice registro»; una riga per studente, senza
  pulsanti: i dati si modificano dalla scheda dello studente (`fetta-3.md` §6).
  «Cognome e nome» c'è sempre; ogni altra colonna compare solo se almeno uno
  studente dell'anno ha quel dato, anche se i filtri o la pagina non lo mostrano
  (`filledColumns`).
- **Ordinamento.** Le intestazioni «Cognome e nome» e «Classe» sono pulsanti
  dentro la cella `columnheader`, con lo stesso nome. Un clic ordina per quella
  colonna in senso crescente, un altro clic inverte. La cella della colonna in uso
  ha `aria-sort` `ascending` o `descending`, le altre non hanno l'attributo.
  All'inizio l'ordine è per nome, crescente. L'ordine vale per tutte le righe
  filtrate, non solo per la pagina; cambiarlo riporta alla prima pagina. Come i
  filtri, resta quando si torna da una scheda; «Azzera filtri» non lo cambia.
  Chi non ha una classe sta sempre in fondo quando si ordina per classe. «Mail»
  e «Codice registro» non si ordinano.
- Pulsante «Aggiungi studente» → `dialog` «Nuovo studente» (dalla scheda
  «Modifica studente») con «Cognome», «Nome», «Mail», «Codice registro»,
  select «Classe»; pulsanti «Salva» e «Annulla». Errori di validazione accanto
  ai campi, che ricevono `aria-invalid="true"`; «Inserisci almeno uno tra cognome, nome, mail e codice registro».
  Nessun campo è obbligatorio da solo, quindi non ci sono asterischi: la regola è
  scritta in testa al modulo, «Compila almeno un campo tra cognome, nome, mail e
  codice registro.»
- Accanto al select «Classe» del dialogo, il pulsante «Nuova classe» mostra i
  campi «Anno di corso» (1–5), «Sezione», «Indirizzo» (facoltativo) e il
  pulsante «Crea classe»; la classe creata diventa la selezionata. Se esiste
  già: «Questa classe esiste già».
- Pulsante «Importa da Excel» e, attaccato, un pulsante freccia con nome
  accessibile «Altre opzioni per l'importazione» (`aria-expanded`): apre un
  riquadro con il link «Scarica il modello Excel», nascosto quando è chiuso. Il
  riquadro si chiude dopo la scelta, con Esc (il focus torna alla freccia) e
  con un clic fuori. La freccia è attiva anche senza un anno aperto. Vedi §8.

## 7. Test

### Organizzazione

| Livello | Dove | Strumento |
|---|---|---|
| API (black box) | `test/api/` (package `apitest`) | `go test`; app costruita con `app.New`, richieste HTTP in-process; lettura e manomissione del file SQLite consentite solo per `audit_log` |
| Crittografia e logica pura | `web/src/app/core/**/*.spec.ts`, `web/src/app/features/**/student-filters.spec.ts` | Vitest (`ng test`) |
| Servizi Angular | `web/src/app/core/session/*.spec.ts` | Vitest con `HttpTestingController` e timer finti |
| End-to-end | `web/e2e/` | Playwright (Chromium) contro il binario `bin/scrinium-server` |

### Regole del processo

1. Chi scrive i test legge solo questa specifica, `api/openapi.yaml`,
   `docs/user-stories.md` e gli altri documenti in `docs/`. Non legge il codice
   in `internal/`, `cmd/`, `desktop/` né `web/src/app` (tranne i file di
   test che scrive).
2. Chi implementa non modifica i test. Se un test sembra in contraddizione con
   la specifica lo segnala invece di aggirarlo; la correzione la decide chi
   coordina.
3. Ogni criterio di accettazione delle user story in §1 ha almeno un test.
4. Dati di test solo sintetici.

### Comandi

| Comando | Cosa fa |
|---|---|
| `go test ./...` | Test Go, inclusi `test/api` e `test/nonrejoin` |
| `cd web && npx ng test --watch=false` | Test Vitest |
| `make e2e` | Build di SPA e server, avvio su `127.0.0.1:18765` con cartella dati temporanea, `SCRINIUM_KEYSTORE=file`, `SCRINIUM_ARGON2_MEMORY_KIB=8192`, poi Playwright |

## 8. Import da Excel

Il modello è `web/public/assets/modello-import-studenti.xlsx`, scaricabile
dall'app da `/assets/modello-import-studenti.xlsx` («Scarica il modello Excel»).
Il foglio «ISTRUZIONI» lo spiega alla scuola; questa sezione è la regola per il
codice.

**Principi.** Il file si legge **solo nel browser** (mai inviato al server, mai
salvato). Il server riceve righe già cifrate tramite `POST /api/v1/students/import`,
tutto o niente. Le righe non valide si mostrano nell'anteprima e si escludono;
se tutte sono escluse non si invia nulla.

**Fogli.** Si leggono solo `DATI_CLASSI` e `DATI_STUDENTI` (nome esatto); gli
altri si ignorano. Se uno dei due manca: errore di file «Manca il foglio
“NOME”». La riga 1 contiene le intestazioni: si cercano per nome esatto dopo
trim e maiuscole, in qualunque ordine; le colonne in più si ignorano (e non si
cifrano né si inviano); se ne manca una prevista: errore di file «Manca la
colonna “NOME” nel foglio “FOGLIO”». La lettura si ferma alla prima riga del
tutto vuota. Le celle si leggono come testo e si fa trim; i numeri sono ammessi
come numeri o come testo.

**DATI_CLASSI** (una classe per riga):

| Colonna | Obbl. | Regola |
|---|---|---|
| `ANNO_SCOLASTICO` | sì | primo anno, `AAAA`: deve essere il primo anno dell'anno scolastico selezionato nella pagina, non l'anno di calendario (2026 per il 2026/2027, anche se si importa a febbraio 2027); altrimenti la riga è non valida |
| `INDIRIZZO` | no | ≤ 60 caratteri; vuoto = `""` |
| `CLASSE` | sì | intero 1–5 |
| `SEZIONE` | sì | 1–3 lettere, maiuscolizzata (`^[A-Z]{1,3}$`) |
| `IDENTIFICATIVO_UNIVOCO` | sì | unico nel foglio (confronto dopo trim, senza distinzione di maiuscole); serve solo a collegare gli studenti, non si invia |

Due righe con la stessa terna (classe, sezione, indirizzo) e identificativi
diversi sono ammesse e indicano la stessa classe. Un `IDENTIFICATIVO_UNIVOCO` ripetuto rende non
valide tutte le righe che lo usano, e gli studenti collegati a quell'identificativo.

**DATI_STUDENTI** (uno studente per riga):

| Colonna | Obbl. | Regola |
|---|---|---|
| `IDENTIFICATIVO_CLASSE` | no | se presente, deve esistere in `DATI_CLASSI` tra le righe valide; vuoto = studente senza classe (`class: null`) |
| `COGNOME` | no | → `last_name` |
| `NOME` | no | → `first_name` |
| `MAIL` | no | → `email`; se presente deve essere valida (regola di `validateProfile`) |
| `CODICE_REGISTRO` | no | → `external_id` (codice del registro elettronico) |

Almeno una tra `COGNOME`, `NOME`, `MAIL`, `CODICE_REGISTRO` è compilata
(regola di `validateProfile`). Riga non valida anche se il suo `lookupValue`
(codice registro, altrimenti mail, normalizzati come in `lookupHmac`) è
già usato da un'altra riga del file: si escludono **tutte** le righe coinvolte.
Ogni riga valida diventa una `ImportRow`: `encrypted_profile = sealJson(registryKey,
profilo)`, `lookup_hmac = lookupHmac(...)` o `null`, `class = {grade, section,
track}` o `null`.

**Modulo.** La logica pura sta in `web/src/app/features/students/import/`:
- `read-workbook.ts`: legge il file senza librerie esterne (zip con
  `DecompressionStream('deflate-raw')`, XML con `DOMParser`, limiti di 10 MB, 20 000
  righe e contro le zip bomb) e restituisce `{ sheets: Record<string, string[][]> }`;
- `parse-import.ts`: `parseImport(sheets, yearStart: number): ImportPreview`, pura,
  senza crittografia, con `ImportPreview = { fileErrors: string[]; classes:
  ParsedClass[]; students: ParsedStudent[]; rowErrors: RowError[] }`, dove
  `RowError = { sheet: 'DATI_CLASSI' | 'DATI_STUDENTI'; row: number /* numero di
  riga Excel, 1-based */; messages: string[] }`;
- `build-import.ts`: `buildImportRows(preview, registryKey)` →
  `Promise<ImportRow[]>`.

**Interfaccia.** «Importa da Excel» apre il dialogo «Importa studenti da
Excel»: campo file «File Excel» (`.xlsx`), poi l'anteprima con «Classi da
creare: N», «Studenti validi: N», «Righe non valide: N» e la tabella delle righe
non valide (foglio, riga, motivo); pulsante «Importa N studenti» (disabilitato
se N = 0) e «Annulla». A fine import l'avviso «Importati: X creati, Y
aggiornati, Z classi create» e l'elenco si ricarica.

