# 14 · Collegamenti esterni e standard

Con chi parla Scrinium fuori dal computer della scuola, che cosa esce e come si
disattiva; poi gli standard su cui si basa e dove si usano.

## Collegamenti esterni

Senza Internet l'app funziona: restano ferme solo le funzioni di questa tabella.
Nessun collegamento porta nomi, pseudonimi, note o dati della scuola. Come in
ogni collegamento, chi riceve la richiesta vede l'indirizzo di rete.

| Collegamento | A che cosa serve | Quando | Che cosa esce | Come si disattiva |
|---|---|---|---|---|
| **Calendari OpenTimestamps** (`a.pool.opentimestamps.org`, `b.pool.opentimestamps.org`, `a.pool.eternitywall.com`) | Datano il registro con una prova esterna (US-31) | Una volta al giorno, poi ogni ora finché la prova non è confermata | Un'impronta SHA-256 di 32 byte; per la conferma, un'altra impronta ricavata dalla prova | «Registro» → «Integrità» → «Ancora il registro ogni giorno», oppure `SCRINIUM_OTS_CALENDARS=off` |
| **Explorer Bitcoin** (`blockstream.info`, `mempool.space`) | Danno l'intestazione del blocco con cui si controlla una prova (US-30) | Solo quando il DS preme «Verifica adesso», con l'ancoraggio attivo | Il numero del blocco e il suo hash, che sono pubblici | Come sopra, oppure `SCRINIUM_BITCOIN_EXPLORERS=off` |
| **Sito di Scrinium** (`scrinium.onlitest.it`) | Dice se c'è una versione più recente (US-43) | Una volta al giorno, o quando il DS preme «Controlla adesso» | La richiesta di un file uguale per tutti, senza la versione in uso | «Informazioni» → «Aggiornamenti» → «Avvisami delle nuove versioni», oppure `SCRINIUM_UPDATES_URL=off` |
| **IdP OpenID Connect della scuola** (previsto, facoltativo) | Accesso con l'account d'istituto al posto di quello di Scrinium | A ogni accesso e a ogni conferma dell'identità | La richiesta di accesso; mai la password di Scrinium | È spento: si usa solo con `SCRINIUM_OIDC_ISSUER` ([12](12-autenticazione-oidc.md)) |

