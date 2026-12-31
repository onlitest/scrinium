# 02 · Architettura

Un solo prodotto, più modalità di installazione dallo stesso codice: un
backend Go leggero che serve un'interfaccia web (SPA Angular), con la
**cifratura delle identità fatta nel browser**. Il server conserva solo dati
cifrati, indici HMAC e log: non vede mai nomi o abbinamenti in chiaro.

## Modalità di distribuzione

| Modalità | Per chi | Installazione | Database | Accesso utenti | Fase |
|---|---|---|---|---|---|
| Desktop (postazione singola) | Scuola piccola, nessun server | Installer firmato (NSIS, DMG notarizzato, deb/AppImage); finestra propria | SQLite in un file nella cartella dati dell'utente | Solo da quel PC, account distinti per DS e docenti | 1 |
| Server d'istituto | Scuola con server o NAS in LAN | Immagine Docker o pacchetto per VM | SQLite (PostgreSQL previsto) | Browser dalla rete interna, HTTPS | 1 |

## Componenti

```mermaid
flowchart TB
  subgraph Client["Client (webview Wails o browser)"]
    SPA["SPA Angular"]
    CRY["Modulo crypto<br/>Web Crypto + Argon2id WASM"]
    SPA --- CRY
  end
  subgraph Server["Processo Go (un solo binario)"]
    API["API REST /api/v1<br/>autorizzazioni, archivio cifrato"]
    RP["RP OIDC + OP incorporato<br/>/auth, /oidc"]
    RP --> API
    AUD["Audit<br/>catena di hash, consultation"]
    JOB["Job di ciclo di vita<br/>scadenze, promemoria, ancoraggio"]
    PDF["Generatore documentale<br/>verbali, registro, kit"]
    ST["Store<br/>sqlc + goose"]
    API --> AUD --> ST
    API --> ST
    JOB --> ST
    PDF --> ST
  end
  DB[("SQLite<br/>solo dati cifrati")]
  KS[["Keystore (archivio chiavi del SO<br/>o cartella privata)<br/>chiavi di epoca, firme"]]
  OTS(("OpenTimestamps<br/>solo hash"))
  SPA -- "HTTPS / IPC Wails" --> API
  ST --> DB
  API -. "strato di epoca, chiave di audit" .- KS
  JOB -- "digest giornaliero" --> OTS
  BTC(("Explorer Bitcoin<br/>solo intestazioni di blocco"))
  API -- "verifica delle prove" --> BTC
```

