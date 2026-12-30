# 13 · Stile

Regole visive dell'interfaccia e dei documenti stampati. I valori stanno in
`web/src/styles.scss` (interfaccia) e in `internal/docs/docs.go` (PDF).

## Colori

| Variabile CSS | Chiaro | Scuro | Uso |
|---|---|---|---|
| `--ground` | `#fcfaf6` | `#0f1620` | Fondo dell'app |
| `--sand` | `#f6f1e7` | `#1f2b39` | Intestazioni delle tabelle, codici, voce del menu sotto il puntatore |
| `--selected` | `#f1dfb8` | `#4b3c20` | Voce selezionata del menu |
| `--surface` | `#ffffff` | `#17212d` | Pannelli, tabelle, dialoghi, barra laterale |
| `--ink` | `#14202e` | `#ece6da` | Testo |
| `--ink-soft` | `#5a6270` | `#a9b2bd` | Testo secondario |
| `--line` | `#d9d2c3` | `#2c3a4a` | Filetti decorativi, mai un'informazione |
| `--control` | `#8a8170` | `#6f7f92` | Bordo dei campi |
| `--accent` | `#004ba8` | `#6aa8ff` | Ciò che si può premere, focus |
| `--accent-dark` | `#00377a` | `#9cc4ff` | Passaggio del puntatore |
| `--on-accent` | `#ffffff` | `#0f1620` | Testo su `--accent` e `--danger` |
| `--success` | `#1e7a46` | `#5cc489` | Esito positivo, stato attivo |
| `--warning-ink` | `#8a5a00` | `#f0b44c` | Attenzione, stato sospeso |
| `--danger` | `#b42318` | `#ff8a80` | Errori e azioni distruttive |

Il tema segue le preferenze del sistema. **La carta è sempre chiara**: stampe e
anteprime dei fogli (`.print-sheet`) usano i colori del tema chiaro.

## Caratteri

- **Titillium Web** (400, 600, 700) per tutto il testo.
- **JetBrains Mono** (400, 600) per pseudonimi, password e impronte.
- **Josefin Sans** (600) solo per il titolo dei verbali in PDF.

I file sono nel repository (`web/public/fonts`, `internal/docs/assets`), ciascuno
con la sua licenza OFL. Di Titillium Web e JetBrains Mono l'interfaccia ha anche
il latino esteso, per i nomi con lettere come `Ș` o `Ł`; nei PDF lo ha Titillium
Web, l'unico carattere usato per i nomi.

## Logo

I file sono in `web/public/brand`, in versione positiva e negativa (tema scuro);
nell'app si usa il componente `app-brand`.

| Versione | Dove |
|---|---|
| Orizzontale | Barra laterale, pagine senza barra, foglio di recupero, verbali |
| Verticale con «un progetto Onlitest» | Accesso, primo avvio, README; mai nelle pagine di lavoro |
| Marchio | Avvio dell'app, icona del browser |
| Icona | App desktop (`desktop/build/appicon.png`, con il margine previsto da macOS) |

Il foglio di consegna delle credenziali non ha il logo.

Nelle pagine di lavoro Onlitest APS compare solo come testo: la firma in fondo
alla barra laterale e il riquadro in fondo alla dashboard, che si può nascondere
([specifica](specs/informazioni.md)). Mai finestre a comparsa, mai nelle stampe.

## Componenti

- **Pulsanti**: pieno per l'azione principale, bordato per le altre. Area di
  tocco minima 44 px.
- **Azioni distruttive**: bordo rosso (`btn-danger-outline`) dove si aprono,
  rosso pieno (`btn-danger`) solo nella conferma finale.
- **Conferma**: un'azione che lascia traccia nel registro non parte mai al primo
  clic. Se serve un motivo o altri dati, conferma il dialogo che li chiede;
  altrimenti un dialogo dice che cosa succede e che «L'operazione viene
  registrata.», con «Annulla» e un pulsante che ripete l'azione
  (`app-confirm-dialog`). Eccezioni: i moduli, che si confermano salvando, i
  backup e lo scarico dei PDF.
- **Stati**: la parola è sempre scritta; il pallino colorato aiuta solo a
  scorrere la colonna.
- **Tabelle**: i nomi delle colonne restano visibili mentre si scorre. Se la tabella
  ci sta in larghezza scorre la pagina e l'intestazione si ferma in cima; se è più
  larga del riquadro, il riquadro scorre nei due sensi ed è un po' più basso della
  finestra. Basta la classe `table-wrap` sul contenitore, con
  `TableWrapDirective` (`shared/table-wrap.directive.ts`).
- **Avvisi**: bordo di 1 px del colore dello stato, con testo esplicito.
- **Raggi**: 8 px per pannelli e pulsanti, 4 px per i campi. Niente ombre né
  sfumature.
- **Campi obbligatori**: asterisco `--danger` dopo l'etichetta, spiegato in testa
  al modulo (`app-required-note`). Lo disegna il foglio di stile accanto a ogni
  campo con `aria-required="true"`: non va scritto nell'etichetta. Regole e campi
  nella [specifica](specs/fetta-1.md#campi-obbligatori).
- **Focus**: contorno di 2 px, staccato di 2 px.

## Nomi dei dati

Un dato ha un solo nome in tutta l'interfaccia, nei PDF, nel modello Excel e nel CSV per la piattaforma.

| Dato | Nome | Note |
|---|---|---|
| Pseudonimo dello studente | «Nome utente IA» | Sul tagliando solo «Nome utente»: lo studente ne ha uno. Nel CSV per la piattaforma `NOME_UTENTE_IA`, con la password in `PASSWORD_INIZIALE`. I modelli di una piattaforma usano le colonne di quella piattaforma |
| Nome con cui DS e docenti entrano in Scrinium | «Username» | «lo username» |
| Indirizzo di posta | «Mail» | Nel modello Excel `MAIL`, per compatibilità con altri sistemi |
| Codice dello studente nel registro elettronico | «Codice registro» | Nel modello Excel `CODICE_REGISTRO` |
| Numero di credenziali di una consultazione | «Credenziali coinvolte» | È un numero, non un elenco |
| Chi ha un account in Scrinium | «Utenti» | Solo DS e docenti |
