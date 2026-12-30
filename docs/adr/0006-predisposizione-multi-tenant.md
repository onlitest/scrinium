# ADR 0006 · Predisposizione multi-tenant

- **Stato:** accettato
- **Data:** 2026-12-20

## Contesto
La fase 1 è solo locale, ma il SaaS multi-scuola è un obiettivo dichiarato.
Le migrazioni dei dati a posteriori sono costose e rischiose con dati cifrati.

## Decisione
- Tabella `SCUOLA` (codice meccanografico, denominazione) fin dalla prima
  migrazione.
- Colonna `scuola_id` in ogni tabella, anche se in locale c'è una sola scuola.
- API separata dall'interfaccia e cifratura nel client già indipendenti dal
  tipo di installazione.

## Conseguenze
- Un vincolo in più in ogni query (filtro per `scuola_id`), da imporre a livello
  di store.
- Nel SaaS ogni scuola avrà chiavi proprie e una console operatore senza
  accesso ai dati.
