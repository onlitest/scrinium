# 07 · Ciclo di vita

## Anno scolastico

```mermaid
stateDiagram-v2
  [*] --> open: US-09 apertura<br/>(precedente chiuso o < 60 gg alla fine)
  open --> closed: US-35 procedura guidata,<br/>credenziali e chiavi avvolte distrutte,<br/>verbale US-36
  closed --> shredded: chiave di epoca distrutta<br/>(automatico, si riprova se non riesce)
  shredded --> [*]
```

Stati in `school_year.status`. All'apertura il browser genera la chiave
dell'anno, la coppia di recupero e la chiave di epoca; la chiave dell'anno
viene avvolta per il DS, per il recupero e, con la consegna fatta dal DS dalla
pagina «Utenti», per i docenti già attivi.
Il server salva la chiave di epoca nel keystore e aggiunge lo strato di epoca
alle chiavi avvolte ([ADR 0008](adr/0008-strato-di-epoca-lato-server.md)).
Segue la stampa del foglio di recupero e la verifica del codice di controllo
(US-10). Con due anni aperti si sceglie su quale lavorare dalla barra laterale.

## Iniziativa IA

```mermaid
stateDiagram-v2
  [*] --> attiva: US-16 creazione
  attiva --> sospesa: US-18
  sospesa --> attiva: US-18 riattivazione
  attiva --> scaduta: US-19 data_scadenza superata
  sospesa --> scaduta: US-19
  scaduta --> chiusa: chiusura dell'anno
  attiva --> chiusa: chiusura dell'anno
```

- `data_scadenza` (`expires_on`) proposta al 31/08, non oltre salvo forzatura
  motivata.
- 30 giorni prima della scadenza l'app avvisa il DS.
- Si riattiva solo un'iniziativa non ancora oltre la scadenza; la chiusura
  (`closed`) avviene con la chiusura dell'anno.
- Sospendendo un'iniziativa, le sue credenziali passano a `Sospesa`; l'app
  ricorda di sospendere le utenze anche sulla piattaforma IA.

## Credenziale

```mermaid
stateDiagram-v2
  [*] --> Attiva: US-20 generazione
  Attiva --> Sospesa: iniziativa sospesa
  Sospesa --> Attiva: iniziativa riattivata
  Attiva --> Revocata: US-24 / US-25 (motivo obbligatorio)
  Sospesa --> Revocata: US-24
  Attiva --> Scaduta: US-19
  Sospesa --> Scaduta: US-19
  Revocata --> Cancellata: chiusura dell'anno
  Scaduta --> Cancellata: chiusura dell'anno
  Cancellata --> [*]
```

- Una credenziale `Revocata` **non si riattiva**: se serve se ne genera una
  nuova con un nuovo `id_ia` (US-25, motivo «sostituzione»).
- Le due credenziali non sono collegate tra loro fuori dal Dominio A.
- `Cancellata` è lo stato logico registrato nel verbale; i record vengono poi
  eliminati fisicamente.

## Abilitazione

```mermaid
stateDiagram-v2
  [*] --> Programmata: US-07 inizio futuro
  [*] --> Attiva: US-07 inizio oggi
  Programmata --> Attiva: data_inizio
  Attiva --> Terminata: dopo data_fine
  Terminata --> Attiva: periodo modificato
  Programmata --> [*]: US-08 revoca
  Attiva --> [*]: US-08 revoca
  Terminata --> [*]: US-08 revoca
```

Ha `data_inizio` (`starts_on`) e `data_fine` (`ends_on`, non oltre la scadenza
dell'iniziativa). Lo stato si calcola sulla data di oggi: passata la
`data_fine` l'accesso si chiude da solo. Se la scadenza dell'iniziativa si
accorcia, si accorciano le abilitazioni; allungarla non le allunga. Per il DS
basta che l'abilitazione esista: le date non contano. La revoca cancella
l'abilitazione e la chiave avvolta.

Quando sono passati 90 giorni dall'ultimo riesame (o dall'inizio) di
un'abilitazione attiva di un docente, l'app ricorda al DS di riesaminarle; il
riesame aggiorna `data_ultimo_riesame` (`last_reviewed_on`).

