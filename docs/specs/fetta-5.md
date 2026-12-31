# Specifica · Fetta 5: chiusura dell'anno, pulizia e verbali

Stesse regole delle fette [1](fetta-1.md), [2](fetta-2.md), [3](fetta-3.md) e
[4](fetta-4.md), che restano valide salvo dove questa specifica le cambia. I
test si scrivono da qui, da [`api/openapi.yaml`](../../api/openapi.yaml) e dalle
[user story](../user-stories.md), senza guardare il codice. Identificatori,
API, schema e commenti in inglese; testi dell'interfaccia in italiano.

## 1. Ambito

| User story | Cosa copre la fetta 5 |
|---|---|
| US-09 | Apertura dell'anno successivo dopo il primo avvio; scelta dell'anno quando due sono aperti |
| US-35 | Chiusura dell'anno con distruzione delle chiavi e delle credenziali |
| US-36 | Verbale di cancellazione in PDF |
| US-15 | Pulizia degli studenti, avviata dal DS quando vuole, con il suo verbale |
| US-17 | Verbale di autorizzazione dell'iniziativa in PDF (All. §15.1) |

Fuori dalla fetta 5: prova OpenTimestamps nei verbali (arriva con US-31; fino ad
allora il verbale lo dice), elenco dei docenti autorizzati e registro delle
consultazioni in PDF.

## 2. Moduli e dati

```
internal/
  docs/        PDF rendering: no database, no HTTP; one function per document
  lifecycle/   closing of a year, renewals, deletion reports
  rotation/    + removal of students within the rotation of the registry key
  school/      + school profile
  initiatives/ + authorization data and report
web/src/app/
  core/years/          + open years and choice of the current one
  features/year/       page /anno: open, close, reports
  features/students/   + cleanup dialog
  features/initiatives/authorization/   data and report of an initiative
```

Migrazione `00011_lifecycle.sql`:

- `school`: `dpo`, `training_info` (testo, default `''`).
- `initiative`: `training_notes`, `dpo_opinion` (testo, default `''`),
  `review_on` (data o NULL), `renewed_from` (id dell'iniziativa di origine o
  NULL).
