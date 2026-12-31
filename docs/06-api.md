# 06 · API

API REST JSON sotto `/api/v1`, servita dallo stesso processo che serve la SPA.
È un'API **interna**: l'unico client è la SPA di Scrinium.

Il **contratto** è [`api/openapi.yaml`](../api/openapi.yaml): path, corpi,
risposte e codici di errore si leggono lì. Le regole di comportamento che non
stanno in OpenAPI sono nelle specifiche della [fetta 1](specs/fetta-1.md),
della [fetta 2](specs/fetta-2.md), della [fetta 3](specs/fetta-3.md) e della
[fetta 4](specs/fetta-4.md),
[fetta 5](specs/fetta-5.md), [fetta 6](specs/fetta-6.md),
[fetta 7](specs/fetta-7.md) e [fetta 8](specs/fetta-8.md). Questo documento dà
la visione d'insieme.

> **Stato:** la fetta 1 implementa primo avvio, attivazione, login con l'OP
> incorporato, anni scolastici, classi, studenti e verifica del registro di
> audit; la fetta 2 iniziative IA, credenziali, consultazioni e step-up; la
> fetta 3 utenti, chiavi di accesso, abilitazioni, ricerca e blocco
> temporaneo; la fetta 4 backup, ripristino, recupero e rotazione delle chiavi;
> la fetta 5 chiusura dell'anno, pulizia degli studenti e verbali in PDF; la
> fetta 6 cambio della password e riattivazione dei docenti; la fetta 7
> consultazione del registro, report di integrità e ancoraggio; la
> fetta 8 il fascicolo dell'iniziativa e la scheda tecnica.

## Convenzioni

- Stessa origine della SPA (CSP `connect-src 'self'`); nessun CORS.
- Corpo e risposte JSON in `snake_case`; nomi dei campi in inglese. I valori
  binari (ciphertext, chiavi, salt) viaggiano in base64url senza padding.
