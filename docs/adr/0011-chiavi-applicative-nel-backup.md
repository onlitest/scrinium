# ADR 0011 · Chiavi dell'applicazione nel backup, sigillate per anno

- **Stato:** accettato
- **Data:** 2026-12-23

## Contesto
Il backup (US-32) contiene il database così com'è. Su un PC nuovo non basta:
i segreti TOTP sono cifrati con una chiave che sta solo nel keystore
(`users/totp`) e il registro si firma con `audit/signing`. Senza la prima
nessuno potrebbe entrare con le credenziali di sempre (US-33); senza la seconda
la catena del registro non continuerebbe con la stessa firma.

Il foglio di recupero porta già la chiave di epoca dell'anno, che per l'[ADR
0008](0008-strato-di-epoca-lato-server.md) non deve mai stare in un backup.

## Decisione
- Il backup contiene le chiavi dell'applicazione (`users/totp`,
  `audit/signing`, `oidc/signing`, `oidc/fake-salt`) **sigillate** con
  `HKDF-SHA-256(epoch_key, info "scrinium/backup")`, una volta per ogni anno
  aperto. La chiave di epoca non c'è in nessuna forma.
- Il ripristino chiede le 24 parole della chiave di epoca di ogni anno del
  file e mette tutto nel keystore del nuovo PC.
- Il file è firmato con `audit/signing`. La firma rivela i danni; che il file
  sia autentico si sa al ripristino, quando la chiave aperta dal sigillo deve
  corrispondere a quella pubblica dell'intestazione.
- Senza un anno aperto il backup non si fa: non ci sarebbe una chiave con cui
  proteggerlo.

## Alternative considerate
- **Rigenerare le chiavi e far riattivare tutti gli utenti**: contraddice US-33
  e costringe a consegnare di nuovo tutte le chiavi.
- **Stampare anche le chiavi dell'applicazione sul foglio**: altre 96 parole da
  custodire e digitare.
- **Una password del backup**: un segreto in più da ricordare, spesso debole.

## Conseguenze
- Chi ha il file **e** la chiave di epoca può leggere i segreti TOTP e firmare
  righe di registro. Non può leggere identità né abbinamenti, che restano
  avvolti per le chiavi degli utenti e di recupero. Il foglio va custodito come
  prima: in cassaforte.
- Distrutta la chiave di epoca a fine anno, nemmeno queste chiavi si aprono più
  dai vecchi backup.
