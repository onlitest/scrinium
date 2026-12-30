# ADR 0004 · Formato dello pseudonimo

- **Stato:** accettato
- **Data:** 2026-12-20

## Contesto
L'Allegato chiede token casuali non parlanti, CSPRNG ≥ 128 bit (§7.1, §15.4).
Lo pseudonimo va digitato dagli studenti e accettato dalle piattaforme IA.

## Decisione
- 128 bit tutti casuali da CSPRNG, nessuna derivazione da dati personali,
  controllo di unicità.
- Visualizzazione: prefisso facoltativo + 32 cifre esadecimali minuscole in
  gruppi 8-4-4-4-12. Nessun prefisso fisso: un prefisso uguale per tutti non
  porta informazione. Il prefisso, se serve alla piattaforma IA, si sceglie
  per iniziativa (default vuoto).
- Anche un suffisso facoltativo, uguale per tutta l'iniziativa: per esempio il
  dominio di un indirizzo email, se la piattaforma lo vuole come nome utente.
  Un'email così composta non corrisponde a una casella reale.
- **Non** è un UUID RFC 9562 (nessun bit di versione/variante): il software non
  lo valida come tale.
- In alternativa, scelta per iniziativa: base32 Crockford a 26 caratteri in
  gruppi 5-5-5-5-6, più facile da digitare, se la piattaforma IA la accetta.
- Terza scelta: sillabe pronunciabili (Proquint), 8 gruppi di 5 lettere come
  `lusab-babad-…`, 128 bit esatti in 47 caratteri. Più lunghe, ma più facili da
  leggere, dettare e copiare a blocchi, senza cifre confondibili con lettere.
  Stanno nei 64 caratteri della parte locale di un'email anche con un prefisso.
- Formati esatti nella [specifica della fetta 2](../specs/fetta-2.md#51-pseudonimi-corecrypto).

## Alternative considerate
- UUIDv4 (122 bit casuali): sotto la soglia letterale di 128 bit.
- Pseudonimi derivati (HMAC dell'ID studente): parlanti per chi ha la chiave,
  non rinnovabili.
- Parole italiane (lista BIP-39): per 128 bit ne servono 12, circa 90
  caratteri; troppe per un nome utente e oltre il limite delle email.
- Due o tre parole e un numero: circa 30 bit, molto sotto la soglia.

## Conseguenze
- Il formato accettato va verificato con ogni partner IA.
- Formato, prefisso e suffisso si scelgono alla creazione dell'iniziativa e non cambiano.
