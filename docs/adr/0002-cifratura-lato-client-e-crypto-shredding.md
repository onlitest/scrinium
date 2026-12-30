# ADR 0002 · Cifratura lato client e crypto-shredding

- **Stato:** accettato
- **Data:** 2026-12-20

## Contesto
Il personale ATA e i fornitori non devono poter reidentificare gli studenti;
il PC della segreteria è spesso condiviso. A fine anno la tabella va
cancellata in modo irreversibile anche dai backup, incluse copie dimenticate.

## Decisione
- Identità e abbinamenti si cifrano **nel client** (Web Crypto API) con chiavi
  che il server non possiede in chiaro.
- Chiavi dati per anno e per iniziativa, avvolte per ogni utente autorizzato e
  per una coppia di recupero annuale stampata su carta.
- Secondo strato di wrap con una **chiave di epoca** dell'anno, tenuta solo
  nell'archivio chiavi del SO e sul foglio di recupero, mai nel DB o nei backup.
- Cancellazione = distruzione delle chiavi dell'anno (crypto-shredding) +
  cancellazione fisica dei record + verbale.

Dettagli in [03 · Modello crittografico](../03-modello-crittografico.md).

## Alternative considerate
- Cifratura lato server (SQLCipher o TDE): chi amministra il server legge tutto.
- Cancellazione solo fisica: non raggiunge i backup.

## Conseguenze
- Perdere password e foglio di recupero rende i dati illeggibili (accettabile:
  vanno comunque distrutti a fine anno).
- Il server non può fare ricerche sui campi cifrati: servono indici HMAC.
