# Specifica · Fetta 3: docenti, abilitazioni e ricerca

Stesse regole della [fetta 1](fetta-1.md) e della [fetta 2](fetta-2.md), che
restano valide salvo dove questa specifica le cambia: è il riferimento comune
per chi scrive i test e per chi implementa; i test si scrivono da qui, da
[`api/openapi.yaml`](../../api/openapi.yaml) e dalle
[user story](../user-stories.md), senza guardare il codice. Identificatori,
API, schema e commenti in inglese; testi dell'interfaccia in italiano.

## 1. Ambito

| User story | Cosa copre la fetta 3 |
|---|---|
| US-04 | Invito di un docente (o di un altro DS) con codice monouso |
| US-05 | Attivazione dell'account invitato, dalla pagina `/attiva` |
| US-06 | Consegna della chiave anagrafica e dell'anno, con verifica dell'impronta |
| US-07 | Abilitazione a un'iniziativa per un periodo, riesame ogni 90 giorni |
| US-08 | Revoca di un'abilitazione o dell'intero account |
| US-20…25 | Le operazioni sulle credenziali anche per i docenti abilitati |
| US-26 | Dallo pseudonimo allo studente |
| US-27 | Dallo studente allo pseudonimo |
| US-28 | Tentativi negati, blocco e avviso al DS |

In più: il blocco dell'account diventa **temporaneo** (30 minuti) per tutti,
sia dopo i tentativi negati sia dopo gli accessi falliti (cambia la fetta 1).

Fuori dalla fetta 3: rotazione delle chiavi (US-11: arriva con il backup,
perché la vecchia chiave si distrugge solo dopo un backup verificato), verbale
PDF (US-17), elenco e filtri del registro (US-29).

## 2. Moduli

Backend:

```
internal/
  users/         + list, invite, new code, revoke, temporary lock, lock notices
  grants/        access keys (US-06), initiative grants (US-07, US-08), review;
                 the only place that answers "may this user use this initiative?"
  consultations/ + lookup (US-26, US-27), denied attempts and lock (US-28)
```

Frontend:

```
web/src/app/
  core/crypto/         + fingerprint, key attestation, parseAiId (§5)
  core/api/            + users.api.ts, grants.api.ts, consultations.api.ts
  core/session/        + KeyringService.refresh, StepUpService.ensureFresh
  features/activation/ page /attiva
  features/waiting/    page /attesa-chiavi
  features/teachers/   pages /utenti and /utenti/:id
  features/students/   + page /studenti/:id
  features/initiatives/grants/  section «Docenti abilitati»
  features/lookup/     page /ricerca, reason fields and result shared with /studenti/:id
```

I passi «account» e «secondo fattore» del primo avvio si riusano in `/attiva`.
Ogni scrittura e la sua riga di audit stanno nella stessa transazione.

## 3. Dati

Migrazione `00008_teachers.sql`; conserva i dati esistenti.

