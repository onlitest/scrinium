# Architecture Decision Records

Ogni decisione architetturale rilevante ha un ADR numerato. Un ADR accettato
non si modifica: se la decisione cambia, se ne scrive uno nuovo che lo
sostituisce.

| # | Titolo | Stato |
|---|---|---|
| [0001](0001-stack-go-angular-wails.md) | Stack: Go, Angular, Wails | Accettato; versione di Wails modificata da [0010](0010-wails-v3.md) |
| [0002](0002-cifratura-lato-client-e-crypto-shredding.md) | Cifratura lato client e crypto-shredding | Accettato |
| [0003](0003-sqlite-postgresql-sqlc-goose.md) | SQLite/PostgreSQL con sqlc e goose | Accettato |
| [0004](0004-formato-pseudonimo.md) | Formato dello pseudonimo | Accettato |
| [0005](0005-opentimestamps.md) | Ancoraggio dei log con OpenTimestamps | Accettato |
| [0006](0006-predisposizione-multi-tenant.md) | Predisposizione multi-tenant | Accettato |
| [0007](0007-autenticazione-oidc.md) | Autenticazione con OpenID Connect | Accettato; sessione modificata da [0009](0009-sessione-bearer-e-login-via-fetch.md) |
| [0008](0008-strato-di-epoca-lato-server.md) | Strato di epoca applicato lato server | Accettato |
| [0009](0009-sessione-bearer-e-login-via-fetch.md) | Sessione con token bearer e login via `fetch` | Accettato; modifica la sessione di [0007](0007-autenticazione-oidc.md) |
| [0010](0010-wails-v3.md) | App desktop con Wails v3 | Accettato |
| [0011](0011-chiavi-applicative-nel-backup.md) | Chiavi dell'applicazione nel backup, sigillate per anno | Accettato |

Modello: contesto, decisione, alternative considerate, conseguenze.
