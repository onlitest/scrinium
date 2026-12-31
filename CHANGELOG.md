# Changelog

Formato: [Keep a Changelog](https://keepachangelog.com/it/1.1.0/); versioni
[SemVer](https://semver.org/lang/it/).

Ogni modifica che chi usa Scrinium può notare aggiunge una voce sotto «Non
rilasciato», nello stesso commit. `make release` la sposta sotto la nuova
versione e la usa come testo della release.

## [Non rilasciato]

## [0.1.0] - 2026-12-31

### Aggiunto
- App per Windows e macOS su un solo computer, oppure server d'istituto con
  Docker. Senza servizi cloud.
- Primo avvio guidato: scuola, account del dirigente, secondo fattore e foglio
  di recupero.
- Importazione di classi e studenti da Excel; nomi cifrati prima di lasciare il
  dispositivo.
- Iniziative IA con pseudonimi casuali, diversi per anno e iniziativa, in più
  formati e con password iniziali facoltative.
- Iniziative da modello, con il file degli account già pronto per Google
  Workspace.
- File CSV di soli pseudonimi per la piattaforma e tagliandi da stampare per
  consegnare le credenziali.
- Docenti invitati con un codice di attivazione e abilitati per singola
  iniziativa e periodo.
- Ricerca dello studente a partire dallo pseudonimo, con causale obbligatoria.
- Registro delle consultazioni che rileva le manomissioni, con prova di data
  OpenTimestamps ed esportazione in PDF.
- Server dietro un proxy HTTPS: con `SCRINIUM_TRUSTED_PROXIES` il registro salva
  l'indirizzo di chi consulta, non quello del proxy.
- Backup e ripristino, recupero dell'accesso con il foglio e rotazione delle
  chiavi.
- Chiusura dell'anno con cancellazione irreversibile e verbale.
- Verbale di autorizzazione, fascicolo dell'iniziativa e scheda tecnica in PDF.
- La scheda tecnica distingue chi gestisce Scrinium: con un partner tecnologico
  contiene la sua dichiarazione, con i suoi dati; altrimenti l'auto-attestazione
  della scuola.
- Collegamenti alle guide su scrinium.onlitest.it dalle pagine principali, da
  «Informazioni» e dal menu dell'app desktop.
- Segnalazione degli errori per email o su GitHub, dalla pagina «Informazioni» e dal
  menu dell'app desktop.
- «Facci sapere che usi Scrinium» apre il modulo sul sito.
- Una nuova password deve avere anche una maiuscola, una minuscola e un numero. Le
  password già scelte continuano a funzionare.
- Conferma prima di uscire dalla pagina, o di chiudere l'app, con un foglio di
  recupero non ancora verificato.
- Avviso quando esce una nuova versione, con le novità e il link per scaricarla. Si
  disattiva da «Informazioni»; Scrinium non invia la versione in uso né altri dati.
- I nomi delle colonne restano visibili mentre si scorre una tabella.
- La pagina «Informazioni» dice che Scrinium è sviluppato con l'aiuto
  dell'intelligenza artificiale e revisionato da persone reali.

### Modificato
- Testi più precisi in tutta l'app e nei PDF, per esempio «chiedere il parere
  dell'RPD» e «prima riga alterata».
- I limiti dichiarati nella scheda tecnica spiegano i termini che usano, per esempio
  che cos'è il foglio di recupero e quando un account si blocca.

### Corretto
- Quando le chiavi si richiudono dopo 15 minuti di inattività, Scrinium chiede
  la password sopra la pagina aperta: moduli e dialoghi restano compilati.
- Senza password iniziale, le istruzioni predefinite del tagliando non ne parlano
  più.
- Nel registro «Nuova password» e «Recupero dello pseudonimo» sono due operazioni
  distinte.
- La chiusura dell'anno spiega che cosa del registro si potrà ancora leggere.
- Dopo un nuovo foglio di recupero, Scrinium chiede di fare un backup prima di
  distruggere quello precedente.
