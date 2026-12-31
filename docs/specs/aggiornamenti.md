# Specifica · Avviso di nuova versione

US-43. Scrinium controlla sul proprio sito se esiste una versione più recente e lo
dice al DS. Non scarica e non installa nulla. I test si scrivono da qui e da
[`api/openapi.yaml`](../../api/openapi.yaml), senza guardare il codice.

## 1. Che cosa esce

Una richiesta `GET` a `https://scrinium.onlitest.it/updates.json`, uguale per tutte
le installazioni: nessun parametro, nessun corpo, nessun cookie, `User-Agent:
Scrinium` senza versione. Il confronto si fa **nell'app**. Il sito vede solo
l'indirizzo di rete, come per ogni pagina.

La richiesta non parte se:

- il controllo è disattivato dal DS o non disponibile nell'installazione;
- la scuola non è ancora stata creata (primo avvio).

## 2. Il file `updates.json`

```json
{
  "schema": 1,
  "versions": [
    {
      "version": "0.2.0",
      "date": "2027-02-01",
      "changes": [{ "title": "Aggiunto", "items": ["Una novità."] }]
    }
  ],
  "notices": [
    {
      "id": "2027-02-chiavi",
      "severity": "critical",
      "title": "Aggiorna subito",
      "text": "La versione 0.1.0 ha un problema di sicurezza.",
      "affected": { "from": "0.1.0", "before": "0.1.1" }
    }
  ]
}
```

- `versions`: solo versioni definitive (`X.Y.Z`), in qualsiasi ordine. Vuoto se non ce
  n'è ancora una.
- `changes`: gruppi di novità, in testo semplice. `title` può essere vuoto.
- `notices`: comunicazioni su versioni precise, anche senza una versione nuova.
  `severity`: `info`, `warning` o `critical`; un valore sconosciuto vale `info`.
  `affected`: `from` compreso, `before` escluso; ognuno dei due può mancare e può essere
  anche una versione di prova (`0.2.0-rc.1`). Senza `affected` l'avviso vale per
  tutte. Per ora il sito pubblica un elenco vuoto.
- Testi semplici, mostrati così come sono: niente HTML, Markdown o link.

L'app ignora i campi che non conosce. Rifiuta **tutto** il file, e conserva quello di
prima, se: la risposta non è `200` (i rinvii non si seguono), supera 1 MiB o non
arriva in 15 secondi, non è JSON, `schema` non è 1, una `version` non è `X.Y.Z`, una
`date` non è `AAAA-MM-GG`, un avviso non ha `id`, `title` o `text`, `from` o `before`
non sono versioni.

## 3. Confronto

Ordine di SemVer: `0.9.0` < `0.10.0`; `0.2.0-rc.1` < `0.2.0-rc.2` < `0.2.0`. La versione
in uso può avere la `v` iniziale; le build fatte dopo un tag
(`v0.2.0-rc.1-3-gabc1234`, `-dirty`) valgono come il tag. Una versione che non si
riconosce (`dev`) vale come precedente a tutte.

## 4. Quando

All'avvio e poi ogni ora l'app guarda se il controllo è dovuto. Lo è se l'ultimo
riuscito ha almeno 24 ore, o se non ce n'è mai stato uno. Subito quando il DS lo
riattiva o preme «Controlla adesso». Un errore non ferma nulla e non apre finestre: si riprova al
giro successivo.

Il file ricevuto resta nel database, così l'avviso si vede anche senza Internet. Dopo
un aggiornamento dell'app il confronto si rifà con la versione nuova.

Migrazione `00016_updates.sql`: `update_state`, una sola riga (`id` = 1): `enabled`
BOOLEAN default vero, `checked_at` BIGINT NULL (ultimo riuscito), `last_error_at`
BIGINT NULL (NULL dopo un controllo riuscito), `feed` TEXT NULL (JSON ricevuto).

| Variabile | Campo di `config.Config` | Predefinito (solo in `Load`) |
|---|---|---|
| `SCRINIUM_UPDATES_URL` | `UpdatesURL string` | `https://scrinium.onlitest.it/updates.json` |

`off` = controllo **non disponibile**: nessuna richiesta. Un `Config` costruito a mano
(test) ha il campo vuoto, che vale lo stesso. Un indirizzo che non è `http` o `https`
è un errore all'avvio. `config.Config.Version` è la versione in uso; vuota = quella
della build. `make dev` usa `off`.

## 5. API

Solo DS (`403 forbidden` per un docente).

- `GET /api/v1/updates` → `Updates`.
- `PUT /api/v1/updates` `{"enabled": bool}` → `Updates`. Un cambio scrive
  `updates.enabled` o `updates.disabled` nel registro. Disattivare cancella il file
  salvato e le due date; riattivare fa partire un controllo in secondo piano.
  `409 updates_unavailable` se non disponibile.
