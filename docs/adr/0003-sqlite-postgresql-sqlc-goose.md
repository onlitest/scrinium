# ADR 0003 · SQLite/PostgreSQL con sqlc e goose

- **Stato:** accettato
- **Data:** 2026-12-20

## Contesto
In desktop serve zero configurazione; nel server d'istituto e nel SaaS serve un
database robusto. Le query devono essere esplicite e verificabili, utili anche
per gli audit.

## Decisione
- **SQLite** con driver puro Go (`modernc.org/sqlite`, niente CGO) in locale;
  **PostgreSQL** (`pgx`) come opzione del server d'istituto e nel SaaS.
- Migrazioni **goose** in SQL, incorporate nel binario e applicate all'avvio.
- Accesso ai dati con **sqlc**, che genera codice Go tipizzato dalle query.
- SQL compatibile con entrambi i motori.

## Alternative considerate
- Ent (ORM Go con schema nel codice): meno trasparente per gli audit.
- Prisma: solo con backend TypeScript (client Go deprecato).

## Conseguenze
- sqlc genera il codice per il motore SQLite; per funzioni specifiche di
  PostgreSQL servirà una seconda configurazione sqlc o query portabili.
- La CI verifica che il codice generato sia aggiornato (`sqlc diff`).
