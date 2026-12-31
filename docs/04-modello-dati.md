# 04 · Modello dati della fase 1

> **Stato:** le tabelle della fetta 1 sono migrate in `db/migrations/`
> (00001–00006); quelle della fetta 2 (iniziative, abilitazioni, credenziali,
> consultazioni) in 00007; le modifiche della fetta 3 (docenti, blocco,
> ricerca) in 00008; stato dei backup e avvisi di rotazione (fetta 4) in 00010;
> chiusura dell'anno e verbali (fetta 5) in 00011. Le parti ancora future sono segnate come tali. I nomi di
> tabelle e colonne sono in inglese, come nel codice.

`credential` è **l'unica tabella che lega uno studente al suo
pseudonimo**: `ai_id` e `initial_password` cifrati con la chiave
dell'iniziativa, che hanno solo il DS e i docenti presenti in `initiative_grant`. Il
profilo dello studente è cifrato con la chiave anagrafica; dalla chiave di
epoca dell'anno si deriva la chiave di audit (vedi
[ADR 0008](adr/0008-strato-di-epoca-lato-server.md)).

## Diagramma ER

```mermaid
erDiagram
  SCHOOL ||--o{ APP_USER : ha
  SCHOOL ||--o| SCHOOL_MANAGEMENT : "gestita da"
  SCHOOL ||--o{ SCHOOL_YEAR : ha
  SCHOOL ||--o{ STUDENT : ha
  APP_USER ||--o{ ACTIVATION_CODE : riceve
  APP_USER ||--o{ ACTIVATION : avvia
  ACTIVATION_CODE ||--o{ ACTIVATION : "usato in"
  APP_USER ||--o{ LOGIN_FAILURE : ha
  APP_USER ||--o{ ACCOUNT_LOCK : ha
  APP_USER ||--o{ USER_SESSION : apre
  APP_USER ||--o| USER_REGISTRY_KEY : "chiave anagrafica avvolta"
  SCHOOL_YEAR ||--o{ USER_YEAR_KEY : "chiave dell'anno avvolta"
  APP_USER ||--o{ USER_YEAR_KEY : riceve
  APP_USER ||--o{ ROTATION_NOTICE : "ha perso l'accesso"
  SCHOOL_YEAR ||--o{ "CLASS" : contiene
  "CLASS" ||--o{ ENROLLMENT : ha
  STUDENT ||--o{ ENROLLMENT : ha
  SCHOOL_YEAR ||--o{ INITIATIVE : contiene
  INITIATIVE |o--o{ INITIATIVE : "prorogata in"
  APP_USER ||--o{ INITIATIVE_GRANT : riceve
  INITIATIVE ||--o{ INITIATIVE_GRANT : autorizza
  INITIATIVE ||--o{ CREDENTIAL : ha
  STUDENT ||--o{ CREDENTIAL : ha
  SCHOOL_YEAR ||--o{ CONSULTATION : registra
  INITIATIVE |o--o{ CONSULTATION : riguarda
  APP_USER ||--o{ CONSULTATION : esegue
  CONSULTATION ||--o{ CONSULTATION_CREDENTIAL : coinvolge
  SCHOOL_YEAR |o--o{ DELETION_REPORT : riguarda
  APP_USER ||--o{ DELETION_REPORT : esegue
  SCHOOL ||--o{ AUDIT_ANCHOR : ha
  APP_USER ||--o{ INTEGRITY_REPORT : richiede

  SCHOOL {
    text id PK
    text code UK "codice meccanografico"
    text name
    text dpo "facoltativo"
    text training_info "facoltativo"
  }
  SCHOOL_MANAGEMENT {
    text school_id PK, FK
    text managed_by "school | partner"
    text partner_name "vuoto senza partner, come i seguenti"
    text partner_tax_code
    text partner_address
    text partner_representative
    text partner_email
  }
  APP_USER {
    text id PK
    text school_id FK
    text role "principal | teacher"
    text status "invited | active | locked | revoked"
    text first_name
    text last_name
    text username UK
    blob auth_secret_hash
    blob argon2_salt
    blob totp_secret_enc
    blob public_key
    blob encrypted_private_key
    text oidc_issuer
    text oidc_subject
    bigint locked_until
    bigint revoked_at
    blob key_attestation
  }
  ACCOUNT_LOCK {
    text id PK
    text user_id FK
    text cause "login_failures | denied_attempts"
    bigint locked_at
    bigint locked_until
    bool acknowledged
  }
  ACTIVATION_CODE {
    text id PK
    text user_id FK
    blob code_hash UK
    bigint expires_at
    bigint used_at
  }
  ACTIVATION {
    text id PK
    text user_id FK
    text activation_code_id FK
    blob argon2_salt
    blob totp_secret_enc
  }
  LOGIN_FAILURE {
    text id PK
    text user_id FK
    bigint occurred_at
  }
  USER_SESSION {
    text id PK
    text user_id FK
    blob token_hash UK
    bigint auth_time
    bigint last_seen_at
  }
  SCHOOL_YEAR {
    text id PK
    text school_id FK
    text label "es. 2026/2027"
    text status "open | closed | shredded"
    blob recovery_public_key
    blob recovery_check_hash
    bool recovery_verified
    blob wrapped_year_key_recovery "con strato di epoca"
    blob wrapped_registry_key_recovery "con strato di epoca"
    bigint closed_at
    bigint shredded_at
    bigint sheet_destroyed_at
  }
  USER_YEAR_KEY {
    text school_year_id PK, FK
    text user_id PK, FK
    blob wrapped_key "con strato di epoca"
  }
  USER_REGISTRY_KEY {
    text user_id PK, FK
    blob wrapped_key "senza strato di epoca"
  }
  "CLASS" {
    text id PK
    text school_year_id FK
    int grade "1-5"
    text section
    text track "indirizzo o plesso"
  }
  STUDENT {
    text id PK
    text school_id FK
    blob encrypted_profile "busta JSON"
    blob lookup_hmac "per deduplica import"
    text status "active | not_enrolled"
  }
  ENROLLMENT {
    text student_id PK, FK
    text class_id PK, FK
    text school_year_id FK
  }
  INITIATIVE {
    text id PK
    text school_year_id FK
    text name
    text ai_system
    text ai_partner
    text purpose
    text cohorts
    bool requires_initial_password
    text id_format "hex | base32 | syllables"
    text id_prefix
    text id_suffix
    text student_instructions
    text template_id "facoltativo"
    text template_params "JSON"
    date activated_on
    date expires_on
    date review_on "facoltativo"
    text renewed_from FK "facoltativo"
    text status "active | suspended | expired | closed"
    blob key_id
    blob wrapped_key_recovery "con strato di epoca"
  }
  INITIATIVE_GRANT {
    text initiative_id PK, FK
    text user_id PK, FK
    blob wrapped_key "con strato di epoca; vuota se da riconsegnare"
    date starts_on
    date ends_on
    text authorized_by FK
    date last_reviewed_on
  }
  CREDENTIAL {
    text id PK
    text initiative_id FK
    text student_id FK
    blob ai_id_enc
    blob ai_id_index UK
    blob initial_password_enc
    text status "active | suspended | revoked | expired"
    text revocation_reason
    bigint printed_at
    bool export_pending
    bigint exported_at
    bigint withdrawn_at
  }
  CONSULTATION {
    text id PK
    text school_year_id FK
    text initiative_id FK "facoltativo"
    text user_id FK
    text operation "export | print | password | read | reidentify"
    text reason "facoltativo"
    blob note_enc
    text outcome "allowed | denied | not_found"
    text denial_cause "solo se denied"
    int credential_count
    text device "facoltativo"
    bigint occurred_at
  }
  CONSULTATION_CREDENTIAL {
    text consultation_id PK, FK
    blob credential_hmac PK
  }
  ROTATION_NOTICE {
    text kind PK "registry | initiative"
    text initiative_id PK "vuoto per la chiave anagrafica"
    text user_id PK, FK
    bigint created_at
  }
  DELETION_REPORT {
    text id PK
    text kind "year_closing | student_cleanup"
    text school_year_id FK "facoltativo"
    text actor_id FK
    text data "dati per rigenerare il PDF"
    bigint audit_seq
    blob audit_hash
  }
  AUDIT_ANCHOR {
    text id PK
    text day UK "uno al giorno"
    bigint seq "riga di audit_log"
    blob row_hash
    text status "queued | submitted | confirmed"
    blob proof "file .ots"
    bigint block_height
  }
  INTEGRITY_REPORT {
    text id PK
    text actor_id FK
    bigint occurred_at
    text data "esito della verifica"
    blob signature "Ed25519"
  }
```

