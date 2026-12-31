# User story – fase 1 (servizio locale)

Le 38 storie coprono ogni operazione del modello dati della fase 1. Ogni
storia ha un codice, il ruolo, l'obiettivo e i criteri di accettazione da
trasformare in test. Ruoli e regole trasversali sono in
[01 · Contesto e requisiti](01-contesto-e-requisiti.md#ruoli).

Regole valide per tutte le storie:
- ogni scrittura produce una riga in `AUDIT_LOG`; ogni accesso a dati di
  `CREDENZIALE` produce una riga in `CONSULTAZIONE`;
- le operazioni sensibili (reidentificazione, export, stampa, revoca,
  cancellazione, rotazione chiavi) chiedono di ripetere l'MFA se l'ultima
  verifica è più vecchia di 15 minuti;
- il personale ATA non ha mai un account;
- nessuna funzione invia dati verso un sistema IA: l'unica uscita verso il
  Dominio B è un file scaricato da una persona.

## 1. Installazione e configurazione iniziale

**US-01 · Installare l'app** — Come DS, voglio installare l'app sul PC della scuola con un installer firmato, così da usarla senza assistenza tecnica.
- [ ] L'installer è firmato e Windows non mostra avvisi di SmartScreen.
- [ ] L'app si apre in una finestra propria, senza browser.
- [ ] Il database viene creato nella cartella dati dell'utente, non in quella del programma.

**US-02 · Configurare la scuola e il primo DS** — Come DS, al primo avvio voglio inserire codice meccanografico e denominazione e creare il mio account, così che l'app sia pronta all'uso.
- [ ] Codice meccanografico e denominazione sono obbligatori e vengono salvati in `SCUOLA`.
- [ ] Il DS sceglie una password (minimo 14 caratteri con maiuscole, minuscole e numeri, verifica di robustezza) e registra l'MFA: passkey via QR come prima scelta, TOTP come alternativa.
- [ ] Il browser genera la coppia di chiavi del DS; la chiave privata è salvata solo cifrata con la password.
- [ ] Finché l'MFA non è attivo non si può fare nient'altro.

**US-03 · Leggere l'informativa iniziale** — Come DS, voglio vedere al primo avvio a cosa serve l'app e quali documenti dovrò produrre, così da capire gli obblighi del DM 215/2026.
- [ ] Una schermata riassume ruoli, cancellazione annuale e divieto di account per il personale ATA.
- [ ] Il DS conferma la lettura; la conferma è registrata in `AUDIT_LOG`.

## 2. Utenti e abilitazioni

**US-04 · Invitare un docente** — Come DS, voglio creare l'account di un docente, così che possa lavorare sulle iniziative a cui lo abiliterò.
- [ ] Il DS inserisce nome, cognome e ruolo; l'app genera un codice di attivazione monouso valido 72 ore.
- [ ] Il ruolo può essere solo DS o docente.
- [ ] Con il codice, l'app spiega al DS come consegnarlo e che cosa succede dopo.

**US-05 · Attivare il proprio account** — Come docente, voglio attivare l'account con il codice ricevuto, scegliere la password e registrare l'MFA.
- [ ] Il codice scade dopo l'uso o dopo 72 ore.
- [ ] La coppia di chiavi nasce nel browser del docente; al server arrivano solo la chiave pubblica e la privata cifrata.
- [ ] Dopo l'attivazione il DS deve completare US-06 per dare al docente l'accesso ai dati.

**US-06 · Dare accesso all'anagrafica e all'anno** — Come DS, voglio consegnare al docente la chiave anagrafica e la chiave dell'anno, così che possa vedere l'elenco studenti.
- [ ] Il browser del DS avvolge le due chiavi con la chiave pubblica del docente.
- [ ] Il DS verifica l'impronta della chiave pubblica del docente, mostrata a entrambi, prima di confermare.

**US-07 · Abilitare un docente a un'iniziativa** — Come DS, voglio abilitare un docente a un'iniziativa per un periodo definito, così che possa gestirne le credenziali.
- [ ] Si crea una riga `ABILITAZIONE` con `data_inizio`, `data_fine` (non oltre la scadenza dell'iniziativa) e `autorizzato_da`.
- [ ] La chiave dell'iniziativa viene avvolta per il docente nel browser del DS.
- [ ] Alla `data_fine` l'accesso si chiude da solo.
- [ ] Ogni 90 giorni l'app ricorda al DS di riesaminare le abilitazioni; il riesame aggiorna `data_ultimo_riesame`.

**US-08 · Revocare un utente** — Come DS, voglio revocare l'abilitazione o l'intero account di un docente, con effetto immediato.
- [ ] Le copie avvolte delle chiavi del docente vengono cancellate subito.
- [ ] L'app propone la rotazione delle chiavi coinvolte (US-11) e spiega perché.
- [ ] L'account sospeso non può accedere; la revoca e il motivo vengono riportati in `AUDIT_LOG`.

> Fetta 3: US-04…US-08 sono implementate. Si invita un docente o un altro DS;
> il codice si attiva dalla pagina `/attiva`. La consegna delle chiavi (US-06)
> richiede il confronto dell'impronta. La revoca (US-08) cancella subito chiavi
> avvolte, abilitazioni e sessioni, ed è rifiutata se toglierebbe l'ultima
> copia di una chiave; la proposta di rotazione c'è dalla fetta 4. Vedi la
> [specifica della fetta 3](specs/fetta-3.md).

**US-37 · Cambiare la propria password** — Come DS o docente, voglio cambiare la mia password, così da sostituirla se temo che qualcuno la conosca.
- [ ] Servono la password attuale e un codice MFA; la nuova rispetta le stesse regole di US-02 e va ripetuta.
- [ ] Il browser ricifra la chiave privata con la nuova password: la coppia di chiavi e gli accessi ai dati non cambiano.
- [ ] La sostituzione è atomica: se si interrompe, resta valida la password precedente.
- [ ] Le altre sessioni aperte dell'utente si chiudono; il cambio finisce in `AUDIT_LOG`, senza la password.

**US-38 · Riattivare un docente che ha dimenticato la password** — Come DS, voglio generare un nuovo codice di attivazione per un docente che ha dimenticato la password, così che possa tornare a lavorare senza creare un altro account.
- [ ] Il DS ripete l'MFA e conferma dopo aver letto che cosa succede: le vecchie chiavi del docente non sono recuperabili.
- [ ] Il codice è monouso e vale 72 ore, come in US-04; generarne un altro annulla il precedente.
- [ ] Da subito il docente non entra più con le vecchie credenziali: sessioni e copie avvolte delle sue chiavi vengono cancellate. L'operazione è rifiutata se toglierebbe l'ultima copia di una chiave.
- [ ] Il docente sceglie una nuova password e registra di nuovo l'MFA; nel browser nasce una nuova coppia di chiavi.
- [ ] Username, abilitazioni e storico restano; il DS riconsegna le chiavi dopo il confronto dell'impronta (US-06, US-07).
- [ ] Generazione del codice e riattivazione vengono riportati in `AUDIT_LOG`.

> Fetta 6: US-37 nella pagina «Il tuo account», US-38 nella pagina «Utenti» con
> «Password dimenticata». I backup fatti prima del cambio si aprono ancora con
> la password precedente. Un DS che ha perso la password usa il foglio di
> recupero (US-34). Vedi la [specifica della fetta 6](specs/fetta-6.md).

## 3. Anno scolastico e chiavi

**US-09 · Aprire un anno scolastico** — Come DS, voglio aprire il nuovo anno scolastico, così da creare classi e iniziative per quell'anno.
- [ ] Il browser genera la chiave dell'anno e la coppia di chiavi di recupero dell'anno.
- [ ] Si può aprire un anno solo se il precedente è chiuso o se ne mancano meno di 60 giorni alla fine.
- [ ] La chiave dell'anno viene avvolta per il DS, per la chiave di recupero (`chiave_anno_recupero`) e, su conferma, per i docenti già attivi.

**US-10 · Custodire la chiave di recupero** — Come DS, voglio stampare la chiave privata di recupero, così da poter recuperare l'accesso se perdo la password.
- [ ] Si stampa come QR e, come riserva, in parole BIP-39 in italiano (24 per la chiave di recupero e 24 per la chiave di epoca), con correzione d'errore al livello massimo (H). Sotto il QR c'è un codice di controllo di 8 caratteri.
- [ ] L'app non salva mai la chiave privata di recupero. Il foglio riporta anche la chiave di epoca dell'anno («Chiave dei backup» nell'interfaccia), che serve a ripristinare un backup su un altro PC (US-33).
- [ ] Prima di proseguire il DS verifica la stampa: scansiona il QR con la webcam o con il telefono, oppure digita il codice di controllo.
- [ ] Il foglio indica di custodirlo in busta sigillata nella cassaforte della scuola e vieta di consegnarlo al personale ATA.

**US-11 · Ruotare una chiave** — Come DS, voglio ruotare la chiave anagrafica o quella di un'iniziativa, così che un utente revocato non possa usare una copia della vecchia chiave.
- [ ] Il browser del DS genera la nuova chiave, ricifra i record e la avvolge per ogni utente ancora autorizzato e per il recupero.
- [ ] Gli altri utenti continuano a entrare senza fare nulla.
- [ ] L'operazione è atomica: se si interrompe, resta valida la chiave precedente. La vecchia chiave si distrugge solo dopo un nuovo backup riuscito e verificato (US-32).

> Fetta 4: US-11 è implementata nella pagina «Backup e chiavi». Dopo la
> rotazione l'app propone di cancellare i backup precedenti, che si aprono
> ancora con la vecchia chiave. Vedi la
> [specifica della fetta 4](specs/fetta-4.md#6-rotazione-us-11-solo-ds).

## 4. Studenti e classi

**US-12 · Importare studenti e classi da CSV** — Come DS o docente, voglio importare l'export CSV del registro elettronico, così da non inserire gli studenti a mano.
- [ ] Una procedura guidata associa le colonne del file a nome, cognome, email, external_id, classe, sezione, indirizzo o plesso.
- [ ] Le colonne non associate vengono scartate e non salvate.
- [ ] Ogni riga deve avere almeno uno tra nome, cognome, email ed external_id; le righe non valide sono mostrate e non importate.
- [ ] Gli studenti già presenti, riconosciuti per external_id o email, vengono aggiornati e non duplicati.
- [ ] Il file sorgente non viene copiato né conservato dall'app.

> Fetta 1: al posto dell'export CSV con associazione delle colonne si usa un
> **modello Excel** fisso (`/assets/modello-import-studenti.xlsx`), letto solo
> nel browser. Vedi [08](08-documenti-e-stampe.md#modello-excel-per-limport-degli-studenti)
> e la [specifica, §8](specs/fetta-1.md#8-import-da-excel).

**US-13 · Gestire uno studente a mano** — Come DS o docente, voglio aggiungere, correggere o assegnare a una classe un singolo studente.
- [ ] Valgono le stesse regole di validazione dell'import.
- [ ] I campi anagrafici sono cifrati nel browser prima dell'invio.

**US-14 · Consultare l'elenco studenti** — Come DS o docente, voglio vedere e filtrare l'elenco degli studenti per classe, senza vedere gli pseudonimi.
- [ ] L'elenco mostra anagrafica, classe e le iniziative a cui lo studente partecipa, mai id_ia o password.
- [ ] Questa vista non genera righe in `CONSULTAZIONE`.

> Fetta 3: le iniziative dello studente stanno nella sua scheda, che si apre dal
> nome nell'elenco.

**US-15 · Pulire gli studenti** — Come DS, voglio cancellare tutti gli studenti non associati a iniziative IA in corso, così da non tenere dati inutili.
- [ ] Prima della conferma l'app mostra quanti e quali studenti verranno cancellati.
- [ ] La cancellazione ruota la chiave anagrafica (US-11): i record cancellati diventano illeggibili anche nei backup. La pulizia fa subito un nuovo backup nella destinazione configurata; la vecchia chiave viene distrutta solo dopo che quel backup è stato scritto e verificato. Se la destinazione non è disponibile, la pulizia non parte.
- [ ] Viene prodotto un verbale PDF con numero di studenti, data ed esecutore, senza nomi.
- [ ] Il DS la avvia quando vuole, separatamente dalla chiusura dell'anno. Alla fine l'app propone di cancellare i backup precedenti e spiega che, finché esistono, la cancellazione richiesta dalla norma non è completa.

## 5. Iniziative IA

**US-16 · Creare un'iniziativa** — Come DS, voglio registrare un'iniziativa IA con le sue informazioni, così da poterne generare le credenziali.
- [ ] Campi obbligatori: nome, sistema_ia, partner_ia, finalità, coorti, data_scadenza; facoltativi: descrizione, richiede_pwd_iniziale.
- [ ] La `data_attivazione` è impostata dall'app.
- [ ] La `data_scadenza` propone il 31/08 dell'anno e non può superarlo, salvo una forzatura motivata dal DS, registrata in `AUDIT_LOG`.
- [ ] Il browser genera la chiave dell'iniziativa e la avvolge per il DS e per la chiave di recupero dell'anno.
- [ ] Il formato del nome utente IA si sceglie alla creazione, con un prefisso e un suffisso facoltativi (per esempio `@scuola.edu.it`, se la piattaforma vuole un'email).
- [ ] Finalità e descrizione mostrano l'avviso di non inserire dati personali.
- [ ] Le istruzioni per lo studente stampate sul tagliando si scrivono per ogni iniziativa, anche dopo la creazione, partendo da un testo predefinito e con l'anteprima del tagliando.

**US-17 · Produrre il verbale di autorizzazione** — Come DS, voglio generare il verbale di autorizzazione dell'iniziativa precompilato, così da firmarlo e protocollarlo.
- [ ] Il PDF segue il modello §15.1 dell'Allegato, con i dati dell'iniziativa e l'elenco dei docenti abilitati.
- [ ] RPD/DPO e modalità di informazione si salvano una volta per tutta la scuola; date, parere e riesame con l'iniziativa. Sono tutti facoltativi: i campi vuoti restano in bianco, da compilare a mano.
- [ ] Le coorti sono descritte senza dettagli identificativi.

**US-18 · Sospendere o riattivare un'iniziativa** — Come DS, voglio sospendere un'iniziativa, così che nessuno possa consultarne o stamparne le credenziali finché non la riattivo.
- [ ] Le credenziali passano a Sospesa insieme all'iniziativa e tornano Attive alla riattivazione.
- [ ] L'app ricorda di sospendere le utenze anche sulla piattaforma IA.

**US-19 · Scadenza automatica** — Come sistema, voglio chiudere le iniziative e le credenziali scadute, così che nessuna utenza resti attiva oltre la data prevista.
- [ ] Il controllo gira a ogni avvio e una volta al giorno se l'app resta aperta.
- [ ] Iniziativa e credenziali passano allo stato Scaduta, da aggiungere ai quattro stati dell'Allegato; il DS riceve un riepilogo al primo accesso.
- [ ] 30 giorni prima della scadenza l'app avvisa il DS.

**US-42 · Creare un'iniziativa da un modello** — Come DS, voglio partire da un modello per la piattaforma che uso, così da non dover ricostruire a mano impostazioni e file degli account.
- [ ] Accanto a «Nuova iniziativa» si sceglie la piattaforma; «Altra piattaforma» apre il modulo generico.
- [ ] Con Google Workspace il file ha le colonne richieste da Google; il nome dell'account è l'inizio dello pseudonimo, il cognome richiama l'iniziativa, mai dati dello studente.
- [ ] Una nuova esportazione comprende solo gli account nuovi, salvo scelta diversa.
- [ ] Per gli account revocati o scaduti si scarica un file che li sospende.
- [ ] La guida alla console della piattaforma sta sul sito, non nel programma.

> US-42: provata su una console Google vera. Vedi la [specifica](specs/modelli-iniziativa.md).

> Fetta 2: US-16, US-18 e US-19 sono implementate, solo per il DS. Il
> controllo delle scadenze gira all'avvio e all'inizio di ogni richiesta su
> iniziative e credenziali, al posto del controllo giornaliero; il riepilogo
> compare sulla dashboard finché il DS non ne prende nota. Il verbale (US-17)
> è previsto. Vedi la [specifica della fetta 2](specs/fetta-2.md).

## 6. Credenziali

**US-20 · Generare le credenziali** — Come DS o docente abilitato, voglio generare le credenziali per gli studenti scelti di un'iniziativa, per classe o uno per uno.
- [ ] Ogni id_ia è di 128 bit casuali, unico, mostrato nel formato concordato.
- [ ] Se l'iniziativa lo richiede, la password iniziale ha almeno 60 bit di entropia, senza caratteri ambigui, a gruppi.
- [ ] id_ia e password sono cifrati con la chiave dell'iniziativa; si salva anche l'indice HMAC.
- [ ] Uno studente ha al massimo una credenziale attiva per iniziativa.

**US-21 · Esportare gli pseudonimi verso la piattaforma IA** — Come DS o docente abilitato, voglio scaricare un CSV con le sole utenze da creare sulla piattaforma IA.
- [ ] Il file contiene solo id_ia ed eventualmente password iniziale: nessun nome, classe, email o external_id.
- [ ] Prima del salvataggio l'app controlla il contenuto e blocca il file se trova altre colonne.
- [ ] L'operazione richiede una causale e genera una riga in `CONSULTAZIONE` con tipo export.
- [ ] L'app avvisa che il file va cancellato dopo il caricamento sulla piattaforma.

**US-22 · Stampare i fogli di consegna** — Come DS o docente abilitato, voglio stampare i tagliandi delle credenziali di una classe o di singoli studenti.
- [ ] Il layout segue il foglio di consegna: matrice con il nome staccabile, credenziali, avvisi, istruzioni dell'iniziativa per lo studente.
- [ ] Al posto del primo tagliando ci sono le istruzioni per chi prepara e per chi consegna, con un'infografica su piega a Z e pinzatura; il tagliando chiuso mostra solo scuola, classe e nome.
- [ ] L'avviso sull'uso dell'IA e il divieto di inserire dati personali ci sono sempre e non si modificano.
- [ ] Ogni classe inizia su un foglio nuovo e classi diverse non compaiono mai sullo stesso foglio; con più classi selezionate le istruzioni per la consegna si ripetono all'inizio di ogni classe, con classe e numero di tagliandi.
- [ ] Il PDF viene generato in memoria e mandato alla stampante, senza file nella cartella Download.
- [ ] La stampa genera una riga in `CONSULTAZIONE` con tipo stampa e causale «consegna credenziali»; una ristampa richiede una causale scritta.

**US-23 · Rigenerare una password** — Come docente abilitato, voglio rigenerare la password iniziale di uno studente che l'ha persa.
- [ ] La nuova password sostituisce la vecchia, che non resta salvata.
- [ ] L'app ricorda di aggiornare la password anche sulla piattaforma IA.

**US-24 · Revocare o sospendere una credenziale** — Come DS o docente abilitato, voglio revocare subito la credenziale di uno studente, ad esempio se ha inserito dati personali nel sistema IA.
- [ ] Lo stato cambia e si salvano `data_revoca` e `motivo_revoca`, obbligatorio.
- [ ] Una credenziale revocata non si riattiva: se serve, se ne genera una nuova con un nuovo id_ia.
- [ ] L'app ricorda di disattivare l'utenza anche sulla piattaforma IA.

**US-25 · Nuova credenziale per uno studente** — Come docente abilitato, voglio dare una nuova credenziale a uno studente la cui utenza è stata compromessa.
- [ ] La vecchia credenziale viene revocata con motivo «sostituzione» e se ne crea una nuova, con un nuovo id_ia.
- [ ] Le due credenziali non sono collegate tra loro fuori dal Dominio A.

> Fetta 2: US-20…US-25 sono implementate per il DS; dalla fetta 3 anche per i
> docenti abilitati all'iniziativa. Export, stampa, nuova password,
> revoca e sostituzione richiedono lo step-up. I tagliandi si compongono nel
> browser e si stampano dall'anteprima, con le cifre in grassetto; il
> formato dello pseudonimo (esadecimale, base32 o sillabe, prefisso e suffisso facoltativi) si
> sceglie per iniziativa. La sospensione di una singola credenziale non c'è:
> le credenziali si sospendono con l'iniziativa. Vedi la
> [specifica della fetta 2](specs/fetta-2.md).

## 7. Consultazione e reidentificazione

**US-26 · Risalire allo studente da uno pseudonimo** — Come docente abilitato, voglio inserire un id_ia e sapere a quale studente corrisponde, per sostenerlo nel suo percorso.
- [ ] Prima della ricerca il docente sceglie una causale (supporto didattico, sicurezza, audit) e può aggiungere una nota.
- [ ] Il server scrive la riga in `CONSULTAZIONE` e solo dopo restituisce la riga cifrata trovata tramite indice HMAC.
- [ ] La ricerca è limitata alle iniziative a cui il docente è abilitato; uno pseudonimo di altre iniziative dà «non trovato», senza rivelare che esiste.
- [ ] Il risultato resta a schermo al massimo 2 minuti e non si può copiare in blocco.

**US-27 · Vedere lo pseudonimo di uno studente** — Come docente abilitato, voglio partire dallo studente e vedere il suo id_ia per un'iniziativa.
- [ ] Valgono la causale obbligatoria e la registrazione in `CONSULTAZIONE`.
- [ ] Si vede una sola credenziale alla volta.

**US-28 · Tentativo non autorizzato** — Come sistema, voglio registrare ogni tentativo di consultazione non consentito e segnalare quelli ripetuti.
- [ ] Un tentativo senza causale, fuori abilitazione o con MFA scaduta produce una riga con esito negato.
- [ ] Dopo 5 tentativi negati in 10 minuti l'account si blocca e il DS viene avvisato al primo accesso.

> Fetta 3: US-26…US-28 sono implementate: US-26 nella pagina «Ricerca
> pseudonimo», US-27 nella scheda dello studente. Serve l'abilitazione attiva anche al DS. Una ricerca senza corrispondenza è
> registrata ma non conta per il blocco, che dura 30 minuti; il DS vede
> l'avviso sulla dashboard. Vedi la [specifica della fetta 3](specs/fetta-3.md).

## 8. Audit e verifica dei log

**US-29 · Consultare il registro** — Come DS, voglio vedere e filtrare il registro delle consultazioni e l'audit, così da controllare chi ha fatto cosa.
- [ ] Filtri per utente, iniziativa, tipo di operazione, esito, periodo.
- [ ] I valori «prima/dopo» si decifrano solo nel browser del DS e solo per l'anno in corso.
- [ ] L'export PDF segue il modello §15.2 dell'Allegato; l'export è a sua volta registrato.

**US-30 · Verificare l'integrità** — Come DS, voglio verificare con un clic che i log non siano stati alterati.
- [ ] L'app ricalcola la catena di hash e controlla le prove OpenTimestamps disponibili.
- [ ] Il risultato indica la prima riga alterata, se esiste, e produce un report PDF firmato dall'app.
- [ ] La verifica funziona anche sui log degli anni chiusi, il cui contenuto non è più leggibile.

**US-31 · Ancorare i log** — Come sistema, voglio ancorare ogni giorno il digest della catena con OpenTimestamps.
- [ ] Senza connessione il digest resta in coda e viene inviato alla prima connessione.
- [ ] Le prove ricevute si salvano accanto al digest; esce dal PC solo l'hash.
- [ ] Fase 2: su richiesta del DS il verbale di cancellazione e il report di audit ricevono una marca temporale qualificata. Nella fase 1 basta la prova OpenTimestamps riportata nel verbale.

> Fetta 7: US-29…US-31. La verifica controlla anche il registro delle
> consultazioni; la marca temporale qualificata resta alla fase 2. Vedi la
> [specifica della fetta 7](specs/fetta-7.md).

**US-39 · Scaricare il fascicolo dell'iniziativa** — Come DS, voglio il fascicolo che l'Allegato tecnico chiede prima di avviare un'iniziativa, già compilato dove possibile, così da completarlo e firmarlo con il parere dell'RPD.
- [ ] Un PDF per iniziativa, dalla sua pagina: documenti da conservare (§6), checklist §15.3, docenti autorizzati e, da staccare, la checklist §15.5 per il fornitore dell'IA.
- [ ] «Sì» compare solo per ciò che Scrinium garantisce o ha controllato in quel momento; il resto si compila a mano.
- [ ] Nessun nome di studente e nessuno pseudonimo; la generazione finisce in `AUDIT_LOG`.

**US-40 · Scaricare la scheda tecnica della scuola** — Come DS, voglio un documento tecnico che valga per tutte le iniziative, così da allegarlo a ogni fascicolo.
- [ ] Un PDF per installazione: checklist §15.4, dichiarazione da firmare (§13), limiti dichiarati.
- [ ] Il DS indica chi gestisce Scrinium: con un partner tecnologico la dichiarazione riporta i suoi dati e la firma lui; altrimenti la scuola auto-attesta e firma il DS. Senza una scelta la scheda non si scarica.
- [ ] Il controllo di non-ricongiungimento confronta le rotte dell'installazione in uso con l'elenco approvato della versione; le rotte si elencano solo se il controllo fallisce.
- [ ] La generazione finisce in `AUDIT_LOG`.

> Fetta 8: US-39 nella scheda «Fascicolo» dell'iniziativa, US-40 nella pagina
> «Anno scolastico». Vedi la [specifica della fetta 8](specs/fetta-8.md).

**US-41 · Sapere chi sviluppa Scrinium** — Come utente, voglio sapere chi sviluppa il programma e come scrivergli, così da conoscerne gli altri servizi e contribuire ai prossimi sviluppi.
- [ ] Versione, licenza, codice sorgente e presentazione di Onlitest APS stanno in una pagina raggiungibile da ogni schermata di lavoro.
- [ ] Il riquadro nella dashboard si nasconde con un clic e non torna.
- [ ] Per far sapere che si usa Scrinium si compila un modulo sul sito: l'app non dice chi la usa.
- [ ] Un errore si segnala per email, senza account, oppure su GitHub; la pagina spiega la differenza e ricorda di non scrivere dati personali.
- [ ] La pagina dice che il programma è sviluppato con l'aiuto dell'intelligenza artificiale e revisionato da persone reali.

> Vedi la [specifica](specs/informazioni.md).

**US-43 · Sapere se c'è una nuova versione** — Come DS, voglio che Scrinium mi avvisi quando esce una nuova versione, così da ricevere le correzioni, comprese quelle di sicurezza.
- [ ] Una finestra dice quale versione è uscita, che cosa cambia e dove scaricarla; chiusa la finestra, resta un avviso nella dashboard.
- [ ] Il sito può segnalare un problema di una versione precisa, con una gravità.
- [ ] Il controllo si disattiva; da disattivato non esce nessuna richiesta.
- [ ] La richiesta è uguale per tutti: non contiene la versione in uso né dati della scuola.
- [ ] Scrinium non scarica e non installa nulla da solo.

> Vedi la [specifica](specs/aggiornamenti.md).

## 9. Backup e recupero

**US-32 · Fare un backup** — Come DS, voglio salvare un backup su una chiavetta o su un NAS, così da non perdere i dati se il PC si rompe.
- [ ] Il backup è un unico file con il database così com'è: i dati sensibili restano cifrati. Non contiene la chiave di epoca dell'anno, che sta solo nell'archivio chiavi del sistema operativo e sul foglio di recupero: senza di essa le chiavi avvolte nel backup non si aprono.
- [ ] Il file contiene una firma che permette di rilevarne l'alterazione.
- [ ] L'app ricorda il backup se l'ultimo ha più di 7 giorni.

**US-33 · Ripristinare un backup** — Come DS, voglio ripristinare un backup su un PC nuovo.
- [ ] Il ripristino rifiuta i file alterati. Su un PC nuovo chiede la chiave di epoca dell'anno dal foglio di recupero; per un anno già cancellato quella chiave non esiste più, quindi i suoi dati restano illeggibili.
- [ ] Dopo il ripristino gli utenti entrano con le loro password di sempre.

**US-34 · Recuperare l'accesso** — Come DS, voglio usare la chiave di recupero quando ho perso la password o quando subentra un nuovo DS.
- [ ] Si scansiona il QR della chiave stampata, con la webcam o con il telefono, oppure si digitano le parole di riserva.
- [ ] Il DS crea una nuova password e una nuova coppia di chiavi; le chiavi dati vengono avvolte di nuovo per lui.
- [ ] L'operazione è registrata in `AUDIT_LOG` e l'app consiglia di generare subito una nuova chiave di recupero.

> Fetta 4: US-32…US-34 sono implementate. Il backup è anche automatico, una
> volta al giorno. Il foglio si inserisce a parole; la scansione del QR è
> prevista. Il ripristino funziona solo su un'installazione nuova. Vedi la
> [specifica della fetta 4](specs/fetta-4.md).

## 10. Chiusura dell'anno e cancellazione

**US-35 · Chiudere l'anno scolastico** — Come DS, voglio chiudere l'anno con una procedura guidata, così da rispettare la cancellazione irreversibile prevista dal DM art. 6 c. 15.
- [ ] L'app elenca cosa verrà distrutto: credenziali e pseudonimi dell'anno, chiavi delle iniziative, chiave dell'anno, chiave di epoca, chiave di recupero dell'anno.
- [ ] Per ogni iniziativa con scadenza forzata oltre il 31/08 il DS sceglie, con una motivazione: chiuderla in anticipo; prorogarla nel nuovo anno con le stesse credenziali; prorogarla con credenziali nuove, cioè una nuova iniziativa con gli stessi studenti che parte oggi. Senza una scelta la chiusura non prosegue.
- [ ] Le chiavi vengono distrutte nel database e nell'archivio chiavi del sistema operativo; poi i record di `CREDENZIALE` dell'anno vengono cancellati fisicamente.
- [ ] I log dell'anno restano verificabili. Date, utenti, operazioni e causali si leggono ancora; note e dettagli, cifrati con la chiave dell'anno, no.
- [ ] Il DS deve confermare di aver distrutto il foglio della chiave di recupero dell'anno.

**US-36 · Produrre il verbale di cancellazione** — Come DS, voglio un verbale della cancellazione da firmare e conservare.
- [ ] Il PDF riporta data, oggetto della cancellazione, numero di credenziali distrutte, esito, esecutore, impronta dell'ultimo digest dei log e prova OpenTimestamps.
- [ ] In fase 2, facoltativa una marca temporale qualificata.
- [ ] Il verbale non contiene nomi né pseudonimi.

## Tracciabilità

Stato: ✅ = implementata nella **fetta 1** ([specifica](specs/fetta-1.md)),
nella **fetta 2** ([specifica](specs/fetta-2.md)), nella **fetta 3**
([specifica](specs/fetta-3.md)), nella **fetta 4**
([specifica](specs/fetta-4.md)), nella **fetta 5**
([specifica](specs/fetta-5.md)), nella **fetta 6**
([specifica](specs/fetta-6.md)), nella **fetta 7**
([specifica](specs/fetta-7.md)) o nella **fetta 8**
([specifica](specs/fetta-8.md)), con i test indicati; le altre sono previste. Package con «*» sono previsti e
non ancora presenti. Percorsi del frontend relativi a `web/src/app/`.

| US | Stato e test | Backend | Frontend | Tabelle | Documenti |
|---|---|---|---|---|---|
| 01 | — | `desktop/`, pipeline `desktop:*` | — | — | [02](02-architettura.md), [11](11-repository-ci-e-rilascio.md) |
| 02–03 | ✅ fetta 1 · [setup_test.go](../test/api/setup_test.go), [audit_test.go](../test/api/audit_test.go), [e2e 01-first-run](../web/e2e/01-first-run.spec.ts) | `internal/school`, `internal/users`, `internal/audit` | `features/setup` | `school`, `app_user`, `activation_code`, `audit_log` | [03](03-modello-crittografico.md), [09](09-sicurezza-e-conformita.md), [12](12-autenticazione-oidc.md) |
| 04, 06 | ✅ fetta 3 · [users_invite_test.go](../test/api/users_invite_test.go), [access_keys_test.go](../test/api/access_keys_test.go), [fingerprint.spec.ts](../web/src/app/core/crypto/fingerprint.spec.ts), [keyring-refresh.spec.ts](../web/src/app/core/session/keyring-refresh.spec.ts), [e2e 05-teachers](../web/e2e/05-teachers.spec.ts) | `internal/users`, `internal/grants` | `features/teachers`, `features/activation`, `features/waiting`, `core/crypto`, `core/access` | `app_user`, `activation_code`, `user_year_key`, `user_registry_key` | [03](03-modello-crittografico.md#autorizzare-un-docente-us-06-us-07), [12](12-autenticazione-oidc.md) |
| 05 | ✅ fetta 1 · [activation_test.go](../test/api/activation_test.go), [login_test.go](../test/api/login_test.go), [session_test.go](../test/api/session_test.go), [nocookies_test.go](../test/api/nocookies_test.go), [password.spec.ts](../web/src/app/core/crypto/password.spec.ts), [keys.spec.ts](../web/src/app/core/crypto/keys.spec.ts), [keyring.service.spec.ts](../web/src/app/core/session/keyring.service.spec.ts), [e2e 01-first-run](../web/e2e/01-first-run.spec.ts), [e2e 02-login-unlock](../web/e2e/02-login-unlock.spec.ts) | `internal/users`, `internal/idp`, `internal/auth`, `internal/totp` | `features/setup`, `features/auth`, `core/session`, `core/crypto` | `app_user`, `activation`, `login_failure`, `user_session` | [12](12-autenticazione-oidc.md#associazione-dellidentità-invito-e-attivazione) |
| 07–08 | ✅ fetta 3, proposta di rotazione dalla fetta 4 · [rotation_notices_test.go](../test/api/rotation_notices_test.go), [grants_manage_test.go](../test/api/grants_manage_test.go), [grants_review_test.go](../test/api/grants_review_test.go), [users_revoke_test.go](../test/api/users_revoke_test.go), [users_last_key_holder_test.go](../test/api/users_last_key_holder_test.go), [e2e 05-teachers](../web/e2e/05-teachers.spec.ts) | `internal/grants`, `internal/users` | `features/initiatives/grants`, `features/teachers` | `initiative_grant`, `app_user` | [07](07-ciclo-di-vita.md#abilitazione) |
| 37–38 | ✅ fetta 6 · [password_change_test.go](../test/api/password_change_test.go), [reactivation_test.go](../test/api/reactivation_test.go), [grants_without_key_test.go](../test/api/grants_without_key_test.go), [password-change.service.spec.ts](../web/src/app/core/session/password-change.service.spec.ts), [e2e 13-password-reactivation](../web/e2e/13-password-reactivation.spec.ts) | `internal/users`, `internal/idp`, `internal/grants` | `features/account`, `features/teachers`, `features/activation`, `core/session` | `app_user`, `activation_code`, `user_year_key`, `user_registry_key`, `initiative_grant` | [03](03-modello-crittografico.md), [12](12-autenticazione-oidc.md) |
| 09–10 | ✅ fetta 1, anni successivi dalla fetta 5 · [schoolyears_test.go](../test/api/schoolyears_test.go), [recovery.spec.ts](../web/src/app/core/crypto/recovery.spec.ts), [wrap.spec.ts](../web/src/app/core/crypto/wrap.spec.ts), [envelope.spec.ts](../web/src/app/core/crypto/envelope.spec.ts), [e2e 01-first-run](../web/e2e/01-first-run.spec.ts), [e2e 11-year-closing](../web/e2e/11-year-closing.spec.ts) | `internal/years`, `internal/keystore` | `features/setup`, `features/year`, `core/years`, `core/crypto` | `school_year`, `user_year_key`, `user_registry_key` | [03](03-modello-crittografico.md#operazioni), [ADR 0008](adr/0008-strato-di-epoca-lato-server.md) |
| 11 | ✅ fetta 4 · [rotation_test.go](../test/api/rotation_test.go), [rotation_crash_test.go](../test/api/rotation_crash_test.go), [rotation.spec.ts](../web/src/app/core/crypto/rotation.spec.ts), [e2e 07-backup-keys](../web/e2e/07-backup-keys.spec.ts), [e2e 10-large-rotation](../web/e2e/10-large-rotation.spec.ts) | `internal/rotation`, `internal/backup` | `features/backup`, `core/crypto` | `user_year_key`, `user_registry_key` | [03](03-modello-crittografico.md#revocare-e-ruotare-us-08-us-11) |
| 12 | ✅ fetta 1 · [import_test.go](../test/api/import_test.go), [classes_test.go](../test/api/classes_test.go), [read-workbook.spec.ts](../web/src/app/features/students/import/read-workbook.spec.ts), [parse-import.spec.ts](../web/src/app/features/students/import/parse-import.spec.ts), [build-import.spec.ts](../web/src/app/features/students/import/build-import.spec.ts), [hmac.spec.ts](../web/src/app/core/crypto/hmac.spec.ts), [e2e 03-students](../web/e2e/03-students.spec.ts) | `internal/students` | `features/students/import` | `student`, `class`, `enrollment` | [08](08-documenti-e-stampe.md#modello-excel-per-limport-degli-studenti), [04](04-modello-dati.md#student) |
| 13–14 | ✅ fetta 1 · [students_test.go](../test/api/students_test.go), [classes_test.go](../test/api/classes_test.go), [profile.spec.ts](../web/src/app/core/students/profile.spec.ts), [student-filters.spec.ts](../web/src/app/features/students/student-filters.spec.ts), [e2e 03-students](../web/e2e/03-students.spec.ts) | `internal/students` | `features/students`, `core/students` | `student`, `class`, `enrollment` | [04](04-modello-dati.md#student) |
| 15 | ✅ fetta 5 · [student_cleanup_test.go](../test/api/student_cleanup_test.go), [deletion_reports_test.go](../test/api/deletion_reports_test.go), [e2e 12-authorization-cleanup](../web/e2e/12-authorization-cleanup.spec.ts) | `internal/rotation`, `internal/lifecycle`, `internal/docs` | `features/students/cleanup` | `student`, `user_registry_key`, `deletion_report` | [03](03-modello-crittografico.md#pulizia-degli-studenti-us-15) |
| 16, 18–19 | ✅ fetta 2 · [initiatives_create_test.go](../test/api/initiatives_create_test.go), [initiatives_update_test.go](../test/api/initiatives_update_test.go), [initiatives_expiry_test.go](../test/api/initiatives_expiry_test.go), [e2e 04-initiatives](../web/e2e/04-initiatives.spec.ts) | `internal/initiatives`, `internal/audit` | `features/initiatives`, `core/crypto` | `initiative`, `initiative_grant` | [07](07-ciclo-di-vita.md), [04](04-modello-dati.md#initiative) |
| 17 | ✅ fetta 5 · [authorization_report_test.go](../test/api/authorization_report_test.go), [e2e 12-authorization-cleanup](../web/e2e/12-authorization-cleanup.spec.ts) | `internal/docs`, `internal/initiatives`, `internal/school` | `features/initiatives/authorization` | `school`, `initiative`, `initiative_grant` | [08](08-documenti-e-stampe.md) |
| 20–25 | ✅ fetta 2, docenti dalla fetta 3 · [teacher_routes_test.go](../test/api/teacher_routes_test.go), [credentials_generate_test.go](../test/api/credentials_generate_test.go), [credentials_export_test.go](../test/api/credentials_export_test.go), [credentials_print_test.go](../test/api/credentials_print_test.go), [credentials_manage_test.go](../test/api/credentials_manage_test.go), [stepup_test.go](../test/api/stepup_test.go), [ai-id.spec.ts](../web/src/app/core/crypto/ai-id.spec.ts), [initial-password.spec.ts](../web/src/app/core/crypto/initial-password.spec.ts), [export-csv.spec.ts](../web/src/app/features/initiatives/export/export-csv.spec.ts), [delivery-layout.spec.ts](../web/src/app/features/initiatives/print/delivery-layout.spec.ts), [step-up.service.spec.ts](../web/src/app/core/session/step-up.service.spec.ts), [e2e 04-initiatives](../web/e2e/04-initiatives.spec.ts) | `internal/credentials`, `internal/consultations`, `internal/stepup`, `internal/audit` | `features/initiatives` (`export/`, `print/`), `core/crypto`, `core/session`, `core/download` | `credential`, `consultation`, `consultation_credential` | [03](03-modello-crittografico.md#pseudonimi), [05](05-audit-e-log.md#consultazione-prima-registra-poi-restituisci), [08](08-documenti-e-stampe.md#foglio-di-consegna-delle-credenziali) |
| 26–28 | ✅ fetta 3 · [consultations_lookup_test.go](../test/api/consultations_lookup_test.go), [consultations_denied_test.go](../test/api/consultations_denied_test.go), [account_lock_test.go](../test/api/account_lock_test.go), [parse-ai-id.spec.ts](../web/src/app/core/crypto/parse-ai-id.spec.ts), [build-lookups.spec.ts](../web/src/app/features/lookup/build-lookups.spec.ts), [step-up-ensure-fresh.spec.ts](../web/src/app/core/session/step-up-ensure-fresh.spec.ts), [e2e 05-teachers](../web/e2e/05-teachers.spec.ts) | `internal/consultations`, `internal/grants`, `internal/users`, `internal/audit` | `features/lookup`, `features/dashboard`, `core/crypto`, `core/session` | `consultation`, `consultation_credential`, `account_lock` | [05](05-audit-e-log.md#consultazione-prima-registra-poi-restituisci) |
| 29 | ✅ fetta 7 · [register_consultations_test.go](../test/api/register_consultations_test.go), [register_audit_test.go](../test/api/register_audit_test.go), [register_pdf_test.go](../test/api/register_pdf_test.go), [audit_key_test.go](../test/api/audit_key_test.go), [device_test.go](../test/api/device_test.go), [audit-reader.service.spec.ts](../web/src/app/core/audit/audit-reader.service.spec.ts), [e2e 14-register](../web/e2e/14-register.spec.ts) | `internal/register`, `internal/device`, `internal/docs` | `features/register`, `core/audit` | `consultation`, `audit_log` | [05](05-audit-e-log.md#consultazione-del-registro-us-29) |
| 30 | ✅ catena e firme dalla fetta 1, il resto dalla fetta 7 · [audit_test.go](../test/api/audit_test.go), [integrity_test.go](../test/api/integrity_test.go), [integrity_reports_test.go](../test/api/integrity_reports_test.go), [e2e 14-register](../web/e2e/14-register.spec.ts) | `internal/integrity`, `internal/audit`, `internal/docs` | `features/register` | `audit_log`, `integrity_report` | [05](05-audit-e-log.md#verifica-dellintegrità-us-30) |
| 31 | ✅ fetta 7 · [anchoring_test.go](../test/api/anchoring_test.go), [anchoring_report_test.go](../test/api/anchoring_report_test.go), [ots_test.go](../internal/ots/ots_test.go), [e2e 14-register](../web/e2e/14-register.spec.ts) | `internal/anchoring`, `internal/ots` | `features/register` | `audit_anchor`, `anchoring_state` | [05](05-audit-e-log.md#ancoraggio-con-opentimestamps-us-31), [14](14-collegamenti-e-standard.md) |
| 39 | ✅ fetta 8 · [initiative_dossier_test.go](../test/api/initiative_dossier_test.go), [e2e 16-compliance-documents](../web/e2e/16-compliance-documents.spec.ts) | `internal/compliance`, `internal/docs`, `api` | `features/initiatives/dossier` | `initiative`, `initiative_grant`, `audit_log` | [08](08-documenti-e-stampe.md) |
| 40 | ✅ fetta 8 · [technical_sheet_test.go](../test/api/technical_sheet_test.go), [routes_test.go](../api/routes_test.go), [e2e 16-compliance-documents](../web/e2e/16-compliance-documents.spec.ts) | `internal/compliance`, `internal/docs`, `api` | `features/year` | `audit_log` | [08](08-documenti-e-stampe.md) |
| 41 | ✅ [specifica](specs/informazioni.md) · [links_test.go](../internal/links/links_test.go), [e2e 17-about](../web/e2e/17-about.spec.ts) | `internal/links`, `desktop/` | `features/about`, `features/dashboard`, `shared` | — | [14](14-collegamenti-e-standard.md) |
| 32–34 | ✅ fetta 4 (senza scansione del QR) · [backup_test.go](../test/api/backup_test.go), [backup_retention_test.go](../test/api/backup_retention_test.go), [backup_leftovers_test.go](../test/api/backup_leftovers_test.go), [restore_test.go](../test/api/restore_test.go), [install_test.go](../internal/restore/install_test.go), [recovery_test.go](../test/api/recovery_test.go), [recovery_sheet_test.go](../test/api/recovery_sheet_test.go), [word-entry.spec.ts](../web/src/app/shared/word-entry.spec.ts), [e2e 07-backup-keys](../web/e2e/07-backup-keys.spec.ts), [e2e 08-restore](../web/e2e/08-restore.spec.ts), [e2e 09-recovery](../web/e2e/09-recovery.spec.ts) | `internal/backup`, `internal/restore`, `internal/recovery`, `internal/keystore` | `features/backup`, `features/restore`, `features/recovery` | tutte | [09](09-sicurezza-e-conformita.md#backup-e-ripristino) |
| 35–36 | ✅ fetta 5, prova OpenTimestamps dalla fetta 7 · [closing_test.go](../test/api/closing_test.go), [closing_renewal_test.go](../test/api/closing_renewal_test.go), [closing_crash_test.go](../test/api/closing_crash_test.go), [deletion_reports_test.go](../test/api/deletion_reports_test.go), [renewal.spec.ts](../web/src/app/core/crypto/renewal.spec.ts), [e2e 11-year-closing](../web/e2e/11-year-closing.spec.ts) | `internal/lifecycle`, `internal/docs` | `features/year`, `core/crypto` | tutte | [07](07-ciclo-di-vita.md#chiusura-dellanno-e-cancellazione-us-35-us-36) |