- `school_year`: `closed_at`, `shredded_at`, `sheet_destroyed_at` (ms o NULL).
- `deletion_report`: `id`, `school_id`, `kind` (`year_closing` |
  `student_cleanup`), `school_year_id` (NULL per la pulizia), `occurred_at`,
  `actor_id`, `data` (JSON: tutto ciò che serve al PDF, compresi nome della
  scuola e dell'esecutore), `audit_seq`, `audit_hash`. Un trigger rifiuta
  `UPDATE` e `DELETE`. Mai nomi di studenti, pseudonimi o id di studenti.

`SchoolYear` nelle risposte ha in più `closed_at`, `shredded_at`,
`sheet_destroyed_at` (RFC 3339 o null).

## 3. Chiusura dell'anno (US-35, solo DS)

«Oltre la fine» = iniziativa `active` o `suspended` con `expires_on` >
`ends_on` dell'anno. Per ognuna il DS sceglie:

| `action` | Effetto |
|---|---|
| `close` | Termina in anticipo: le sue credenziali si distruggono con l'anno |
| `extend` | Prorogata: una copia passa nel nuovo anno con **le stesse credenziali** |
| `replace` | Prorogata con cambio di credenziali: nuova iniziativa nel nuovo anno, stessi studenti, **pseudonimi e password nuovi**, che parte oggi |

Ogni scelta richiede una motivazione, riportata nel verbale. `extend` e
`replace` richiedono che l'anno di destinazione sia già aperto. Tutte le altre
iniziative dell'anno si chiudono senza scelta.

### 3.1 Rotte

- `GET /api/v1/school-years/{id}/closing` → `200`:
  `{school_year, early, credentials, initiatives: [{id, name, status,
  expires_on, credentials, beyond_end}], target_years: [{id, label, ends_on,
  recovery_public_key, key_held}], registry_recovery_left}`.
  `early` = oggi ≤ `ends_on`. `credentials` = numero di righe, in qualunque
  stato. `target_years` = gli altri anni `open` che iniziano dopo questo;
  `key_held` = chi chiede ha la chiave di quell'anno.
  `registry_recovery_left` = resta un altro anno `open`, quindi un altro foglio
  da cui recuperare la chiave anagrafica. Anno non `open` → `409
  year_not_open`.
- `POST /api/v1/school-years/{id}/closing/snapshot` 🔐
  `{target_year_id, initiative_ids}` (1–100 iniziative oltre la fine, `400`
  altrimenti) → `200 {revision, initiatives: [{id, key_id, credentials: [{id,
  student_id, ai_id_enc, initial_password_enc}], holders: [{user_id,
  first_name, last_name, role, public_key, key_attestation}],
  skipped_holders: [{user_id, first_name, last_name}]}]}`. `credentials` =
  quelle `active` o `suspended`. `holders` = chi riceverà la nuova chiave: chi
  chiede, e gli altri utenti `active` o `locked` con un'abilitazione non
  terminata e la chiave dell'anno di destinazione; `skipped_holders` = quelli
  senza quella chiave. Chi chiede deve avere la chiave di ogni iniziativa e
  dell'anno di destinazione: `409 key_not_held`. Audit
  `initiative_key.snapshot` per iniziativa, prima di rispondere.
- `POST /api/v1/school-years/{id}/close` 🔐 → `200`:

  ```
  {label, target_year_id?, revision?,
   decisions: [{initiative_id, action, reason,
     renewal?: {key_id, wrapped_key_recovery,
                holders: [{user_id, wrapped_key}],
                credentials: [{source_id, ai_id_enc, ai_id_index,
                               initial_password_enc}]}}]}
  ```

  Risposta `{school_year, report_id, renewed: [{from_id, id, name}], backup:
  {file_name, created_at, size} | null}`.
- `POST /api/v1/school-years/{id}/sheet-destroyed` → `200` anno. Il DS dichiara
  di aver distrutto il foglio; solo per un anno `closed` o `shredded` (`409
  year_open`), idempotente. Audit `school_year.sheet_destroyed`.

Controlli di `close`, nell'ordine: `label` uguale all'etichetta dell'anno (`400`
con `fields.label`); una decisione per ogni iniziativa oltre la fine e nessun'altra
(`400` con `fields.decisions`); `reason` 1–500 caratteri dopo trim (`400` con
`fields["decisions[i].reason"]`); `renewal`, `target_year_id` e `revision`
presenti se e solo se servono (`400`); `409 stale_snapshot` se i dati
dell'istantanea sono cambiati. `source_id` e `holders` devono coincidere con
l'istantanea (`400`); `key_id` nuovo; ogni busta porta il nuovo `key_id`;
`initial_password_enc` presente se e solo se: con `extend` se la credenziale di
origine ce l'ha, con `replace` se l'iniziativa usa le password; `409
ai_id_collision` se un indice esiste già. Corpo fino a 64 MiB.

### 3.2 Effetti

In **una transazione**:

1. le iniziative da rinnovare si creano nell'anno di destinazione con
   `renewed_from`, gli stessi testi (comprese le istruzioni per lo studente), formato, prefisso, suffisso, stato e `expires_on`.
   I dati del verbale di autorizzazione (§6) non si copiano: parere, date e
   riesame vanno rifatti per il nuovo anno.
   `activated_on`: quello di origine con `extend`, oggi con `replace`. Se
   `expires_on` supera anche la fine del nuovo anno,
   `expiry_override_reason` è la motivazione, altrimenti NULL. Le chiavi avvolte
   ricevono lo strato di epoca del nuovo anno. Le abilitazioni conservano
   `starts_on`, `ends_on`, `authorized_by` e `last_reviewed_on`. Le credenziali
   conservano studente e stato, e con `extend` anche `printed_at`, che con
   `replace` è NULL. Audit `initiative.renewed`;
2. tutte le iniziative dell'anno diventano `closed`; le loro righe di
   `credential` si **cancellano fisicamente**;
3. si distruggono `user_year_key` dell'anno; `wrapped_key` delle abilitazioni,
   `wrapped_key_recovery` delle iniziative e `wrapped_*_recovery` dell'anno
   diventano vuoti. Restano l'elenco dei docenti abilitati e i testi delle
   iniziative, che non contengono dati di studenti;
