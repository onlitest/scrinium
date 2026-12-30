# 10 · Sviluppo

## Prerequisiti

| Strumento | Versione | Note |
|---|---|---|
| Go | ≥ 1.25 (CI: 1.27) | `brew install go` su macOS |
| Node.js | ≥ 22 (CI: 24) | Angular 22 |
| make | qualsiasi | |
| sqlc, goose, govulncheck | versioni in `make tools` | Installati in `$(go env GOPATH)/bin` |
| Chromium per Playwright | per `make e2e` | Una volta sola: `cd web && npx playwright install chromium` |
| Docker | opzionale | Per l'immagine del server d'istituto |
| NSIS | 3.x, per `make package-windows` | Windows: `winget install NSIS.NSIS`; Debian/Ubuntu: `apt install nsis`; se `makensis` non è nel `PATH`: `make package-windows MAKENSIS="C:/Program Files (x86)/NSIS/makensis.exe"` |
| Xcode CLT / WebView2 / webkit2gtk | per la build desktop | Vedi la documentazione di Wails v3; la CLI di Wails non serve |

Aggiungi `$(go env GOPATH)/bin` al `PATH`.

## Primo avvio

```bash
make tools
make web-install
make build
./bin/scrinium-server            # http://127.0.0.1:8080
```

Per sviluppare con ricarica automatica del frontend:

```bash
make dev    # backend su :8080, ng serve su :4200 con proxy /api → :8080
```

App desktop:

```bash
make build-desktop   # desktop/build/bin/Scrinium.app (o .exe)
make package-windows # desktop/build/bin/scrinium-amd64-installer.exe
```

Su Windows `make` va eseguito da Git Bash, che fornisce i comandi Unix usati
dal Makefile.

L'installer Windows (`desktop/build/windows/installer.nsi`):

- installa solo per l'utente corrente, in `%LOCALAPPDATA%\Programs\Scrinium`,
  senza diritti di amministratore;
- se manca WebView2 lo scarica e lo installa: serve Internet;
- aggiorna una versione già installata; se l'app è aperta chiede di chiuderla;
- alla disinstallazione toglie il programma e la cache di WebView2, mai il
  database (`%APPDATA%\Scrinium`) né le chiavi (Gestione credenziali);
- accetta `/S` per l'installazione silenziosa. Codici di uscita: 2 app aperta,
  3 sistema non supportato, 4 WebView2 non installato.

Senza un tag `vX.Y.Z` la versione numerica dell'installer è `0.0.0`. La firma
Authenticode non c'è ancora (vedi [11](11-repository-ci-e-rilascio.md)): Windows
può mostrare l'avviso di SmartScreen.

## Struttura del repository