| Componente | Package | Responsabilità |
|---|---|---|
| SPA | `web/` | Unico punto in cui le identità sono in chiaro, dopo la decifratura con le chiavi dell'utente. Import da Excel (letto solo nel browser), stampa, consultazione. |
| Modulo crypto client | `web/src/app/core/crypto/` | Generazione chiavi, wrap/unwrap, cifratura AES-GCM, HMAC, Argon2id, foglio di recupero. Vedi [03](03-modello-crittografico.md). |
| API | `internal/httpapi` + moduli di dominio (`school`, `users`, `years`, `students`, `initiatives`, `credentials`, `grants`, `consultations`) | Router, errori, intestazioni di sicurezza; ogni modulo monta le proprie rotte. Step-up in `internal/stepup`; autorizzazioni per iniziativa in `internal/grants`. |
| Autenticazione (RP OIDC) | `internal/auth` | Relying Party OIDC con pattern BFF: login via `fetch`, callback, verifica ID token e MFA, sessione con token bearer. Vedi [12](12-autenticazione-oidc.md). |
| OpenID Provider incorporato | `internal/idp` | OP minimale della fase 1 (username, password e TOTP; passkey prevista); disattivato con un IdP esterno. |
| Keystore | `internal/keystore` | Segreti fuori dal DB: chiavi di epoca, firma dell'audit e dell'OP. Archivio del SO, cartella privata o memoria. |
| Audit | `internal/audit` | Scrittura append-only con catena di hash e firme; «prima registra, poi restituisci» per le consultazioni, ricerca e tentativi negati (`internal/consultations`). |
| Ciclo di vita dell'anno | `internal/lifecycle` | Chiusura dell'anno, proroga delle iniziative, distruzione delle chiavi (ripresa all'avvio e ogni ora) e verbali. Il controllo delle scadenze delle iniziative è già in `internal/initiatives` (all'avvio e a ogni richiesta su iniziative, credenziali, utenti e ricerche); il promemoria di riesame si calcola in `internal/grants` quando si chiedono gli avvisi. |
| Registro, integrità e ancoraggio | `internal/register`, `internal/integrity`, `internal/anchoring`, `internal/ots` | Elenchi ed export del registro; verifica e report firmati; ancora giornaliera; formato `.ots` e client di calendari ed explorer. |
| Backup e ripristino | `internal/backup`, `internal/restore` | Copia coerente del database firmata e verificata; al ripristino `internal/app` sostituisce il database dietro lo stesso handler, senza riavvio. |
| Recupero e rotazione | `internal/recovery`, `internal/rotation` | Accesso con il foglio di recupero; sostituzione atomica delle chiavi tra due backup. |
| Generatore documentale | `internal/docs` | PDF generati in memoria, identici in tutte le modalità: verbali di autorizzazione, di cancellazione e di pulizia, registro delle consultazioni, report di integrità, kit di conformità. |
| Documenti di conformità | `internal/compliance`, `api` | Fascicolo dell'iniziativa (All. §6, §15.3, §15.5) e scheda tecnica della scuola (§13, §15.4), compilati con lo stato dell'installazione; il pacchetto `api` incorpora l'elenco delle rotte approvate e lo confronta con quelle esposte |
| Store | `internal/store` | Apertura DB, migrazioni goose incorporate, query sqlc. |
| Wiring | `internal/app` | Condiviso da `cmd/scrinium-server` e `desktop/`. |

### Desktop: niente porte in ascolto

La finestra dell'app desktop si apre ingrandita su tutto lo schermo; restano
visibili la barra dei menu o delle applicazioni e i pulsanti della finestra.

Nell'app Wails la webview chiama l'handler HTTP Go **in-process** tramite
l'asset server di Wails: nessuna porta TCP aperta sul PC, quindi nessun altro
utente o processo della macchina può raggiungere l'API. Il database sta nella
cartella dati dell'utente (`os.UserConfigDir()/Scrinium`), non in quella del
programma.

### Server d'istituto

Il binario `scrinium-server` ascolta su `SCRINIUM_ADDR` e va esposto **solo in
LAN e dietro HTTPS** (reverse proxy con certificato interno). Mai su Internet.

Dietro un proxy ogni connessione arriva dall'indirizzo del proxy, e il Registro
salverebbe quello. Per salvare l'indirizzo di chi consulta:

1. impostare `SCRINIUM_TRUSTED_PROXIES` con l'indirizzo del proxy come lo vede
   Scrinium, cioè quello che compare come dispositivo nel Registro. Con il proxy
   sull'host e Scrinium in Docker è di solito il gateway della rete Docker, non
   `127.0.0.1`;
2. configurare il proxy perché aggiunga a `X-Forwarded-For` l'indirizzo di chi
   si collega (in nginx
   `proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;`).

Elencare **solo i proxy**, mai l'intera LAN: chi si collega da un indirizzo
fidato può dichiarare nel Registro l'indirizzo che vuole. Con più proxy in
catena vanno elencati tutti; se è fidato ogni indirizzo dell'elenco, vale il più
lontano. Un valore non valido o una rete `/0` impedisce l'avvio. Le righe già
scritte non cambiano.

L'indirizzo serve solo al Registro: il blocco dopo troppi tentativi, di accesso o
di ricerca, conta per utente e non per indirizzo.

## Configurazione

