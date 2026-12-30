# Contribuire a Scrinium

Il modo per contribuire è una
[issue](https://github.com/onlitest/scrinium/issues): un errore, una proposta,
una correzione alla documentazione. Le **pull request non sono attive**: lo
sviluppo si fa in un repository interno, e su GitHub il codice arriva a ogni
versione. Se hai già una modifica, descrivila nella issue.

Le issue sono pubbliche. Una vulnerabilità si segnala in privato: vedi
[SECURITY.md](SECURITY.md).

## Regole del progetto

1. **Niente dati reali.** Non inserire mai in issue, test, fixture o log nomi di
   studenti, pseudonimi reali, password o estratti di database.
2. **Nessuna funzione del Dominio B.** Scrinium non deve offrire API, job o export
   verso sistemi IA. L'unica uscita ammessa è il CSV di soli pseudonimi (US-21).
3. **Ogni nuova rotta HTTP** va aggiunta a `api/allowed_routes.txt`
   con motivazione nella merge request.
4. **Niente crittografia fatta in casa:** solo Web Crypto API e librerie
   standard (vedi `docs/03-modello-crittografico.md`).
5. **Le decisioni architetturali** si registrano come ADR in `docs/adr/`.
6. **Accessibilità:** le interfacce devono rispettare WCAG 2.1 AA (L. 4/2004).

## Flusso di lavoro interno

- Branch da `main`, nome `tipo/breve-descrizione` (es. `feat/us-20-credenziali`).
- Commit in stile Conventional Commits (`feat:`, `fix:`, `docs:`, …).
- Una modifica che chi usa Scrinium può notare aggiunge una voce sotto «Non
  rilasciato» in `CHANGELOG.md`, nello stesso commit.
- `make lint test` deve passare in locale; la pipeline GitLab deve essere verde.
- Almeno una review approvata; le modifiche a crittografia, audit o
  autorizzazioni richiedono la review di un maintainer della sicurezza.

Il codice e i testi che proponi in una issue si intendono offerti con licenza
EUPL-1.2.
