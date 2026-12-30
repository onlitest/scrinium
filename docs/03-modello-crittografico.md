# 03 · Modello crittografico

La cifratura avviene **nel client** con Web Crypto API, così la stessa logica
vale in tutte le modalità e chi gestisce il server o il PC non legge le
identità. Nessuna crittografia fatta in casa: solo primitive standard.
Il codice sta in `web/src/app/core/crypto` (funzioni pure, senza Angular);
interfacce e formati sono fissati nella
[specifica della fetta 1, §4–§5](specs/fetta-1.md#5-crittografia-nel-client-websrcappcorecrypto).
Unica eccezione voluta: lo **strato di epoca** lo applica il server
([ADR 0008](adr/0008-strato-di-epoca-lato-server.md)).

## Primitive

| Uso | Primitiva | Implementazione |
|---|---|---|
| Cifratura dati (buste) | AES-256-GCM, nonce casuale 96 bit | Web Crypto `AES-GCM`; Go `crypto/aes` per lo strato di epoca |
| Coppie di chiavi utente e di recupero | ECDH P-256 + HKDF-SHA-256 → chiave di wrap AES-GCM (ECIES) | `@noble/curves` (P-256), Web Crypto `HKDF` |
| Derivazione da password | Argon2id (default m = 64 MiB, t = 3, p = 1, configurabili; da tarare sui PC delle segreterie) | `hash-wasm` (WebAssembly) |
| Parole del foglio di recupero | BIP-39, lista italiana | `@scure/bip39` |
| Indici ciechi | HMAC-SHA-256 | Web Crypto `HMAC` |
| ID e contenuti nei log | HMAC-SHA-256, AES-256-GCM con la chiave di audit | Go, lato server |
| Catena dei log | SHA-256 | Go `crypto/sha256` |
| Firma applicativa dei log e dei backup | Ed25519 | Go `crypto/ed25519` |
| Casualità | CSPRNG | `crypto.getRandomValues` / Go `crypto/rand` |

## Gerarchia delle chiavi

```mermaid
flowchart TB
  PP["Password utente<br/>(≥ 14 caratteri)"] -- "Argon2id + HKDF" --> KEK["unlock_key"]
  PP -- "Argon2id + HKDF" --> AUTH["auth_secret<br/>(solo all'OP incorporato)"]
  KEK -- cifra --> UPRIV["Chiave privata utente<br/>(ECDH P-256)"]
  UPUB["Chiave pubblica utente"]

  REC["Coppia di recupero dell'anno<br/>privata solo su carta"]
  EPO["Chiave di epoca dell'anno<br/>solo keystore + carta"]

  ANA["Chiave anagrafica<br/>(AES-256, non legata all'anno)"]
  ANNO["Chiave dell'anno<br/>(AES-256)"]
  INI["Chiave dell'iniziativa<br/>(AES-256)"]
  HM["Chiave di audit dell'anno<br/>(HKDF dalla chiave di epoca)"]

  ANA -- "avvolta per" --> UPUB
  ANNO -- "avvolta per" --> UPUB
  INI -- "avvolta per DS e docenti abilitati" --> UPUB
  ANA & ANNO & INI -- "avvolte anche per" --> REC
  EPO -- "strato esterno (lato server) sulle chiavi avvolte dell'anno" --> ANNO
  EPO -- "HKDF scrinium/audit" --> HM

  ANA -. cifra .-> STU["student.encrypted_profile"]
  ANA -. HMAC .-> LKP["student.lookup_hmac"]
  INI -. cifra .-> CRE["credential: ai_id, initial_password"]
  INI -. HMAC .-> IDX["credential.ai_id_index"]
  HM -. "cifra e HMAC" .-> AUD["audit_log: before/after_data, record_hmac"]
  HM -. HMAC .-> CON["consultation_credential"]
```

| Chiave | Tipo | Ambito | Dove sta | Chi la possiede | Distrutta |
|---|---|---|---|---|---|
| Privata utente | ECDH P-256 | Utente | DB, cifrata con `unlock_key` derivata dalla password | Solo l'utente | Non cancellata: alla revoca si cancellano le chiavi avvolte per l'utente |
| Pubblica utente | ECDH P-256 | Utente | DB in chiaro | — | — |
| Anagrafica | AES-256 | Scuola | DB: `user_registry_key` (per utente, senza strato di epoca) e `school_year.wrapped_registry_key_recovery` (per il recupero, con strato di epoca) | DS e docenti a cui è stata consegnata | A ogni pulizia studenti (rotazione) |
| Anno | AES-256 | Anno scolastico | DB: `user_year_key`, `school_year.wrapped_year_key_recovery`, sempre con strato di epoca | DS e docenti a cui è stata consegnata | Chiusura dell'anno |
| Iniziativa | AES-256 | Iniziativa | `initiative_grant.wrapped_key`, `initiative.wrapped_key_recovery` | DS e docenti abilitati | Chiusura dell'anno; rotazione dopo una revoca |
| Audit | AES-256 / HMAC-SHA-256 | Anno | Derivata: `HKDF-SHA-256(epoch_key, "scrinium/audit")`, mai salvata | Il server, finché esiste la chiave di epoca | Con la chiave di epoca |
| Recupero | ECDH P-256 | Anno | Pubblica nel DB; privata **solo su carta** (QR + 24 parole BIP-39) | Cassaforte della scuola | Chiusura dell'anno (triturazione del foglio) |
| Epoca | AES-256 | Anno | Keystore (`epoch/<school_year_id>`: archivio chiavi del SO in desktop, cartella privata `0600` nel server) + foglio di recupero; **mai nel DB né nei backup** | Il PC/server dell'istituto | Chiusura dell'anno |

### Password: autenticazione e sblocco separati

Dalla password il client deriva due valori indipendenti con Argon2id e HKDF:
`auth_secret`, che l'OpenID Provider incorporato verifica come primo fattore
(ne conserva solo un hash), e `unlock_key`, che non lascia mai il client e
decifra la chiave privata. Con un IdP esterno si usa solo `unlock_key`.
Vedi [12](12-autenticazione-oidc.md#password-unica-con-lop-incorporato).

### Wrap a due strati e chiave di epoca

Le chiavi private degli utenti sopravvivono all'anno; un vecchio backup
contiene le chiavi dati dell'anno avvolte per loro. Per impedire che un
backup permetta di riaprirle dopo la cancellazione, ogni chiave avvolta
**legata all'anno** è cifrata **anche** con la chiave di epoca dell'anno:

```
interno  = ECIES(pub_destinatario, chiave_dati)          ← client
salvato  = seal(epoch_key, interno)                       ← server
           key_id = i 16 byte dell'UUID dell'anno
```

- «Epoca» (*epoch*) è il periodo in cui vale una chiave, qui l'anno scolastico.
  Nell'interfaccia e sul foglio di recupero si chiama **«Chiave dei backup»**.
- Il client genera la chiave di epoca all'apertura dell'anno e la invia una
  volta; il server la tiene **solo nel keystore** (`epoch/<school_year_id>`)
  e applica lo strato prima di salvare.
- `GET /api/v1/me/keys` toglie lo strato e restituisce lo strato interno.
- La chiave anagrafica avvolta per gli utenti non è legata all'anno e non ha
  strato di epoca; quella per il recupero sì.
- Dalla chiave di epoca il server deriva anche la **chiave di audit**
  dell'anno.

Distruggere la chiave di epoca rende inutili tutti i backup di quell'anno,
anche le copie dimenticate su chiavette o NAS. I backup contengono
anche le chiavi dell'applicazione, sigillate con una chiave derivata da quella
di epoca ([ADR 0011](adr/0011-chiavi-applicative-nel-backup.md)). Il prezzo è che il server
conosce la chiave di epoca finché l'anno è aperto: decisione e conseguenze in
[ADR 0008](adr/0008-strato-di-epoca-lato-server.md).

## Operazioni

### Autorizzare un docente (US-06, US-07)
Il browser del DS scarta (unwrap) le chiavi e le riavvolge per la chiave
pubblica del docente: prima la chiave anagrafica e quella dell'anno (consegna,
US-06), poi quella di ogni iniziativa a cui lo abilita (US-07). La consegna
della chiave dell'anno si ripete quando si apre un nuovo anno.

La chiave pubblica arriva dal server, quindi va verificata:

- **Impronta**: i primi 100 bit di
  `SHA-256("scrinium/public-key" ‖ chiave_pubblica)`, in base32 Crockford,
  20 caratteri in 5 gruppi di 4. Il docente la vede calcolata **dalla sua
  chiave privata**; il DS la confronta una volta, alla prima consegna.
- **Attestazione**: `HMAC-SHA-256(HKDF(chiave_anagrafica,
  "scrinium/key-attestation"), id_utente ‖ chiave_pubblica)`, salvata in
  `app_user.key_attestation`. Ricorda la verifica; il server non ha la chiave
  anagrafica e non può falsificarla. Prima di avvolgere un'altra chiave per
  quell'utente il client del DS la controlla: se manca o non torna, richiede
  il confronto.

### Revocare e ruotare (US-08, US-11)
1. Si cancellano subito le copie avvolte per l'utente revocato (implementato).
2. Il browser del DS riceve un'istantanea dei record cifrati, genera una nuova
   chiave, li ricifra e la avvolge per ogni utente ancora autorizzato e per il
   recupero ([specifica della fetta 4, §6](specs/fetta-4.md#6-rotazione-us-11-solo-ds)).
   La revoca lascia un avviso che propone la rotazione.
3. L'operazione è **atomica** (una transazione): se si interrompe resta valida
   la chiave precedente. Se nel frattempo i dati sono cambiati è rifiutata.
4. Si fa un **backup verificato prima e uno dopo** (US-32): non c'è mai un
   momento senza backup utilizzabile. Senza cartella dei backup non parte.
5. Le altre sessioni della scuola si chiudono, perché hanno in memoria la
   chiave vecchia.

I backup precedenti si aprono ancora con la vecchia chiave: dopo la rotazione
l'app propone di cancellarli.

**Ultima copia di una chiave.** Una revoca (dell'account o di
un'abilitazione) è rifiutata se toglierebbe l'ultima copia utilizzabile di una
chiave: deve restarne una a un altro DS `active` o `locked`. I docenti non
contano, perché non possono consegnare chiavi a nessuno. Regole esatte nella
[specifica della fetta 3, §4.2 e §4.4](specs/fetta-3.md#42-utenti-solo-ds).

Gli altri utenti continuano a entrare con la propria password senza fare
nulla.

### Pulizia degli studenti (US-15)
È una rotazione della chiave anagrafica in cui passano alla nuova chiave solo
gli studenti che restano; gli altri si cancellano nella stessa transazione.
Prima si esegue un backup verificato nella destinazione configurata; se non è
disponibile la pulizia non parte.

I backup precedenti si aprono ancora con la vecchia chiave e contengono i
nomi cancellati: l'app propone di cancellarli e spiega che finché esistono la
cancellazione non è completa. Non può raggiungere le copie fatte altrove.

### Recupero dell'accesso (US-10, US-34)
- All'apertura dell'anno il browser genera la coppia di recupero; la privata si
  stampa come **QR** (correzione d'errore H) e come **24 parole BIP-39 in
  italiano**, insieme alla chiave di epoca (altre 24 parole) e a un codice di
  controllo di 8 caratteri. L'app non la salva mai.
- Il DS verifica la stampa digitando il codice di controllo (fetta 1;
  `POST /api/v1/school-years/{school_year_id}/recovery/verify`). Il server
  conserva solo `SHA-256` del codice canonico. La scansione del QR con webcam o
  telefono è prevista.
- Per recuperare si inseriscono le 24 parole: il browser ricava la chiave
  privata e la **dimostra** aprendo un valore casuale avvolto dal server; la
  chiave non viene mai inviata. Poi l'utente sceglie nuova password, nuovo
  TOTP e nuova coppia di chiavi, e il browser riavvolge per lui le chiavi dati.
- Due casi distinti: il DS che ha perso le credenziali **recupera il proprio
  account**; un nuovo DS **prende il posto** del precedente, che è revocato
  subito. Operazione in `audit_log`.
- Dopo l'uso il foglio va sostituito: il DS ne stampa uno nuovo, con una nuova
  chiave di recupero e la stessa chiave di epoca. Il vecchio non vale più per
  il recupero. Regole nella
  [specifica della fetta 4, §5](specs/fetta-4.md#5-recupero-dellaccesso-us-34).
- Il foglio serve ai DS. Un docente che ha dimenticato la password si
  **riattiva** con un nuovo codice: crea una nuova coppia di chiavi e il DS gli
  riavvolge le chiavi dati (US-38).
- Il cambio della password non tocca i backup già fatti: la chiave privata che
  contengono si apre ancora con quella precedente (US-37).
- Senza recupero, la perdita della password rende i dati illeggibili: esito
  accettabile, perché vanno comunque distrutti a fine anno.

### Crypto-shredding a fine anno (US-35)
Si distruggono le chiavi avvolte dell'anno e delle iniziative, la chiave di
epoca (una voce del keystore: con essa sparisce anche la chiave di audit) e la
chiave di recupero (triturazione del foglio); si cancellano fisicamente i
record di `credential` dell'anno e si genera il verbale.

L'ordine rende la chiusura ripetibile dopo un crash: una transazione cancella i
dati e svuota le chiavi avvolte (anno `closed`), poi si pulisce il file del
database e si distrugge la chiave di epoca (anno `shredded`). Se il secondo
passo non riesce si ripete all'avvio e ogni ora.

Un'iniziativa che continua dopo l'anno passa nel nuovo con una **nuova chiave**:
il browser ricifra le credenziali, oppure ne genera di nuove, e avvolge la
chiave per i possessori e per il foglio del nuovo anno. Distrutto il vecchio,
nulla del nuovo anno dipende da esso. Regole nella
[specifica della fetta 5](specs/fetta-5.md#3-chiusura-dellanno-us-35-solo-ds).

## Pseudonimi

- **128 bit** da CSPRNG; nessuna derivazione da dati personali; controllo di
  unicità (`ai_id_index` UNIQUE).
- Formato di visualizzazione, scelto per iniziativa: 32 cifre esadecimali in
  gruppi 8-4-4-4-12 (es. `3f9c2a71-0b4e-8d15-c6a2-71e9f04b3d58`),
  base32 Crockford a 26 caratteri in gruppi 5-5-5-5-6 oppure 8 gruppi di
  5 lettere pronunciabili (47 caratteri con i trattini), con un prefisso e un suffisso facoltativi (nessuno dei due è fisso).
- **Non è un UUID RFC 9562**: tutti i 128 bit sono casuali (nessun bit di
  versione o variante). Il software non deve validarlo come UUID.
- Diversi per anno e per iniziativa: uno studente ha al più una credenziale
  attiva per iniziativa; una credenziale revocata non si riattiva.

Vedi [ADR 0004](adr/0004-formato-pseudonimo.md).

## Password iniziali

- 12 simboli da un alfabeto di 46 senza caratteri ambigui (niente `0/O`,
  `1/l/I`, né minuscole che sembrano maiuscole), con almeno una maiuscola, una
  minuscola e una cifra: circa 66 bit, oltre i 60 richiesti. Mostrata in
  gruppi di 4 (es. `Kq7M 4RtX hB9e`), senza separatori nella password vera.
- Cifrate con la chiave dell'iniziativa; la rigenerazione sostituisce la
  vecchia, che non resta salvata (US-23).

## Indice cieco per la ricerca

`ai_id_index = HMAC-SHA-256(HKDF(chiave_iniziativa, "scrinium/ai-id"), ai_id)`. Permette al server di
trovare la riga senza conoscere lo pseudonimo; chi non ha la chiave
dell'iniziativa non può calcolarlo, quindi un docente non trova pseudonimi di
iniziative altrui (risposta «non trovato», US-26). Il client calcola un indice
per ogni iniziativa attiva di cui ha la chiave e per cui il testo inserito ha un
formato valido; lo pseudonimo non lascia il browser.

## Indice cieco degli studenti

`lookup_hmac = HMAC-SHA-256(HKDF(chiave_anagrafica, "scrinium/lookup"), valore)`,
con `valore` = `ext:<external_id>` o, in mancanza, `email:<email>`,
normalizzato (NFC, trim, minuscole, spazi interni compattati). Serve a
riconoscere all'import uno studente già presente senza decifrare tutti i
profili.

## Cosa vede chi apre il database senza chiavi

- l'elenco delle tabelle e il numero di righe;
- che uno studente (UUID) partecipa a un'iniziativa;
- stati e date;
- **non** nomi, email, external_id, pseudonimi, password, valori dei log.
