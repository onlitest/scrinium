# ADR 0009 · Sessione con token bearer e login via `fetch`

- **Stato:** accettato
- **Data:** 2026-12-20
- **Modifica:** [ADR 0007](0007-autenticazione-oidc.md), solo la parte
  «cookie di sessione alla SPA». Il resto dell'ADR 0007 resta valido.

## Contesto
L'[ADR 0007](0007-autenticazione-oidc.md) prevede il pattern BFF con un
cookie di sessione `HttpOnly` alla SPA, protetto da CSRF double-submit. Il
login seguiva una catena di redirect (`/auth/login` → `/oidc/authorize` →
`/login` → `/auth/callback`).

Nell'app desktop la webview di Wails serve le pagine con uno schema
personalizzato (`wails://`):
- non segue i redirect: una risposta 302 resta una pagina «Found»;
- su macOS non conserva i cookie.

Il login e la sessione usavano entrambi, quindi nella webview non
funzionavano. Il browser e la webview devono avere un solo percorso di codice.

## Decisione
- **Nessun cookie e nessun token CSRF.** Il server non imposta mai
  `Set-Cookie`.
- **Sessione con un token bearer opaco:** 256 bit casuali in base64url,
  restituito da `POST /auth/callback` come `session_token`. Nel DB
  (`user_session`) solo il suo SHA-256. Ogni richiesta autenticata porta
  `Authorization: Bearer <token>`. Il token non compare mai in log, URL o
  audit.
- **La SPA tiene il token in memoria e in `sessionStorage`** con la chiave
  `scrinium.session`: sopravvive al ricaricamento della scheda, non è
  condiviso tra schede, sparisce alla chiusura. Mai in `localStorage` né in
  cookie. Un interceptor lo aggiunge solo alle richieste verso la stessa
  origine.
- **Login tutto via `fetch`**, senza navigazioni né redirect da seguire:
  1. `POST /auth/login` → `{authorize_url}`;
  2. `GET <authorize_url>` con `Accept: application/json` →
     `{auth_request_id, login_url}`;
  3. challenge e login su `/oidc/login/<id>` → `{redirect_to}`;
  4. `GET <redirect_to>` con `Accept: application/json` → `{code, state}`;
  5. `POST /auth/callback` `{code, state}` → `{session_token, expires_at,
     return_to}`.
- Gli endpoint OIDC dell'OP restano **standard** (302) per le richieste
  normali; rispondono in JSON solo con `Accept: application/json`.
- `state` è monouso e vale **10 minuti**, come la richiesta di
  autorizzazione nell'OP.
- I token OIDC (ID token, access token) restano sul server, come prima.

Dettagli in [12 · Autenticazione con OpenID Connect](../12-autenticazione-oidc.md)
e nella [specifica della fetta 1, §3.4](../specs/fetta-1.md#34-accesso-con-lop-incorporato).

## Alternative considerate
- **Cookie nel browser, header solo in desktop:** due percorsi di codice e
  due modelli di minaccia da mantenere e testare.
- **Login OIDC nel browser di sistema anche con l'OP incorporato:** funziona,
  ma l'utente esce dall'app per digitare la password, e `unlock_key` non
  arriva alla webview: andrebbe ridigitata.
- **Servire la webview da `http://127.0.0.1`:** cookie e redirect
  funzionerebbero, ma servirebbe una porta in ascolto sul PC, che la modalità
  desktop esclude.
- **Token in `localStorage`:** sopravvive alla chiusura e si condivide tra
  schede; più esposto senza vantaggi.

## Conseguenze
- **Un solo percorso** per browser e webview desktop, senza porte aperte.
- **Niente CSRF per costruzione:** il browser non allega da solo l'header
  `Authorization`, quindi una pagina terza non può usare la sessione.
- **Trade-off accettato:** il token è leggibile da JavaScript, quindi un XSS
  può rubarlo. È la stessa esposizione delle chiavi sbloccate, che stanno già
  in memoria nella SPA: chi esegue codice nella SPA legge comunque i dati in
  chiaro. La mitigazione è la stessa: CSP restrittiva (`default-src 'self'`,
  `connect-src 'self'`, nessuno script inline o esterno), dipendenze minime.
  Il token scade dopo 30 minuti di inattività o 8 ore e il logout lo
  invalida sul server.
- La riga del [threat model](../09-sicurezza-e-conformita.md#threat-model-fase-1)
  sull'attaccante di rete passa da «cookie `Secure`» a «token bearer solo su
  HTTPS».
- Con un IdP esterno in desktop resta valido quanto previsto dall'ADR 0007:
  browser di sistema con redirect su loopback (RFC 8252).