4. si cancellano gli avvisi di rotazione di quelle iniziative; si chiudono le
   sessioni della scuola tranne quella che esegue;
5. l'anno diventa `closed` con `closed_at`; audit `school_year.closed`, cifrato
   con la chiave che sta per sparire; si scrive il verbale con `seq` e `hash`
   dell'ultima riga del registro, cioè quella.

Poi, fuori dalla transazione: si cancella `epoch/<id>` dal keystore e ogni copia
in memoria (compresa la chiave di audit) e l'anno diventa `shredded` con
`shredded_at`. Se il keystore non risponde l'anno resta `closed`: si riprova a
ogni avvio e ogni ora. Un crash fra i due passi si completa così al riavvio.
Un evento del registro non deve mai essere salvato in chiaro perché la chiave
di un anno chiuso non c'è più.

Le righe cancellate non devono restare leggibili nel file del database
(`secure_delete`, checkpoint del WAL con troncamento).

Infine, se c'è una cartella dei backup e un altro anno `open`, si fa un backup:
`null` se non si può o non riesce; la chiusura resta valida.

Dopo la chiusura: `GET /me/keys` non dà più chiavi di quell'anno; il foglio di
quell'anno non vale più (`404 unknown_recovery_key`); `POST /audit/verify` è
ancora `ok`; l'etichetta non si può riusare (`409 year_exists`). Le rotte su
un'iniziativa `closed` rispondono come nelle fette precedenti.

**Limite dichiarato.** Un backup fatto prima della chiusura si apre ancora con la
chiave dei backup scritta sul foglio: per questo il foglio va distrutto.

## 4. Verbali di cancellazione (US-36, solo DS)

- `GET /api/v1/deletion-reports` → `{items: [{id, kind, school_year_label,
  occurred_at, actor_name, records}]}`, dal più recente; `records` =
  credenziali o studenti cancellati.
- `GET /api/v1/deletion-reports/{id}/pdf` → `application/pdf`,
  `Content-Disposition: attachment; filename="verbale-cancellazione-…pdf"` o
  `"verbale-pulizia-studenti-…pdf"`.

I PDF si generano in memoria a ogni richiesta, in A4, con **testo estraibile** e
font incorporato che copre le lettere accentate. `Cache-Control: no-store`.

**Verbale di chiusura.** Titolo «Verbale di cancellazione»; «Istituzione
scolastica» (denominazione e codice), «Anno scolastico», «Data e ora»
(Europe/Rome), «Eseguita da», «Oggetto della cancellazione» (credenziali, chiavi
delle iniziative, dell'anno, dei backup e di recupero), «Credenziali distrutte»,
«Iniziative chiuse», «Iniziative oltre il termine dell'anno» (nome, scelta,
motivazione; assente se non ce ne sono), «Esito» («Completata» se `shredded`,
altrimenti «Dati cancellati; distruzione della chiave dei backup in corso»),
«Foglio di recupero» («Distrutto il GG/MM/AAAA» o «Distruzione da confermare»),
«Impronta del registro» (`seq` e hash in esadecimale), «Prova OpenTimestamps»
(«Non disponibile in questa versione»), spazio per data e firma del DS.

Con `extend` il verbale dichiara che gli pseudonimi restano in uso nel nuovo
anno, con la motivazione.

**Verbale di pulizia.** Titolo «Verbale di pulizia degli studenti»; istituzione,
data e ora, «Eseguita da», «Studenti cancellati», «Credenziali scadute
cancellate con loro», «Impronta del registro», spazio per la firma. Riporta che
i backup precedenti contengono ancora quei dati finché non vengono cancellati.

## 5. Pulizia degli studenti (US-15, solo DS)

Si cancellano tutti gli studenti **non associati a iniziative in corso**:
quelli senza nessuna credenziale, in qualunque stato, in iniziative `active` o
`suspended` di anni `open`. Conta anche una credenziale revocata: finché
l'iniziativa è in corso deve restare possibile risalire a chi la usava. Con lo
studente si cancellano iscrizioni e credenziali di iniziative `expired`.
Essere iscritti a una classe **non** protegge: l'interfaccia lo dice.