```
cmd/scrinium-server/   server d'istituto (main)
desktop/               app Wails v3 (main, servizio Desktop, risorse di build)
internal/
  app/                 wiring di tutti i moduli, condiviso da server e desktop
  config/              configurazione da variabili d'ambiente
  clock/               orologio reale e finto (test)
  httpapi/             router chi, errori JSON, intestazioni, SPA handler
  store/               apertura DB, migrazioni goose, codice sqlc (sqlcdb/)
  keystore/            segreti fuori dal DB: archivio del SO, file, memoria
  envelope/            formati binari condivisi con il client (buste, chiavi avvolte)
  audit/               registro append-only: catena di hash, firme, verifica
  register/            elenchi, filtri e PDF del registro
  integrity/           verifica dell'integrità e report firmati
  anchoring/           ancora giornaliera del registro
  ots/                 formato OpenTimestamps, client di calendari ed explorer
  device/              nome del computer o del browser della richiesta
  identity/            utente autenticato nel contesto della richiesta
  school/              primo avvio e stato della scuola
  users/               utenti, inviti, attivazione, revoca, blocco temporaneo
  totp/                RFC 6238 con protezione dal riuso
  idp/                 OpenID Provider incorporato (zitadel/oidc v3)
  inproc/              trasporto HTTP in-process tra RP e OP
  auth/                Relying Party / BFF: login, callback, sessioni bearer
  years/               anni scolastici, strato di epoca, foglio di recupero
  students/            classi, studenti, iscrizioni, import
  initiatives/         iniziative IA, controllo delle scadenze
  grants/              chiavi di accesso, abilitazioni, riesame
  credentials/         credenziali, export, stampa, password, revoca, sostituzione
  consultations/       righe di consultazione, ricerca, tentativi negati
  backup/              formato del file, copia, conservazione, automatismo
  restore/             controllo e installazione di un backup, con giornale
  recovery/            recupero con il foglio, subentro, nuovo foglio
  rotation/            rotazione delle chiavi e avvisi
  stepup/              middleware: richiede un'autenticazione recente
  web/                 embed della build Angular (dist/)
db/
  migrations/          migrazioni goose (SQL), incorporate nel binario
  queries/             query sqlc
api/openapi.yaml       contratto dell'API
tools/release/         pubblicazione di una versione (`make release`)
web/                   SPA Angular
  src/app/core/        crypto/ (funzioni pure), api/, session/, access/, students/,
                       years/, download/, print/
  src/app/features/    setup/, auth/, activation/, waiting/, shell/, dashboard/,
                       students/, initiatives/, teachers/, lookup/, register/, backup/,
                       restore/, recovery/
  e2e/                 test end-to-end Playwright
test/api/              test black box dell'API (package apitest)
test/contract/         openapi.yaml leggibile e uguale alle rotte approvate
test/nonrejoin/        test negativo di non-ricongiungimento + allowlist rotte
deploy/docker/         Dockerfile e compose del server d'istituto
docs/                  questa documentazione; docs/specs/ le specifiche per fetta
```


## Comandi

