# Specifica · Riquadri della dashboard

`/dashboard` è la prima pagina dopo l'accesso. Dall'alto: `h1` «Dashboard», gli
avvisi per il DS (descritti nelle specifiche delle fette 2–5 e in
[Avviso di nuova versione](aggiornamenti.md#62-dashboard)), i riquadri di
lavoro e, per ultimo, il riquadro di Onlitest APS
([specifica](informazioni.md#23-riquadro-nella-dashboard)).

## Riquadri di lavoro

Quattro regioni, ciascuna con il nome del proprio `h2`, in quest'ordine:

| `h2` | Contenuto |
|---|---|
| Scuola e anno scolastico | Nome e codice della scuola; «Anno scolastico» seguito dall'anno corrente, oppure «Nessun anno scolastico aperto.». Solo per il DS, se serve: «Il foglio di recupero di quest'anno non è ancora stato verificato.» |
| Persone | Link «Vai all'elenco di studenti e classi» a `/studenti`; solo per il DS, link «Vai alla gestione degli utenti» a `/utenti` |
| Iniziative IA | Link «Vai alle iniziative IA e alle credenziali» a `/iniziative` |
| Ricerca pseudonimo | Link «Risali allo studente da un nome utente IA» a `/ricerca` |

Un docente vede gli stessi quattro riquadri, senza il link agli utenti: la pagina
`/utenti` è riservata al DS. I riquadri stanno su due colonne, o su una sola se
lo spazio non basta.

## Test

In `17-about.spec.ts`, che ha già un DS e un docente sulla dashboard.