- `GET /api/v1/students/cleanup` → `{student_ids, enrolled, kept}`:
  `enrolled` = quanti di quelli da cancellare sono in una classe di un anno
  `open`; `kept` = quanti restano.
- `POST /api/v1/students/cleanup` 🔐: corpo di `keys/registry/rotate` (fetta 4
  §6) con in `students` **solo chi resta**, più `delete_student_ids` →
  `200 {deleted, report_id, backup: {…} | null}`. L'istantanea è quella di
  `keys/registry/snapshot`. Se `delete_student_ids` non è esattamente l'elenco
  attuale → `409 stale_snapshot`; se è vuoto → `409 nothing_to_clean`.

Sequenza, errori, sessioni e secondo backup come `rotate`: un backup verificato
prima, poi cancellazione e rotazione in una transazione. Senza cartella la
pulizia non parte. Audit `students.cleaned` con i conteggi, oltre a
`registry_key.rotated`. Si applica anche qui la cancellazione fisica di §3.2.

## 6. Verbale di autorizzazione (US-17, solo DS)

- `GET /api/v1/school` → `{code, name, dpo, training_info}`; `PUT
  /api/v1/school` `{dpo, training_info}` (0–1000 caratteri) → `200`. Audit
  `school.updated`, senza i testi. `code` e `name` non cambiano.
- `GET /api/v1/initiatives/{id}/authorization` → `{training_notes, dpo_opinion,
  review_on}`; `PUT` con gli stessi campi (testi 0–2000; `review_on` data o
  null) → `200`. In qualunque stato dell'iniziativa. Audit
  `initiative.authorization_updated`, senza i testi.
- `GET /api/v1/initiatives/{id}/authorization-report` → `application/pdf`,
  allegato `verbale-autorizzazione-….pdf`.

Tutti i campi sono facoltativi. **Un campo vuoto diventa uno spazio con righe da
compilare a mano**, mai un testo che dichiari qualcosa. Voci del PDF, nell'ordine
del modello §15.1: «Istituzione Scolastica», «Iniziativa IA», «Finalità
didattica», «Sistema di IA utilizzato» (sistema e partner), «Coorti coinvolte»,
«Docenti interessati» (abilitati `teacher`, cognome e nome con periodo; righe
vuote se nessuno), «Periodo», «Misure adottate» (testo del modello), «Informativa
e formazione» (`training_info` della scuola e `training_notes`), «RPD/DPO» (`dpo`
e `dpo_opinion`), «Data di riesame» (All. §6), «Autorizzazione» (spazio per firma
e data). Titolo «Verbale di autorizzazione dell'iniziativa IA». La descrizione
interna dell'iniziativa non compare.

## 7. Client

```ts
// core/crypto/renewal.ts — pure functions
export interface RenewedCredential { sourceId: string; aiIdEnc: Bytes; aiIdIndex: Bytes; initialPasswordEnc: Bytes | null }
export function extendCredential(c: CredentialRecord, oldKey: Bytes, newKey: Bytes): Promise<RenewedCredential>;
//   same pseudonym and password, sealed with newKey
export function replaceCredential(sourceId: string, newKey: Bytes, withPassword: boolean): Promise<RenewedCredential>;
//   new random pseudonym and, if withPassword, a new initial password
```

Le chiavi dei possessori si avvolgono con le stesse verifiche dell'impronta
della rotazione (fetta 4 §7).

**Anno corrente.** Con più anni `open`, la barra laterale mostra una select
«Anno scolastico» con gli anni aperti; la scelta vale per tutte le pagine finché
non si ricarica. All'avvio è quello che comprende la data di oggi, altrimenti il
più recente. Con un solo anno aperto resta il testo. Un utente senza la chiave
dell'anno scelto va a `/attesa-chiavi`, dove può sceglierne un altro.