## Account utente

```mermaid
stateDiagram-v2
  [*] --> invited: US-02 / US-04 invito
  invited --> active: US-05 attivazione
  active --> locked: accessi falliti o tentativi negati (US-28)
  locked --> active: dopo 30 minuti
  invited --> revoked: US-08
  active --> revoked: US-08
  locked --> revoked: US-08
  revoked --> [*]
```

Il blocco dura 30 minuti, per qualunque causa; lo stato torna `active` al primo
login successivo. La revoca è definitiva: per riammettere la persona si fa un
nuovo invito.

## Job del ruolo Sistema

| Job | Quando | Cosa fa | US |
|---|---|---|---|
| Scadenze | All'avvio e all'inizio di ogni richiesta sotto `/api/v1/initiatives`, `/api/v1/credentials`, `/api/v1/users` e `/api/v1/consultations` | Iniziative `active` o `suspended` con `expires_on` passata → `expired`, con le loro credenziali `active` o `suspended`; una riga di audit `initiative.expired` senza attore; riepilogo al DS. Le abilitazioni scadute non richiedono un job | US-19 |
| Promemoria scadenze | Alla consultazione degli avvisi (fetta 2) | Avviso 30 giorni prima della scadenza di un'iniziativa; elenco delle scadute finché il DS non ne prende visione | US-19 |
| Riesame abilitazioni | Alla consultazione degli avvisi (fetta 3) | Promemoria dopo 90 giorni o più dall'ultimo riesame (o dall'inizio) | US-07 |
| Backup automatico | All'avvio e ogni ora (fetta 4) | Uno al giorno se la cartella è raggiungibile e c'è un anno aperto; poi cancella i file oltre gli ultimi 10 e più vecchi di 30 giorni | US-32 |
| Promemoria backup | Sulla dashboard (fetta 4) | Se l'ultimo backup riuscito ha più di 7 giorni | US-32 |
| Ancoraggio log | All'avvio e ogni ora (fetta 7) | Un'ancora al giorno verso OpenTimestamps; coda se offline | US-31 |
| Aggiornamento prove | Con lo stesso job | Completa le prove inviate quando un blocco Bitcoin le conferma | US-31 |
| Promemoria chiusura | Sulla dashboard, da agosto (fetta 5) | Ricorda la chiusura dell'anno al DS | US-35 |
| Completamento della chiusura | All'avvio e ogni ora (fetta 5) | Distrugge la chiave di epoca degli anni rimasti `closed` | US-35 |

In modalità desktop il PC può restare spento per settimane: i job sono
**idempotenti** e recuperano al primo avvio tutto ciò che è maturato nel
frattempo, basandosi sulle date e non su un timer. Il controllo delle
scadenze della fetta 2 non usa alcun timer: «oggi» è la data nel fuso
`Europe/Rome`.

## Chiusura dell'anno e cancellazione (US-35, US-36)

```mermaid
flowchart TD
  A[DS avvia la procedura] --> B{Iniziative con scadenza<br/>forzata oltre il 31/08?}
  B -- sì --> B1[Per ognuna, con motivazione:<br/>chiudere, prorogare o prorogare<br/>con credenziali nuove] --> C
  B -- no --> C[Riepilogo di cosa verrà distrutto]
  C --> D[Step-up MFA]
  D --> E[Distruzione: chiavi avvolte dell'anno e delle iniziative,<br/>chiave di epoca nel keystore, recupero]
  E --> F[Cancellazione fisica dei record<br/>credential dell'anno]
  F --> G[Anno → shredded, data di cancellazione]
  G --> H[Verbale PDF con digest dei log<br/>e prova OpenTimestamps]
  H --> J[DS conferma di aver distrutto<br/>il foglio di recupero]
```

Dopo la chiusura i log dell'anno restano verificabili ma non leggibili. Un
rinnovo crea una nuova iniziativa nel nuovo anno (`renewed_from`), che non
eredita i dati del verbale di autorizzazione. La pulizia degli studenti (US-15)
è separata: il DS la avvia quando vuole. Regole nella
[specifica della fetta 5](specs/fetta-5.md).
