# ADR 0008 · Strato di epoca applicato lato server

- **Stato:** accettato
- **Data:** 2026-12-20

## Contesto
L'[ADR 0002](0002-cifratura-lato-client-e-crypto-shredding.md) prevede un
secondo strato di wrap con una **chiave di epoca** dell'anno, tenuta fuori dal
DB e dai backup, così che distruggerla renda inutili anche i vecchi backup.
Restava da decidere chi applica lo strato: il client (che fa già tutta la
cifratura) o il server (che ha accesso al keystore).

Se lo applica il client, ogni client deve ricevere la chiave di epoca a ogni
sblocco, cioè il server la consegna comunque, e la logica di wrap diventa a
due livelli in ogni punto dell'interfaccia.

## Decisione
- All'apertura dell'anno (US-09) il **client genera** la chiave di epoca
  (32 byte) e la invia una volta in `POST /api/v1/school-years`
  (`epoch_key`); la stampa anche sul foglio di recupero (24 parole).
- Il server la salva **solo nel keystore**, con nome
  `epoch/<school_year_id>`; **mai nel DB né nei backup**.
- Il server applica lo strato a ogni chiave avvolta legata all'anno prima di
  salvarla: chiave dell'anno per ogni utente (`user_year_key.wrapped_key`) e
  per il recupero, chiave anagrafica per il recupero
  (`school_year.wrapped_*_recovery`). Il formato è
  `seal(epoch_key, wrapped)`, una busta AES-256-GCM con
  `key_id` = i **16 byte dell'UUID dell'anno**.
- `GET /api/v1/me/keys` toglie lo strato e restituisce **lo strato interno**
  (ECIES per l'utente). Il client non vede la chiave di epoca dopo l'apertura.
- La chiave anagrafica avvolta per gli utenti non è legata all'anno e non ha
  strato di epoca.
- La **chiave di audit** dell'anno è
  `HKDF-SHA-256(epoch_key, info "scrinium/audit")`: con essa il server calcola
  `record_hmac` e cifra `before_data`/`after_data` di `audit_log`.

Dettagli in [03 · Modello crittografico](../03-modello-crittografico.md#wrap-a-due-strati-e-chiave-di-epoca)
e nella [specifica della fetta 1, §3.5](../specs/fetta-1.md#35-anni-scolastici).

## Alternative considerate
- **Strato applicato dal client:** il server non terrebbe mai la chiave di
  epoca in uso, ma dovrebbe comunque consegnarla a ogni sblocco; più codice
  crittografico nel client e nessun guadagno reale contro chi controlla il
  server durante l'anno.
- **Chiave di epoca nel DB, cifrata con una chiave del keystore:** stessa
  protezione dei backup, ma la distruzione richiederebbe due passi e lascerebbe
  copie cifrate nei backup.
- **Nessuno strato di epoca:** un backup vecchio più la password di un
  utente riaprirebbero i dati di un anno già cancellato.

## Conseguenze
- **Crypto-shredding semplice:** alla chiusura dell'anno basta cancellare una
  voce del keystore (`epoch/<school_year_id>`) e distruggere il foglio; tutte
  le chiavi avvolte dell'anno, nel DB e in ogni backup, diventano inutili, e
  con esse il contenuto di `audit_log` di quell'anno.
- **Client più semplice:** gestisce solo lo strato ECIES.
- **Fiducia nel server durante l'anno:** il processo server conosce la chiave
  di epoca mentre l'anno è aperto. Non basta per leggere i dati (servono anche
  le chiavi private degli utenti, che il server non ha in chiaro), ma chi
  controlla il server può copiarla prima della chiusura. Il limite è dichiarato
  nel [threat model](../09-sicurezza-e-conformita.md#threat-model-fase-1).
- Il backup non contiene il keystore: per ripristinare su un PC nuovo serve la
  chiave di epoca dal foglio di recupero.