- Errori: `{"error": {"code": "...", "message": "...", "fields": {...}}}` con
  status HTTP coerente; `fields` indica i campi non validi
  (`school.code`, `rows[3].class.section`…). I messaggi non contengono mai dati
  personali o pseudonimi. Elenco dei codici nella
  [specifica, §3.2](specs/fetta-1.md#32-errori).
- ID UUID nei path.
- Ogni risposta ha `Cache-Control: no-store` e le intestazioni di sicurezza
  impostate da `internal/httpapi` (CSP, `X-Frame-Options: DENY`, ecc.).
- **Nessun cookie e nessun token CSRF**: il server non imposta mai
  `Set-Cookie`. La sessione viaggia solo nell'intestazione
  `Authorization: Bearer <session_token>`, che il browser non allega da solo
  ([ADR 0009](adr/0009-sessione-bearer-e-login-via-fetch.md)).
- Ordine dei controlli su una rotta protetta: sessione → ruolo → step-up →
  abilitazione → validazione → stato → logica (la ricerca ha una sua
  [sequenza](specs/fetta-3.md#46-ricerca-us-26-us-27)). Bearer assente,
  sconosciuto, scaduto o chiuso: `401 unauthenticated`.

## Autenticazione e sessione

L'autenticazione usa **OpenID Connect** con pattern BFF: Scrinium è un Relying
Party, nella fase 1 con un OpenID Provider incorporato sostituibile da un IdP
esterno. Dettagli in [12 · Autenticazione con OpenID Connect](12-autenticazione-oidc.md).

Il login si svolge **tutto via `fetch`**, senza redirect da seguire, così
funziona anche nella webview desktop.

1. La SPA chiama `POST /auth/login` e riceve `{authorize_url}` (Authorization
   Code + PKCE S256, `state`, `nonce`).
2. La SPA chiama l'`authorize_url` con `Accept: application/json`; l'OP
   incorporato risponde con l'id della richiesta e la SPA apre la sua pagina di
   login, che si autentica con username, `auth_secret` e codice TOTP.
3. La SPA ottiene `{code, state}` dall'OP (sempre in JSON) e li invia a
   `POST /auth/callback`. L'RP verifica l'ID token (firma, `nonce`, MFA
   tramite `amr`) e associa `(issuer, subject)` a un utente `active` in
   `app_user`. `state` è monouso e vale 10 minuti.
4. L'RP restituisce `{session_token, expires_at, return_to}`. Il token è
   opaco (256 bit, base64url); nel DB (`user_session`) solo il suo SHA-256.
   La SPA lo tiene in memoria e in `sessionStorage` e lo invia come
   `Authorization: Bearer`. Scade dopo 30 minuti senza richieste o dopo 8 ore.
   I token OIDC restano sul server.
5. Lo sblocco delle chiavi avviene solo nel client (vedi
   [03](03-modello-crittografico.md)); `GET /api/v1/me/keys` consegna il
   materiale cifrato.
6. **Step-up**: le rotte 🔐 richiedono un'autenticazione con `auth_time` di
   meno di 15 minuti; altrimenti `401` con `code = "step_up_required"` (la
   sessione resta valida) e la SPA rifà il login con `step_up: true`, cioè
   `max_age=900`. La nuova sessione sostituisce la precedente dello stesso
   utente ([specifica della fetta 2, §4.2](specs/fetta-2.md#42-step-up)).

Le rotte `/auth/*` e `/oidc/*` stanno fuori da `/api/v1` perché seguono il
protocollo OIDC: la redirect URI è `/auth/callback` e gli endpoint `/oidc/*`
rispondono con i 302 standard a chi non chiede JSON.

## Endpoint

Legenda della colonna **Vincoli**: 🔓 = senza sessione; 🔐 = step-up
(autenticazione recente); 📝 = riga in `consultation`. Ruoli: DS
(`principal`), Doc (`teacher`).

### Fetta 1 (implementati)

| Metodo e path | Vincoli | Ruoli | Note | US |
|---|---|---|---|---|
| `GET /api/v1/health` | 🔓 | — | Stato del processo e del DB | — |
| `GET /api/v1/setup/status` | 🔓 | — | Passi del primo avvio già fatti | US-02 |
| `POST /api/v1/setup` | 🔓 | — | Solo al primo avvio: scuola + primo DS, codice di attivazione 72 h | US-02, US-03 |
| `POST /api/v1/activation/start` | 🔓 | — | Con il codice di attivazione; restituisce i parametri Argon2id | US-05 |
| `POST /api/v1/activation/{activation_id}/totp` | 🔓 | — | Genera il segreto TOTP | US-05 |
| `POST /api/v1/activation/{activation_id}/complete` | 🔓 | — | Username, `auth_secret`, TOTP, coppia di chiavi | US-05 |
| `POST /auth/login`, `POST /auth/callback` | 🔓 | tutti | Flusso OIDC via `fetch`; `return_to` sulla stessa origine; il callback restituisce il token di sessione | US-05 |
| `POST /auth/logout`, `GET /auth/session` | | tutti | Logout; dati della sessione | — |
| `GET /oidc/.well-known/openid-configuration`, `/oidc/authorize`, `/oidc/authorize/callback`, `/oidc/token`, `/oidc/keys`, `/oidc/end_session` | 🔓 | — | OP incorporato, semantica OIDC standard; `authorize` e `authorize/callback` rispondono in JSON con `Accept: application/json`; assente con IdP esterno | US-05 |
| `POST /oidc/login/{auth_request_id}/challenge` | 🔓 | — | Parametri Argon2id per uno username (salt fittizio se sconosciuto) | US-05 |
| `POST /oidc/login/{auth_request_id}` | 🔓 | — | `auth_secret` + TOTP; blocco di 30 minuti dopo 5 tentativi in 10 minuti | US-05 |
| `GET /api/v1/me/keys` | | DS, Doc | Chiavi dell'utente, tutte opache al server | US-09 |
| `POST /api/v1/me/password/start` | | DS, Doc | Parametri Argon2id per la nuova password | US-37 |
| `POST /api/v1/me/password` | | DS, Doc | Cambia la password; la richiesta contiene i due fattori | US-37 |
| `GET /api/v1/school-years` | | DS, Doc | Dal più recente | US-09 |
| `POST /api/v1/school-years` | | DS | Apre l'anno; chiave di epoca nel keystore | US-09 |
| `POST /api/v1/school-years/{school_year_id}/recovery/verify` | | DS | Codice di controllo del foglio | US-10 |
| `GET/POST /api/v1/school-years/{school_year_id}/classes` | | DS, Doc | Classi dell'anno | US-12, US-13 |
| `GET/POST /api/v1/students` | | DS, Doc | Profilo già cifrato dal client; filtri per classe | US-13, US-14 |
| `PUT /api/v1/students/{student_id}` | | DS, Doc | Sostituisce profilo e iscrizioni dell'anno | US-13 |
| `POST /api/v1/students/import` | | DS, Doc | Righe già cifrate, tutto o niente; il file Excel non arriva al server | US-12 |
| `POST /api/v1/audit/verify` | | DS | Catena di hash, firme, continuità di `seq` | US-30 |

### Fetta 2 (implementati)

Dalla fetta 3 un docente con abilitazione attiva può leggere le iniziative a cui
è abilitato e lavorare sulle loro credenziali; senza abilitazione riceve
`404 not_found`. Creazione, modifica, sospensione, riattivazione e avvisi
restano del DS (`403 forbidden` per un docente). All'inizio di ogni richiesta
sotto `/api/v1/initiatives`, `/api/v1/credentials`, `/api/v1/users` e
`/api/v1/consultations` gira il controllo delle scadenze (vedi
[07](07-ciclo-di-vita.md#job-del-ruolo-sistema)).

| Metodo e path | Vincoli | Ruoli | Note | US |
|---|---|---|---|---|
| `GET /api/v1/initiatives`, `POST /api/v1/initiatives` | | DS; `GET` anche Doc | Iniziative dell'anno (un docente vede solo quelle abilitate) con i conteggi delle credenziali; creazione con chiave generata nel client e avvolta per il DS e per il recupero; anno `open` | US-16 |
| `GET /api/v1/initiatives/{initiative_id}`, `PUT /api/v1/initiatives/{initiative_id}` | | DS; `GET` anche Doc | Dettaglio; modifica di testi e scadenza (forzatura oltre il 31/08 con motivo), che accorcia le abilitazioni oltre la nuova scadenza | US-16 |
| `POST /api/v1/initiatives/{initiative_id}/suspend`, `POST /api/v1/initiatives/{initiative_id}/resume` | | DS | Insieme alle credenziali dell'iniziativa | US-18 |
| `GET /api/v1/initiatives/notices`, `POST /api/v1/initiatives/notices/ack` | | DS | Iniziative scadute non ancora viste e in scadenza entro 30 giorni; presa visione; `reviews_due` per le abilitazioni da riesaminare | US-07, US-19 |
| `GET /api/v1/initiatives/{initiative_id}/credentials` | | DS, Doc | Elenco senza pseudonimi né password: non è una consultazione | US-20 |
| `POST /api/v1/initiatives/{initiative_id}/credentials` | | DS, Doc | Pseudonimi e password generati e cifrati nel client; tutto o niente | US-20 |
| `POST /api/v1/initiatives/{initiative_id}/export` | 🔐 📝 | DS, Doc | Causale obbligatoria; righe cifrate, il CSV si compone nel client | US-21 |
| `POST /api/v1/initiatives/{initiative_id}/print` | 🔐 📝 | DS, Doc | Causale «consegna»; ristampa con nota obbligatoria; i tagliandi si compongono nel client | US-22 |
| `POST /api/v1/credentials/{credential_id}/password` | 🔐 📝 | DS, Doc | Nuova password iniziale, cifrata nel client | US-23 |
| `POST /api/v1/credentials/{credential_id}/revoke` | 🔐 | DS, Doc | Motivo obbligatorio | US-24 |
| `POST /api/v1/credentials/{credential_id}/replace` | 🔐 | DS, Doc | Revoca con motivo `replaced` e nuova credenziale, nella stessa transazione | US-25 |

`GET /api/v1/me/keys` restituisce anche le chiavi delle iniziative non
`closed` per cui l'utente ha un'abilitazione; per un docente solo quelle con
abilitazione attiva.

### Fetta 3 (implementati)

| Metodo e path | Vincoli | Ruoli | Note | US |
|---|---|---|---|---|
| `GET /api/v1/users`, `POST /api/v1/users` | | DS | Elenco degli account; invito di un docente o di un DS con codice monouso di 72 ore, mostrato solo nella risposta | US-04 |
| `POST /api/v1/users/{user_id}/invitation` | | DS | Nuovo codice per un utente `invited`; i precedenti non valgono più | US-04 |
| `POST /api/v1/users/{user_id}/reactivation` | 🔐 | DS | Nuovo codice per un docente che ha dimenticato la password | US-38 |
| `PUT /api/v1/users/{user_id}/keys` | | DS | Consegna chiave anagrafica e dell'anno (avvolte) e attestazione della chiave pubblica | US-06 |
| `POST /api/v1/users/{user_id}/revoke` | 🔐 | DS | Motivo obbligatorio; cancella chiavi avvolte, grant, sessioni e codici; definitiva; non su sé stessi | US-08 |
| `GET /api/v1/users/lock-notices`, `POST /api/v1/users/lock-notices/ack` | | DS | Blocchi di account non ancora visti; presa visione | US-28 |
| `GET /api/v1/users/{user_id}/grants` | | DS | Abilitazioni di un utente nell'anno, con nome e stato dell'iniziativa | US-07 |
| `GET /api/v1/students/{student_id}/initiatives` | | DS, Doc | Iniziative dell'anno in cui lo studente ha una credenziale, con il suo stato; un docente vede solo quelle abilitate. Senza pseudonimi: non è una consultazione | US-14, US-27 |
| `GET /api/v1/initiatives/{initiative_id}/grants` | | DS | Abilitazioni con stato `active`, `scheduled`, `ended` | US-07 |
| `PUT /api/v1/initiatives/{initiative_id}/grants/{user_id}` | | DS | Crea o sostituisce: chiave dell'iniziativa avvolta e periodo; non il proprio grant | US-07 |
| `POST /api/v1/initiatives/{initiative_id}/grants/{user_id}/revoke` | 🔐 | DS | Motivo obbligatorio; cancella grant e chiave avvolta | US-08 |
| `POST /api/v1/initiatives/{initiative_id}/grants/review` | | DS | Riesame delle abilitazioni dei docenti | US-07 |
| `POST /api/v1/consultations` | 🔐 📝 | DS, Doc | Ricerca per indice HMAC o per studente; serve l'abilitazione attiva anche al DS; una credenziale alla volta; blocco dopo tentativi negati | US-26, US-27, US-28 |

Le revoche sono rifiutate con `409 last_key_holder` se toglierebbero l'ultima
copia di una chiave (vedi
[03](03-modello-crittografico.md#revocare-e-ruotare-us-08-us-11)). L'account
invitato si attiva con le rotte `activation/*` della fetta 1.

### Fetta 4 (implementati)

| Metodo e path | Vincoli | Ruoli | Note | US |
|---|---|---|---|---|
| `GET /api/v1/backups`, `POST /api/v1/backups` | | DS | Stato e promemoria; backup verificato nella cartella. Il file non passa mai dall'API | US-32 |
| `PUT /api/v1/backups/folder` | | DS | Cartella dei backup; rifiutata se la fissa l'installazione | US-32 |
| `POST /api/v1/backups/cleanup` | 🔐 | DS | Cancella i backup più vecchi dell'ultimo | US-11 |
| `POST /api/v1/restore`, `POST /api/v1/restore/{restore_id}` | 🔓 | — | Solo se non esiste una scuola: file, poi chiavi di epoca | US-33 |
| `POST /api/v1/recovery`, `…/{recovery_id}/prove`, `…/totp`, `…/complete` | 🔓 | — | Prova di possesso della chiave di recupero, poi nuove credenziali o subentro | US-34 |
| `POST /api/v1/school-years/{school_year_id}/recovery/prepare`, `PUT …/recovery` | 🔐 | DS | Nuovo foglio di recupero | US-10, US-34 |
| `GET /api/v1/keys` | | DS | Chiavi che si possono ruotare e rotazioni consigliate | US-08, US-11 |
| `POST /api/v1/keys/registry/snapshot`, `…/rotate` | 🔐 | DS | Istantanea (registrata prima della risposta) e rotazione atomica tra due backup | US-11 |
| `POST /api/v1/keys/initiatives/{initiative_id}/snapshot`, `…/rotate` | 🔐 | DS | Come sopra, per un'iniziativa | US-11 |

### Fetta 5 (implementati)

| Metodo e path | Vincoli | Ruoli | Note | US |
|---|---|---|---|---|
| `GET /api/v1/school-years/{school_year_id}/closing` | | DS | Che cosa distruggerebbe la chiusura | US-35 |
| `POST /api/v1/school-years/{school_year_id}/closing/snapshot`, `POST …/close` | 🔐 | DS | Istantanea delle iniziative da prorogare (registrata prima della risposta) e chiusura irreversibile | US-35 |
| `POST /api/v1/school-years/{school_year_id}/sheet-destroyed` | | DS | Dichiarazione di distruzione del foglio | US-35 |
| `GET /api/v1/deletion-reports`, `GET …/{report_id}/pdf` | | DS | Verbali di cancellazione e di pulizia | US-36, US-15 |
| `GET /api/v1/students/cleanup`, `POST /api/v1/students/cleanup` | 🔐 (POST) | DS | Studenti non associati a iniziative in corso; cancella e ruota la chiave anagrafica tra due backup | US-15 |
| `GET /api/v1/school`, `PUT /api/v1/school` | | DS | Testi comuni ai verbali (RPD/DPO, informativa) | US-17 |
| `GET /api/v1/school/management`, `PUT /api/v1/school/management` | | DS | Chi gestisce Scrinium: la scuola o un partner tecnologico, con i suoi dati ([fetta 8, §2.8](specs/fetta-8.md#28-chi-gestisce-scrinium)) | US-40 |
| `GET /api/v1/initiatives/{initiative_id}/authorization`, `PUT …`, `GET …/authorization-report` | | DS | Dati facoltativi e PDF secondo il modello §15.1 | US-17 |

### Fetta 7 (implementati)

| Metodo e path | Vincoli | Ruoli | Note | US |
|---|---|---|---|---|
| `GET /api/v1/consultations`, `GET /api/v1/audit` | | DS | Elenchi con filtri e pagine; note e valori restano cifrati | US-29 |
| `GET /api/v1/school-years/{school_year_id}/audit-key` | 🔐 | DS | Chiave di audit dell'anno: il browser decifra note e valori | US-29 |
| `POST /api/v1/consultations/export` | 🔐 | DS | PDF §15.2, al massimo 5000 righe; registrato prima della risposta | US-29 |
| `GET /api/v1/audit/integrity-reports`, `POST …`, `GET …/{report_id}/pdf` | | DS | Report di integrità firmati | US-30 |
| `GET /api/v1/audit/anchoring`, `PUT …` | | DS | Stato dell'ancoraggio, attivo o disattivato | US-31 |
| `GET /api/v1/audit/anchors`, `GET …/{anchor_id}/proof` | | DS | Ancore e prova `.ots` da scaricare | US-31 |
| `GET /api/v1/updates`, `PUT …` | | DS | Avviso di nuova versione: stato, novità, attivo o disattivato | US-43 |
| `POST /api/v1/updates/check` | | DS | Controlla adesso se c'è una nuova versione | US-43 |

`POST /api/v1/audit/verify`, dalla fetta 1, ora controlla anche consultazioni e
prove OpenTimestamps.

### Fascicolo e scheda tecnica

| Metodo e path | Vincoli | Ruoli | Note | US |
|---|---|---|---|---|
| `POST /api/v1/initiatives/{initiative_id}/dossier` | | DS | PDF del fascicolo, in qualunque stato dell'iniziativa; scrive l'audit prima di rispondere ([fetta 8, §2](specs/fetta-8.md#24-fascicolo-titolo-fascicolo-delliniziativa-ia)) | US-39 |
| `POST /api/v1/technical-sheet` | | DS | PDF della scheda tecnica della scuola; scrive l'audit prima di rispondere ([fetta 8, §2](specs/fetta-8.md#25-scheda-tecnica-titolo-scheda-tecnica-della-scuola)) | US-40 |

Ogni nuovo endpoint va aggiunto a
`api/allowed_routes.txt` e ad `api/openapi.yaml`.

## Endpoint vietati

Per costruzione Scrinium **non** offre e non deve mai offrire:

- endpoint per sistemi IA o altri sistemi automatici (token API, grant OAuth
  `client_credentials`, `password` o `device_code`, webhook, SCIM,
  sincronizzazioni): l'OP incorporato ammette solo Authorization Code + PKCE
  per il client Scrinium;
- endpoint che restituiscano insieme identità e pseudonimi in chiaro (il
  server non li possiede);
- export dell'intera tabella di transcodifica;
- endpoint di consultazione senza causale;
- endpoint accessibili senza sessione oltre a quelli segnati 🔓 qui sopra
  (`health`, `setup`, `activation`, `/auth/login`, `/auth/callback`,
  `/oidc/*` e, in futuro, `recovery`).

Il test `test/nonrejoin` confronta le rotte registrate con l'elenco approvato.
Con il modello dati completo andrà esteso con test negativi sui contenuti:
nessuna risposta contiene campi in chiaro dell'anagrafica o di `id_ia`; il CSV
verso il Dominio B contiene solo le colonne ammesse.
