# Specifica · Fetta 6: password e riattivazione

Stesse regole delle fette [1](fetta-1.md), [2](fetta-2.md), [3](fetta-3.md),
[4](fetta-4.md) e [5](fetta-5.md), che restano valide salvo dove questa
specifica le cambia. I test si scrivono da qui, da
[`api/openapi.yaml`](../../api/openapi.yaml) e dalle
[user story](../user-stories.md), senza guardare il codice. Identificatori,
API, schema e commenti in inglese; testi dell'interfaccia in italiano.

## 1. Ambito

| User story | Cosa copre la fetta 6 |
|---|---|
| US-37 | Cambio della propria password, per DS e docenti |
| US-38 | Riattivazione di un docente che ha dimenticato la password |

Fuori dalla fetta 6: cambio della coppia di chiavi e del secondo fattore senza
riattivazione; riattivazione di un DS, che usa il foglio di recupero (US-34).

## 2. Moduli e dati

```
internal/users/                 + password change, reactivation
internal/grants/                + grants without a key, initiative keys in the delivery
web/src/app/
  core/session/                 password change service
  features/account/             page /account
  features/teachers/            + reactivation
  features/activation/          + accounts that already have a username
```

Nessuna tabella nuova. Un utente **in riattivazione** è `invited` con
`username` non null. Un'abilitazione **senza chiave** è un grant con
`wrapped_key` vuota (0 byte).

## 3. Cambio della password (US-37)

Serve una sessione, di qualunque ruolo e anche senza chiavi di accesso. Niente
step-up: la richiesta stessa contiene i due fattori.

- `POST /api/v1/me/password/start` (senza corpo) → `200 {argon2}`: i parametri
  con cui derivare i segreti dalla **nuova** password, con un salt casuale
  nuovo a ogni richiesta. Restano in memoria 30 minuti, uno per utente: una
  nuova richiesta annulla la precedente.
- `POST /api/v1/me/password` `{current_auth_secret, totp_code, auth_secret,
  encrypted_private_key}` → `204`. `current_auth_secret` è derivato dalla
  password attuale con i parametri di `GET /me/keys`.

Controlli, nell'ordine: formato dei campi (`400 invalid_request` con `fields`);
cambio iniziato e non scaduto (`409 password_change_not_started`); password
attuale e codice MFA (`403 invalid_credentials`, senza dire quale è sbagliato).
Un codice MFA già usato, anche per il login, non vale. Un tentativo con
credenziali errate conta come un login fallito, insieme a quelli: stesso evento
di audit `auth.login_failed`, stesso blocco al quinto in 10 minuti. Quel
tentativo risponde `423 account_locked` e le sessioni dell'utente si chiudono. Se
l'account è già bloccato la risposta è `423` senza controllare le credenziali,
dopo i primi due controlli. Il cambio iniziato resta valido dopo un errore, e si
consuma quando riesce.

In **una transazione**: nuovi hash, salt, parametri Argon2id e chiave privata
cifrata; `totp_last_step`; cancellate le altre sessioni dell'utente e i
tentativi di login falliti. Quella che ha fatto la richiesta continua, con lo
stesso `auth_time`. Non cambiano `public_key`, attestazione, chiavi avvolte,
grant e segreto TOTP. Audit `user.password_changed`, `after_data` = `{user_id}`.
Se la richiesta fallisce o si interrompe, vale la password precedente.

**Client.** Con la password attuale e `GET /me/keys` decifra la chiave
privata (`key_mismatch` = password attuale errata: non invia nulla), la
ricifra con lo `unlock_key` nuovo e controlla che si riapra prima di inviarla.
Il portachiavi già sbloccato resta com'è. Segreti e chiave privata si azzerano
sempre, anche in caso di errore.

**Limite.** I backup già fatti contengono la chiave privata cifrata con la
password precedente e si aprono ancora con quella: l'interfaccia lo dice.

## 4. Riattivazione di un docente (US-38)

### 4.1 Nuovo codice

`POST /api/v1/users/{id}/reactivation` 🔐 (DS, senza corpo) → `200 {user,
activation_code, expires_at}`. Il codice è monouso, vale 72 ore e compare solo
in questa risposta.