| Variabile | Default | Note |
|---|---|---|
| `SCRINIUM_ADDR` | `127.0.0.1:8080` | Solo server d'istituto; nell'immagine Docker `0.0.0.0:8080` |
| `SCRINIUM_DB_DRIVER` | `sqlite` | Per ora solo `sqlite`: `postgres` è accettato dalla configurazione ma migrazioni e query della fetta 1 sono solo SQLite |
| `SCRINIUM_DB_DSN` | `<data dir>/scrinium.db` | |
| `SCRINIUM_DATA_DIR` | `os.UserConfigDir()/Scrinium` | Nell'immagine Docker `/data` |
| `SCRINIUM_PUBLIC_URL` | `http://` + `SCRINIUM_ADDR` | Origine pubblica (issuer OIDC, redirect URI) |
| `SCRINIUM_TRUSTED_PROXIES` | — | Solo server d'istituto: indirizzi IP o reti CIDR dei reverse proxy di cui si accetta `X-Forwarded-For`, separati da virgole. Vuoto = intestazione ignorata. Vedi [Server d'istituto](#server-distituto) |
| `SCRINIUM_KEYSTORE` | `os` in desktop, `file` in server | `os`, `file` (`<data dir>/keystore`, permessi 0600) o `memory` |
| `SCRINIUM_BACKUP_DIR` | — | Cartella dei backup, che deve già esistere. In server è l'unico modo per attivarli; in desktop, se manca, la sceglie il DS |
| `SCRINIUM_OTS_CALENDARS` | tre calendari pubblici | Calendari OpenTimestamps, separati da virgole; `off` = ancoraggio non disponibile |
| `SCRINIUM_BITCOIN_EXPLORERS` | `https://blockstream.info/api`, `https://mempool.space/api` | Explorer per verificare le prove, in ordine; `off` = nessuna richiesta |
| `SCRINIUM_UPDATES_URL` | `https://scrinium.onlitest.it/updates.json` | File con le versioni di Scrinium, per avvisare il DS; `off` = nessun controllo |

I collegamenti verso l'esterno sono descritti in
[14 · Collegamenti esterni e standard](14-collegamenti-e-standard.md).

Variabili OIDC e Argon2id in [12](12-autenticazione-oidc.md#configurazione).

## Flusso tipico di un anno scolastico

```mermaid
sequenceDiagram
  autonumber
  actor DS
  actor Doc as Docente
  participant S as Scrinium
  participant IA as Piattaforma IA
  DS->>S: Apre l'anno e invita i docenti
  Doc->>S: Attiva l'account con il codice ricevuto
  DS->>S: Verifica l'impronta e consegna le chiavi
  DS->>S: Crea l'iniziativa e abilita i docenti
  Doc->>S: Importa studenti e classi (modello Excel)
  Doc->>S: Genera gli pseudonimi per l'iniziativa
  Doc->>S: Scarica il CSV di soli pseudonimi (causale, consultation)
  Doc->>IA: Carica il CSV (azione umana, fuori da Scrinium)
  Doc->>S: Stampa i fogli di consegna (consultation)
  Doc->>S: Consulta uno pseudonimo con causale (durante l'anno)
  DS->>S: Chiude l'anno: crypto-shredding e verbale
```

## Regola architetturale: nessun canale verso il Dominio B

- Nessun endpoint pubblico o macchina-a-macchina; nessun webhook, nessun job
  di sincronizzazione, nessuna integrazione con piattaforme IA.
- L'unica uscita è un **file CSV** con soli pseudonimi (ed eventuale password
  iniziale), scaricato da una persona autenticata con causale (US-21).
- Le rotte esposte sono elencate in `api/allowed_routes.txt`; il test
  fallisce se ne compare una non approvata. Il programma
  contiene l'elenco e ripete il confronto quando genera il fascicolo e la scheda
  tecnica (§15.3, §15.4).

## Scuola e database

- Tabella `school` e colonna `school_id` in ogni tabella: ogni installazione
  gestisce una sola scuola ([ADR 0006](adr/0006-predisposizione-multi-tenant.md)).
- PostgreSQL non è ancora supportato: le migrazioni e le query sono scritte per
  SQLite. Andranno rese portabili o affiancate da una seconda configurazione
  sqlc ([ADR 0003](adr/0003-sqlite-postgresql-sqlc-goose.md)).