**Senza anni aperti** (dopo una chiusura) il primo avvio non si ripete: il DS va
a `/anno`, un docente a `/attesa-chiavi` con «Nessun anno scolastico aperto.
Rientra quando il dirigente avrà aperto il nuovo anno.» `/primo-avvio` serve solo
finché non è mai stato aperto un anno: `GET /setup/status` ha in più
`school_year_exists`.

## 8. Interfaccia

### 8.1 `/anno` (DS; voce «Anno scolastico» in «Sezioni»)

`h1` «Anno scolastico». Un docente è rimandato alla dashboard.

- `h2` «Anni aperti»: tabella «Anno», «Inizio», «Fine», «Azioni» con «Chiudi
  l'anno» (nome accessibile «Chiudi l'anno AAAA/AAAA»). Vuota: «Nessun anno
  aperto.»
- `h2` «Apri il nuovo anno»: campo «Anno scolastico», pulsante «Apri l'anno», poi
  anteprima, stampa e verifica del foglio come al primo avvio, con gli stessi
  testi. Se non si può ancora: «Potrai aprire il nuovo anno dal GG/MM/AAAA (60
  giorni prima della fine del corrente) o dopo aver chiuso quello in corso.»
- `h2` «Verbali di cancellazione»: tabella «Data», «Tipo» («Chiusura dell'anno
  AAAA/AAAA» o «Pulizia degli studenti»), «Eseguita da», «Azioni» con «Scarica il
  PDF». Vuota: «Nessun verbale.»