| Comando | Cosa fa |
|---|---|
| `make help` | Elenco dei comandi |
| `make generate` | Rigenera il codice sqlc |
| `make web` | Build Angular e copia in `internal/web/dist` |
| `make build` | SPA + binario server in `bin/` |
| `make build-desktop` | App desktop per la piattaforma corrente |
| `make dmg` | Immagine disco per macOS (processori Apple e Intel), firmata e notarizzata se configurata ([firma su macOS](11-repository-ci-e-rilascio.md#firma-su-macos)) |
| `make release V=X.Y.Z` | Pubblica una versione: changelog, DMG, tag, release su GitHub e sito ([rilascio](11-repository-ci-e-rilascio.md#rilascio)) |
| `make package-windows` | SPA + installer Windows (con NSIS, anche da Linux o macOS) |
| `make windows-installer` | Installer Windows con la SPA già incorporata: lo usa la CI |
| `make run` / `make dev` | Avvio locale |
| `make test` | Test Go (inclusi `test/api` e non-ricongiungimento) e Angular |
| `make e2e` | Build di SPA e server, poi i test Playwright in `web/e2e` (Chromium) |
| `make lint` | `go vet`, `gofmt`, `sqlc diff` |
| `make vuln` | `govulncheck` |
| `make docker` | Immagine del server d'istituto |

## Convenzioni

### Database
- Una migrazione goose per modifica, mai modificare una migrazione già
  rilasciata. Le migrazioni sono incorporate nel binario e applicate
  all'avvio.
- Query solo tramite sqlc (`db/queries/*.sql` → `internal/store/sqlcdb`); dopo
  ogni modifica `make generate`. La CI fallisce se il codice generato non è
  aggiornato (`sqlc diff`).
- Per ora migrazioni e query sono **solo SQLite** (segnaposto `?`, trigger
  SQLite in `audit_log`): PostgreSQL non è ancora supportato, anche se la
  configurazione accetta `SCRINIUM_DB_DRIVER=postgres`. Il supporto richiederà
  query portabili o una seconda configurazione sqlc
  ([ADR 0003](adr/0003-sqlite-postgresql-sqlc-goose.md)).
- Nomi di tabelle e colonne in inglese; `school_id` in ogni tabella.

### Go
- `gofmt`, `go vet`, errori con contesto (`fmt.Errorf("pkg: …: %w", err)`).
- Log strutturati (`log/slog`) **senza dati personali, pseudonimi o segreti**.
- Ogni nuova rotta va in `api/allowed_routes.txt`.

### Frontend
- Componenti standalone, signals, `HttpClient` con `withFetch`.
- Nessuna risorsa esterna (font, CDN, analytics): lo impedisce anche la CSP.
- La logica crittografica sta solo in `core/crypto`, con test unitari.
- Accessibilità WCAG 2.1 AA.

### Desktop
- L'app Wails passa dall'API HTTP. Le sole funzioni native (stampa e
  salvataggio file) sono metodi del servizio `Desktop`, chiamati per nome
  tramite il runtime di Wails v3 e il ponte `core/desktop/desktop-bridge.ts`;
  nessun binding JavaScript generato. Vedi [ADR 0010](adr/0010-wails-v3.md).

### Lingue
Documentazione in `docs/` e specifiche in italiano; identificatori, API,
schema del database e commenti nel codice in inglese; testi dell'interfaccia
in italiano.

### Test

#### Processo (TDD da specifica)

Ogni fetta parte da una specifica in `docs/specs/`
([fetta-1.md](specs/fetta-1.md), [fetta-2.md](specs/fetta-2.md),
[fetta-3.md](specs/fetta-3.md), [fetta-4.md](specs/fetta-4.md)) e dal contratto `api/openapi.yaml`.

1. **Chi scrive i test non è chi implementa.** I test si scrivono dalla
   specifica, da `api/openapi.yaml`, dalle [user story](user-stories.md) e da
   `docs/`, senza leggere il codice dell'implementazione.
2. Chi implementa fa passare i test **senza modificarli**. Se un test sembra in
   contraddizione con la specifica lo segnala; la correzione la decide chi
   coordina.
3. Ogni criterio di accettazione delle user story della fetta ha almeno un
   test.

#### Dove stanno

| Livello | Dove | Strumento |
|---|---|---|
| API (black box) | `test/api/` (package `apitest`) | `go test`; app costruita con `app.New`, richieste HTTP in-process, orologio finto, SQLite in `t.TempDir()` |
| Unità Go | `internal/**/*_test.go` | `go test` |
| Non-ricongiungimento | `test/nonrejoin/` | `go test`; rotte confrontate con `allowed_routes.txt` |
| Crittografia e logica pura | `web/src/app/core/**/*.spec.ts`, `web/src/app/features/**/*.spec.ts` | Vitest (`ng test`, builder `@angular/build:unit-test`) |
| Servizi Angular | `web/src/app/core/session/*.spec.ts` | Vitest con `HttpTestingController` e timer finti |
| End-to-end | `web/e2e/*.spec.ts` | Playwright (Chromium) contro `bin/scrinium-server` |
| Accessibilità | `web/e2e/15-accessibility.spec.ts` | Playwright con axe; anche in CI |

#### Comandi

```bash
go test ./...                          # Go, inclusi test/api e test/nonrejoin
cd web && npx ng test --watch=false    # Vitest
make e2e                               # build + Playwright
```

`make e2e` richiede una volta sola `cd web && npx playwright install chromium`.
La configurazione (`web/e2e/playwright.config.ts`) avvia il server su
`127.0.0.1:18765` con una cartella dati temporanea, `SCRINIUM_KEYSTORE=file` e
parametri Argon2id leggeri; non riusa mai un server già avviato. I file
`.spec.ts` girano in ordine sullo stesso server: dettagli in
`web/e2e/README.md`.

### Dati di test
Solo dati sintetici. Mai dati reali di studenti, nemmeno anonimizzati a mano.