- `POST /api/v1/updates/check` → `Updates`, dopo il controllo. `409
  updates_unavailable`, `409 updates_disabled`, `502 updates_unreachable` se il file
  non arriva o non è valido (`last_error_at` viene aggiornato).

`Updates`: `available`, `enabled`, `current` (la versione in uso, senza `v` e senza la
coda delle build; com'è se non si riconosce), `checked_at`, `last_error_at`,
`outdated`, `versions` (quelle più recenti di `current`, dalla più nuova), `notices`
(quelli che riguardano `current`: prima `critical`, poi `warning`, poi `info`; a parità,
nell'ordine del file). `outdated` è vero se `versions` non è vuoto. Se disattivato o non
disponibile: `outdated` falso, elenchi vuoti.

## 6. Interfaccia (solo DS)

### 6.1 Finestra

Si apre sulla dashboard, dopo l'accesso, se c'è una versione nuova o un avviso che
questo utente non ha ancora chiuso su questo computer. Una volta chiusa non torna per
la stessa versione e gli stessi avvisi; torna per una versione o un avviso nuovi. La
memoria sta in `localStorage`, chiave `scrinium.updates-seen`.

- Titolo: «È disponibile Scrinium 0.2.0», con la versione più nuova; se ci sono solo
  avvisi, «Avviso sulla versione in uso».
- Avvisi, uno per riquadro: titolo in grassetto e testo; davanti al titolo di un
  `critical`, «Importante: ».
- Con una versione nuova: «Stai usando la versione 0.1.0. Prima di aggiornare fai un
  backup.» Poi `h3` «Che cosa cambia» e, per ogni versione, `h4` «Versione 0.2.0 del
  GG/MM/AAAA» con i gruppi di novità. Le novità scorrono dentro la finestra.
- Link «Scarica la nuova versione» a `https://scrinium.onlitest.it/scarica/` (solo con
  una versione nuova) e «Tutte le versioni» a
  `https://scrinium.onlitest.it/docs/riferimento/versioni/`.
- Link «Impostazioni di questo avviso» a `/informazioni#aggiornamenti`, che chiude la
  finestra.
- Pulsante «Chiudi»; anche Esc chiude.

### 6.2 Dashboard

Finché la versione è superata, o c'è un avviso, resta un riquadro tra gli avvisi per il
DS, il primo, anche dopo aver chiuso la finestra: regione «Aggiornamenti di Scrinium»
(`h2` nascosto) con «È disponibile la versione 0.2.0: stai usando la 0.1.0.», i titoli
degli avvisi («Importante: » davanti ai `critical`) e il pulsante «Leggi i dettagli», che
riapre la finestra.

### 6.3 Pagina «Informazioni»

Seconda regione, `h2` «Aggiornamenti» (`id="aggiornamenti"`), solo per il DS:

- «Una volta al giorno Scrinium scarica dal suo sito l'elenco delle versioni e controlla
  se ce n'è una nuova. Non invia la versione in uso né dati della scuola: il sito vede
  solo l'indirizzo di rete. Non scarica e non installa nulla da solo.»
- Interruttore «Avvisami delle nuove versioni». Per disattivarlo,
  [conferma](fetta-2.md#conferme) «Disattiva gli avvisi»: «Non saprai da Scrinium se una
  nuova versione corregge un problema di sicurezza.», pulsante «Disattiva».
- Se attivo: «Scrinium è aggiornato.» oppure «È disponibile la versione 0.2.0.» con il
  link «Scarica la nuova versione»; «Ultimo controllo: GG/MM/AAAA, HH:MM.» Prima del
  primo controllo solo «Nessun controllo ancora riuscito.» Se dopo l'ultimo controllo
  riuscito ce n'è stato uno fallito (`last_error_at` non nullo all'apertura della
  pagina), sotto la data: «L'ultimo tentativo non è riuscito.»
- Pulsante «Controlla adesso», se attivo. Se fallisce (`role="alert"`): «Non è stato
  possibile controllare. Verifica il collegamento a Internet o riprova più tardi.»
- Se non disponibile, al posto di interruttore e pulsante: «Il controllo delle versioni
  non è disponibile in questa installazione.»

Un docente non vede nulla di tutto questo e l'app non chiama l'API per lui.

Etichette nel registro delle operazioni: tipo «Aggiornamenti»; «Avvisi di nuova versione
attivati», «Avvisi di nuova versione disattivati».

## 7. Test

Mai richieste a Internet: un server finto in locale. Unitari del confronto e della
lettura del file; API in `test/api`; e2e in `web/e2e/21-updates.spec.ts`. Tutti gli altri
e2e partono con `SCRINIUM_UPDATES_URL=off`. Casi obbligatori: la richiesta non contiene
versione né parametri; nessuna richiesta da disattivato e prima della creazione della
scuola; un file non valido non cancella quello buono; niente seconda richiesta entro 24
ore, nemmeno dopo un riavvio; HTML nei testi mostrato come testo; un docente non riceve
nulla; accessibilità di finestra, dashboard e «Informazioni».
