# ADR 0001 · Stack: Go, Angular, Wails

- **Stato:** accettato
- **Data:** 2026-12-20

## Contesto
Il prodotto deve girare come app desktop sui PC spesso datati delle segreterie
(Windows soprattutto), come server d'istituto e in futuro come SaaS, dallo
stesso codice, con installazione banale e manutenzione pluriennale.

## Decisione
- **Backend Go** (router `chi`), un solo binario statico per Windows, macOS e
  Linux, senza runtime da installare.
- **Frontend Angular** in build statica (SPA), incorporata nel binario con
  `embed`: framework completo (TypeScript, form, routing, test), stabile nel
  lungo periodo; accessibilità con Angular CDK.
- **Desktop con Wails v2**: finestra propria con la webview di sistema
  (WebView2, WebKit), tutto in Go, richieste servite in-process senza porte.

## Alternative considerate
- Node.js/TypeScript con Fastify: valida se il team la conosce meglio; pacchetto
  desktop più pesante (Node incorporato) e più dipendenze.
- SvelteKit, Vue, React: bundle più leggeri, ma meno «batterie incluse».
- Tauri (Rust), Electron (troppo pesante).

## Conseguenze
- Le passkey nella webview funzionano bene su Windows, sono limitate su macOS e
  assenti su Linux: serve il TOTP come alternativa o l'apertura del browser
  solo per l'MFA.
- Il bundle Angular è più pesante, irrilevante per un'app interna.
