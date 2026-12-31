# 09 · Sicurezza e conformità

## Threat model (fase 1)

| Attore / scenario | Capacità | Obiettivo da impedire | Contromisura |
|---|---|---|---|
| Personale ATA o altri utenti del PC della segreteria | Accesso al PC e al file del database, account Windows condiviso | Leggere identità o abbinamenti | Cifratura lato client; senza password di DS o docente il file è illeggibile; nessun account ATA; avviso all'installazione |
| Amministratore del server/NAS d'istituto | Accesso root, copia del DB e dei backup | Idem; alterare i log | Il server non ha mai in chiaro le chiavi private degli utenti né le chiavi dati; catena di hash, firme e OpenTimestamps danno evidenza di manomissione |
| Chi controlla il processo server durante l'anno | Lettura del keystore e della memoria del server | Copiare la chiave di epoca per aggirare il crypto-shredding | **Limite accettato** ([ADR 0008](adr/0008-strato-di-epoca-lato-server.md)): lo strato di epoca è applicato dal server, che conosce la chiave finché l'anno è aperto. Da sola non basta a leggere i dati (servono anche la chiave privata di un utente e la sua password); keystore fuori dal DB e dai backup |
| Docente abilitato | Chiavi delle proprie iniziative | Vedere pseudonimi di iniziative altrui | Chiave per iniziativa; indice HMAC; «non trovato» senza rivelare l'esistenza; tentativi negati registrati, blocco al quinto in 10 minuti |
| Docente revocato | Possibile copia della vecchia chiave | Continuare a leggere | Cancellazione di chiavi avvolte, grant e sessioni (US-08); rotazione delle chiavi proposta dopo la revoca (US-11), vedi i limiti dichiarati |
| Amministratore del server che sostituisce la chiave pubblica di un docente | Scrittura sul DB | Farsi consegnare le chiavi dati | Confronto dell'impronta alla prima consegna e attestazione calcolata con la chiave anagrafica (vedi [03](03-modello-crittografico.md#autorizzare-un-docente-us-06-us-07)) |
| Fornitore IA (Dominio B) | Riceve gli pseudonimi | Ricongiungerli alle identità | Nessun canale di ritorno, nessuna API; pseudonimi casuali; CSV controllato |
| Chi trova un vecchio backup | File su chiavetta o NAS dimenticato | Leggere dati di anni cancellati | Chiave di epoca fuori dal backup, distrutta a fine anno |
| Ladro del foglio di recupero | QR e parole | Riaprire i dati | Custodia in cassaforte; foglio distrutto a fine anno; uso tracciato |
| Attaccante di rete (server d'istituto) | LAN della scuola | Intercettare sessioni | HTTPS obbligatorio: il token bearer viaggia solo su HTTPS, mai in URL; nessuna esposizione su Internet |
| Codice di terze parti nella SPA | Esecuzione nel punto in cui i dati sono in chiaro | Esfiltrare identità | CSP restrittiva (`default-src 'self'`, `connect-src 'self'`), nessuna risorsa esterna, dipendenze minime e SBOM |
| XSS nella SPA | Esecuzione di JavaScript nell'origine di Scrinium | Rubare il token di sessione (in memoria e in `sessionStorage`) | **Limite accettato** ([ADR 0009](adr/0009-sessione-bearer-e-login-via-fetch.md)): stessa esposizione delle chiavi sbloccate, già in memoria. CSP restrittiva, nessuno script inline o esterno; token mai in `localStorage`, URL o log; scadenza 30 minuti di inattività o 8 ore; logout che lo invalida sul server |

## Autenticazione

- Protocollo **OpenID Connect** (Authorization Code + PKCE, pattern BFF,
  login tutto via `fetch`), con OpenID Provider incorporato nella fase 1 e
  sostituibile da un IdP esterno:
  vedi [12 · Autenticazione con OpenID Connect](12-autenticazione-oidc.md).
- L'MFA è verificata da Scrinium sui claim `amr`/`acr` dell'ID token; ruoli e
  abilitazioni non dipendono dall'IdP e un account dell'IdP senza invito non
  entra.
- Chi amministra l'IdP può autenticarsi al posto di un utente ma non decifrare
  i dati: lo sblocco delle chiavi richiede la password, solo nel client.
- Password ≥ 14 caratteri con maiuscole, minuscole e numeri, più un indicatore di
  robustezza ([regole](specs/fetta-1.md#regole-della-password)); derivazione Argon2id
  nel client.
- **MFA obbligatoria** prima di qualsiasi altra operazione (fattori dell'OP
  incorporato). La fetta 1 implementa **username + `auth_secret` + TOTP**;
  la passkey arriva subito dopo e il TOTP resta come alternativa:
  - prima scelta: **passkey su smartphone via QR** (WebAuthn cross-device,
    `authenticatorAttachment: "cross-platform"`, hint `hybrid`); richiede il
    Bluetooth sul PC;
  - alternativa: **TOTP** (RFC 6238);
  - Windows Hello disattivato di default, attivabile dalla scuola.
- Blocco di 30 minuti dopo 5 tentativi falliti in 10 minuti, con avviso al DS;
  risposte identiche per utente sconosciuto, segreto errato e TOTP errato. Lo
  stesso blocco scatta dopo 5 ricerche negate (US-28).
- Sessione lato server con token bearer opaco (nel DB solo l'hash), niente
  cookie e niente CSRF: scadenza dopo 30 minuti di inattività o 8 ore; le
  chiavi sbloccate nel client si richiudono dopo 15 minuti senza attività,
  e un dialogo chiede la password senza lasciare la pagina.
- Step-up dopo 15 minuti per le operazioni sensibili (`max_age`, `auth_time`):
  implementato per export, stampa, nuova password, revoca e sostituzione delle
  credenziali, revoca di account e abilitazioni, ricerca
  (`401 step_up_required`, la sessione resta valida); le altre operazioni 🔐 di
  [06](06-api.md#endpoint) lo useranno
  quando arriveranno.
- Da verificare nel prototipo: le passkey nella webview funzionano su Windows
  (WebView2), sono limitate su macOS e assenti su Linux. Dove mancano si usa il
  TOTP, oppure si apre il browser di sistema solo per il passaggio MFA.

## Autorizzazione

- Ruoli DS e docente; nessun ruolo ATA.
- Il docente opera solo sulle iniziative presenti in `initiative_grant` con
  data corrente tra `starts_on` e `ends_on`; per la ricerca l'abilitazione
  serve anche al DS. Controllo **lato server** (accesso alle righe cifrate,
  deciso solo da `internal/grants`) e **lato crittografico** (possesso della
  chiave).

## Backup e ripristino

- Un unico file con il database così com'è: i dati sensibili restano cifrati.
- **Non contiene la chiave di epoca**, che sta solo nel keystore
  (`epoch/<school_year_id>`): senza di essa le chiavi avvolte dell'anno non si
  aprono. Vedi [ADR 0008](adr/0008-strato-di-epoca-lato-server.md).
- Contiene le chiavi dell'applicazione (per esempio quella dei segreti TOTP)
  **sigillate** con una chiave derivata da quella di epoca:
  [ADR 0011](adr/0011-chiavi-applicative-nel-backup.md).
- Automatico una volta al giorno e a richiesta, sempre riletto e verificato. Si
  tengono almeno gli ultimi 10 file e tutti quelli degli ultimi 30 giorni.
- Firma applicativa per rilevarne l'alterazione; il ripristino rifiuta file
  alterati.
- Su un PC nuovo il ripristino chiede la chiave di epoca dal foglio di
  recupero; per un anno già cancellato non esiste più, quindi i dati restano
  illeggibili.
- Il ripristino è possibile solo su un'installazione vuota: sostituire i dati di
  una scuola riporterebbe indietro anche il registro.
- Promemoria se l'ultimo backup ha più di 7 giorni.

## Intestazioni HTTP e superficie web

Implementate in `internal/httpapi/router.go`:

| Intestazione | Valore |
|---|---|
| `Content-Security-Policy` | `default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; …; frame-ancestors 'none'` |
| `X-Frame-Options` | `DENY` |
| `X-Content-Type-Options` | `nosniff` |
| `Referrer-Policy` | `no-referrer` |
| `Cross-Origin-Opener-Policy` | `same-origin` |
| `Permissions-Policy` | webcam solo per la scansione del QR di recupero |

`'wasm-unsafe-eval'` serve ad Argon2id in WebAssembly.

## Accessibilità

Conformità alla L. 4/2004 (WCAG 2.1 AA): Angular CDK per componenti
accessibili, verifica automatica con axe di ogni schermata, in tema chiaro e
scuro, anche in CI ([fetta 8, §3](specs/fetta-8.md#3-accessibilità)); test
manuale con lettore di schermo prima della 1.0.

## Evidenze per la checklist §15.4

| Evidenza | Dove si produce |
|---|---|
| Elenco degli endpoint | `api/allowed_routes.txt` |
| Test negativo di non-ricongiungimento | Job CI `nonrejoin`, artefatto `nonrejoin-report.txt`; lo stesso confronto sull'installazione in uso nel fascicolo e nella scheda tecnica |
| SBOM | Job CI `sbom` (CycloneDX) |
| Build riproducibili | `-trimpath`, versioni fissate, `go.sum`, `package-lock.json` |
| Analisi delle vulnerabilità | `govulncheck`, template GitLab SAST, Secret Detection, Dependency Scanning |
| Divulgazione responsabile | [SECURITY.md](../SECURITY.md) |
| Aggiornamenti firmati | Pipeline di rilascio (vedi [11](11-repository-ci-e-rilascio.md)) |

## Limiti dichiarati

- In locale l'immodificabilità assoluta dei log non è ottenibile contro chi
  amministra il PC: si garantisce l'evidenza di manomissione delle righe. La
  verifica non si accorge se mancano le ultime: servono i report di integrità e le
  prove conservati altrove.
- La protezione dipende dalla robustezza delle password e dalla custodia del
  foglio di recupero.
- Un vecchio backup resta leggibile, per i nomi degli studenti, con la password di
  un utente di allora; per pseudonimi e password dell'anno, con il foglio di
  recupero, finché non viene distrutto. Classi, iniziative e nomi del personale
  non sono cifrati nel database.
- Un PC compromesso da malware mentre un utente è collegato può leggere ciò che
  l'utente vede: è fuori dal perimetro di Scrinium.
- Un docente revocato o non più abilitato che avesse conservato una copia di una
  chiave potrebbe usarla su dati ottenuti per altra via, per esempio un vecchio
  backup. La rotazione (US-11) protegge i dati da quel momento in poi; i backup
  precedenti vanno cancellati, e l'app lo propone. Le copie fatte altrove non
  sono sotto il controllo di Scrinium.
- Chi ha il foglio di recupero può subentrare al DS: è lo scopo del foglio, e
  funziona anche se lo possiede una persona non autorizzata. L'uso dentro Scrinium resta nel
  registro e il DS sostituito non riesce più a entrare.
- Il blocco è temporaneo: dopo 30 minuti i tentativi possono riprendere. Ogni
  tentativo resta registrato e ogni blocco è segnalato al DS.

## Inquadramento privacy

| Aspetto | Desktop e server d'istituto |
|---|---|
| Ruolo degli autori | Non trattano dati; un integratore che installa o assiste diventa responsabile ex art. 28 GDPR |
| Dichiarazione §13 e checklist §15.4 | Nella scheda tecnica: dichiarazione del partner tecnologico, se c'è, altrimenti auto-attestazione della scuola (interpretazione, da confermare con l'RPD) |
| Hosting | PC o server della scuola, in Italia |