Controlli, nell'ordine: utente della scuola (`404`); docente (`409
not_a_teacher`); `active` o `locked` (`409 user_not_active`); `409
last_key_holder` con le stesse regole della revoca (fetta 3 §4.2). Un rifiuto non
modifica nulla.

In **una transazione**: `status` = `invited`; cancellati `auth_secret` (hash e
salt), parametri Argon2id, segreto TOTP, `public_key`, chiave privata cifrata,
attestazione, blocco, tentativi falliti, sessioni, chiave anagrafica e chiavi
degli anni avvolte; svuotate le chiavi avvolte dei suoi grant; annullati i codici
e le attivazioni precedenti. Restano nome, ruolo, `username`, `activated_at`,
identità OIDC, grant con periodo e riesame, storico. Audit
`user.reactivation_started`, `after_data` = `{user_id}`.

Da subito il login risponde `401 invalid_credentials`, come per uno sconosciuto.
Un altro codice per chi è in riattivazione si crea con la rotta già esistente
`POST /users/{id}/invitation`. Una password dimenticata non è una
compromissione: non si propone la rotazione delle chiavi.

### 4.2 Attivazione

Rotte `activation/*` della fetta 1. `start` risponde in più
`user.username`: null per un invito nuovo, quello esistente per una
riattivazione. In questo caso `complete` accetta solo quello stesso username
(`400` con `fields.username`). `activated_at` conserva la prima attivazione.
Audit `user.reactivated` al posto di `user.activated`. Il docente entra ma non ha
le chiavi: aspetta in `/attesa-chiavi` che il DS le consegni.

### 4.3 Abilitazioni senza chiave

- `Grant` e `UserGrant` hanno in più `key_missing`: vero se la chiave avvolta è
  vuota e l'iniziativa non è `closed`. `state` dipende solo dalle date, come
  prima.
- Un'abilitazione senza chiave **non vale** per le regole della fetta 3 §4.4 e
  §4.5: il docente non opera sull'iniziativa, che non compare né nel suo elenco
  né in `GET /me/keys`.
- Rotazione della chiave di un'iniziativa: chi ha un grant senza chiave non è tra
  i `holders` e il suo grant resta senza chiave.
- Proroga alla chiusura dell'anno: passano solo le abilitazioni con la chiave;
  le altre vanno ridate nel nuovo anno e non compaiono in `skipped_holders`.
- `GET /users/{id}/grants` le elenca anche durante la riattivazione.
- `PUT /initiatives/{id}/grants/{user_id}` ridà la chiave come prima.
- La cancellazione dopo la revoca, il riesame e il verbale di autorizzazione le
  contano come le altre.

### 4.4 Consegna delle chiavi

`PUT /users/{id}/keys` accetta in più `initiatives: [{id, wrapped_key}]`
(facoltativo, al massimo 100, id non ripetuti: `400` con `fields.initiatives`).
Ogni iniziativa deve essere dell'anno indicato, non `closed`, e l'utente deve
avere un grant senza chiave: altrimenti `409 stale_snapshot` e non si salva
nulla. Il server applica lo strato di epoca. Tutto in una transazione, con un
solo evento `user.keys_delivered`; se ci sono iniziative, `after_data` ha in più
`initiatives` (il numero).

**Client.** Alla consegna, dopo il confronto dell'impronta, il browser legge i
grant del docente per l'anno e avvolge la chiave di ogni iniziativa con
`key_missing` che il DS possiede. Quelle che non possiede restano senza chiave.

## 5. Interfaccia

### 5.1 Il tuo account (`/account`)

Nella barra laterale il nome dell'utente è un link alla pagina, con nome
accessibile «Il tuo account: Cognome Nome». In `/attesa-chiavi` il link è «Il tuo
account». La pagina è raggiungibile anche senza le chiavi.

- `h1` «Il tuo account»; sotto, nome, username e ruolo.
- `h2` «Cambia la password», modulo nella pagina: «Password attuale», «Nuova
  password» (con le [regole](fetta-1.md#regole-della-password) e l'indicatore del
  primo avvio; sotto il campo «Almeno 14 caratteri, con maiuscole, minuscole e
  numeri: meglio più parole.»), «Ripeti la nuova password», «Codice a 6 cifre» (con lo stesso aiuto del
  login); pulsante «Cambia la password». Nessun dialogo di conferma: è un modulo.
- Testo: «Le tue chiavi e i tuoi accessi non cambiano. Le altre sessioni aperte
  si chiudono.»
- Errori `role="alert"`: «La nuova password deve avere almeno 14 caratteri.»,
  «Nella nuova password manca una maiuscola.» (con l'elenco di ciò che manca, come
  nell'indicatore),
  «Le due password non coincidono.», «La nuova password è uguale a quella
  attuale.», «Password attuale o codice non validi. Se hai già usato questo
  codice, aspetta 30 secondi e inserisci quello nuovo.»
- Esito `role="status"` «Password cambiata.»; i campi si svuotano. Sotto, per
  un DS: «I backup fatti finora si aprono ancora con la password precedente. Se
  temi che qualcuno la conosca, fanne uno nuovo e cancella quelli vecchi.» con
  link a «Backup e chiavi»; per un docente: «Se temi che qualcuno conoscesse la
  password precedente, avvisa il dirigente.»

### 5.2 Utenti (`/utenti`)

- Stato «In riattivazione» per chi è `invited` con uno username; ha le stesse
  azioni di un invitato («Nuovo codice», «Revoca»).
- Azione «Password dimenticata» per i docenti `active` e `locked`, non per i
  DS. Apre la [conferma](fetta-2.md#conferme) «Riattiva l'account»: «Cognome Nome
  non potrà più accedere con le vecchie credenziali e le sue chiavi non saranno
  recuperabili. Con il nuovo codice sceglierà una nuova password e un nuovo
  secondo fattore; poi dovrai riconsegnare le chiavi. Le abilitazioni restano.»,
  pulsante «Crea il codice». Step-up se serve; poi il dialogo «Codice di
  attivazione» della fetta 3.
- La consegna delle chiavi restituisce anche quelle delle iniziative (§4.4). Se
  ne restano senza: «Chiavi consegnate. Per N iniziative non hai la chiave: deve
  riconsegnarla un dirigente che ce l'ha.» (con una sola: «Per 1 iniziativa…»).

### 5.3 Abilitazioni

Nella scheda «Docenti» di un'iniziativa e nella scheda del docente, lo stato di
un'abilitazione con `key_missing` è «Chiave da riconsegnare».

### 5.4 Attivazione (`/attiva`)

In una riattivazione il passo dell'account mostra lo username senza poterlo
cambiare. L'ultimo passo è uguale: il docente comunica la nuova impronta.

## 6. Test

Test API in `test/api`, unitari del servizio di cambio, e2e. Casi obbligatori:
dopo il cambio la vecchia password non entra e la nuova apre gli stessi dati;
un errore a qualunque controllo lascia valida quella precedente; dopo la
riattivazione il docente rilegge gli pseudonimi delle sue iniziative senza che il
DS ricrei le abilitazioni; una rotazione fatta tra le due cose funziona.
