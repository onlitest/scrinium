# Specifica · Rilascio di una versione

Un solo comando, da un Mac con il certificato, porta alla release pubblica su
GitHub con l'installer per Windows, il DMG per macOS e i binari del server, e
aggiorna la pagina «Scarica» del sito:

```bash
make release V=1.2.0
```

Principi:

- **il tag è l'ultimo passo irreversibile**: il DMG si crea prima, così se firma
  o notarizzazione falliscono non è uscito nulla;
- **la release nasce completa**: la pipeline la rende visibile solo con tutti i
  file;
- **GitLab è privato, GitHub è pubblico**: sviluppo, pipeline e log restano su
  GitLab; il codice arriva su GitHub solo con una versione, anche di prova;
- **il comando si può rilanciare uguale** dopo un'interruzione: riprende da dove
  era arrivato.

## 1. Versioni

- Versione definitiva `X.Y.Z`; versione di prova `X.Y.Z-rc.N` (`N` ≥ 1). Numeri
  senza zeri iniziali. Una `v` iniziale è ammessa e ignorata. Ogni altra forma è
  un errore.
- Il tag è `v` seguito dalla versione.
- La versione dev'essere maggiore di tutti i tag `v…` presenti sul remoto, con
  l'ordine SemVer: `1.2.0-rc.2` < `1.2.0-rc.10` < `1.2.0` < `1.10.0`.
- Una versione di prova non cambia file del repository e non aggiorna il sito.

## 2. File aggiornati

Solo per una versione definitiva, in un unico commit con oggetto
`chore: rilascio vX.Y.Z` che contiene soltanto questi due file.

**`CHANGELOG.md`**. Le voci sotto `## [Non rilasciato]` passano sotto
`## [X.Y.Z] - AAAA-MM-GG`, inserita subito dopo; `## [Non rilasciato]` resta,
vuota. Il resto del file non cambia. Se non ci sono voci (righe che iniziano con
`- `) il rilascio si ferma.

**`publiccode.yml`**. `softwareVersion: "X.Y.Z"` e `releaseDate: "AAAA-MM-GG"`,
come chiavi di primo livello: se ci sono se ne cambia il valore, altrimenti si
aggiungono. Commenti e resto del file non cambiano.

Le **novità** di una versione sono il contenuto della sua sezione del changelog,
senza il titolo; per una versione di prova, quello di `## [Non rilasciato]`.

## 3. Il comando `tools/release`

`go run ./tools/release <sottocomando>`, dalla radice del repository. In caso di
errore scrive il motivo su stderr, con prefisso `release: `, ed esce con un
codice diverso da zero.

| Variabile d'ambiente | Valore predefinito |
|---|---|
| `RELEASE_GITLAB_API` | `https://gitlab.com/api/v4` |
| `RELEASE_PROJECT` | `onlitest/scrinium/scrinium` |
| `RELEASE_GITHUB` | `https://github.com/onlitest/scrinium`, pagina pubblica del repository |
| `RELEASE_GITHUB_API` | `https://api.github.com/repos/onlitest/scrinium` |
| `RELEASE_GITHUB_GIT` | `<RELEASE_GITHUB>.git`, dove si invia il codice |
| `RELEASE_SITE` | `https://scrinium.onlitest.it/scarica/` |
| `RELEASE_POLL` | `30s`, intervallo tra due controlli |
| `RELEASE_TIMEOUT` | `2h`, attesa massima della pipeline e, a parte, del sito |
| `GITLAB_TOKEN` | dal Portachiavi: `security find-generic-password -s scrinium-gitlab-release -w` |
| `GITHUB_TOKEN` | nessuno; serve solo a `github` (§3.4), nella pipeline |
| `SIGN_IDENTITY` | l'unico certificato «Developer ID Application» elencato da `security find-identity -v -p codesigning` |
| `NOTARY_PROFILE` | `scrinium` |

`git`, `make`, `security`, `xcrun` e `spctl` si cercano nel `PATH`.

### 3.1 `publish -version X [-yes]`

1. Legge i tag del remoto `origin`. Se il tag della versione c'è già, passa al
   punto 7.
2. Controlla, prima di qualsiasi modifica:
   - ramo `main`, nessuna modifica in sospeso (nemmeno file nuovi);
   - `HEAD` uguale a `origin/main`, oppure un solo commit più avanti, quello di
     rilascio di questa stessa versione (è una ripresa);
   - versione maggiore di quelle esistenti;
   - voci nel changelog;
   - token e progetto GitLab validi;
   - per una versione definitiva, repository GitHub pubblico, altrimenti i file
     non si potrebbero scaricare: `GET RELEASE_GITHUB_API` senza token risponde
     200 con `"private": false`. Un 404 vuol dire che è privato o non esiste;
   - ultima pipeline di `origin/main` su quel commit con stato `success`;
   - certificato (se ce n'è più d'uno va scelto con `SIGN_IDENTITY`) e profilo
     di notarizzazione (`xcrun notarytool history --keychain-profile <profilo>`).