I calendari rispondono con prove che indicano un loro sottodominio
(`*.calendar.opentimestamps.org`, `*.calendar.eternitywall.com`,
`*.calendar.catallaxy.com`): la conferma si chiede lì. Un firewall che filtra le
uscite deve ammettere questi domini, i tre qui sopra, i due explorer e il sito di
Scrinium, sulla porta 443. Regole esatte nella
[specifica della fetta 7, §4.2](specs/fetta-7.md#42-il-job).

Una prova si controlla anche **senza explorer**: Scrinium mostra il numero del
blocco e fa scaricare il file `.ots`, da verificare con gli strumenti di
OpenTimestamps o con un proprio nodo Bitcoin.

### Che cosa non si collega

- **Sistemi IA**: nessun collegamento. L'unica uscita verso di loro è il CSV di
  soli pseudonimi, scaricato da una persona
  ([06](06-api.md#endpoint-vietati)).
- **Browser**: la pagina parla solo con Scrinium. La Content Security Policy
  (`default-src 'self'`) blocca il resto; caratteri, icone e WebAssembly sono
  dentro il programma.
- **Statistiche, invio automatico di errori, installazione di aggiornamenti**: assenti.
  Scrinium avvisa di una nuova versione, ma la scarica e la installa una persona
  ([specifica](specs/aggiornamenti.md)).
- **App desktop**: la voce del menu Aiuto apre la pagina del progetto nel browser
  di sistema, solo quando la si sceglie.
- **Link della pagina «Informazioni» e della dashboard**: aprono il sito di Onlitest,
  il codice sorgente o un'email da completare solo con un clic, senza dati presi
  dall'app ([specifica](specs/informazioni.md)).

### Collegamenti sul computer o nella rete della scuola

| Che cosa | Uso |
|---|---|
| Archivio delle chiavi del sistema operativo | Chiavi di epoca e di firma nell'app desktop |
| Cartella dei backup, anche di rete o su un disco esterno | File di backup, con i dati sensibili cifrati |
| App di autenticazione sul telefono | Riceve il segreto TOTP dal QR; non si collega a Scrinium |
| Reverse proxy HTTPS | Solo server d'istituto ([02](02-architettura.md#server-distituto)) |

Sviluppo e rilascio usano altri servizi (GitLab, GitHub, registri dei pacchetti e
delle immagini), che l'app installata non contatta:
[11](11-repository-ci-e-rilascio.md).

## Standard

### Crittografia

| Standard | Riferimento | Dove si usa |
|---|---|---|
| AES-256-GCM | FIPS 197, NIST SP 800-38D | Buste di anagrafica, pseudonimi, password e note; chiavi avvolte; contenuto del registro ([03](03-modello-crittografico.md)) |
| SHA-256 | FIPS 180-4 | Catena del registro, impronte dei documenti e delle ancore |
| HMAC-SHA-256 | RFC 2104 | Indici ciechi, id nel registro, attestazione delle chiavi |
| HKDF-SHA-256 | RFC 5869 | Chiavi derivate: sblocco, accesso, audit, indici |
| Argon2id | RFC 9106 | Derivazione dalla password, nel browser |
| ECDH su P-256 | NIST SP 800-56A, SP 800-186 | Chiavi avvolte per utente e per il recupero |
| Ed25519 | RFC 8032 | Firma di registro, backup e report di integrità |
| Web Cryptography API | W3C | Cifratura nel browser |
| BIP-39, elenco italiano | Bitcoin BIP-39 | Parole del foglio di recupero |
| Unicode NFC | UAX #15 | Password uguali su tastiere e sistemi diversi |

### Accesso

| Standard | Riferimento | Dove si usa |
|---|---|---|
| OpenID Connect Core e Discovery 1.0 | OpenID Foundation | Accesso, conferma dell'identità (`max_age`, `auth_time`), MFA (`amr`) ([12](12-autenticazione-oidc.md)) |
| OAuth 2.0, solo Authorization Code | RFC 6749 | Base di OpenID Connect |
| PKCE, metodo S256 | RFC 7636 | Scambio del codice di accesso |
| Token bearer | RFC 6750 | Sessione, solo nell'intestazione `Authorization` |
| JWT, JWS, JWK (ES256) | RFC 7519, 7515, 7517, 7518 | ID token e chiavi dell'OP incorporato |
| TOTP | RFC 6238 | Secondo fattore |

### Registro e prove

| Standard | Riferimento | Dove si usa |
|---|---|---|
| OpenTimestamps, formato `.ots` versione 1 | [opentimestamps.org](https://opentimestamps.org) | Ancoraggio del registro ([05](05-audit-e-log.md#ancoraggio-con-opentimestamps-us-31)) |
| Intestazione dei blocchi Bitcoin | Protocollo Bitcoin | Verifica delle prove |
| Marca temporale qualificata | Regolamento eIDAS (UE) 910/2014, RFC 3161 | Prevista in fase 2 ([ADR 0005](adr/0005-opentimestamps.md)) |

### Dati, documenti e interfaccia

| Standard | Riferimento | Dove si usa |
|---|---|---|
| OpenAPI 3.1 | [`api/openapi.yaml`](../api/openapi.yaml) | Contratto dell'API |
| HTTP e JSON | RFC 9110, RFC 8259 | API |
| Date e ore | RFC 3339 (profilo di ISO 8601) | API |
| UUID | RFC 9562 | Identificativi interni; **non** gli pseudonimi, che sono 128 bit casuali ([ADR 0004](adr/0004-formato-pseudonimo.md)) |
| Office Open XML (`.xlsx`) | ECMA-376, ISO/IEC 29500 | Import degli studenti |
| CSV | RFC 4180 | Export degli pseudonimi |
| PDF | ISO 32000 | Verbali, registro, report |
| QR Code | ISO/IEC 18004 | Foglio di recupero, attivazione del TOTP |
| WCAG 2.1 AA | W3C, L. 4/2004 | Obiettivo di accessibilità ([09](09-sicurezza-e-conformita.md#accessibilità)) |

### Progetto e rilascio

| Standard | Dove si usa |
|---|---|
| EUPL-1.2 | Licenza |
| `publiccode.yml` 0.x | Scheda per il catalogo del riuso di Developers Italia |
| CycloneDX | Elenco dei componenti (SBOM) di ogni build |
| Versionamento semantico, Keep a Changelog | Versioni e [`CHANGELOG.md`](../CHANGELOG.md) |

Le norme da cui nascono i requisiti sono in [01 · Contesto e requisiti](01-contesto-e-requisiti.md).
