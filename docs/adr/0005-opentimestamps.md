# ADR 0005 · Ancoraggio dei log con OpenTimestamps

- **Stato:** accettato
- **Data:** 2026-12-20

## Contesto
I log devono essere immodificabili (All. §12). In locale chi amministra il PC
può alterare il database: serve un'evidenza esterna, gratuita e verificabile
in modo indipendente, che non faccia uscire dati.

## Decisione
- Catena di hash SHA-256 con firma applicativa su ogni riga.
- Digest giornaliero ancorato con **OpenTimestamps**: esce solo un hash; in
  locale l'invio avviene alla prima connessione disponibile. Attivo da subito,
  il DS può disattivarlo.
- Le prove si controllano con un explorer pubblico o, senza, scaricando il file
  `.ots`.
- Fase 2: marca temporale qualificata eIDAS (RFC 3161) su richiesta del DS per
  verbale di cancellazione e report di audit; in alternativa il digest si
  protocolla con il report.

## Alternative considerate
- Solo marca temporale qualificata: a pagamento, dipendenza da un prestatore.
- Log su servizio esterno: farebbe uscire dati dal Dominio A.

## Conseguenze
- Si ottiene evidenza di manomissione, non immodificabilità assoluta: il limite
  va dichiarato nella scheda tecnica della scuola.
- Serve una connessione Internet occasionale.
