# 05 · Audit e log

La norma chiede che ogni consultazione sia registrata con utente, ruolo, ID
coinvolti, causale, esito, data/ora e dispositivo, in log immodificabili che
non contengano mai prompt o output dei sistemi IA (All. §4 p.5, §12).

## Due registri

| Registro | Cosa registra | Chi scrive |
|---|---|---|
| `audit_log` | Ogni **scrittura** su ogni tabella e gli eventi di accesso, comprese le righe di `consultation` (evento `consultation.recorded`) | Server, nella stessa transazione della scrittura |
| `consultation` | Ogni **accesso** ai dati di `credential`: export, stampa, lettura (nuova password o ricerca dallo studente), ricerca dallo pseudonimo; anche ricerche senza corrispondenza e tentativi negati | Server, prima di restituire i dati |

## Struttura di audit_log

Migrazione `db/migrations/00002_audit.sql`; regole esatte (codifica dell'hash,
elenco degli eventi) nella [specifica, §3.7](specs/fetta-1.md#37-registro-di-audit).
La fetta 2 aggiunge gli eventi `initiative`.`created`, `updated`,
`expiry_overridden`, `suspended`, `resumed`, `expired` (senza attore);
`credentials`.`generated`; `credential`.`revoked`, `password_reset`;
`consultation`.`recorded`
([specifica della fetta 2, §4.6](specs/fetta-2.md#46-altre-modifiche)). In
`after_data` mai pseudonimi, password o nomi.

La fetta 7 aggiunge gli eventi di export, lettura della chiave di audit, report di
integrità e ancoraggio ([specifica della fetta 7](specs/fetta-7.md)).

La fetta 3 aggiunge `user`.`invitation_renewed`, `keys_delivered`, `revoked`;
`grant`.`created`, `updated`, `revoked`, `reviewed`; `consultation`.`denied`;
`auth`.`account_unlocked`
([specifica della fetta 3, §4.8](specs/fetta-3.md#48-eventi-di-audit-nuovi)).
`record_hmac` è quello dell'id dell'utente, dell'iniziativa (per `grant`) o
della consultazione. In `after_data` mai nomi, note o indici.

La fetta 6 aggiunge `user`.`password_changed`, `reactivation_started`,
`reactivated`; un cambio della password con credenziali errate è un
`auth`.`login_failed` ([specifica della fetta 6](specs/fetta-6.md)).

| Campo | Note |
|---|---|
| `seq` | Intero monotono, PK; 1, 2, 3… senza buchi |
| `school_id` | |
| `occurred_at` | RFC 3339 UTC, precisione al millisecondo |
| `actor_id`, `actor_role` | `NULL` per il sistema e per le azioni anonime |
| `entity`, `action` | Evento applicativo, es. `school_year` / `opened`, `auth` / `login_failed` |
| `school_year_id` | Per sapere quale chiave di audit vale per la riga |
| `record_hmac` | HMAC-SHA-256 dell'id del record con la chiave di audit dell'anno |
| `before_data`, `after_data` | JSON senza dati personali; cifrati (AES-GCM) con la chiave di audit dell'anno se c'è un anno aperto; illeggibili dopo la cancellazione |
| `prev_hash` | `hash` della riga precedente; 32 zeri per la prima |
| `hash` | `SHA-256(prev_hash ‖ seq ‖ campi con prefisso di lunghezza)`, sul testo cifrato |
| `signature` | Ed25519 di `hash` con la chiave di firma dell'applicazione (keystore `audit/signing`) |

La **chiave di audit** dell'anno è `HKDF-SHA-256(epoch_key, "scrinium/audit")`:
la calcola il server dalla chiave di epoca nel keystore. Distrutta la chiave di
epoca, il contenuto delle righe di quell'anno non si legge più. Vedi
[ADR 0008](adr/0008-strato-di-epoca-lato-server.md).

Regole:
- Tabella **append-only**: nessun `UPDATE` o `DELETE` dall'applicazione; i
  trigger `audit_log_no_update` e `audit_log_no_delete` li rifiutano (SQLite
  `RAISE(ABORT)`; l'equivalente PostgreSQL arriverà con il supporto a quel
  motore).
- L'hash è calcolato sul **testo cifrato**: dopo la cancellazione la catena
  resta verificabile anche se il contenuto non è più leggibile.
- Nessun dato personale, pseudonimo o password in chiaro, in nessun campo.

## Consultazione: prima registra, poi restituisci

Poiché la decifratura avviene nel client, il tracciamento lo fa il server.

La ricerca (US-26, US-27) è `POST /api/v1/consultations`: dallo pseudonimo
allo studente, o dallo studente allo pseudonimo.

```mermaid
sequenceDiagram
  autonumber
  actor D as Docente o DS
  participant C as SPA
  participant A as API
  participant DB as Database
  D->>C: Inserisce id_ia (o sceglie lo studente) e la causale
  C->>C: Indici HMAC(chiave_iniziativa, id_ia), uno per iniziativa
  C->>C: Se l'autenticazione ha più di 14 minuti, la ripete
  C->>A: POST /api/v1/consultations
  A->>A: Verifica step-up, forma, causale, abilitazioni attive
  alt tentativo negato
    A->>DB: consultation (denied) e audit_log, COMMIT
    A-->>C: 401, 400 o 404 (al quinto in 10 minuti: blocco e 423)
  else ammesso, nessuna corrispondenza
    A->>DB: consultation (not_found) e audit_log, COMMIT
    A-->>C: 404 «non trovato»
  else trovata
    A->>DB: cerca la credenziale
    A->>DB: consultation (allowed), consultation_credential, audit_log
    A->>DB: COMMIT
    A-->>C: Una credenziale e lo studente, cifrati
    C->>C: Decifra con chiave dell'iniziativa e chiave anagrafica
    C-->>D: Mostra il risultato per al massimo 2 minuti
  end
```

Per la ricerca dallo studente il client non calcola indici: manda l'iniziativa
e lo studente scelti.

- **Senza causale non esce nulla**, e il tentativo resta registrato.
- L'abilitazione attiva serve a tutti, **DS compreso**.
- Uno pseudonimo di un'iniziativa non abilitata produce «non trovato». La
  risposta `404` è identica per un tentativo fuori abilitazione e per una
  ricerca senza corrispondenza.
- Una ricerca senza corrispondenza è registrata come `not_found` e **non**
  conta per il blocco: può essere un errore di battitura.
- Uno pseudonimo si trova in qualunque stato della credenziale, anche
  revocata; si restituisce sempre una sola credenziale, mai la password.
- Il risultato resta a schermo al massimo 2 minuti e non si copia in blocco.
- Export (US-21), stampa (US-22) e nuova password (US-23) seguono lo stesso
  schema con `operation` `export`, `print` e `password`: il server scrive
  `consultation`, le righe `consultation_credential` e l'audit
  `consultation.recorded` in una transazione che si conclude **prima** di
  restituire i dati. Causali: `platform_provisioning`, `security` o `audit`
  per l'export, `platform_withdrawal` per il file di sospensione degli account, `credential_delivery` per stampa e nuova password,
  `teaching_support`, `security` o `audit` per la ricerca; una ristampa
  richiede una nota scritta.

### Tentativi negati e blocco (US-28)
Un tentativo senza causale, fuori abilitazione o con MFA scaduta produce una
riga con esito `denied` e l'audit `consultation.denied`. Contano anche le
richieste di export, stampa o nuova password di un docente su un'iniziativa a
cui non è abilitato. Lo step-up scaduto sulle altre rotte 🔐 non si registra:
è il normale dialogo di conferma.

Al **quinto tentativo negato in 10 minuti** l'account passa a `locked` per 30
minuti, le sessioni si chiudono e la risposta è `423 account_locked`. Vale per
docenti e DS. Il DS trova l'avviso sulla dashboard finché non ne prende nota.
Anche 5 accessi falliti in 10 minuti bloccano per 30 minuti, con lo stesso
avviso. Nessuno sblocca a mano
([specifica della fetta 3, §4.7](specs/fetta-3.md#47-tentativi-negati-e-blocco-us-28)).

## Ancoraggio con OpenTimestamps (US-31)

- Una volta al giorno il job prende l'hash dell'ultima riga, che dipende da tutte
  le precedenti, e ne invia un'impronta ai calendari OpenTimestamps. **Esce dal PC
  solo l'impronta.**
- Senza connessione l'ancora resta in coda (`queued`) e parte alla prima
  connessione; poi è `submitted` e, quando il calendario la scrive in un blocco
  Bitcoin, `confirmed`.
- Le prove stanno in `audit_anchor`. Il DS scarica ogni prova con il testo a cui si
  riferisce, per controllarla anche senza Scrinium.
- È attivo da subito; il DS può disattivarlo (con conferma, e la scelta va nel
  registro) e l'installazione può escluderlo.
- Fase 2: marca temporale qualificata eIDAS (RFC 3161) su richiesta del DS per
  verbale di cancellazione e report di integrità. Vedi [ADR 0005](adr/0005-opentimestamps.md).

Regole in [fetta 7, §4](specs/fetta-7.md#4-ancoraggio-us-31); servizi contattati in
[14](14-collegamenti-e-standard.md#collegamenti-esterni).

## Verifica dell'integrità (US-30)

Un clic del DS:
1. ricalcola la catena dalla prima riga e verifica le firme;
2. controlla che non manchino valori di `seq`;
3. confronta le consultazioni con le righe del registro che le raccontano;
4. verifica le prove OpenTimestamps e, con Internet, i blocchi Bitcoin;
5. indica la **prima riga alterata**, se esiste.

A richiesta produce un report PDF che riporta impronta dei dati, firma Ed25519
dell'applicazione e chiave pubblica
([specifica della fetta 7, §5](specs/fetta-7.md#5-verifica-dellintegrità-us-30)).

Funziona anche sui log degli anni chiusi, il cui contenuto non è più leggibile.

## Limite dichiarato

In locale chi amministra il PC può alterare il file del database: si ottiene
l'**evidenza** di manomissione (catena, firme, ancoraggi esterni), non
l'immodificabilità assoluta. Il limite va dichiarato nella scheda tecnica della scuola.

## Consultazione del registro (US-29)

Filtri per utente, iniziativa, tipo di operazione, esito, periodo. I valori
`before_data`/`after_data` si decifrano con la chiave di audit dell'anno, quindi
solo finché esiste la sua chiave di epoca. Si decifrano nel browser del DS, che
riceve la chiave di audit dopo lo step-up
([specifica della fetta 7, §3.3](specs/fetta-7.md#33-chiave-di-audit)).
L'export PDF segue il modello §15.2 ed è a sua volta registrato. Le note vi entrano
solo se il DS lo chiede, dopo un avviso.
