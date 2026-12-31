# Scrinium

<p>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="web/public/brand/lockup-endorsed-negative.svg">
    <img src="web/public/brand/lockup-endorsed.svg" alt="Scrinium, un progetto Onlitest" width="240">
  </picture>
</p>

Gestore open source della **tabella di transcodifica** prevista dal DM 215/2026
(art. 6) e dal suo Allegato Tecnico: lega ogni studente allo pseudonimo con cui
usa un sistema di intelligenza artificiale a scuola, senza che quel legame esca
mai dal Dominio A della scuola.

> **Stato:** beta (fase 1, servizio locale). Ci sono primo avvio, anni e
> studenti, iniziative e credenziali, docenti, abilitazioni, ricerca,
> backup, ripristino, recupero dell'accesso, rotazione delle chiavi, chiusura
> dell'anno, verbali, cambio della password e riattivazione dei docenti,
> consultazione del registro, verifica dell'integrità e ancoraggio con
> OpenTimestamps, fascicolo dell'iniziativa. L'installer per Windows non è ancora firmato.

## Garanzie di progetto

- **Pseudonimi casuali** a 128 bit da CSPRNG, diversi per anno e per iniziativa.
- **Cifratura lato client** (Web Crypto API): chi amministra il PC o il server
  non legge identità né abbinamenti.
- **Accessi nominativi con MFA** (TOTP) solo per DS e docenti abilitati;
  il personale ATA non ha mai un account.
- **Log a prova di manomissione**: catena di hash SHA-256 ancorata ogni giorno con
  OpenTimestamps; causale obbligatoria per ogni reidentificazione.
- **Cancellazione irreversibile** a fine anno tramite distruzione delle chiavi
  (crypto-shredding), con verbale. Distrutto anche il foglio di recupero, gli
  abbinamenti tra pseudonimi e studenti non si aprono più, nemmeno dai backup.
- **Nessun ricongiungimento**: nessuna API verso i sistemi IA; l'unica uscita è un
  CSV di soli pseudonimi scaricato da una persona.

## Modalità di installazione

| Modalità | Per chi | Come |
|---|---|---|
| Desktop | Scuola senza server | App nativa (Wails) per Windows e macOS; SQLite |
| Server d'istituto | Scuola con server o NAS | Immagine Docker; SQLite (PostgreSQL previsto); accesso via browser in LAN |

## Avvio rapido per sviluppatori

Prerequisiti: Go ≥ 1.25, Node.js ≥ 22, `make`. Dettagli in
[docs/10-sviluppo.md](docs/10-sviluppo.md).

```bash
make tools web-install   # strumenti Go e dipendenze frontend
make build               # SPA + server in bin/scrinium-server
./bin/scrinium-server    # http://127.0.0.1:8080
make dev                 # backend + ng serve con proxy su /api
make build-desktop       # app desktop per la piattaforma corrente
make package-windows     # installer Windows (con NSIS, anche da Linux o macOS)
make test                # test Go, non-ricongiungimento e Angular
```

## Documentazione

La documentazione tecnica è in [`docs/`](docs/README.md): requisiti normativi,
architettura, modello crittografico, modello dati, audit, API, ciclo di vita,
documenti prodotti, sicurezza, sviluppo, CI e user story.

## Come è sviluppato

Scrinium è sviluppato con l'aiuto dell'intelligenza artificiale. Il processo di
ingegnerizzazione e il risultato finale sono comunque revisionati e rifiniti da
persone reali.

## Repository

Codice, versioni e segnalazioni sono su
[GitHub](https://github.com/onlitest/scrinium). Lo sviluppo si fa in un
repository interno: qui il codice arriva a ogni versione, e le pull request non
sono attive. Per un problema o una proposta apri una
[issue](https://github.com/onlitest/scrinium/issues).

## Licenza

[EUPL-1.2](LICENSE). Vulnerabilità: vedi [SECURITY.md](SECURITY.md).
Contributi: vedi [CONTRIBUTING.md](CONTRIBUTING.md).
