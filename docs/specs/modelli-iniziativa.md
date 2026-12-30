# Specifica · Iniziative da modello

**Stato: implementata, tranne la guida sul sito (§7) e le prove su una console Google
vera (§11).** Un modello precompila l'iniziativa per una
piattaforma diffusa e produce il file nel formato che quella piattaforma accetta
(US-42). Il primo è Google Workspace, per Gemini e Gemini Notebook (prima
NotebookLM). Valgono le regole della [fetta 2](fetta-2.md), tranne dove è scritto
diversamente.

## 1. Regole

- Scrinium **non si collega** alla piattaforma: il file lo scarica e lo carica una
  persona. Nessuna rotta nuova.
- Il file contiene solo pseudonimi, password iniziali e testi uguali per tutta
  l'iniziativa. Mai nomi, classi, email di persone o codici del registro.
- Il programma contiene solo ciò che serve a creare l'iniziativa e il file. **La
  guida alla console della piattaforma sta sul sito**, così si aggiorna senza una
  nuova versione (§7).
- Ogni piattaforma è un modulo a sé: aggiungerne una non tocca le altre.
- Senza modello tutto resta com'è oggi, compreso il CSV della fetta 2.

## 2. Creazione

In `/iniziative`, accanto a «Nuova iniziativa», un pulsante freccia con nome
accessibile «Scegli la piattaforma», che si comporta come quello
dell'[importazione](fetta-1.md) (Esc, clic fuori, focus). Voci, in quest'ordine:

1. «Google Workspace», con sotto «Gemini e Gemini Notebook»;
2. «Altra piattaforma», il modulo generico.

Il pulsante principale apre anch'esso il modulo generico. Indirizzi:
`/iniziative/nuova` e `/iniziative/nuova?modello=google-workspace`; un modello
ignoto apre il modulo generico. Le voci sono link. Il modello non cambia dopo la
creazione; il dettaglio lo mostra tra i dati dell'iniziativa: «Modello», «Google
Workspace».

## 3. Modulo di Google Workspace

`h1` «Nuova iniziativa con Google Workspace». Tutti i valori proposti si possono
cambiare, salvo dove indicato.

| Campo | Proposta | Regole |
|---|---|---|
| «Servizi»: caselle «Gemini» e «Gemini Notebook» | Gemini | Almeno una |
| «Sistema IA» | «Gemini», «Gemini Notebook» o «Gemini e Gemini Notebook» | Segue le caselle finché non lo si modifica a mano |
| «Partner IA» | «Google» | |
| «Nome», «Finalità», «Coorti», «Scadenza» | Come nel modulo generico | Finalità e coorti restano da scrivere: spettano alla scuola |
| «Dominio degli account» | Vuoto | Obbligatorio, senza `@`, con almeno un punto, minuscolo (le maiuscole si convertono), al massimo 63 caratteri. Diventa il suffisso `@dominio` |
| «Unità organizzativa» | Vuoto | Obbligatoria, inizia con `/`, al massimo 200 caratteri, senza virgole, virgolette né caratteri di controllo (il file non ha virgolette). Suggerimento: «Deve esistere già in Google, per esempio /IA/Studenti.» |
| «Cognome degli account» | Il nome dell'iniziativa (§4) | Segue il nome finché non lo si modifica a mano |
| «Mail di recupero (facoltativa)» | Vuoto | Una casella della scuola, uguale per tutti gli account (§4.1) |
| «Formato del nome utente IA» | Sillabe | Solo sillabe o esadecimale: Google trasforma le maiuscole in minuscole |
| «Prefisso (facoltativo)» | Vuoto | `^[a-z0-9_-]{0,16}$` |
| «Istruzioni per lo studente» | §5 | Limiti della fetta 2. Seguono le caselle finché non le si modifica a mano |

