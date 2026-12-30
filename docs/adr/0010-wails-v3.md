# ADR 0010 · App desktop con Wails v3

- **Stato:** accettato
- **Data:** 2026-12-21
- **Modifica:** [ADR 0001](0001-stack-go-angular-wails.md), solo la versione di
  Wails. Il resto dell'ADR 0001 resta valido.

## Contesto
L'[ADR 0001](0001-stack-go-angular-wails.md) ha scelto Wails v2 senza
confrontarlo con la v3, allora in alpha. La v3 è stabile da ottobre 2026
(v3.0.0, poi v3.1.0). Con la v2 l'app desktop aveva limiti che costringevano
a soluzioni ad hoc:

- su macOS il tasto verde della finestra non porta a schermo intero;
- `window.print()` e i link `download` non fanno nulla nella webview;
- il runtime JavaScript di Wails si carica solo sulla pagina iniziale `/`,
  quindi dopo un ricaricamento su un'altra pagina le funzioni native non ci
  sono più;
- la stampa nativa di Wails forza l'orientamento orizzontale senza margini.

## Decisione
- L'app desktop usa **Wails v3** (`application.New`, una finestra, il servizio
  `Desktop`). Tutte le richieste continuano a passare dall'handler HTTP
  in-process: nessuna porta aperta.
- Le finestre su macOS hanno il comportamento «schermo intero primario»: il
  tasto verde porta a schermo intero nativo.
- Le funzioni native (`Print`, `SaveFile`) sono metodi del servizio `Desktop`,
  chiamati dalla pagina per nome (`main.Desktop.Print`,
  `main.Desktop.SaveFile`) tramite il runtime di Wails v3, caricato da
  `/wails/runtime.js` solo dentro l'app desktop. Un piccolo ponte nell'SPA li
  espone come `window.go.main.Desktop`, così `PrintService` e
  `DownloadService` non dipendono dalla versione di Wails.
- La stampa su macOS resta la nostra (A4 verticale, margini di 15 mm): anche
  quella di Wails v3 forza l'orientamento orizzontale.
- La build non richiede la CLI di Wails: `make build-desktop` compila con
  `go build` e su macOS assembla il pacchetto `.app`.

## Alternative considerate
- **Restare su Wails v2**: collaudata più a lungo e ancora mantenuta, ma con i
  limiti sopra; lo schermo intero su macOS non si risolve senza intervenire
  sulla finestra nativa.
- **Tauri**: richiede Rust, scartato già nell'ADR 0001.

## Conseguenze
- Wails v3 inietta il proprio stato in ogni pagina della webview, quindi le
  funzioni native funzionano anche dopo un ricaricamento.
- La versione minima di macOS è 13 (quella per cui compila Go 1.27).
- La v3 è stabile da poco: gli aggiornamenti vanno seguiti con attenzione.
- Su Windows i flussi principali sono stati provati nella finestra dell'app; la
  stampa e il salvataggio completo dalle finestre native vanno ancora provati.
  Su Windows la finestra non ha menu, per scelta. L'app su Linux va ancora
  provata.
- Su Windows icona e versione vanno incorporate nell'exe: `make build-desktop`
  genera `desktop/rsrc_windows_<arch>.syso` con `desktop/build/windows`, e il
  linker di Go lo include da solo.