- **`app_user`**: `status` ∈ {`invited`, `active`, `locked`, `revoked`};
  nuove colonne `locked_until` (ms, NULL se non bloccato), `revoked_at`,
  `key_attestation` (32 byte, NULL finché il DS non ha verificato l'impronta).
  Un utente già `locked` alla migrazione ha `locked_until` = 0.
- **`account_lock`**: `id`, `school_id`, `user_id`, `cause`
  (`login_failures` | `denied_attempts`), `locked_at`, `locked_until`,
  `acknowledged` (0/1).
- **`consultation`**: `initiative_id` e `reason` diventano facoltativi (NULL
  solo se `outcome` = `denied` o `not_found`); `operation` ∈ {`export`,
  `print`, `password`, `read`, `reidentify`}; `outcome` ∈ {`allowed`, `denied`,
  `not_found`}; nuova colonna `denial_cause` (`missing_reason` |
  `not_authorized` | `step_up_expired`, NULL se non `denied`).
- **`initiative_grant`**: struttura invariata.

## 4. Regole del backend

### 4.1 Errori nuovi

| HTTP | `code` | Quando |
|---|---|---|
| 409 | `user_not_active` | Consegna delle chiavi o abilitazione di un utente non `active` o `locked`; abilitazione di un utente senza le chiavi di accesso |
| 409 | `user_not_invited` | Nuovo codice per un utente non `invited` |
| 409 | `cannot_revoke_self` | Il DS revoca il proprio account |
| 409 | `already_revoked` | Revoca di un account già `revoked` |
| 409 | `last_key_holder` | Revoca che toglierebbe l'ultima copia utilizzabile di una chiave (§4.2, §4.4) |
| 409 | `public_key_mismatch` | `public_key` della richiesta diversa da quella dell'utente |
| 423 | `account_locked` | Anche dalla ricerca, dall'export, dalla stampa e dalla nuova password, sul tentativo negato che fa scattare il blocco |

### 4.2 Utenti (solo DS)

Formato `User`: `{id, first_name, last_name, role, status, username,
public_key, key_attestation, created_at, activated_at, locked_until,
invitation_expires_at, has_registry_key, school_year_ids}`. `username`,
`public_key`, `key_attestation`, `activated_at`, `locked_until` e
`invitation_expires_at` sono `null` quando non hanno senso per lo stato;
`school_year_ids` sono gli anni di cui l'utente ha la chiave. Mai TOTP, hash,
chiavi private.

- `GET /api/v1/users` → `{items: [User]}`, per `created_at` poi `id`. Un
  utente `locked` con `locked_until` passato risulta `active`.
- `POST /api/v1/users` `{first_name, last_name, role}` → `201 {user,
  activation_code, expires_at}`. Nome e cognome 1–100 caratteri dopo trim;
  `role` ∈ {`teacher`, `principal`}. Il codice (come nella fetta 1: monouso,
  72 ore, nel DB solo l'hash) compare **solo** in questa risposta. Audit
  `user.invited` con attore il DS.
- `POST /api/v1/users/{id}/invitation` → `200 {user, activation_code,
  expires_at}`: nuovo codice per un utente `invited`; i codici precedenti e le
  attivazioni iniziate smettono di valere. Audit `user.invitation_renewed`.
- L'attivazione usa le rotte `activation/*` della fetta 1, senza modifiche.
- `POST /api/v1/users/{id}/revoke` 🔐 `{reason}` (1–500 caratteri dopo trim)
  → `204`. In una transazione: `status` = `revoked`; cancellate la chiave
  anagrafica avvolta, le chiavi degli anni, i grant delle iniziative, le
  sessioni e i codici di attivazione dell'utente. Audit `user.revoked`, con il
  motivo in `after_data`. Vale anche per un utente `invited`. Un utente
  revocato non può più entrare: il login risponde `401 invalid_credentials`
  come per uno sconosciuto. Lo username resta occupato. Non si torna
  indietro: per riammettere la persona si fa un nuovo invito.

- **Ultima copia di una chiave.** La revoca è rifiutata con `409
  last_key_holder`, senza modificare nulla, se nessun altro **DS** `active` o
  `locked` ha: la chiave anagrafica; la chiave di un anno `open`; un grant per
  un'iniziativa `active` o `suspended`. Conta solo ciò che l'utente revocato
  possiede. I docenti non contano come altri possessori: non possono
  consegnare le chiavi a nessuno. Prima si consegnano le chiavi a un altro DS. Il controllo
  viene dopo `cannot_revoke_self` e `already_revoked`.
- Il controllo delle scadenze (fetta 2 §4.4) gira anche all'inizio delle
  richieste sotto `/api/v1/users` e `/api/v1/consultations`.

### 4.3 Chiavi di accesso (US-06, solo DS)

`PUT /api/v1/users/{id}/keys` `{public_key, wrapped_registry_key,
school_year_id, wrapped_year_key, key_attestation}` → `204`.

- Utente `active` o `locked`, altrimenti `409 user_not_active`; `public_key`
  uguale a quella registrata, altrimenti `409 public_key_mismatch`; anno
  `open`, altrimenti `409 year_not_open`. Chiavi avvolte da 126 byte,
  attestazione da 32 byte.
- Idempotente: ripeterla sostituisce i valori. Alla chiave dell'anno il server
  applica lo strato di epoca (fetta 1 §3.5); a quella anagrafica no.
- Audit `user.keys_delivered`, con l'anno in `school_year_id`.
- Quando si apre un nuovo anno, ai docenti va consegnata la chiave di
  quell'anno: la stessa rotta.

### 4.4 Abilitazioni (US-07, US-08)

`Grant`: `{initiative_id, user_id, first_name, last_name, role, starts_on,
ends_on, authorized_by, last_reviewed_on, state}` con `state` ∈ {`active`,
`scheduled`, `ended`} calcolato su «oggi» (Europe/Rome).

- **Abilitazione attiva** di un docente: esiste il grant e `starts_on ≤ oggi ≤
  ends_on`. Per un DS basta che il grant esista: le date non contano. È la
  regola usata ovunque sotto.
- `GET /api/v1/initiatives/{id}/grants` (DS) → `{items: [Grant]}`, per
  cognome, nome, `user_id`.
- `PUT /api/v1/initiatives/{id}/grants/{user_id}` (DS) `{public_key,
  wrapped_key, starts_on, ends_on}` → `200` Grant. Crea o sostituisce.
  Iniziativa `active` o `suspended` (`409 initiative_not_active`). Utente
  `active` o `locked`, con chiave anagrafica e chiave dell'anno
  dell'iniziativa (`409 user_not_active`), `public_key` come in §4.3. Date
  valide; `starts_on ≤ ends_on`; `ends_on ≤ initiative.expires_on`;
  `ends_on ≥ oggi`; alla creazione `starts_on ≥ oggi`, in modifica è ammesso
  anche lo `starts_on` già registrato. Violazioni → `400` con
  `fields.starts_on` o `fields.ends_on`. Strato di epoca come per il grant del
  DS. `authorized_by` = il DS che scrive; `last_reviewed_on` invariato (NULL
  alla creazione). Non si può sostituire il proprio grant: `400` con
  `fields.user_id`. Audit `grant.created` o `grant.updated`, con utente e
  date in `after_data`.
- `POST /api/v1/initiatives/{id}/grants/{user_id}/revoke` 🔐 (DS) `{reason}`
  (1–500) → `204`. Cancella il grant (e quindi la chiave avvolta), in
  qualunque stato dell'iniziativa. Proprio grant: `400` con `fields.user_id`.
  Se l'iniziativa è `active` o `suspended` e nessun altro DS `active` o
  `locked` ha un grant: `409 last_key_holder`.
  Audit `grant.revoked` con il motivo.
- `POST /api/v1/initiatives/{id}/grants/review` (DS) → `204`:
  `last_reviewed_on` = oggi per tutti i grant dei docenti dell'iniziativa.
  Audit `grant.reviewed`.
- `PUT /api/v1/initiatives/{id}`: se la nuova scadenza è prima della `ends_on`
  di qualche grant, quelle date si accorciano alla nuova scadenza. Allungare
  la scadenza non allunga le abilitazioni.
- `GET /api/v1/initiatives/notices` aggiunge `reviews_due: [{id, name,
  due_since}]`: iniziative `active` con almeno un grant `active` di un docente
  per cui `last_reviewed_on` (o `starts_on` se NULL) è di **90 o più giorni**
  fa. `due_since` = la più vecchia di quelle date + 90 giorni.
- `GET /api/v1/me/keys`: per un docente `initiatives` contiene solo le
  iniziative con abilitazione attiva.

### 4.5 Rotte della fetta 2 aperte ai docenti

| Rotta | Docente |
|---|---|
| `GET /initiatives` | Solo le iniziative con abilitazione attiva |
| `GET /initiatives/{id}`, `GET /initiatives/{id}/credentials`, `POST …/credentials`, `…/export`, `…/print` | Con abilitazione attiva, altrimenti `404 not_found` |
| `POST /credentials/{id}/password`, `…/revoke`, `…/replace` | Con abilitazione attiva all'iniziativa della credenziale, altrimenti `404 not_found` |
| `POST /initiatives`, `PUT /initiatives/{id}`, `suspend`, `resume`, `notices`, `notices/ack`, tutte le rotte `grants` e `users` | `403 forbidden` |

Ordine dei controlli: sessione → ruolo → step-up → **abilitazione** →
validazione → stato → logica. Per il DS queste rotte restano come nella fetta
2 (nessun controllo sul grant).

Un docente che chiama `export`, `print` o `password` su un'iniziativa
**esistente** senza abilitazione attiva produce un tentativo negato (§4.7,
causa `not_authorized`; `operation` `export`, `print` o `password`); la risposta
resta `404`, salvo il quinto tentativo in 10 minuti che dà `423` (§4.7).
Un id inesistente dà `404` e nessun tentativo.

### 4.6 Ricerca (US-26, US-27)

`POST /api/v1/consultations` 🔐, DS e docenti. Due forme, distinte da `kind`:

```jsonc
{"kind": "pseudonym", "reason": "...", "note": "...",
 "lookups": [{"initiative_id": "...", "ai_id_index": "..."}]}   // 1–200
{"kind": "student", "reason": "...", "note": "...",
 "initiative_id": "...", "student_id": "..."}
```

`reason` ∈ {`teaching_support`, `security`, `audit`}; `note` 0–500 caratteri.
Il client manda un indice per ogni iniziativa di cui ha la chiave (§5.4).

Per tutti, **DS compreso**, vale l'abilitazione attiva di §4.4. Sequenza:

1. **Step-up** scaduto → `401 step_up_required` e tentativo negato
   `step_up_expired`.
2. Forma non valida (`kind`, `lookups`, id, indici, `note` troppo lunga) →
   `400`, senza tentativo negato.
3. `reason` assente o fuori elenco → `400` con `fields.reason` e tentativo
   negato `missing_reason`.
4. Almeno un'iniziativa della richiesta esiste ma l'utente non ha
   l'abilitazione attiva → `404 not_found` e tentativo negato
   `not_authorized`. Non si dice quale e non si cerca nelle altre.
5. `kind: student` con iniziativa non `active` → `409 initiative_not_active`.
   `kind: pseudonym`: le iniziative non `active` o inesistenti si saltano.
6. Nessuna credenziale trovata (o iniziativa o studente inesistente) →
   `404 not_found`, consultazione con `outcome` `not_found`, che **non** conta
   per il blocco: può essere un errore di battitura.
7. Trovata → si scrivono consultazione (`allowed`, `credential_count` 1),
   `consultation_credential` e audit `consultation.recorded`; **dopo** il
   commit si risponde `200`.

La risposta `404` dei passi 4 e 6 è identica, byte per byte (a parte
eventuali id di richiesta).

Quale credenziale: per `pseudonym` quella con l'indice, in **qualunque stato**
(anche revocata: serve per risalire a un abuso); per `student` quella `active`
dell'iniziativa, altrimenti la più recente. Sempre una sola.

`200`: `{consultation_id, initiative_id, credential: {id, status, ai_id_enc},
student: {id, encrypted_profile, classes}}`, con `classes` come in
`GET /students` per l'anno dell'iniziativa. Mai la password.

`operation`: `reidentify` per `pseudonym`, `read` per `student`; `password` è
della nuova password, non di una ricerca. Nelle righe
`not_found` e `denied`, `initiative_id` c'è solo se la richiesta ne indica
una sola ed esiste; `reason` solo se valida. La nota si salva cifrata come
nella fetta 2.

### 4.7 Tentativi negati e blocco (US-28)

- Un tentativo negato è una riga `consultation` con `outcome` `denied`,
  `denial_cause`, `credential_count` 0, più l'audit `consultation.denied`
  (causa e operazione in `after_data`). Si salva anche se la risposta è un
  errore. Serve un anno `open`: `school_year_id` è quello dell'iniziativa se
  nota, altrimenti l'anno aperto più recente.
  Senza anni aperti il tentativo non si può registrare e non conta.
- Le altre rotte 🔐 non registrano lo step-up scaduto: è il funzionamento
  normale del dialogo di conferma.
- **Blocco**: al quinto tentativo negato dello stesso utente in 10 minuti,
  nella stessa transazione: utente `locked` con `locked_until` = ora + 30
  minuti, sue sessioni cancellate, riga `account_lock` (`denied_attempts`),
  audit `auth.account_locked`. La risposta di quel tentativo è `423
  account_locked`. Vale per docenti e DS.
- I tentativi negati precedenti all'ultimo blocco non contano per il
  successivo.

**Blocco temporaneo, per ogni causa.** Anche i 5 accessi falliti in 10 minuti
(fetta 1 §3.4) bloccano per 30 minuti, con la riga `account_lock`
(`login_failures`); le sessioni già aperte in quel caso restano valide. Un
login durante il blocco → `423 account_locked` e non prolunga il blocco. Dal
momento `locked_until` in poi il login torna a funzionare: lo stato passa ad
`active`, i fallimenti precedenti si azzerano, audit `auth.account_unlocked`.
Nessuna rotta sblocca a mano.

**Avviso al DS**: `GET /api/v1/users/lock-notices` (DS) → `{items: [{id,
user_id, first_name, last_name, cause, locked_at, locked_until}]}` con i
blocchi non ancora visti, dal più recente; `POST
/api/v1/users/lock-notices/ack` (DS) → `204`, li segna visti.

### 4.8 Eventi di audit nuovi

`user`: `invitation_renewed`, `keys_delivered`, `revoked`; `grant`:
`created`, `updated`, `revoked`, `reviewed`; `consultation`: `denied`; `auth`:
`account_unlocked`. `record_hmac` = HMAC dell'id dell'utente, dell'iniziativa
(per `grant`) o della consultazione. Mai nomi, note o indici in `after_data`.

### 4.9 Elenchi per studente e per docente

Due letture: niente step-up, nessuna riga `consultation`, nessun audit. In
entrambe `school_year_id` è obbligatorio: `400` se manca o non è un UUID, `404
not_found` se l'anno non esiste. Un id di studente o utente malformato vale come
inesistente. Il controllo delle scadenze (fetta 2 §4.4) gira prima di entrambe.

- `GET /api/v1/students/{student_id}/initiatives?school_year_id=…` (DS e
  docenti) → `{items: [{initiative_id, name, initiative_status,
  credential_status}]}`: le iniziative dell'anno in cui lo studente ha almeno
  una credenziale, per `name` poi `initiative_id`. Una riga per iniziativa;
  `credential_status` è lo stato della credenziale che la ricerca di §4.6
  troverebbe (quella `active`, altrimenti la più recente). Un docente vede solo
  le iniziative con abilitazione attiva; il DS tutte. Studente inesistente →
  `404 not_found`. Mai id di credenziali, pseudonimi, indici o password.
- `GET /api/v1/users/{user_id}/grants?school_year_id=…` (solo DS) → `{items:
  [UserGrant]}`: le abilitazioni dell'utente per le iniziative dell'anno, per
  `initiative_name` poi `initiative_id`. `UserGrant` = `Grant` (§4.4) più
  `initiative_name` e `initiative_status`. Utente inesistente → `404
  not_found`; invitato o revocato → elenco vuoto.

## 5. Client

### 5.1 Impronta e attestazione (`core/crypto`)

```ts
export function publicKeyFingerprint(publicKey: Bytes): Promise<string>;
//   first 100 bits of SHA-256("scrinium/public-key" as UTF-8 ‖ publicKey), in
//   Crockford base32 (0123456789ABCDEFGHJKMNPQRSTVWXYZ), most significant bit
//   first: 20 characters in 5 groups of 4 joined by '-'.
//   publicKey must be 65 bytes starting with 0x04 (CryptoError 'malformed')
export function attestPublicKey(registryKey: Bytes, userId: string, publicKey: Bytes): Promise<Bytes>;
//   HMAC-SHA-256(HKDF-SHA-256(registryKey, salt empty, info "scrinium/key-attestation", 32),
//                userId as UTF-8 ‖ publicKey)   → 32 bytes
export function verifyAttestation(registryKey: Bytes, userId: string, publicKey: Bytes, attestation: Bytes): Promise<boolean>;
//   constant-time comparison; false for a wrong length
```

L'impronta mostrata al docente si calcola **dalla sua chiave privata**, non
dalla chiave pubblica che manda il server. Il DS confronta le due impronte una
volta, alla prima consegna. L'attestazione ricorda la verifica: il server non
ha la chiave anagrafica e non può falsificarla. Prima di avvolgere una chiave
per un utente (abilitazione, chiave di un nuovo anno) il client del DS
controlla l'attestazione; se manca o non torna, richiede il confronto.

### 5.2 Lettura di uno pseudonimo (`core/crypto`)

```ts
export function parseAiId(text: string, format: AiIdFormat, prefix: string, suffix?: string): Bytes | null;
//   inverse of formatAiId. Whitespace and hyphens are ignored anywhere between
//   the prefix and the suffix (default ''), letters are case-insensitive, base32 maps O→0 and I,L→1.
//   Prefix and suffix are each optional in the input; when present they are
//   matched case-insensitively after trimming. null if the rest is not exactly 32 hex
//   digits (hex) or 26 Crockford characters encoding at most 128 bits (base32)
//   or 40 letters forming 8 groups as in formatAiId (syllables; no aliases)
```

Se il testo è valido sia con sia senza il prefisso, vince la lettura con il
prefisso tolto; lo stesso vale per il suffisso.

### 5.3 Sessione

```ts
// KeyringService (additions)
hasRegistryKey(): boolean;                 // false if locked
hasYearKey(schoolYearId: string): boolean; // false if locked
refresh(): Promise<void>;
//   fetches me/keys again and unwraps with the private key already in memory;
//   replaces registry, year and initiative keys. Throws if locked. On error
//   the previous keys stay.

// StepUpService (addition)
ensureFresh(): Promise<void>;
//   if the session's auth_time is older than 14 minutes, re-authenticates with
//   the same dialog as run(); StepUpCancelled on «Annulla»; otherwise nothing
```

La ricerca chiama `ensureFresh()` **prima** della richiesta, così l'uso normale
non genera tentativi negati.

### 5.4 Ricerca (`features/lookup/build-lookups.ts`)

```ts
export interface LookupInitiative { id: string; status: string; id_format: AiIdFormat; id_prefix: string; id_suffix: string; }
export function buildLookups(text: string, initiatives: LookupInitiative[],
  keyOf: (initiativeId: string) => Bytes | null):
  Promise<{ initiative_id: string; ai_id_index: string }[]>;
//   one entry per 'active' initiative whose key is available and for which
//   parseAiId succeeds, in the given order; ai_id_index in base64url
```

Se il risultato è vuoto non parte nessuna richiesta: «Il nome utente IA non ha un
formato valido.»

## 6. Interfaccia

Navigazione «Sezioni»: «Dashboard», «Studenti e classi», «Iniziative IA»,
«Ricerca pseudonimo», e solo per il DS «Utenti». Nella barra il ruolo è «DS» o
«Docente».

La barra resta ferma mentre la pagina a destra scorre: occupa l'altezza della
finestra e, se non ci sta, scorre per conto suo senza spostare la pagina. Sotto
i 48rem di larghezza sta sopra il contenuto e scorre con la pagina.

### Attivazione (`/attiva`, senza sessione)

La pagina di login ha il link «Ho un codice di attivazione». Sopra il riquadro,
in ogni passo tranne l'ultimo, il pulsante «Torna all'accesso» riporta al login e
abbandona quanto scritto. `h1` per passo:

1. «Attiva il tuo account»: campo «Codice di attivazione», pulsante «Avanti».
   Errore `role="alert"` «Codice non valido o scaduto: chiedine uno nuovo al
   dirigente.» Spazi, trattini e minuscole nel codice sono ammessi.
2. «Il tuo account»: «Username», «Password», «Ripeti la password», con
   gli stessi controlli del primo avvio; il nome della persona è mostrato,
   non modificabile.
3. «Secondo fattore di sicurezza (MFA)»: come nel primo avvio.
4. «Account attivato»: l'impronta (nome accessibile «Impronta della tua
   chiave»), il testo «Comunica questa impronta al dirigente: la confronterà
   prima di darti accesso ai dati.» e il pulsante «Accedi».

### In attesa delle chiavi (`/attesa-chiavi`)

Dopo l'accesso, chi non ha la chiave anagrafica o quella dell'anno corrente
arriva qui da qualunque pagina dell'app. `h1` «In attesa delle chiavi»;
impronta come sopra; pulsanti «Controlla di nuovo» (`refresh`; se le chiavi ci
sono si va alla dashboard, altrimenti `role="status"` «Le chiavi non sono ancora
arrivate.») ed «Esci e richiudi le chiavi». Con le chiavi già presenti la
pagina porta alla dashboard.

### Utenti (`/utenti`, solo DS)

La pagina elenca DS e docenti: il decreto non ammette altri ruoli.

Un docente che apre `/utenti` va alla dashboard.

- `h1` «Utenti»; pulsante «Invita un utente» → `dialog` «Invita un utente»:
  «Cognome», «Nome», select «Ruolo» («Docente», «Dirigente»), «Invita» e
  «Annulla». Sotto i campi: «Dopo l'invito vedrai un codice da consegnare di
  persona.» Poi `dialog` «Codice di attivazione» ([sotto](#codice-di-attivazione)).
- Tabella: «Cognome e nome», «Ruolo», «Stato», «Accesso ai dati», «Azioni».
  Stati: «Invitato», «Attivo», «Bloccato», «Revocato». Accesso, per l'anno
  corrente: «Consegnato», «Da consegnare», «—» (invitati e revocati).
- Azioni: «Nuovo codice» (invitati; [conferma](fetta-2.md#conferme), poi lo
  stesso dialogo del codice); «Consegna le
  chiavi» (attivi con accesso «Da consegnare»); «Revoca» (tutti tranne sé
  stessi e i revocati).
- «Consegna le chiavi» → `dialog` «Consegna le chiavi a Cognome Nome»:
  impronta (nome accessibile «Impronta della chiave»), casella «L'impronta è
  uguale a quella mostrata al docente», pulsanti «Consegna» (attivo solo con la
  casella) e «Annulla». Con un'attestazione valida non si mostra la casella.
  Esito `role="status"` «Chiavi consegnate.»
- «Revoca» → `dialog` «Revoca l'account»: «Motivo della revoca», «Revoca» e
  «Annulla»; step-up se serve. Esito «Account revocato. Non può più accedere.»

#### Codice di attivazione

Il `dialog` compare dopo un invito, un «Nuovo codice» o una riattivazione, con
gli stessi testi per docenti e DS. Dice come passare dallo schermo alla persona:

- «Per **Cognome Nome**»; il codice a gruppi di 4 (nome accessibile «Codice di
  attivazione»); «Valido fino al GG/MM/AAAA alle HH:MM».
- Pulsante «Copia il codice»: mette negli appunti il codice com'è mostrato, con i
  trattini. Esito `role="status"` «Codice copiato.»; se gli appunti non sono
  disponibili, `role="alert"` «Non è stato possibile copiare il codice: scrivilo
  a mano.» Un nuovo clic toglie l'esito precedente.
- Avviso: «Copialo ora: chiusa questa finestra non si potrà rivedere. Se si
  perde, crea un nuovo codice.»
- `h3` «Che cosa fare adesso» e un elenco numerato:
  1. «Consegna il codice di persona a Cognome Nome, su un foglio. Non inviarlo
     per email o in chat.»
  2. «Cognome Nome apre Scrinium, sceglie «Ho un codice di attivazione» nella
     pagina di accesso e segue i passi.» Nell'app desktop «apre Scrinium» è «apre
     Scrinium su questo computer».
  3. «Alla fine ti comunica l'impronta della sua chiave. Premi «Consegna le
     chiavi» in questa pagina e confrontala: fino ad allora non vede i dati.»
- «Chiudi».

### Scheda dell'utente (`/utenti/:id`, solo DS)

Nella tabella degli utenti «Cognome Nome» è un link alla scheda. Un docente che
la apre va alla dashboard.

- Link «Torna agli utenti»; `h1` «Cognome Nome»; sotto, ruolo e stato («Docente
  · Attivo»).
- `h2` «Abilitazioni», tabella «Iniziativa» (link al dettaglio
  dell'iniziativa), «Stato iniziativa», «Dal», «Al», «Stato». Per un DS le date
  sono «—» e lo stato «Attiva». Vuota: «Nessuna abilitazione per questo anno.»
- Sola lettura: periodo e revoca si gestiscono dal dettaglio dell'iniziativa.
- Id inesistente: `role="alert"` «Utente non trovato.»

### Scheda dello studente (`/studenti/:id`)

Nella tabella degli studenti «Cognome Nome» è un link alla scheda, per DS e
docenti. Tornando all'elenco i filtri restano come erano; si azzerano al blocco
delle chiavi.

- Link «Torna agli studenti»; `h1` «Cognome Nome»; accanto, le classi («Senza
  classe» se non ne ha).
- Sotto, «Mail» e «Codice registro» come elenco di termini (`dl`); un dato che
  manca non compare.
- Pulsante «Modifica», per DS e docenti → `dialog` «Modifica studente» con i
  campi già compilati (`fetta-1.md` §6). Dopo «Salva» il dialogo si chiude e la
  scheda mostra subito i dati nuovi, che si ritrovano anche nell'elenco;
  «Annulla» non cambia nulla.
- `h2` «Iniziative IA», tabella «Iniziativa» (link al dettaglio), «Stato
  iniziativa», «Credenziale», «Azioni». Vuota: «Nessuna credenziale per questo
  anno.» Sotto l'`h2`: «Ogni recupero di uno pseudonimo viene registrato.»
- «Recupera pseudonimo», solo sulle righe di iniziative `active` di cui è
  disponibile la chiave → `dialog` «Recupera pseudonimo»: nome dell'iniziativa,
  select «Causale» e «Nota (facoltativa)» come in `/ricerca`, «Mostra» e
  «Annulla». Senza causale: «Scegli una causale» e nessuna richiesta.
- «Mostra» chiude il dialogo, fa `ensureFresh()` e la richiesta `kind:
  student`; l'esito compare nella scheda. Risultato, scadenza a 2 minuti,
  «Nascondi subito», `404` («Nessuna corrispondenza nelle iniziative a cui sei
  abilitato.») e `423` come in `/ricerca`. Aprire di nuovo il dialogo toglie il
  risultato precedente.
- Id inesistente: `role="alert"` «Studente non trovato.»

### Dettaglio dell'iniziativa

- Docente: niente «Modifica», «Sospendi», «Riattiva» né sezione dei docenti;
  nell'elenco non c'è «Nuova iniziativa». Senza iniziative vede «Non sei
  abilitato a nessuna iniziativa.» Le pagine di creazione e modifica lo
  portano all'elenco.
- DS: nella [scheda «Docenti»](fetta-2.md#schede), `h2` «Docenti abilitati» con tabella «Cognome e nome», «Dal»,
  «Al», «Stato», «Azioni». Stati: «Attiva», «Non ancora iniziata»,
  «Terminata». Il DS che la gestisce compare con «—» nelle date e senza
  azioni.
  - «Abilita un docente» → `dialog` «Abilita un docente»: select «Docente»
    (chi ha le chiavi dell'anno e non è già in elenco), «Dal» (oggi), «Al»
    (scadenza dell'iniziativa), «Abilita» e «Annulla». Se nessuno è
    disponibile: «Nessun docente disponibile: consegna prima le chiavi dalla
    pagina Utenti.»
  - Per riga «Modifica periodo» (`dialog` omonimo con «Dal», «Al», «Salva»,
    «Annulla») e «Revoca» (`dialog` «Revoca l'abilitazione» con «Motivo della
    revoca», «Revoca», «Annulla»).
  - «Ho riesaminato le abilitazioni», presente se c'è almeno un docente;
    [conferma](fetta-2.md#conferme), poi esito «Riesame registrato.»

### Ricerca pseudonimo (`/ricerca`)

Solo dallo pseudonimo allo studente; il verso opposto sta nella scheda dello
studente.

- `h1` e titolo della pagina «Ricerca pseudonimo»; campo «Nome utente IA».
- Select «Causale» senza valore predefinito (prima opzione «Scegli…»;
  «Supporto didattico», «Sicurezza», «Verifica (audit)»), «Nota
  (facoltativa)», pulsante «Cerca». Senza causale: errore accanto al campo
  «Scegli una causale» e nessuna richiesta.
- Risultato: regione con nome «Risultato» con «Studente», «Classe»,
  «Iniziativa», «Nome utente IA» (monospaziato, cifre in grassetto), «Stato
  della credenziale», «Sparisce tra M:SS» e «Nascondi subito». Sparisce dopo
  **2 minuti**, al cambio di pagina, al blocco delle chiavi e a ogni nuova
  ricerca. Il testo non si può selezionare (`user-select: none`).
- Nulla di trovato: `role="status"` «Nessuna corrispondenza nelle iniziative a
  cui sei abilitato.» Con `423`: si richiudono le chiavi e si va al login con
  il messaggio del blocco.
- Sotto il titolo: «Ogni ricerca viene registrata.»

### Precisazioni

- `409 last_key_holder`, nel dialogo di revoca, `role="alert"`: «È l'unico
  dirigente ad avere una delle chiavi. Prima consegna le chiavi a un altro
  dirigente.»
- I pulsanti di conferma dei dialoghi restano cliccabili anche con campi non
  validi: l'errore compare all'invio, con `aria-invalid="true"`. Fa eccezione
  «Consegna», che dipende dalla casella.
- Opzioni del select «Docente»: «Cognome Nome».
- «Abilita un docente» è sempre attivo: se nessuno è disponibile il messaggio
  sta nel dialogo.
- Una nuova abilitazione arriva al docente alla ricarica o al login seguente.
  `/ricerca` carica le iniziative all'apertura, non a ogni ricerca.
- `/utenti` rilegge i dati a ogni apertura. Gli esiti sono `role="status"`.
- In `/attiva` il nome della persona è testo, non un campo.

### Login

`423`: «Account bloccato per troppi tentativi. Riprova tra 30 minuti.»
(sostituisce il testo della fetta 1).

### Dashboard

- DS, `role="status"`: «Account bloccati» (nome, causa «troppi accessi
  falliti» o «troppi tentativi di ricerca non consentiti», data e ora) con «Ho
  preso nota»; «Abilitazioni da riesaminare» (link alla scheda «Docenti» delle iniziative).
- Docente: nessun avviso; il riquadro delle iniziative e il collegamento alla
  ricerca.

## 7. Test

Come nelle fette precedenti, con in più:

| Livello | Dove |
|---|---|
| API | `test/api/users_*_test.go`, `access_keys_test.go`, `grants_*_test.go`, `teacher_routes_test.go`, `consultations_*_test.go`, `account_lock_test.go` |
| Pure | `core/crypto/fingerprint.spec.ts`, `core/crypto/parse-ai-id.spec.ts`, `features/lookup/build-lookups.spec.ts` |
| Servizi | `core/session/keyring-refresh.spec.ts`, `core/session/step-up-ensure-fresh.spec.ts` |
| e2e | `web/e2e/05-teachers.spec.ts` (invito, attivazione, attesa, consegna, abilitazione, ricerca nei due versi, revoca) |

I test API possono leggere nel file SQLite anche `consultation`,
`account_lock`, `user_registry_key`, `user_year_key`, `initiative_grant` e
`user_session`, per verificare che le righe esistano o siano state cancellate.
Un test verifica che la migrazione conservi le consultazioni di un database
della fetta 2.