- Per ogni anno chiuso senza conferma: `role="status"` «Distruggi il foglio di
  recupero dell'anno AAAA/AAAA: con quel foglio i vecchi backup si aprono
  ancora.» e pulsante «Ho distrutto il foglio», con la
  [conferma](fetta-2.md#conferme).

**Procedura** `/anno/:id/chiudi`, `h1` «Chiudi l'anno AAAA/AAAA», un passo alla
volta con `h2`; «Indietro» e «Annulla» fino all'ultimo:

1. «Che cosa viene distrutto»: elenco con i numeri (credenziali e pseudonimi,
   chiavi delle iniziative, dell'anno, dei backup, di recupero) e «Restano gli
   studenti, le classi e il registro. Nel registro si leggono ancora date, utenti,
   operazioni e causali, e lo si può sempre verificare. Le note e i dettagli delle
   operazioni non si potranno più leggere.» Se `early`: `role="alert"` «L'anno finisce il GG/MM/AAAA: se lo
   chiudi ora le credenziali smettono di esistere da subito.» Se non
   `registry_recovery_left`: `role="alert"` «Non c'è un altro anno aperto. Finché
   non ne apri uno non potrai fare backup né recuperare l'accesso con il foglio:
   se puoi, apri prima il nuovo anno.» «Ricorda di disattivare le utenze anche
   sulla piattaforma IA.» Pulsante «Avanti».
2. «Iniziative oltre la fine dell'anno» (solo se ce ne sono): per ognuna un
   `group` con il nome, tre `radio` e «Motivazione» obbligatoria:
   - «Chiudi in anticipo» — «Le credenziali vengono distrutte insieme all'anno.»
   - «Proroga con le stesse credenziali» — «L'iniziativa passa nel nuovo anno.
     Gli studenti continuano a usare le utenze di adesso.» Sotto, sempre
     visibile: «Il DM 215/2026 chiede pseudonimi diversi ogni anno e la
     cancellazione a fine anno: scegli questa strada solo se è necessario e
     dopo aver chiesto il parere dell'RPD. La motivazione viene riportata nel verbale.»
   - «Proroga con credenziali nuove» — «Parte oggi una nuova iniziativa con gli
     stessi studenti. Dovrai creare le nuove utenze sulla piattaforma e
     consegnare i nuovi fogli.»

   Nessuna scelta predefinita. Senza un anno di destinazione le due proroghe sono
   disattivate, con «Per prorogare apri prima il nuovo anno.» Se qualcuno
   perderebbe l'abilitazione: «Non riceveranno la nuova chiave: …. Consegna loro
   prima le chiavi del nuovo anno dalla pagina «Utenti».»
3. «Conferma»: riepilogo delle scelte, «L'operazione non si può annullare.»,
   campo «Scrivi AAAA/AAAA per confermare», pulsante «Chiudi l'anno e distruggi
   le chiavi», attivo solo se il testo coincide. Durante il lavoro «Chiusura in
   corso: non chiudere l'app.»
4. `h1` «Anno AAAA/AAAA chiuso»: «Scarica il verbale», richiesta di distruggere
   il foglio con «Ho distrutto il foglio», link alle iniziative prorogate, e se
   `backup` è null con un anno aperto «Il nuovo backup non è riuscito: fanne uno
   appena possibile.» La pulizia degli studenti **non** viene proposta.

`stale_snapshot`: «I dati sono cambiati nel frattempo. Riprova.»

### 8.2 Pulizia in `/studenti` (DS)

(Con account da sospendere su una piattaforma c'è un avviso in più:
[modelli](modelli-iniziativa.md#62-sospensione-degli-account).)

Pulsante «Pulisci gli studenti» → dialogo «Pulisci gli studenti»: «Verranno
cancellati N studenti che non partecipano a iniziative in corso. Ne restano M.»,
elenco dei nomi (cognome, nome) in un riquadro che scorre; se `enrolled` > 0,
`role="alert"` «K di questi sono iscritti a una classe dell'anno in corso: se
devono ancora partecipare a un'iniziativa, crea prima le loro credenziali.»;
casella obbligatoria «Ho controllato l'elenco: questi studenti vanno cancellati»;
«Cancella N studenti» e «Annulla». Nessuno: «Non ci sono studenti da cancellare.»
Confronto delle impronte come per la rotazione, se serve.

Alla fine: «N studenti cancellati.», «Scarica il verbale» e `role="alert"`
**«Cancella i backup precedenti per completare la pulizia. Contengono ancora i
dati degli studenti cancellati: finché esistono, la cancellazione richiesta dal
DM 215/2026 e dal GDPR non è completa. Le copie su chiavette o altri dischi vanno
cancellate a mano.»**, pulsanti «Cancella i backup precedenti» e «Lo farò più
tardi». Senza secondo backup, prima serve un backup riuscito: «Il nuovo backup
non è riuscito: fanne uno prima di cancellare i precedenti.»

### 8.3 Verbale nell'iniziativa (DS)

Nella scheda «Verbale» del [dettaglio](fetta-2.md#schede), `h2` «Verbale di
autorizzazione» e, nella pagina senza dialogo, il modulo: `group` «Per tutta la
scuola» («RPD/DPO: nome e contatti», «Come informate docenti e studenti») con
«Valgono per tutte le iniziative.», `group` «Per questa iniziativa»
(«Informativa e formazione: date e note», «Parere dell'RPD/DPO o DPIA», «Data di
riesame»), «I campi sono facoltativi: quelli vuoti restano in bianco, da
compilare a mano.», pulsanti «Salva» (attivo solo se c'è qualcosa da salvare) e
«Scarica il verbale». Esito `role="status"` «Dati salvati.»

Il PDF usa i dati salvati: con modifiche non salvate «Scarica il verbale» è
disattivato e si legge «Salva le modifiche per scaricare il verbale
aggiornato.» Le modifiche non salvate restano passando a un'altra scheda.

### 8.4 Dashboard (DS)

Con link a `/anno`: dal 1° agosto dell'anno in cui finisce, per ogni anno aperto:
«L'anno AAAA/AAAA finisce il 31 agosto: preparane la chiusura.», e dopo la fine
«L'anno AAAA/AAAA è finito: chiudilo per cancellare i dati, come chiede il DM
215/2026.»; «Distruggi il foglio di recupero dell'anno AAAA/AAAA» finché non è
confermato.

## 9. Test

Test API in `test/api`, unitari di `renewal.ts` e dell'anno corrente, e2e. I test
API possono leggere il database, il keystore e il file di backup. Casi
obbligatori: con una copia del database, del keystore e di un backup presi
**dopo** la chiusura nessuna chiave dell'anno si apre; un `kill` del processo in
ogni momento della chiusura lascia l'anno intero e utilizzabile oppure, al
riavvio, `shredded`; nessun file del database contiene ancora le buste
cancellate; nessun PDF contiene nomi di studenti o pseudonimi.
