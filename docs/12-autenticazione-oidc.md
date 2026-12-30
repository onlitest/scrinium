# 12 · Autenticazione con OpenID Connect

Scrinium usa **OpenID Connect (OIDC)** come unico protocollo di autenticazione,
anche nella fase 1. Così l'autenticazione si può affidare in seguito a un
Identity Provider esterno (IdP della scuola, Microsoft Entra ID, Google
Workspace, Keycloak di una rete di scuole) cambiando
configurazione, non codice.

Decisioni: [ADR 0007](adr/0007-autenticazione-oidc.md) e, per la sessione e
il login via `fetch`, [ADR 0009](adr/0009-sessione-bearer-e-login-via-fetch.md).
Contratto delle rotte
in [`api/openapi.yaml`](../api/openapi.yaml); regole osservabili nella
[specifica della fetta 1, §3.3–§3.4](specs/fetta-1.md#34-accesso-con-lop-incorporato).

> **Stato:** implementati RP e OP incorporato con login per **username +
> password + TOTP**, lo step-up, l'invito dei docenti e il blocco temporaneo.
> Passkey WebAuthn, IdP esterno, `acr`, MFA locale dopo un IdP esterno e
> rotazione delle chiavi di firma sono previsti e segnati come tali.

## Principi

1. **Scrinium è sempre un Relying Party (RP) OIDC.** Il codice applicativo non
   verifica mai password o secondi fattori: riceve un ID token firmato e ne
   controlla i claim.
2. **Nella fase 1 l'OpenID Provider (OP) è incorporato** nello stesso binario,
   così desktop e server d'istituto funzionano senza servizi esterni.
3. **Autenticazione e sblocco delle chiavi sono separati.** L'IdP dice *chi* è
   l'utente; i dati si decifrano solo con la password dell'utente, nel
   client. Nemmeno chi amministra l'IdP può leggere le identità degli
   studenti (vedi [03](03-modello-crittografico.md)).
4. **Le autorizzazioni restano in Scrinium.** Ruoli (DS, docente) e abilitazioni
   per iniziativa non arrivano dai claim dell'IdP. Un login valido sull'IdP
   **non crea** un utente: serve un account già invitato dal DS. Così il
   personale ATA, anche se ha un account nel dominio della scuola, non entra.
5. **MFA obbligatoria e verificata dall'RP** tramite i claim `amr`/`acr` e
   `auth_time` dell'ID token.

## Componenti

```mermaid
flowchart LR
  subgraph Client["Client (webview o browser)"]
    SPA["SPA Angular"]
  end
  subgraph Bin["Binario Scrinium"]
    RP["RP / BFF<br/>internal/auth"]
    API["API /api/v1"]
    OP["OP incorporato<br/>internal/idp<br/>(fase 1, disattivabile)"]
  end
  EXT["IdP esterno<br/>(fase 2)"]
  SPA -- "Authorization: Bearer" --> API
  API --> RP
  RP -- "Authorization Code + PKCE" --> OP
  RP -. "stessa interfaccia, altro issuer" .-> EXT
```

| Componente | Package | Ruolo |
|---|---|---|
| RP / BFF | `internal/auth` | Client OIDC *confidential* (`client_secret_basic`); gestisce login, callback, verifica dell'ID token, sessione, step-up e logout. I token OIDC restano sul server; la SPA riceve solo un token di sessione opaco. |
| OP incorporato | `internal/idp` | OpenID Provider minimale: discovery, authorize, token, JWKS, end session, più le due rotte di login `/oidc/login/…`. La pagina di login è una pagina della SPA (`/login?auth_request=…`). |
| Trasporto in-process | `internal/inproc` | Con l'OP incorporato l'RP lo chiama **nello stesso processo**, con un `http.RoundTripper` che invoca direttamente l'handler: nessuna connessione di rete, nemmeno su loopback. |
| Libreria | `github.com/zitadel/oidc/v3` | `pkg/op` per l'OP e `pkg/client/rp` per l'RP, implementazione certificata OpenID. |

## Flusso di login (pattern BFF, tutto via `fetch`)

La SPA non vede mai access token o ID token: riceve solo un **token di
sessione opaco**, che invia come `Authorization: Bearer`. Nessun cookie e
nessun token CSRF. Il login si svolge **tutto via `fetch`**, senza navigazioni
né redirect da seguire, così funziona uguale nel browser e nella webview
desktop: lo schema `wails://` non segue i redirect e su macOS non conserva i
cookie ([ADR 0009](adr/0009-sessione-bearer-e-login-via-fetch.md)).

```mermaid
sequenceDiagram
  autonumber
  actor U as Utente
  participant S as SPA
  participant RP as Scrinium RP
  participant OP as OpenID Provider
  U->>S: Apre Scrinium
  S->>RP: POST /auth/login {return_to}
  RP-->>S: 200 {authorize_url} (code, PKCE S256, state, nonce)
  S->>OP: GET authorize_url, Accept: application/json
  OP-->>S: 200 {auth_request_id, login_url}
  S->>S: Router a /login?auth_request=<id>
  U->>S: Username, password, codice TOTP
  S->>OP: POST /oidc/login/<id>/challenge {username}
  OP-->>S: Parametri Argon2id (salt dell'utente)
  S->>S: Argon2id + HKDF → auth_secret, unlock_key
  S->>OP: POST /oidc/login/<id> {username, auth_secret, totp_code}
  OP-->>S: 200 {redirect_to}
  S->>OP: GET redirect_to, Accept: application/json
  OP-->>S: 200 {code, state}
  S->>RP: POST /auth/callback {code, state}
  RP->>OP: POST /oidc/token (code + code_verifier + client secret), in-process
  OP-->>RP: ID token ES256 (sub, amr, auth_time, nonce)
  RP->>RP: Verifica firma, iss, aud, nonce, amr, auth_time
  RP->>RP: Cerca app_user per (issuer, subject), stato active
  RP-->>S: 200 {session_token, expires_at, return_to}
  S->>S: Salva il token, sblocca le chiavi con unlock_key già in memoria
  S->>S: Router a return_to
```

Con l'OP incorporato la password si digita **una sola volta**: vedi
[Password unica con l'OP incorporato](#password-unica-con-lop-incorporato).

Gli endpoint OIDC dell'OP (`authorize`, `authorize/callback`) mantengono il
comportamento standard (302) per le richieste normali; rispondono in JSON solo
se la richiesta porta `Accept: application/json` (`internal/idp/jsonmode.go`).
Così un IdP esterno o un client OIDC qualsiasi li usa come sempre.

### La pagina di login non si ricarica

Tutti i passi sono `fetch` e cambi di rotta di Angular: la pagina non si
ricarica mai. `unlock_key`, derivata pochi istanti prima, resta **in memoria**
e sblocca le chiavi (`KeyringService.unlockWith`) senza ridigitare la
password. Se la pagina si ricarica, il token di sessione resta (vedi sotto),
ma le chiavi sono perse e si passa da `/sblocca`.

Se `POST /auth/callback` fallisce, l'RP risponde `400` con uno dei codici
`invalid_state`, `token_invalid`, `mfa_required`, `unknown_user`,
`access_denied`, registra `auth` / `login_failed` in `audit_log` e non crea
sessioni; la SPA mostra `/login-error?code=<codice>`.

### Sessione

| Aspetto | Regola |
|---|---|
| Token | Casuale da 256 bit, base64url, restituito da `POST /auth/callback` come `session_token` |
| Nel DB | Solo il suo SHA-256 (`user_session.token_hash`) |
| Trasporto | `Authorization: Bearer <session_token>` su ogni richiesta autenticata; mai in URL, log o audit |
| Nella SPA | In memoria e in `sessionStorage` (`scrinium.session`): resta al ricaricamento della scheda, non passa ad altre schede, sparisce alla chiusura. Mai in `localStorage` né in cookie |
| Invio | Un interceptor lo aggiunge solo alle richieste verso la stessa origine. Su `401` lo cancella, richiude le chiavi e riavvia il login |
| Scadenza | **30 minuti** senza richieste o **8 ore** in assoluto. `POST /auth/logout` lo invalida subito sul server |
| Login in corso | `state`, `nonce`, `code_verifier` in memoria nell'RP, indicizzati da `state`: monouso, **10 minuti** |
| Cookie e CSRF | Nessuno: il server non imposta mai `Set-Cookie`. Il browser non allega da solo l'header `Authorization`, quindi non serve protezione CSRF |

Trade-off accettato: il token è leggibile da JavaScript e un XSS potrebbe
rubarlo. È la stessa esposizione delle chiavi sbloccate in memoria; la
mitigazione è la CSP restrittiva (vedi
[09](09-sicurezza-e-conformita.md#intestazioni-http-e-superficie-web)).

## Verifica dell'ID token

| Controllo | Regola |
|---|---|
| Firma | JWKS dell'issuer configurato; l'OP incorporato firma in ES256; mai `none` |
| `iss`, `aud`, `azp` | Uguali all'issuer e al client id configurati |
| `nonce`, `state` | Uguali a quelli della richiesta; monouso |
| `exp`, `iat` | Validi, tolleranza 60 s |
| MFA | `amr` contiene un valore tra quelli configurati come «MFA» (default: `mfa`, `hwk`, `otp`, `swk`); l'OP incorporato emette `["pwd","otp"]`. Il controllo su `acr` è previsto |
| `auth_time` | Presente; salvato nella sessione (serve allo step-up) |
| Utente | Esiste un `app_user` con (`oidc_issuer`, `oidc_subject`) uguali e stato `active`; con l'OP incorporato `oidc_issuer` è il valore fisso `scrinium:embedded` |

Previsto: se un IdP esterno non attesta l'MFA in modo affidabile, Scrinium
potrà chiedere un **secondo fattore proprio** (passkey o TOTP registrati in
Scrinium) dopo il login, con l'opzione `SCRINIUM_OIDC_LOCAL_MFA=true`.

## Step-up per le operazioni sensibili

> Implementato per export, stampa, nuova password, revoca e sostituzione delle
> credenziali (fetta 2), revoca di account e abilitazioni e ricerca (fetta 3)
> ([specifica, §4.2](specs/fetta-2.md#42-step-up)). `acr_values` è previsto.

Le operazioni sensibili richiedono un'autenticazione recente (≤ 15 minuti):

1. l'API risponde `401` con `code = "step_up_required"`; la sessione resta
   valida;
2. la SPA rifà il login con `POST /auth/login {step_up: true}`;
3. l'RP chiede all'OP `max_age=900` e, se configurato, `acr_values`;
4. al ritorno l'RP verifica che `auth_time` sia entro 15 minuti; se il
   callback arriva con il bearer valido dello stesso utente, la vecchia
   sessione viene chiusa e sostituita dalla nuova.

Questo meccanismo è standard OIDC e funziona allo stesso modo con l'OP
incorporato e con un IdP esterno.

## Associazione dell'identità (invito e attivazione)

- Nasce un `app_user` in stato `invited` senza identità OIDC e un codice di
  attivazione monouso valido 72 ore (`activation_code`, solo l'hash): per il
  primo DS in `POST /api/v1/setup`, per gli altri con l'invito del DS
  (`POST /api/v1/users`, US-04), che li attivano dalla pagina `/attiva`. Il DS
  può generare un nuovo codice finché l'utente è `invited`.
- **Attivazione con l'OP incorporato** (US-05), senza passare dal login OIDC:
  1. `POST /api/v1/activation/start` con il codice → parametri Argon2id con un
     salt nuovo;
  2. `POST /api/v1/activation/{activation_id}/totp` → segreto TOTP (QR);
  3. il browser deriva `auth_secret` e `unlock_key`, genera la coppia di chiavi
     e cifra la privata;
  4. `POST /api/v1/activation/{activation_id}/complete` con `username`,
     `auth_secret`, un codice TOTP, chiave pubblica e privata cifrata. Il server
     associa `oidc_issuer` = `scrinium:embedded` (valore fisso, non l'URL: lo
     stesso database si apre da indirizzi diversi) e `oidc_subject` = id
     dell'utente, e porta l'utente a `active`.
- **Riattivazione** (US-38): il docente che ha dimenticato la password torna
  `invited` con un nuovo codice e ripete questi passi. Restano username,
  identità OIDC e abilitazioni; le chiavi vanno riconsegnate. Regole nella
  [specifica della fetta 6, §4](specs/fetta-6.md#4-riattivazione-di-un-docente-us-38).
- Con un IdP esterno (previsto) l'associazione avverrà al primo login OIDC con
  il codice di attivazione.
- Nessun provisioning automatico (*just-in-time*): un `sub` sconosciuto finisce
  su `/login-error?code=unknown_user` e il tentativo va in `audit_log`.
- Cambiare IdP richiede di riassociare gli utenti (nuovo codice di
  attivazione); le chiavi dell'utente non cambiano.

## Password unica con l'OP incorporato

Per non far digitare due segreti, con l'OP incorporato la password viene
divisa nel client in due valori indipendenti:

```
master       = Argon2id(NFC(password), salt_utente, m, t, p)
auth_secret  = HKDF(master, "scrinium/auth")    → inviato all'OP, che ne salva solo un hash
unlock_key   = HKDF(master, "scrinium/unlock")  → mai fuori dal client, decifra la chiave privata
```

Il salt e i parametri arrivano da `POST /oidc/login/<id>/challenge`. Per un
username sconosciuto l'OP restituisce un salt **fittizio deterministico**
(HMAC con una chiave del keystore), indistinguibile da uno vero: la challenge
non rivela quali utenti esistono.

L'OP verifica `auth_secret` come primo fattore senza poter ricavare
`unlock_key`. Con un IdP esterno l'utente si autentica con le credenziali
dell'IdP e digita la password solo per lo sblocco locale.

**Cambio della password** (US-37): il browser apre la chiave privata con la
password attuale e la ricifra con quella nuova, derivata da un salt nuovo. Il
server verifica i due fattori attuali e sostituisce hash, salt e busta in una
transazione. La coppia di chiavi non cambia
([specifica della fetta 6, §3](specs/fetta-6.md#3-cambio-della-password-us-37)).

Opzione da valutare: sblocco con passkey tramite l'estensione WebAuthn `prf`,
dove supportata, al posto della password.

## OP incorporato (fase 1)

- Basato su `zitadel/oidc/v3` (`pkg/op`), con uno storage proprio in
  `internal/idp`. Issuer = `SCRINIUM_PUBLIC_URL` + `/oidc`.
- Endpoint sotto `/oidc/`: `/.well-known/openid-configuration`, `authorize`,
  `authorize/callback`, `token`, `keys` (JWKS), `end_session`, più
  `login/{auth_request_id}/challenge` e `login/{auth_request_id}` per la pagina
  di login. `userinfo` non serve.
- Le richieste di autorizzazione restano in memoria per 10 minuti; l'OP non
  tiene una propria sessione SSO: ogni login chiede di nuovo le credenziali.
- Un solo client registrato: Scrinium stesso, con redirect URI fissa
  (`/auth/callback`). Nessuna registrazione dinamica, nessun grant diverso da
  Authorization Code + PKCE S256: niente `client_credentials`, `password`,
  `device_code`. È coerente con il divieto di accessi macchina-a-macchina.
  Se `SCRINIUM_OIDC_CLIENT_SECRET` è vuoto, il segreto si genera a ogni avvio
  (OP e RP stanno nello stesso processo).
- **Login per username.** Fattori: `auth_secret` (`amr: pwd`) + TOTP
  (`amr: otp`; RFC 6238, SHA-1, 6 cifre, 30 s, finestra ±1 passo, un codice
  già usato non vale di nuovo). Passkey WebAuthn (`hwk`/`swk`) prevista.
- **Blocco:** 5 tentativi falliti per lo stesso username in 10 minuti
  (`login_failure`) portano l'utente a `locked` per 30 minuti; nel frattempo
  `423 account_locked` anche con credenziali corrette, senza prolungare il
  blocco. Le sessioni già aperte restano valide (le chiude invece il blocco per
  ricerche negate). Scaduto il blocco, il primo login riporta l'utente ad
  `active`, azzera i fallimenti e registra `auth` / `account_unlocked`; nessuna
  rotta sblocca a mano. Un utente revocato riceve la stessa risposta di uno
  sconosciuto. Utente sconosciuto, segreto errato e TOTP
  errato danno la stessa risposta `401 invalid_credentials`. Eventi
  `auth` / `login_failed` e `account_locked` in `audit_log`.
- Chiave di firma ES256 generata al primo avvio e conservata nel keystore
  (`oidc/signing`). Rotazione annuale con JWKS a due chiavi prevista.
- L'OP è disattivato automaticamente quando è configurato un issuer esterno.

## Modalità desktop

- **OP incorporato:** tutto avviene nella webview, in-process, senza porte.
- **IdP esterno:** molti IdP (Google, Microsoft) non permettono il login dentro
  una webview incorporata. Si usa il **browser di sistema** con redirect su
  loopback (RFC 8252): l'app apre `127.0.0.1:<porta casuale>` solo per la durata
  del login, riceve il code e chiude la porta. PKCE obbligatorio.

## Configurazione

| Variabile | Default | Note |
|---|---|---|
| `SCRINIUM_PUBLIC_URL` | `http://` + `SCRINIUM_ADDR` | Origine pubblica: issuer dell'OP = `…/oidc`, redirect = `…/auth/callback` |
| `SCRINIUM_OIDC_ISSUER` | *(vuoto)* | Vuoto = OP incorporato; altrimenti URL dell'IdP esterno (previsto) |
| `SCRINIUM_OIDC_CLIENT_ID` | `scrinium` | |
| `SCRINIUM_OIDC_CLIENT_SECRET` | generato a ogni avvio | Obbligatorio con IdP esterno; mai nel repository |
| `SCRINIUM_OIDC_MFA_AMR` | `mfa,hwk,otp,swk` | Valori `amr` accettati come MFA |
| `SCRINIUM_ARGON2_MEMORY_KIB`, `…_ITERATIONS`, `…_PARALLELISM` | `65536`, `3`, `1` | Parametri Argon2id consegnati al client; memoria minima 8192 |
| `SCRINIUM_OIDC_SCOPES` | `openid` | Previsto |
| `SCRINIUM_OIDC_MFA_ACR` | *(vuoto)* | Previsto: valori `acr` accettati come MFA e inviati in `acr_values` |
| `SCRINIUM_OIDC_LOCAL_MFA` | `false` | Previsto: secondo fattore Scrinium dopo il login esterno |

I valori `amr`/`acr` che attestano l'MFA cambiano da IdP a IdP (ad esempio
Entra ID usa `amr: ["pwd","mfa"]`) e vanno verificati per ciascun provider
prima di supportarlo.

## Endpoint

| Endpoint | Chi lo usa | Note |
|---|---|---|
| `POST /auth/login` | SPA | Avvia il flusso: `{return_to?, step_up?}` → `{authorize_url}`; `return_to` è un path della stessa origine |
| `POST /auth/callback` | Pagina di login della SPA | `{code, state}` → `{session_token, expires_at, return_to}` |
| `POST /auth/logout` | SPA (con il bearer) | Chiude la sessione sul server |
| `GET /auth/session` | SPA (con il bearer) | Utente (con `username`), scuola, `auth_time`, `expires_at` |
| `POST /oidc/login/{auth_request_id}/challenge` | Pagina di login della SPA | Parametri Argon2id per lo username |
| `POST /oidc/login/{auth_request_id}` | Pagina di login della SPA | `auth_secret` + TOTP → `{redirect_to}` |
| `/oidc/*` standard | RP (in-process) e SPA via `fetch` con `Accept: application/json` | Solo con OP incorporato; senza quell'intestazione rispondono con i 302 standard |

Sono tutti in `api/allowed_routes.txt`; il contratto è in `api/openapi.yaml`.

## Verso l'SSO

Con questa impostazione:
- l'**SSO con Google Workspace o Microsoft 365** della scuola (fase 2) è un
  cambio di configurazione più la verifica dei claim MFA del provider;
- l'autenticazione con **SPID/CIE** per il personale scolastico passa da un
  proxy OIDC (gli IdP SPID/CIE espongono OIDC o SAML tramite gateway) senza
  modifiche al codice applicativo.
