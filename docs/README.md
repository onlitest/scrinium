# Documentazione tecnica di Scrinium

Questa cartella raccoglie requisiti, user story e specifiche per lo sviluppo
della **fase 1 (servizio locale)**: app desktop e server d'istituto.

## Indice

| # | Documento | Contenuto |
|---|---|---|
| 01 | [Contesto e requisiti](01-contesto-e-requisiti.md) | Dominio A/B, requisiti normativi, punti ambigui e default configurabili |
| 02 | [Architettura](02-architettura.md) | Modalità di distribuzione, componenti, flusso tipico |
| 03 | [Modello crittografico](03-modello-crittografico.md) | Gerarchia delle chiavi, rotazione, recupero, crypto-shredding, pseudonimi |
| 04 | [Modello dati](04-modello-dati.md) | Schema ER della fase 1, campi cifrati, vincoli |
| 05 | [Audit e log](05-audit-e-log.md) | Catena di hash, consultazioni, OpenTimestamps, verifica |
| 06 | [API](06-api.md) | Convenzioni REST, autenticazione, endpoint previsti e vietati |
| 07 | [Ciclo di vita](07-ciclo-di-vita.md) | Stati, scadenze, job, chiusura dell'anno |
| 08 | [Documenti e stampe](08-documenti-e-stampe.md) | Verbali, registro, foglio di consegna, fascicolo dell'iniziativa |
| 09 | [Sicurezza e conformità](09-sicurezza-e-conformita.md) | Threat model, MFA, backup, limiti dichiarati, evidenze §15.4 |
| 10 | [Sviluppo](10-sviluppo.md) | Prerequisiti, struttura del repo, comandi, convenzioni |
| 11 | [Repository, CI e rilascio](11-repository-ci-e-rilascio.md) | Repository, pipeline, firma e rilascio |
| 12 | [Autenticazione con OpenID Connect](12-autenticazione-oidc.md) | RP OIDC, OP incorporato, MFA, step-up, IdP esterni |
| 13 | [Stile](13-stile.md) | Colori, caratteri, logo e regole di interfaccia e stampe |
| 14 | [Collegamenti esterni e standard](14-collegamenti-e-standard.md) | Servizi esterni, che cosa esce e come si spengono; standard usati e dove |
| — | [User story](user-stories.md) | Le 38 storie della fase 1 e la tracciabilità verso i moduli |
| — | [ADR](adr/) | Registro delle decisioni architetturali |
| — | [Specifica della fetta 1](specs/fetta-1.md) | Riferimento comune per test e implementazione della prima fetta; contratto API in [`api/openapi.yaml`](../api/openapi.yaml) |
| — | [Specifica della fetta 2](specs/fetta-2.md) | Iniziative IA, credenziali, consultazioni e step-up |
| — | [Specifica della fetta 3](specs/fetta-3.md) | Docenti, chiavi di accesso, abilitazioni, ricerca e blocco temporaneo |
| — | [Specifica della fetta 4](specs/fetta-4.md) | Backup, ripristino, recupero dell'accesso e rotazione delle chiavi |
| — | [Specifica della fetta 5](specs/fetta-5.md) | Chiusura dell'anno, pulizia degli studenti e verbali in PDF |
| — | [Specifica della fetta 6](specs/fetta-6.md) | Cambio della password e riattivazione dei docenti |
| — | [Specifica della fetta 7](specs/fetta-7.md) | Consultazione del registro, verifica dell'integrità e ancoraggio |
| — | [Specifica della fetta 8](specs/fetta-8.md) | Fascicolo dell'iniziativa, scheda tecnica, controllo dell'accessibilità |
| — | [Specifica «Iniziative da modello»](specs/modelli-iniziativa.md) | Modelli per piattaforma, a partire da Google Workspace |
| — | [Specifica «Avviso di nuova versione»](specs/aggiornamenti.md) | Controllo delle versioni, impostazione e avvisi al DS |
| — | [Specifica della dashboard](specs/dashboard.md) | Riquadri di lavoro della dashboard |
| — | [Specifica «Informazioni»](specs/informazioni.md) | Pagina «Informazioni», presenza di Onlitest APS e link esterni |
| — | [Specifica del rilascio](specs/rilascio.md) | Comando `make release`, pipeline del tag e aggiornamento del sito |

## Glossario minimo

| Termine | Significato |
|---|---|
| **Dominio A** | Ambiente della scuola dove stanno identità e tabella di transcodifica |
| **Dominio B** | Sistema IA usato dagli studenti, che vede solo pseudonimi |
| **id_ia** | Pseudonimo dello studente per una iniziativa (128 bit casuali) |
| **Tabella di transcodifica** | La tabella `credential`: unico legame studente ↔ pseudonimo |
| **DS** | Dirigente Scolastico |
| **Iniziativa IA** | Progetto didattico che usa un sistema IA, autorizzato dal DS |
| **Reidentificazione** | Qualunque operazione che rivela l'abbinamento studente ↔ pseudonimo |
| **Crypto-shredding** | Cancellazione ottenuta distruggendo le chiavi con cui i dati sono cifrati |
| **Chiave avvolta** | Chiave cifrata con un'altra chiave (wrap), per consegnarla a un utente |
| **RPD/DPO** | Responsabile della protezione dei dati |

## Fonti

- Decreto Ministeriale n. 215 del 6 novembre 2026 e relativo Allegato Tecnico.

I riferimenti normativi (articoli, paragrafi dell'Allegato) vanno verificati sul
testo ufficiale prima di usarli in documenti destinati alle scuole.
