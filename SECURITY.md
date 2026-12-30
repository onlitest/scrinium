# Sicurezza

Scrinium gestisce dati che collegano minori ai loro pseudonimi: le
vulnerabilità vanno segnalate in modo riservato.

## Come segnalare

- **Non** aprire issue pubbliche per problemi di sicurezza.
- Usa [Report a vulnerability](https://github.com/onlitest/scrinium/security/advisories/new)
  su GitHub: la segnalazione la vedono solo i maintainer. Serve un account GitHub.
- Indica versione, modalità (desktop o server d'istituto), passi per
  riprodurre e impatto. Non includere dati reali.

Rispondiamo entro 5 giorni lavorativi e concordiamo con chi segnala i tempi
della divulgazione (di norma 90 giorni).

## Versioni supportate

Prima della 1.0 è supportata solo l'ultima versione rilasciata.

## Limiti noti dichiarati

In modalità desktop e server d'istituto chi amministra la macchina può
alterare i file: i log offrono **evidenza** di manomissione (catena di hash e
OpenTimestamps), non immodificabilità assoluta. Vedi
`docs/09-sicurezza-e-conformita.md`.