3. Aggiorna i file, mostra le novità e le modifiche e chiede
   `Publish vX? [y/N]`. Solo `y` o `yes` confermano; ogni altra risposta, o la
   fine dell'input, rimette i file com'erano ed esce con errore. `-yes` salta la
   domanda. Una versione di prova mostra le novità e chiede lo stesso. In una
   ripresa con il commit già fatto non chiede di nuovo.
4. Crea il commit di rilascio.
5. DMG: se su GitLab c'è già quello di questo commit, lo riusa. Altrimenti esegue
   `make dmg VERSION=vX SIGN_IDENTITY=… NOTARY_PROFILE=…`, che produce
   `desktop/build/bin/Scrinium-vX-universal.dmg`, controlla che sia notarizzato
   (`xcrun stapler validate`, `spctl --assess`) e carica, in quest'ordine:

   | File nel Package Registry (`generic/scrinium/vX/`) | Contenuto |
   |---|---|
   | `scrinium-macos-universal.dmg` | il DMG |
   | `scrinium-macos-universal.dmg.sha256` | `<sha256>  scrinium-macos-universal.dmg` |
   | `scrinium-macos-universal.dmg.commit` | l'hash completo del commit |

   Il terzo file dice che i primi due sono completi e di quale commit sono.
6. Crea il tag annotato e lo invia insieme a `main`, in un'unica operazione
   atomica: o arrivano entrambi o nessuno dei due. Un tag locale già presente si
   riusa se è su `HEAD`, altrimenti è un errore.
7. Attende la pipeline del tag. `success` prosegue; `failed`, `canceled` e
   `skipped` terminano con l'indirizzo della pipeline. Uno stato intermedio, o
   nessuna pipeline ancora, fa attendere fino a `RELEASE_TIMEOUT`.
8. Verifica:
   - la release esiste su GitLab;
   - `release.json` è della versione pubblicata e i file che indica hanno lo
     SHA-256 dichiarato.
     Per una versione definitiva si legge da
     `RELEASE_GITHUB/releases/latest/download/release.json`, l'indirizzo che usa
     il sito, e si scaricano i file agli indirizzi indicati: tutto **senza
     token**, come farebbe una scuola.
     Per una versione di prova si legge, con il token di GitLab, da
     `generic/scrinium/vX/`, e da lì si scaricano i file con gli stessi nomi. Se
     il repository GitHub è pubblico si controllano, senza token, anche quelli
     agli indirizzi indicati; se è privato lo si dice e si prosegue;
   - per una versione definitiva, la pagina `RELEASE_SITE` contiene la versione e
     i due SHA-256. La pagina può arrivare in ritardo: si riprova fino a
     `RELEASE_TIMEOUT`.

Nessun token compare mai nell'output né negli argomenti di un processo.

### 3.2 `check -tag vX -out DIR`

Primo job della pipeline del tag. Fallisce se:

- il tag non è una versione valida;
- versione definitiva: `softwareVersion` è diverso, `releaseDate` manca o è
  diversa dalla data della sezione del changelog, la sezione manca o non ha voci;
- versione di prova: `## [Non rilasciato]` non ha voci;
- nel Package Registry manca uno dei tre file del DMG, il commit non è quello
  della pipeline o lo SHA-256 non corrisponde.

Se tutto è a posto scrive in `DIR` il DMG e il suo `.sha256`. Usa `CI_API_V4_URL`,
`CI_PROJECT_ID`, `CI_COMMIT_SHA` e `CI_JOB_TOKEN` (intestazione `JOB-TOKEN`).

### 3.3 `bundle -tag vX -windows FILE -macos FILE -package-url URL -out DIR`

Scrive in `DIR`:

- `release-notes.md`: le novità della versione;
- `release.json`: i dati per la pagina «Scarica».

```json
{
  "version": "1.2.0",
  "date": "2027-01-15",
  "packages": {
    "windows": { "url": "<URL>/<nome del file>", "size": 12345678, "sha256": "…" },
    "macos": { "url": "<URL>/<nome del file>", "size": 23456789, "sha256": "…" },
    "server": { "url": null, "size": null, "sha256": null }
  }
}
```

`date` è `releaseDate`; per una versione di prova è la data di oggi. `size` è in
byte. Il server d'istituto si installa con Docker e non ha un file da scaricare.

`-package-url` è `RELEASE_GITHUB/releases/download/vX`: gli indirizzi sono quelli
pubblici.

### 3.4 `github -tag vX -notes FILE FILE…`