Il diagramma mostra i campi principali; `school_id`, presente in quasi tutte le
tabelle, è indicato solo dove conta. Restano fuori le tabelle senza relazioni:
`audit_log`, che registra ogni scrittura su ogni tabella (vedi
[05](05-audit-e-log.md)), `anchoring_state`, `update_state`, `backup_state`, `keystore_binding` e `keystore_key`.

## Convenzioni

- **Chiavi primarie UUID** generate dall'applicazione, salvate come `TEXT`.
- **`school_id` in ogni tabella** ([ADR 0006](adr/0006-predisposizione-multi-tenant.md)).
  Ogni installazione gestisce una sola scuola.
- **Istanti** in millisecondi Unix (`BIGINT`, colonne `*_at`); **date** come
  testo `YYYY-MM-DD` (colonne `*_on`). Fa eccezione `audit_log.occurred_at`,
  testo RFC 3339 UTC. La data di fine anno scolastico è il **31/08**.
- **Buste** (colonne `encrypted_*`, `*_enc`, `wrapped_*` con strato di epoca):
  `versione(1) ‖ key_id(16) ‖ nonce(12) ‖ ciphertext ‖ tag(16)`, AES-256-GCM.
  Il `key_id` permette rotazioni e verifica che il record sia stato cifrato
  con la chiave attesa.