La password iniziale è sempre prevista e la casella non compare. Con il prefisso
più lungo la parte prima della `@` è di 63 caratteri: Google ne ammette
[64](https://knowledge.workspace.google.com/admin/users/name-guidelines-for-users-and-groups).

Sopra i pulsanti, un avviso fisso: «Prima di iniziare valuta con il RPD dove Google
tratta i dati: non tutte le edizioni e non tutti i servizi permettono di
sceglierlo.» Il testo resta generico perché le condizioni di Google cambiano; i
dettagli stanno nella guida.

Dopo la creazione si possono modificare servizi, unità organizzativa, cognome degli
account e mail di recupero; non dominio, formato e prefisso. In modifica il cognome
non segue più il nome. Cambiarli non aggiorna gli account già creati, e il modulo lo
dice: «Le modifiche valgono per i prossimi file: gli account già creati su Google non
cambiano.»

## 4. Nome e cognome degli account

Google li richiede entrambi. Servono a far riconoscere l'account allo studente
senza dire chi è.

- **Nome**: il primo gruppo dello pseudonimo, senza prefisso, scritto come nel nome
  utente. Per `lusab-babad-…@ia.scuola.example` è `lusab`. Non aggiunge
  informazioni: è già nell'indirizzo.
- **Cognome**: uguale per tutti, richiama l'iniziativa. Proposta: il nome
  dell'iniziativa senza i caratteri non ammessi, tagliato a 60.

Un account si presenta quindi come «lusab Laboratorio di scrittura».

Il cognome **esce verso Google**. Il nome dell'iniziativa può contenere una classe,
che lì non deve arrivare (All. §4 p. 1): sotto il campo c'è «Questo testo arriva a
Google: non scrivere classe, sezione o nomi.» e un esempio dell'account. Regole:
1–60 caratteri dopo trim; vietati `<`, `>`, `"`, la virgola, i caratteri di
controllo e, all'inizio, `=`, `+`, `-`, `@`. Scrinium non può riconoscere un nome
di persona: la responsabilità di quel testo è di chi lo scrive.

### 4.1 Mail di recupero

Una casella **della scuola**, la stessa per tutti gli account. Con il campo già
compilato lo studente ha meno motivi per dare a Google la propria email, e un
eventuale codice di verifica arriva alla scuola. Essendo uguale per tutti non dice
nulla su chi è lo studente. Il telefono di recupero resta sempre vuoto.

Chi legge quella casella può reimpostare la password di tutti gli account. Sotto il
campo: «Usa una casella dedicata della scuola, protetta dalla verifica in due
passaggi e letta solo dal dirigente o dai docenti abilitati. Mai quella personale di
qualcuno.» La casella riceve anche avvisi di Google che possono contenere gli
pseudonimi: nessuno deve annotarci accanto i nomi.

Regole: vuota, oppure un solo indirizzo ASCII `nome@dominio` di al massimo 254
caratteri, con almeno un punto nel dominio, senza spazi, virgole né virgolette; non
inizia con `=`, `+`, `-`, `@`. Si salva in minuscolo. Non può essere uno pseudonimo
dell'iniziativa. Scrinium non può sapere se la casella è di una persona: ne risponde
chi la scrive.

## 5. Tagliando

Istruzioni proposte, al massimo 4 righe di 60 caratteri:

1. «Usa un profilo del browser diverso da quello personale.»
2. secondo i servizi: «Accedi a gemini.google.com», «Accedi a
   notebook.google.com» o «Accedi a gemini.google.com o notebook.google.com»;
3. «Su Google il tuo nome è l'inizio del nome utente.»
4. «Se Google chiede telefono o mail, avvisa il docente.»

La prima riga evita che l'account con il nome vero e quello con lo pseudonimo siano
aperti insieme. L'ultima serve perché Google
[può chiedere dati di recupero](https://knowledge.workspace.google.com/admin/security/protect-google-workspace-accounts-with-security-challenges),
che sono personali. L'avviso fisso del tagliando non cambia.

## 6. File per Google

Intestazione identica a quella del modello che si scarica dalla console di Google
(29 colonne, stesso ordine):

```csv
First Name [Required],Last Name [Required],Email Address [Required],Password [Required],Password Hash Function [UPLOAD ONLY],Org Unit Path [Required],New Primary Email [UPLOAD ONLY],Recovery Email,Home Secondary Email,Work Secondary Email,Recovery Phone [MUST BE IN THE E.164 FORMAT],Work Phone,Home Phone,Mobile Phone,Work Address,Home Address,Employee ID,Employee Type,Employee Title,Manager Email,Department,Cost Center,Building ID,Floor Name,Floor Section,Change Password at Next Sign-In,New Status [UPLOAD ONLY],New Licenses [UPLOAD ONLY],Advanced Protection Program enrollment
```

Ogni riga ha tutte le 29 colonne; quelle non indicate qui sotto restano **vuote**,
compresi il telefono di recupero e le email secondarie. Separatore virgola, righe chiuse da CRLF,
nessuna virgoletta (i valori non ne hanno bisogno), UTF-8. Il file inizia con il BOM
solo se contiene caratteri non ASCII, per esempio un accento nel cognome, come
indica Google. Se Google cambia il modello si aggiorna questa intestazione.

### 6.1 Creazione degli account

Il pulsante diventa «Esporta per Google Workspace». Una riga per account:

| Colonna | Valore |
|---|---|
| `First Name [Required]` | Primo gruppo dello pseudonimo |
| `Last Name [Required]` | Cognome degli account |
| `Email Address [Required]` | Nome utente completo |
| `Password [Required]` | Password iniziale |
| `Org Unit Path [Required]` | Unità organizzativa |
| `Recovery Email` | Mail di recupero, vuota se non è indicata |
| `Change Password at Next Sign-In` | `TRUE` |

Il dialogo ha lo stesso nome del pulsante, con la causale e la nota della fetta 2. In
«Account da esportare» si sceglie:

- «Solo gli account nuovi o con una nuova password (N)», predefinito;
- «Tutti gli account attivi (N)», con l'avviso «Google reimposta la password
  iniziale anche a chi l'ha già cambiata.» Serve se il primo file è andato perso.

La distinzione c'è perché, se l'indirizzo esiste già,
[Google aggiorna l'account](https://knowledge.workspace.google.com/admin/users/add-or-update-multiple-users-from-a-csv-file).

Gli account contano come esportati quando il server consegna i dati, anche se poi il
file non si salva: in quel caso si usa «Tutti». Se non c'è nulla da esportare:
«Nessun account da esportare.» Il file si chiama `utenze-<iniziativa>-<data>.csv`,
come nella fetta 2.

### 6.2 Sospensione degli account

«Esporta gli account da sospendere (N)» compare quando almeno un account già esportato
ha la credenziale revocata, sostituita o scaduta. N sono quelli non ancora compresi in
un file di sospensione. Funziona con l'iniziativa attiva o scaduta. Il dialogo «Esporta
gli account da sospendere» ha la nota ma non la causale, che è una sola, e in «Account
da esportare» offre:

- «Solo gli account non ancora esportati per la sospensione (N)», predefinito;
- «Tutti gli account da sospendere (N)», se il file precedente è andato perso.

Stesse colonne obbligatorie, con password `****` (Google mantiene quella attuale), più
`New Status [UPLOAD ONLY]` = `Suspended`; `Recovery Email` e `Change Password at Next
Sign-In` vuote. Il file si chiama `sospensione-<iniziativa>-<data>.csv`. Esito: «File
salvato. Caricalo su Google e poi elimina gli account dalla console.»

**Chiusura dell'anno.** Gli pseudonimi si distruggono e questo file non si può più
fare. Il primo passo della procedura lo segnala senza bloccare, solo per le iniziative
con un modello:

- con account da sospendere non ancora esportati: «Account da sospendere su Google: N»
  e il link all'iniziativa;
- con account già esportati e ancora attivi o sospesi: «Account ancora attivi su Google:
  N», il link all'iniziativa e «Se non continua nel nuovo anno con gli stessi account,
  prima di chiudere porta la scadenza a oggi: da domani puoi esportare il file per
  sospenderli.»

**Pulizia degli studenti.** Anche questa cancella le credenziali delle iniziative
scadute. Il dialogo «Pulisci gli studenti» lo segnala prima della conferma, senza
bloccare, con un avviso per ogni iniziativa con un modello che ha account da sospendere
non ancora esportati, contando solo quelli degli studenti da cancellare: «Account da
sospendere su Google: N», il link all'iniziativa e «Esporta il file per sospenderli
prima di cancellare gli studenti: dopo non si può più fare.»

Un'iniziativa **prorogata** nel nuovo anno mantiene gli account, quindi anche il loro
stato di esportazione; una con **nuovi pseudonimi** riparte da zero. Entrambe mantengono
modello e parametri.

### 6.3 Controllo prima del salvataggio

Come nella fetta 2, il file si ricontrolla riga per riga e **non si salva** se
qualcosa non torna: intestazione e numero di colonne esatti; colonne non usate
vuote; indirizzo che è uno pseudonimo dell'iniziativa; nome uguale al primo gruppo di
**quella** riga; cognome, unità, mail di recupero, stato e cambio password uguali ai
valori attesi, gli stessi su ogni riga; password valida, oppure `****` nella
sospensione.

## 7. Guida sul sito

Dettaglio e modulo mostrano il link alla guida `google-workspace`
([regole](informazioni.md#24-guide)). La guida copre: unità organizzativa ed età, servizi attivi solo lì,
rubrica e condivisione, conservazione delle conversazioni, regione dei dati per
edizione, caricamento del file, casella di recupero, richieste di verifica all'accesso, sospensione ed
eliminazione.

## 8. Dati e API

Migrazione `00015`:

- `initiative.template_id` TEXT, default `''` (nessun modello);
- `initiative.template_params` TEXT, JSON, default `'{}'`;
- `credential.export_pending` BOOLEAN, default vero; torna vero con una nuova
  password;
- `credential.exported_at` e `credential.withdrawn_at` BIGINT, NULL: ultima
  esportazione e ultimo file di sospensione.

`POST /api/v1/initiatives` accetta `template_id?` e `template_params?`; `PUT` solo i
parametri: se mancano restano quelli di prima, e `template_id` si ignora come gli altri
campi che non cambiano. Il server li controlla con le regole di §3 e §4 e risponde `400`
con `fields.template_id` (modello ignoto) o `fields.template_params.<campo>`, anche per un
campo sconosciuto. Senza modello i parametri devono mancare o
essere vuoti, altrimenti `fields.template_params`. Per `google-workspace`:

| Parametro | Regole |
|---|---|
| `services` | Da 1 a 2 valori diversi tra `gemini` e `gemini-notebook`; si salvano in quest'ordine |
| `org_unit`, `account_label` | §3 e §4, dopo trim |
| `recovery_email` | Facoltativa, §4.1; si salva sempre, vuota se manca |

Sono obbligatori `requires_initial_password` vero, `id_format` diverso da `base32`,
`id_prefix` con la regola di §3 e `id_suffix` nella forma `@dominio`: l'errore è nel campo
corrispondente. I parametri sono in chiaro come il nome dell'iniziativa. `Initiative` ha in
più `template_id` e `template_params`, anche per i docenti abilitati.

`POST /api/v1/initiatives/{id}/export` accetta `scope?`:

| `scope` | Credenziali | Iniziativa | Effetto |
|---|---|---|---|
| `all` (predefinito) | Attive | `active` | `export_pending` falso, `exported_at` |
| `new` | Attive con `export_pending` | `active` | Come sopra |
| `withdraw` | `revoked` o `expired`, con `exported_at` e senza `withdrawn_at` | `active` o `expired` | `withdrawn_at`; `initial_password_enc` null |
| `withdraw_all` | `revoked` o `expired`, con `exported_at` | `active` o `expired` | Come sopra |

Gli `scope` valgono per ogni iniziativa; un valore ignoto dà `fields.scope`. I due
`withdraw` vogliono la causale nuova `platform_withdrawal`, «Sospensione delle utenze
sulla piattaforma IA», non ammessa con gli altri. Step-up, consultazione e audit restano
quelli della fetta 2; senza righe non c'è consultazione.

`credential_counts` ha in più:

| Campo | Credenziali |
|---|---|
| `to_export` | Quelle di `new` |
| `to_withdraw` | Quelle di `withdraw` |
| `withdrawable` | Quelle di `withdraw_all` |

In `GET /api/v1/school-years/{id}/closing` ogni iniziativa ha in più `template_id`,
`to_withdraw` ed `exported_live`: attive o sospese con `exported_at`.

`GET /api/v1/students/cleanup` ha in più `to_withdraw`: `[{initiative_id, name,
template_id, credentials}]`, in ordine di creazione delle iniziative. Comprende solo
iniziative con un modello e conta le credenziali di `withdraw` degli studenti in
`student_ids`; vuoto se non ce ne sono.

## 9. Moduli

```
internal/initiatives/templates/              registry and one validator per template
web/src/app/features/initiatives/templates/
  initiative-template.ts                     interfaces
  registry.ts                                TEMPLATES, findTemplate(id)
  google-workspace/
    google-params.ts                         defaults and rules of §3–§5
    google-file.ts                           files of §6
    google-workspace.ts                      GOOGLE_WORKSPACE, form fields
```

```ts
// initiative-template.ts
export interface AccountRow { aiId: string; password?: string }
export interface AccountsFileOptions {
  format: AiIdFormat; prefix: string; suffix: string; params: TemplateParams;
}
export interface InitiativeTemplate {
  id: string; label: string; hint: string;
  accountsFile(rows: AccountRow[], o: AccountsFileOptions): string;
  withdrawalFile(rows: AccountRow[], o: AccountsFileOptions): string;
  /** ExportCheck of export/export-csv.ts. */
  check(csv: string, kind: 'accounts' | 'withdrawal', o: AccountsFileOptions): ExportCheck;
}
// google-params.ts; the *Error functions return a message or null
export type GoogleService = 'gemini' | 'gemini-notebook';
export function aiSystemFor(services: readonly GoogleService[]): string;
export function instructionsFor(services: readonly GoogleService[]): string; // one line per point
export function proposedAccountLabel(initiativeName: string): string;
export function domainError(text: string): string | null;
export function orgUnitError(text: string): string | null;
export function accountLabelError(text: string): string | null;
export function recoveryEmailError(
  text: string, o: { format: AiIdFormat; prefix: string; suffix: string },
): string | null;
export function prefixError(text: string): string | null;
// google-file.ts
export const GOOGLE_HEADER: string; // without CRLF nor BOM
```

Il testo del file, BOM compreso, è una stringa: il BOM è `\uFEFF` iniziale.
Il CSV della fetta 2 resta dov'è e vale per le iniziative senza modello.

## 10. Test

Dalla specifica, senza leggere il codice. Oltre ai casi normali:

- unitari dei file: valori noti, ogni alterazione di §6.3 rifiutata, compreso il
  nome di un'altra riga e una mail di recupero diversa su una sola riga; cognome e
  mail di recupero che cercano di aggiungere colonne;
- API: parametri non validi, modello non modificabile, i quattro `scope` e i loro stati,
  nuova password che rimette l'account tra quelli da esportare, rinnovo alla chiusura;
- `test/nonrejoin`: elenco delle rotte invariato;
- e2e su un server proprio: menu, creazione, file scaricato, seconda esportazione
  con i soli nuovi, revoca e sospensione, avviso alla chiusura, tagliando; axe sul
  modulo.

## 11. Da verificare prima del rilascio

Con tre account finti su una console Google vera, due con la stessa mail di recupero
e uno senza:

1. caricamento di un file con le colonne facoltative vuote;
2. accenti nel cognome, con il BOM;
3. sospensione con password `****`;
4. che cosa chiede Google al primo accesso e se i due indirizzi di §5 sono giusti;
5. se con la mail di recupero Google smette di chiedere telefono o email, confrontando
   i due account che ce l'hanno con il terzo;
6. dove arrivano i codici di verifica e se il messaggio dice per quale account sono.

La prova non dice se Google accetta la stessa mail di recupero su centinaia di
account: va cercato nella sua documentazione o provato con la prima classe vera. Se
la prova 5 non mostra vantaggi, il campo si toglie prima del rilascio.

## 12. Ordine di lavoro

1. Modelli, menu, modulo e dati, più il file di creazione con le nuove
   esportazioni.
2. File di sospensione e avviso alla chiusura.
3. Guida sul sito e link.
4. Altre piattaforme, ognuna con la propria specifica.
