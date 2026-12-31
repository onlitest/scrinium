# Specifica · Informazioni su Scrinium e Onlitest

Chi usa Scrinium deve poter sapere chi lo sviluppa, che cos'altro offre e come
scrivergli, anche per segnalare un errore, senza che questo intralci il lavoro
(US-41).

## 1. Regole

- Nessun tracciamento e nessuna richiesta di rete verso l'esterno, tranne il
  [controllo delle versioni](aggiornamenti.md): testi e immagini sono dentro l'app. Un sito o la posta si aprono solo con un clic.
- Mai una finestra a comparsa su Onlitest, mai sopra gli avvisi di lavoro.
- Mai in ciò che si stampa o si consegna: tagliandi, verbali, fascicolo, scheda
  tecnica. Lì resta solo il piè di pagina dei PDF già previsto.
- Il nome per esteso è sempre «Onlitest APS».

## 2. Interfaccia

### 2.1 Firma nella barra laterale

Ultimo elemento della barra, sotto «Esci e richiudi le chiavi»: link «Un progetto
Onlitest APS» a `/informazioni`, per tutti gli utenti. Sta su **una riga sola**
anche alla larghezza minima della barra. È testo, non il logo.

### 2.2 Pagina `/informazioni`

Titolo della scheda «Informazioni · Scrinium», `h1` «Informazioni su Scrinium».
Per tutti gli utenti con la sessione aperta, anche se aspettano ancora le chiavi
(come `/account`). Quattro sezioni `h2`; per il DS, dopo la prima, c'è anche
«Aggiornamenti» ([specifica](aggiornamenti.md#63-pagina-informazioni)):

1. **Il programma.** «Versione» seguita da `version` di `GET /api/v1/health`; se
   la richiesta non riesce la riga manca, il resto della pagina resta. «Software
   libero, con licenza EUPL-1.2.» Link «Guide all'uso» e «Codice sorgente su
   GitHub».
2. **Segnala un errore.** «Se qualcosa non funziona, puoi dircelo in due modi.» Un
   elenco di due voci, ognuna con il link e una frase:
   - «Segnala per email»: «Scrivi a scrinium@onlitest.it da qualsiasi casella di posta,
     non serve un account. Il link apre il tuo programma di posta con un messaggio da
     completare.» L'indirizzo è scritto per esteso per chi usa la posta dal browser.
   - «Segnala su GitHub»: «Serve un account gratuito e la segnalazione è pubblica:
     chiunque può leggerla e seguirne gli sviluppi.»

   Sotto: «Non scrivere nomi di studenti o docenti, pseudonimi né password, nemmeno
   nelle immagini.»
3. **Chi lo sviluppa.** «Scrinium è un progetto di Onlitest APS, associazione di
   docenti e studenti senza scopo di lucro. Con la piattaforma Onlitest le scuole
   creano, somministrano e correggono verifiche online, anche come prove comuni
   per più classi.» Link «Onlitest per le scuole».

   Sotto: «Il programma è sviluppato con l'aiuto dell'intelligenza artificiale. Il
   processo di ingegnerizzazione e il risultato finale sono comunque revisionati e
   rifiniti da persone reali.»
4. **Facci sapere che usi Scrinium.** «Sapere chi usa il programma ci aiuta a
   decidere su che cosa lavorare nei prossimi sviluppi. Scrinium non ci dice
   chi lo usa: se vuoi, puoi segnalarcelo.» Link «Compila il modulo sul sito» e,
   sotto, «È breve e si apre nel browser. Non scrivere nomi di studenti né
   pseudonimi.»

### 2.3 Riquadro nella dashboard

Ultimo elemento della dashboard, dopo le schede, per **tutti** gli utenti. Regione
con titolo `h2` «Conosci Onlitest APS?». Testo: «L'associazione che sviluppa
Scrinium offre alle scuole anche una piattaforma per creare, somministrare e
correggere verifiche online. Se usi Scrinium segnalacelo: ci aiuta a decidere i
prossimi sviluppi.» Link «Scopri di più» a `/informazioni`, link «Facci sapere che
usi Scrinium» (lo stesso modulo di §2.2), pulsante «Non mostrare più».

Posizione, con la barra laterale di fianco alla pagina (finestra larga almeno
48rem): se il contenuto della dashboard lascia spazio, il riquadro è ancorato in
basso, con il bordo inferiore al margine della pagina (2rem dal fondo della
finestra), e la pagina non scorre. Se lo spazio non basta viene dopo i riquadri di
lavoro e si raggiunge scorrendo: non copre mai nulla e non resta fisso sopra il
contenuto. Con la finestra più stretta segue sempre i riquadri di lavoro.

«Non mostrare più» toglie il riquadro subito e per sempre, per quell'utente su
quel browser o computer; gli altri utenti dello stesso computer continuano a
vederlo. Il focus va all'`h1` della pagina. Si ricorda solo l'identificativo
dell'utente, in `localStorage`, chiave `scrinium.onlitest-card-hidden`, come array
JSON di stringhe. Se il valore è illeggibile o la memoria non è disponibile, il
riquadro si mostra e il pulsante lo toglie almeno finché la pagina resta aperta.

### 2.4 Guide

Le pagine principali hanno accanto all'`h1` un link alla guida sul sito
(`app-guide-link`): un punto interrogativo cerchiato. Il nome accessibile, che compare
anche passando con il mouse, è «Guida: » e il titolo della guida.

| Pagina | Guida | Titolo |
|---|---|---|
| Primo avvio, a ogni passo | `primo-anno` | Primo anno |
| `/utenti` | `docenti-e-abilitazioni` | Docenti e abilitazioni |
| `/studenti` | `studenti-e-classi` | Studenti e classi |
| `/iniziative`, dettaglio di un'iniziativa | `iniziativa-ia` | Gestire un'iniziativa IA |
| Nuova iniziativa e modifica, senza modello | `altra-piattaforma` | Altra piattaforma di IA |
| Nuova iniziativa, modifica e dettaglio, con il modello Google | `google-workspace` | Google Workspace |
| `/ricerca` | `consultare-la-tabella` | Consultare la tabella |
| `/backup` | `backup-e-recupero` | Backup e recupero |
| `/anno` | `chiudere-l-anno` | Chiudere l'anno |

Il dettaglio di un'iniziativa da modello ha tutti e due i link: quello del modello ha
anche il titolo visibile (`showTitle`), per distinguerli. Un modello indica la
sua guida nel campo `guide` di `InitiativeTemplate`. I link non si stampano e non
contengono mai dati della scuola, degli utenti o degli studenti: sono indirizzi
fissi, senza parametri. Senza Internet la pagina funziona lo stesso.

Nell'app desktop il menu «Help» ha come prima voce «Guide all'uso», poi «Segnala un
errore», che apre la spiegazione dei due modi sul sito, e «Scrinium su GitHub».

## 3. Collegamenti

| Nome | Indirizzo |
|---|---|
| Codice sorgente | `https://github.com/onlitest/scrinium` |
| Onlitest per le scuole | `https://www.onlitest.it/scuole/` |
| Guide all'uso | `https://scrinium.onlitest.it/docs/` |
| Una guida di §2.4 | `https://scrinium.onlitest.it/docs/guide/<guida>/` |
| Modulo «Usiamo Scrinium» | `https://scrinium.onlitest.it/usiamo-scrinium/` |
| Scaricare una nuova versione | `https://scrinium.onlitest.it/scarica/` |
| Tutte le versioni | `https://scrinium.onlitest.it/docs/riferimento/versioni/` |
| Errore, per email | `mailto:scrinium@onlitest.it` con oggetto «Errore in Scrinium» e corpo da completare |
| Errore, su GitHub | `https://github.com/onlitest/scrinium/issues/new/choose` |
| Errore, spiegazione sul sito | `https://scrinium.onlitest.it/contatti/#errori`, solo dal menu «Help» |

Corpo dell'email, righe separate da CRLF, senza alcun dato preso dall'app: «Che cosa
succede:», riga vuota, «Che cosa stavi facendo:», riga vuota, «Windows, macOS o
server d'istituto:», «Versione (è nella pagina Informazioni):».

Oggetto e corpo sono codificati con `%20` per gli spazi, mai `+`, e `%27` per
l'apostrofo. Il modulo si apre vuoto: l'indirizzo non ha parametri.

I siti si aprono in un'altra scheda, con `rel="noopener noreferrer"`; l'email non
apre schede. Nell'app desktop, dove la webview non apre né siti né posta, il clic
chiama `main.Desktop.OpenLink(url)`, che usa il browser o la posta del sistema.

`OpenLink` rifiuta ogni indirizzo che non sia in tabella: la pagina non può far
aprire altro. Il controllo è `links.Allowed(url string) bool` in `internal/links`:
vero solo per gli indirizzi `https` esatti che le pagine usano, con le guide elencate
una per una, e per `mailto:scrinium@onlitest.it`, da
solo o seguito da `?` con soli parametri `subject` e `body`. Falso per altri
schemi, altri domini, altri destinatari (anche in `cc`, `bcc` o `to`), maiuscole o
spazi aggiunti, caratteri di controllo, apostrofi non codificati e query malformate.

### Contratti web

- `web/src/app/core/links.ts`: costanti `SOURCE_URL`, `SCHOOLS_URL`,
  `USAGE_URL`, `ISSUE_URL`, `ISSUE_EMAIL`,
  `ISSUE_MAILTO`, `DOWNLOAD_URL`, `RELEASES_URL`, `GUIDES_URL`; `GUIDES`, oggetto guida → titolo con una riga
  `'<guida>': '<titolo>'` per guida; tipo `GuideName`; `guideUrl(guide)`.
- `internal/links`: `Guides() []string`, gli indirizzi delle guide; `GuidesHome`;
  `Report`, la spiegazione sul sito, che `Allowed` rifiuta perché nessuna pagina la
  usa.
  Un test confronta l'elenco con le guide di `core/links.ts`: se uno dei due cambia
  da solo, fallisce.
- `web/src/app/shared/guide-link.component.ts`: `GuideLinkComponent`,
  `<app-guide-link guide="studenti-e-classi" />`.
- `web/src/app/core/desktop/desktop-bridge.ts`: `window.go.main.Desktop.OpenLink`,
  che chiama `Call.ByName('main.Desktop.OpenLink', url)`.
- `web/src/app/shared/external-link.directive.ts`: `ExternalLinkDirective`,
  standalone, su `<a appExternalLink [href]="…">`. Con il ponte annulla il clic e
  chiama `OpenLink` con l'indirizzo; senza, lascia fare al browser.
- `web/src/app/features/dashboard/onlitest-card.store.ts`: servizio
  `OnlitestCardStore` con `isHidden(userId: string): boolean` e
  `hide(userId: string): void`.

## 4. Test

Unitari di `internal/links`, dei quattro contratti web, e2e `17-about.spec.ts` su
un server proprio; axe sulla pagina nuova, in tema chiaro e scuro. Casi
obbligatori: firma su una riga; riquadro ancorato in basso in una finestra alta e
dopo le schede, raggiungibile scorrendo, in una bassa; riquadro presente per il DS
e per un docente, nascosto per uno solo dei due sullo stesso browser, anche dopo
un nuovo accesso; nessuna richiesta fuori dall'origine; assente nella stampa dei
tagliandi.