- **Chiavi avvolte** per un utente o per il recupero: ECIES P-256, 126 byte.
  Formati in [specifica, §4](specs/fetta-1.md#4-formati-binari).
- Nessun campo per il **codice fiscale**, in nessuna tabella.
- Per ora migrazioni e query sono scritte per **SQLite** (`?` come
  segnaposto, trigger SQLite in `audit_log`): PostgreSQL non è ancora
  supportato. Vedi [ADR 0003](adr/0003-sqlite-postgresql-sqlc-goose.md).

## Tabelle della fetta 1

### school
Una riga in locale. `code` (codice meccanografico, `^[A-Z]{4}[A-Z0-9]{6}$`
dopo trim e maiuscole) e `name` obbligatori (US-02).

### school_management
Chi installa e gestisce Scrinium (US-40). Senza riga il DS non ha ancora scelto.
`managed_by` ∈ {`school`, `partner`}; i dati del partner sono in chiaro, come quelli
della scuola, e vuoti con `school`.

### app_user
- `role` ∈ {`principal`, `teacher`}. Nessun ruolo ATA.
- `status` ∈ {`invited`, `active`, `locked`, `revoked`}.
- `locked_until`: fine del blocco temporaneo, `NULL` se non bloccato (0 per un
  utente già `locked` alla migrazione 00008).
- `revoked_at`: istante della revoca. La riga resta, quindi lo username resta
  occupato.
- `key_attestation`: 32 byte, `NULL` finché il DS non ha verificato l'impronta
  della chiave pubblica (vedi
  [03](03-modello-crittografico.md#autorizzare-un-docente-us-06-us-07)).
- `username`: scelto all'attivazione, unico, minuscolo
  (`^[a-z0-9][a-z0-9._-]{2,31}$`). Serve al login con l'OP incorporato.
- `auth_secret_hash` = `SHA-256(auth_secret_salt ‖ auth_secret)`: primo
  fattore dell'OP incorporato. `auth_secret` è derivato dalla password nel
  client; il server non vede mai la password.
- `argon2_*`: salt e parametri Argon2id dell'utente, restituiti al client per
  la derivazione.
- `totp_secret_enc`: segreto TOTP in busta, con la chiave del keystore
  `users/totp`. `totp_last_step` impedisce di riusare un codice.
- `public_key`, `encrypted_private_key`: coppia di chiavi P-256; la privata è
  cifrata nel client con `unlock_key`.
- `oidc_issuer`, `oidc_subject`: identità OIDC associata all'attivazione
  (US-05); `UNIQUE(oidc_issuer, oidc_subject)`, `NULL` finché l'utente è
  `invited`. Con l'OP incorporato l'issuer è il valore fisso
  `scrinium:embedded` e il subject è l'id dell'utente. Vedi
  [12](12-autenticazione-oidc.md#associazione-dellidentità-invito-e-attivazione).

### activation_code e activation
- `activation_code`: codice monouso valido 72 ore; si salva solo
  `code_hash` (SHA-256). `used_at` valorizzato al completamento.
- `activation`: un'attivazione in corso, con il salt Argon2id nuovo e
  l'ultimo segreto TOTP generato. Al completamento i valori passano in
  `app_user`.

### login_failure
Un tentativo di login fallito per utente. Cinque righe in 10 minuti portano
l'utente a `locked` per 30 minuti.

### user_session
Sessione lato server. Il client tiene un token bearer casuale (256 bit) e lo
invia come `Authorization: Bearer`; il DB ne tiene solo `token_hash`
(SHA-256). `auth_time` viene dall'ID token, `last_seen_at` serve alla
scadenza per inattività (30 minuti); scadenza assoluta 8 ore.

### school_year
- `label` `AAAA/AAAA`, unica per scuola; `starts_on` = 1/9, `ends_on` = 31/8.
- `status` ∈ {`open`, `closed`, `shredded`}.
- Si apre un nuovo anno solo se nessuno è `open` o se quello aperto finisce
  entro 60 giorni (US-09).
- `recovery_public_key`: pubblica della coppia di recupero; la privata è solo
  sul foglio.
- `recovery_check_hash`, `recovery_verified`: verifica del foglio di recupero
  (US-10).
- `wrapped_year_key_recovery`, `wrapped_registry_key_recovery`: chiave
  dell'anno e chiave anagrafica avvolte per la coppia di recupero, **con lo
  strato di epoca**.
- La chiave di epoca **non** sta nel DB: è nel keystore come
  `epoch/<school_year_id>`. Vedi [ADR 0008](adr/0008-strato-di-epoca-lato-server.md).

### user_year_key
Chiave dell'anno avvolta per un utente, con lo strato di epoca (relazione n:n
`app_user` ↔ `school_year`). `GET /api/v1/me/keys` restituisce lo strato
interno. Si cancella alla revoca dell'utente e alla
chiusura dell'anno.

### user_registry_key
Chiave anagrafica avvolta per un utente. Non è legata all'anno, quindi **senza**
strato di epoca.

### class e enrollment
- `class`: per anno; `grade` 1–5, `section` 1–3 lettere maiuscole, `track`
  (indirizzo o plesso) facoltativo, stringa vuota se assente. Unica su
  (`school_year_id`, `grade`, `section`, `track`). In chiaro: serve ai filtri.
- `enrollment`: relazione n:n studente ↔ classe, con `school_year_id` per
  filtrare per anno.

### student
- Indipendente dall'anno: non va reimportato ogni anno.
- `encrypted_profile`: **una sola busta** con la chiave anagrafica, che
  contiene il JSON `{first_name, last_name, email, external_id}`. Il server non
  la apre. Almeno un campo è compilato (validato nel client, l'unico a vedere i
  valori).
- `lookup_hmac`: indice cieco per riconoscere gli studenti già presenti
  all'import (US-12) senza decifrare tutto. È
  `HMAC-SHA-256(HKDF(chiave anagrafica, "scrinium/lookup"), valore)` dove il
  valore è `ext:<external_id>` o, in mancanza, `email:<email>`, normalizzato.
  `NULL` se lo studente non ha né l'uno né l'altra; unico nella scuola.
- `status` ∈ {`active`, `not_enrolled`}.

### audit_log
Vedi [05 · Audit e log](05-audit-e-log.md#struttura-di-audit_log) e la
[specifica, §3.7](specs/fetta-1.md#37-registro-di-audit).

## Tabelle della fetta 2

Migrazione `00007_initiatives.sql`; regole complete nella
[specifica della fetta 2, §3–§4](specs/fetta-2.md#3-dati).

### initiative
- Obbligatori: `name`, `ai_system`, `ai_partner` (1–120 caratteri),
  `purpose`, `cohorts` (1–2000), `requires_initial_password`, `id_format`,
  `expires_on`. Facoltativi: `description` (stringa vuota se assente),
  `id_prefix` (`^[A-Za-z0-9_.-]{0,16}$`, anche vuoto), `id_suffix` (fino a 64
  caratteri, anche vuoto; può essere un dominio email, `@scuola.edu.it`),
  `student_instructions` (istruzioni per lo studente sul tagliando: al massimo 4
  righe di 60 caratteri; vuoto = testo predefinito). Si copia nel rinnovo.
- `template_id` e `template_params`: modello della piattaforma e i suoi parametri
  ([specifica](specs/modelli-iniziativa.md#8-dati-e-api)); vuoti senza modello. Si
  copiano nel rinnovo.
- `id_format` ∈ {`hex`, `base32`, `syllables`}: come si mostra lo pseudonimo nel CSV e sui
  tagliandi. `id_format`, `id_prefix`, `id_suffix`, `requires_initial_password` e
  la chiave non cambiano dopo la creazione.
- `activated_on` impostata dall'app al giorno della creazione.
- `expires_on ≤ 31/08` dell'anno, salvo forzatura motivata dal DS:
  il motivo sta in `expiry_override_reason` (NULL senza forzatura) e
  nell'audit `initiative.expiry_overridden`.
- `status` ∈ {`active`, `suspended`, `expired`, `closed`}; `closed` arriva
  con la chiusura dell'anno (US-35).
- `purpose`, `description`, `cohorts`: testo in chiaro, con avviso a video di
  non inserire dati personali (servono al verbale §15.1).
- `key_id`: 16 byte che identificano la chiave dell'iniziativa nelle buste.
- `wrapped_key_recovery`: chiave dell'iniziativa avvolta per il recupero, con
  lo strato di epoca.
- `expiry_acknowledged`: il DS ha visto l'avviso di scadenza (US-19).

### initiative_grant
È l'**elenco dei docenti autorizzati** del §6. Alla creazione
dell'iniziativa riceve il grant del DS (`ends_on` = `expires_on`,
`authorized_by` = il DS stesso); il DS vi aggiunge i docenti, o un altro DS
(US-07).
- `wrapped_key`: chiave dell'iniziativa avvolta per l'utente, con lo strato
  di epoca. `GET /api/v1/me/keys` la restituisce senza strato per le
  iniziative non `closed`.
- `ends_on ≤ initiative.expires_on`: se la scadenza dell'iniziativa si
  accorcia, si accorciano anche le `ends_on`. L'abilitazione di un docente è
  attiva solo se `starts_on ≤ oggi ≤ ends_on`; dopo la `ends_on` l'accesso si
  chiude da solo, senza job. Per un DS basta che il grant esista.
- `authorized_by`: il DS che ha scritto il grant. `last_reviewed_on`: ultimo
  riesame, promemoria al DS ogni 90 giorni.
- La revoca cancella la riga, e con essa la chiave avvolta.
- `wrapped_key` vuota: chiave da riconsegnare dopo la riattivazione del docente
  (US-38). Finché è vuota il grant non dà accesso.
- PK composta (`initiative_id`, `user_id`).

### credential — la tabella di transcodifica
- `ai_id_enc`: busta con la chiave dell'iniziativa dei 16 byte grezzi dello
  pseudonimo; `ai_id_index`: HMAC di 32 byte, `UNIQUE`.
- `initial_password_enc`: busta, presente se e solo se l'iniziativa usa le
  password iniziali; una nuova password (US-23) sovrascrive la precedente.
- `status` ∈ {`active`, `suspended`, `revoked`, `expired`}. `expired` si
  aggiunge agli stati dell'Allegato (US-19); `Cancellata` resta lo stato
  logico della chiusura dell'anno, senza una riga in tabella.
- Al più una credenziale `active` o `suspended` per (`initiative_id`,
  `student_id`): indice univoco parziale `credential_live`.
- La scadenza è quella dell'iniziativa.
- `revocation_reason` e `revoked_at` valorizzati alla revoca; `replaced` per
  la sostituzione (US-25). Nessuna colonna collega la vecchia credenziale
  alla nuova.
- `printed_at`: prima stampa del tagliando; da lì in poi è una ristampa.
- `export_pending`: da comprendere nella prossima esportazione dei soli nuovi; torna
  vero con una nuova password. `exported_at` e `withdrawn_at`: ultima esportazione e
  ultimo file di sospensione. Una proroga copia i primi due.
- Mappatura sui campi dell'Allegato §11.1: `id_pseudonimo_ia` → `ai_id`,
  `id_studente_registro` → `external_id` nel profilo dello studente,
  `iniziativa_ia` → `initiative_id`.

### consultation e consultation_credential
- Una riga per ogni operazione che mostra o esporta pseudonimi, scritta
  **prima** di restituire i dati, nella stessa transazione dell'audit
  `consultation.recorded`. Dalla fetta 3 anche per le ricerche senza
  corrispondenza e per i tentativi negati (audit `consultation.denied`).
- `operation` ∈ {`export`, `print`, `password`, `read`, `reidentify`}: `password`
  per la nuova password, `read` per il recupero dello pseudonimo dallo studente,
  `reidentify` per la ricerca dallo pseudonimo. Le prime versioni scrivevano `read`
  anche per la nuova password: quelle righe non si toccano, perché il registro
  rileva ogni modifica. Registro e PDF le mostrano e le filtrano come `password`
  quando `reason` è `credential_delivery`, che un recupero non ha mai. Un vecchio tentativo negato non ha
  `reason` e resta `read`.
- `reason` ∈ {`platform_provisioning`, `credential_delivery`,
  `teaching_support`, `security`, `audit`, `platform_withdrawal`}; `note_enc`: nota facoltativa
  cifrata con la chiave di audit dell'anno (obbligatoria per una ristampa).
- `outcome` ∈ {`allowed`, `denied`, `not_found`}. `denial_cause` ∈
  {`missing_reason`, `not_authorized`, `step_up_expired`}, presente se e solo
  se l'esito è `denied`.
- `initiative_id` e `reason` possono essere `NULL` solo nelle righe `denied` o
  `not_found`: l'iniziativa c'è solo se la richiesta ne indica una sola ed
  esiste, la causale solo se valida.
- `credential_count`: numero di credenziali coinvolte.
- `consultation_credential.credential_hmac`: HMAC con la chiave di audit
  dell'anno degli id delle credenziali coinvolte, così il log non ricostruisce
  la tabella dopo la cancellazione.
- La semplice visualizzazione dell'elenco delle credenziali non è una
  consultazione: non contiene pseudonimi né password.

## Tabelle della fetta 3

Migrazione `00008_teachers.sql`, che conserva i dati esistenti: aggiunge le
colonne `locked_until`, `revoked_at` e `key_attestation` ad `app_user`, crea
`account_lock` e ricrea `consultation` e `consultation_credential` per rendere
facoltativi `initiative_id` e `reason` e aggiungere `denial_cause`.
`initiative_grant` non cambia struttura. Regole nella
[specifica della fetta 3, §3–§4](specs/fetta-3.md#3-dati).

### account_lock
Una riga per ogni blocco di un account: `cause` ∈ {`login_failures`,
`denied_attempts`}, `locked_at`, `locked_until`, `acknowledged` (il DS ha
preso nota dell'avviso).

## Tabelle della fetta 4

Migrazione `00010_backup.sql`. Regole nella
[specifica della fetta 4](specs/fetta-4.md).

### backup_state
Una sola riga: `folder` (scelta dall'interfaccia; non si usa se la cartella è
fissata dalla configurazione), ultimo backup riuscito (`last_file_name`,
`last_created_at`, `last_size`) e ultimo errore (`last_error_code`,
`last_error_at`), che si azzera al primo backup riuscito. Si svuota al
ripristino.

### rotation_notice
Un utente che ha perso l'accesso a una chiave che aveva: `kind` ∈ {`registry`,
`initiative`}, `initiative_id` (vuoto per la chiave anagrafica), `user_id`,
`created_at`. La rotazione della chiave cancella i suoi avvisi.

## Tabelle della fetta 5

Migrazione `00011_lifecycle.sql`; regole nella
[specifica della fetta 5](specs/fetta-5.md).

- `school`: `dpo` e `training_info`, testi facoltativi comuni a tutti i verbali
  di autorizzazione.
- `initiative`: `training_notes`, `dpo_opinion`, `review_on` (dati facoltativi
  del verbale) e `renewed_from` (iniziativa dell'anno chiuso di cui è la
  proroga).
- `school_year`: `closed_at` (dati cancellati), `shredded_at` (chiave di epoca
  distrutta), `sheet_destroyed_at` (il DS dichiara di aver distrutto il foglio).
  Dopo la chiusura le chiavi avvolte sono vuote.

### deletion_report
Un verbale per ogni chiusura (`year_closing`) o pulizia (`student_cleanup`), con
i dati che servono a rigenerare il PDF e con `seq` e `hash` dell'ultima riga del
registro. Append-only, con trigger. Mai nomi, pseudonimi o id di studenti.

## Tabelle della fetta 7

Migrazione `00013_register.sql`; regole nella
[specifica della fetta 7, §2–§5](specs/fetta-7.md#2-moduli-e-dati).
`consultation.device` è il computer o il browser della richiesta, `NULL` per le
righe precedenti.

### audit_anchor
Un'ancora al giorno: `seq` e `row_hash` dell'ultima riga del registro, stato e
prova. Trigger: la riga ancorata non cambia e non si cancella; si aggiornano solo
stato, prova e conferma.

### anchoring_state
Una riga sola: ancoraggio attivo o no e ultimo invio non riuscito.

### update_state

Una sola riga (`id` = 1): `enabled`, `checked_at`, `last_error_at` e `feed`, l'ultimo
`updates.json` ricevuto dal sito ([specifica](specs/aggiornamenti.md)). Tutto in chiaro:
non contiene dati della scuola.

### integrity_report
Esito di ogni report di integrità, firmato con la chiave dell'applicazione: il
PDF si rigenera da qui. Append-only, con trigger.

## Migrazioni

| # | Contenuto | User story |
|---|---|---|
| 00001 | `school` | US-02 |
| 00002 | `audit_log` con i trigger append-only | US-03, US-30 |
| 00003 | `app_user`, `activation_code`, `activation`, `login_failure`, `user_session` | US-02, US-05 |
| 00004 | `school_year`, `user_year_key`, `user_registry_key` | US-09, US-10 |
| 00005 | `class`, `student`, `enrollment` | US-12, US-13, US-14 |
| 00006 | `keystore_binding`, `keystore_key`: impronte delle chiavi del keystore legate al DB | — |
| 00007 | `initiative`, `initiative_grant`, `credential`, `consultation`, `consultation_credential` | US-16, US-18…25 |
| 00008 | `app_user` (nuove colonne), `account_lock`, `consultation` e `consultation_credential` ricreate | US-04…08, US-26…28 |
| 00009 | `app_user.oidc_issuer` degli account dell'OP incorporato portato al valore fisso | US-05 |
| 00010 | `backup_state`, `rotation_notice` | US-08, US-11, US-32 |
| 00011 | `deletion_report`; nuove colonne di `school`, `school_year`, `initiative` | US-15, US-17, US-35, US-36 |
| 00012 | `initiative.id_suffix` | US-16 |
| 00013 | `consultation.device`; `audit_anchor`, `anchoring_state`, `integrity_report` | US-29, US-30, US-31 |
| 00014 | `initiative.student_instructions` | US-16, US-22 |
| 00015 | `initiative.template_id`, `template_params`; `credential.export_pending`, `exported_at`, `withdrawn_at` | US-42 |
| 00016 | `update_state` | US-43 |
