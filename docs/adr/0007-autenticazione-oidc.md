# ADR 0007 · Autenticazione con OpenID Connect

- **Stato:** accettato
- **Data:** 2026-12-20

## Contesto
La fase 1 gira in locale senza servizi esterni, ma in prospettiva
l'autenticazione potrebbe essere affidata a un Identity Provider esterno: SSO
con Google Workspace o Microsoft 365 della scuola, IdP centrale nel SaaS,
SPID/CIE tramite gateway. Un'autenticazione proprietaria andrebbe riscritta.

Vincoli: MFA obbligatoria (All. §10, §15.4), step-up dopo 15 minuti per le
operazioni sensibili, nessun accesso del personale ATA, nessun accesso
macchina-a-macchina, cifratura lato client delle identità.

## Decisione
- Scrinium è sempre un **Relying Party OIDC** (Authorization Code + PKCE,
  pattern BFF: token sul server, cookie di sessione alla SPA).
- Nella fase 1 l'**OpenID Provider è incorporato** nel binario (`internal/idp`),
  con password + passkey/TOTP; si disattiva configurando un issuer esterno.
- MFA verificata dall'RP con `amr`/`acr`; step-up con `max_age` e `auth_time`.
- Ruoli e abilitazioni restano in Scrinium; nessun provisioning automatico,
  utenti associati all'IdP con `(issuer, sub)` tramite invito.
- Sblocco delle chiavi separato dall'autenticazione: con l'OP incorporato la
  password è divisa nel client in `auth_secret` (per l'OP) e `unlock_key`
  (mai fuori dal client).
- Libreria candidata: `github.com/zitadel/oidc/v3` (OP e RP, certificata).

Dettagli in [12 · Autenticazione con OpenID Connect](../12-autenticazione-oidc.md).

## Alternative considerate
- **Autenticazione proprietaria** (login + MFA nell'API): più semplice oggi,
  da riscrivere per l'SSO.
- **Keycloak o altro IdP separato anche in locale:** troppo pesante per la
  modalità desktop e per i server delle scuole.
- **SAML:** più diffuso in alcuni contesti PA, ma più complesso; si può
  coprire con un gateway SAML→OIDC.
- **Ruoli dai claim dell'IdP:** ridurrebbe l'amministrazione, ma farebbe
  dipendere chi accede alla tabella da chi amministra l'IdP (dove possono
  esserci account ATA).

## Conseguenze
- Più componenti nella fase 1 (OP minimale), ma un solo percorso di codice per
  tutte le modalità.
- Chi amministra l'IdP può autenticarsi al posto di un utente, ma non può
  decifrare i dati senza la sua password: va scritto nella scheda tecnica della scuola.
- Per ogni IdP esterno vanno verificati i claim che attestano l'MFA.
- In desktop con IdP esterno serve il browser di sistema con redirect su
  loopback (RFC 8252).