Penultimo passo della pipeline del tag, dalla radice del repository clonato con
tutta la storia. Pubblica su GitHub il codice e la release con i file indicati.
Il nome di ogni file nella release è quello del file, senza cartella.

1. Si ferma, senza inviare nulla, se manca `GITHUB_TOKEN`, se il tag non è una
   versione valida, se `HEAD` non è il commit del tag, se non ci sono file, se un
   file (note comprese) non esiste o se due file hanno lo stesso nome.
2. Invia a `RELEASE_GITHUB_GIT` il commit del tag come `main` e il tag, in
   un'unica operazione atomica e **mai forzata**: se `main` su GitHub ha commit
   che qui non ci sono è un errore, e non cambia nulla. Nessun altro ramo o tag.
   Git riceve il token dall'ambiente (`GIT_CONFIG_*`), come intestazione
   `Authorization: Basic` con utente `x-access-token`.
3. Cerca la release di questo tag tra le ultime 100. Se è già pubblicata finisce
   qui con successo: è uscita completa. Se c'è una bozza, resto di un tentativo
   interrotto, la elimina; bozze di altri tag non si toccano.
4. Crea la release come bozza: `tag_name` e `name` uguali al tag, `body` le note,
   `draft: true`, `prerelease: true` solo per una versione di prova.
5. Carica i file all'indirizzo `upload_url` della risposta, senza la parte tra
   graffe, con `?name=<file>`, `Content-Type: application/octet-stream` e la
   dimensione dichiarata.
6. Solo quando sono arrivati tutti la pubblica (`draft: false`), e scrive
   l'indirizzo della release. Un errore prima di questo punto lascia al più una
   bozza, che nessuno vede.

Ripetere il comando dopo un errore porta allo stesso risultato.

## 4. API di GitLab usate

| Richiesta | Uso |
|---|---|
| `GET /projects/<percorso codificato>` | `id` |
| `GET /projects/:id/pipelines?ref=…&sha=…` | stato (`status`) e indirizzo (`web_url`), dalla più recente |
| `PUT` e `GET /projects/:id/packages/generic/scrinium/<versione>/<file>` | file |
| `GET /projects/:id/releases/:tag` | esistenza della release |

Dal Mac l'autenticazione è l'intestazione `PRIVATE-TOKEN`.

### 4.1 API di GitHub usate

Rispetto a `RELEASE_GITHUB_API`, con `Accept: application/vnd.github+json` e, nei
comandi che usano il token, `Authorization: Bearer <token>`. Il token va solo a
questo indirizzo e a `upload_url`, mai a un altro host dopo un reindirizzamento.

| Richiesta | Uso |
|---|---|
| `GET` senza percorso | `private` |
| `GET /releases?per_page=100` | elenco con `id`, `tag_name`, `draft`, `html_url` |
| `DELETE /releases/:id` | bozza rimasta |
| `POST /releases` | bozza; risponde `id`, `upload_url`, `html_url` |
| `POST <upload_url>?name=…` | un file |
| `PATCH /releases/:id` | pubblicazione |

## 5. Pipeline del tag

`release:check` → test, build, installer Windows → `release:upload` (file e
`release.json` nel Package Registry) → `release` (release interna su GitLab) →
`release:github` (codice, tag e release pubblica) → solo per una versione
definitiva: `site` (avvia la pipeline di `main` del sito e ne attende l'esito).

`docker:github` copia l'immagine del server in `ghcr.io/onlitest/scrinium:vX`, e
in `:latest` solo per una versione definitiva.

| Variabile CI, protetta e mascherata | Uso |
|---|---|
| `GITHUB_TOKEN` | token *fine-grained* limitato a `onlitest/scrinium`, permesso «Contents: read and write» |
| `GHCR_USER`, `GHCR_TOKEN` | utente e token *classic* con il solo ambito `write:packages`: il registro di GitHub non accetta gli altri |

Le variabili protette arrivano solo ai rami e ai tag protetti: il modello `v*` lo
dev'essere.

Se un job fallisce per una causa esterna si rilancia da GitLab e poi si ripete
`make release`. Se serve cambiare il codice si pubblica una versione successiva:
un tag inviato non si sposta.

## 6. Sito

Prima di costruire le pagine, la pipeline del sito scarica
`https://github.com/onlitest/scrinium/releases/latest/download/release.json` al
posto di `landing/src/data/release.json`. GitHub non conta le versioni di prova
come ultima. Se nessuna versione definitiva è ancora uscita, o se il repository è
privato (404), usa il file del repository, che è vuoto; ma se la pipeline è stata
avviata da un rilascio, il file deve esserci. Ogni altro errore, e un file con dati
mancanti o malformati, fermano la pubblicazione. Ogni pipeline crea immagini con un nome proprio,
così ripubblicare lo stesso commit aggiorna davvero il sito.
