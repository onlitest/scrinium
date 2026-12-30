# 11 · Repository, CI e rilascio

## Due repository

| | GitLab `onlitest/scrinium/scrinium` | GitHub `onlitest/scrinium` |
|---|---|---|
| Chi lo vede | chi sviluppa | tutti |
| Contenuto | rami, merge request, pipeline, pacchetti e release interni | `main` e tag delle versioni, release, immagine Docker |
| Segnalazioni | attività interne | issue e segnalazioni private di vulnerabilità |

Il codice arriva su GitHub solo a ogni versione, anche di prova, con il job
`release:github`: niente mirror automatico, niente push a mano. Il push non è mai
forzato, quindi su GitHub non si fanno commit.

### Impostazioni di GitLab

- Branch di default `main`, **protetto**.
- Tag `v*` **protetti**: senza, i job non ricevono i token di GitHub.
- MR con pipeline verde e discussioni risolte.
- Review di un maintainer della sicurezza per `internal/auth`, `internal/audit`,
  `web/src/app/core/crypto`, `db/migrations`, `test/nonrejoin`.
- Template in `.gitlab/issue_templates/` e `.gitlab/merge_request_templates/`.

### Impostazioni di GitHub

- Issues attive, con i modelli in `.github/ISSUE_TEMPLATE/`.
- Pull requests, Wiki, Projects e Actions disattivati. Il repository non contiene
  workflow.
- *Private vulnerability reporting* attivo: c'è solo nei repository pubblici.
- Pacchetto `ghcr.io/onlitest/scrinium` pubblico: il primo invio lo crea privato.

## Pipeline (`.gitlab-ci.yml`)

```mermaid
flowchart LR
  subgraph lint
    L1[go:lint]
    L2[go:vuln]
  end
  subgraph test
    T1[go:test]
    T2[nonrejoin]
    T3[web:test]
  end
  subgraph build
    B1[web:build] --> B2[server:build]
    B3[sbom]
  end
  subgraph package
    P1[docker:image]
    P2[desktop:windows]
  end
  subgraph release
    R1[release:upload] --> R2[release] --> R3[release:github] --> R4[site]
    R3 --> R5[docker:github]
  end
  lint --> test --> build --> package --> release
```

| Job | Stage | Quando | Cosa produce |
|---|---|---|---|
| `release:check` | lint | tag | Controlla versione, changelog e DMG prima dei job lunghi |
| `go:lint` | lint | sempre | `go vet`, `gofmt`, `sqlc diff` |
| `go:vuln` | lint | sempre (non bloccante) | `govulncheck` |
| SAST, Secret Detection, Dependency Scanning | template GitLab | sempre | Report di sicurezza nella MR |
| `go:test` | test | sempre | Test con `-race`, copertura |
| `nonrejoin` | test | sempre | `nonrejoin-report.txt` (conservato 1 anno, evidenza §15.4) |
| `web:test` | test | sempre | Test Angular |
| `web:build` | build | sempre | Build della SPA |
| `server:build` | build | sempre | Binari server per linux/amd64, linux/arm64, windows/amd64, darwin/arm64 + `SHA256SUMS` |
| `sbom` | build | sempre | `sbom.cdx.json` (CycloneDX, conservato 1 anno) |
| `web:a11y` | package | sempre | Controllo axe delle schermate contro il binario Linux (WCAG 2.1 AA) |
| `docker:image` | package | `main` e tag | Immagine in `$CI_REGISTRY_IMAGE` (`:sha`, `:latest`, `:vX.Y.Z`) |
| `desktop:windows` | package | sempre | Installer Windows, creato su Linux con NSIS; senza firma Authenticode |
| `release:upload` | release | tag | Installer, binari server, SBOM, checksum e `release.json` nel Package Registry |
| `release` | release | tag | Release interna su GitLab con quei file, il DMG e le novità del changelog |
| `release:github` | release | tag | Codice, tag e release pubblica su GitHub |
| `docker:github` | release | tag | Immagine in `ghcr.io/onlitest/scrinium` (`:vX.Y.Z`; `:latest` solo per le versioni definitive) |
| `site` | release | tag definitivo | Avvia la pipeline del sito e ne attende l'esito |

I job Go girano su Linux e lasciano fuori `desktop/`, che lì richiederebbe GTK
e WebKitGTK: `go vet` e `govulncheck` lo controllano a parte come build Windows.

La pipeline gira per le MR, per `main` e per i tag (regole `workflow`), senza
pipeline duplicate per branch con MR aperta.

## Rilascio

Da un Mac con il certificato e le credenziali nel Portachiavi
([firma su macOS](#firma-su-macos)), sul ramo `main` aggiornato:

```bash
make release V=1.2.0
```

Il comando mostra le novità e le modifiche a `CHANGELOG.md` e `publiccode.yml`,
chiede conferma e fa il resto. Regole complete nella
[specifica](specs/rilascio.md).

```mermaid
flowchart TD
  A[Controlli] --> B[Changelog e publiccode.yml] --> C{Conferma} --> D[DMG firmato e notarizzato]
  D --> E[DMG nel Package Registry] --> F[Tag e main su GitLab]
  F --> G[Pipeline: test, installer Windows, server] --> H[Release su GitHub con tutti i file]
  H --> I[Sito aggiornato] --> J[Verifica dei download]
```

- **Il tag parte per ultimo.** Fino a quel punto non è uscito nulla: se la firma
  o la notarizzazione falliscono, si corregge e si ripete.
- **Se il comando si interrompe** si rilancia uguale e riprende da dove era
  arrivato. Dopo l'invio del tag si può anche chiudere: la pipeline prosegue da
  sola.
- **Se la pipeline fallisce** per una causa esterna si rilanciano i job da GitLab
  e poi si ripete il comando. Se serve cambiare il codice si pubblica la versione
  successiva: un tag inviato non si sposta.
- **Per una prova** si usa una versione come `1.2.0-rc.1`: crea una release
  completa, segnata come *pre-release*, senza cambiare i file del repository e il
  sito. Si può fare anche con il repository GitHub ancora privato.
- `YES=1` salta la conferma.

Per annullare prima dell'invio del tag basta togliere il commit locale
`chore: rilascio vX.Y.Z` e, se c'è, il tag locale.

### Preparazione, una volta sola

- **Repository GitHub pubblico**, per una versione definitiva: altrimenti i link
  di download non funzionano.
- **Token di GitHub**, nelle variabili CI di GitLab protette e mascherate, con una
  scadenza da segnare in calendario:
  - `GITHUB_TOKEN`: *fine-grained*, limitato a `onlitest/scrinium`, permesso
    «Contents: read and write»;
  - `GHCR_USER` e `GHCR_TOKEN`: utente e token *classic* con il solo ambito
    `write:packages`, l'unico tipo che il registro delle immagini accetta.
- **Token di GitLab** (*Settings → Access tokens* del progetto, ambito `api`, con
  scadenza; ruolo *Maintainer* se `main` o i tag sono protetti, altrimenti
  *Developer*), salvato nel Portachiavi. Il comando lo chiede senza mostrarlo:

  ```bash
  security add-generic-password -U -a "$USER" -s scrinium-gitlab-release -w
  ```

- **Chi invia il tag** deve poter inviare su `main` e avviare pipeline sul ramo
  `main` del progetto del sito.

### Firma del codice (da completare prima della 1.0)

| Piattaforma | Requisito | Variabili CI (protette, mascherate) |
|---|---|---|
| Windows | Certificato Authenticode (OV/EV) per evitare SmartScreen (US-01); firma di `scrinium.exe` e dell'installer NSIS (e del suo disinstallatore) con `signtool` o servizio cloud di firma | `WINDOWS_CERT_*` |
| macOS | Developer ID Application, `codesign` + notarizzazione `notarytool` | nessuna: si firma da un Mac |
| Linux | Pacchetti deb/AppImage con firma GPG dei checksum | `GPG_PRIVATE_KEY` |
| Aggiornamenti | Manifest degli aggiornamenti firmato (Ed25519), verificato dall'app prima dell'installazione | `UPDATE_SIGNING_KEY` |

L'app per macOS si crea a mano, non in CI. Xcode Cloud richiede un progetto
Xcode con uno schema condiviso e firma l'archivio prodotto da Xcode: Scrinium si
compila con Go e `make`, e servirebbe un progetto fittizio solo per questo. I
runner macOS di GitLab.com sono in beta e riservati ai piani Premium e Ultimate
e ai progetti open source ammessi. Se i rilasci diventano frequenti, la strada
più diretta è un runner GitLab su un Mac, che usa lo stesso comando.

#### Firma su macOS

Senza configurazione l'app è firmata «ad hoc»: va bene solo sul computer che
l'ha compilata. Per distribuirla servono:

1. un certificato **Developer ID Application** con la sua chiave privata nel
   Portachiavi, e il certificato intermedio
   [Developer ID G2](https://www.apple.com/certificateauthority/) di Apple.
   `security find-identity -v -p codesigning` lo deve elencare tra le identità
   valide;
2. le credenziali per la notarizzazione, salvate nel Portachiavi con
   `xcrun notarytool store-credentials <profilo>`, mai in un file o in una
   variabile del repository.

```bash
make dmg SIGN_IDENTITY="Developer ID Application: <nome> (<team>)" NOTARY_PROFILE=<profilo>
```

Il comando firma l'app con *hardened runtime* e marca temporale, crea il DMG in
`desktop/build/bin/`, lo firma, lo manda ad Apple e gli allega l'esito. Senza
`NOTARY_PROFILE` il DMG è firmato ma non notarizzato, e Gatekeeper lo blocca
sugli altri computer. L'app nel DMG è universale:
funziona sui Mac con processore Apple e Intel, da macOS 13.

### Build riproducibili

`-trimpath`, versione iniettata via `-ldflags`, dipendenze fissate (`go.sum`,
`package-lock.json`), immagini base con versione esplicita. Obiettivo per la
1.0: verificare che due build dello stesso tag producano binari identici.
