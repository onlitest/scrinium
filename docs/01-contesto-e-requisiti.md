# 01 · Contesto e requisiti

## Perché esiste Scrinium

Il DM 215/2026 consente alle scuole di usare sistemi di intelligenza
artificiale con gli studenti a condizione che i sistemi IA (Dominio B) vedano
solo **pseudonimi**. Il legame tra studente e pseudonimo sta in una **tabella di
transcodifica** custodita dalla scuola (Dominio A). L'art. 6, comma 14 ammette
che la tabella sia conservata anche «in file elettronici cifrati e protetti da
specifiche password», non solo nel registro elettronico: Scrinium è quel file,
con le garanzie richieste dalla norma costruite nel software.

Il valore non sta nel CRUD (la tabella ha pochi campi) ma in quattro garanzie:

1. pseudonimi CSPRNG ≥ 128 bit;
2. accessi nominativi con MFA;
3. log immodificabili con causale;
4. cancellazione irreversibile, anche dai backup, a fine anno.

```mermaid
flowchart LR
  subgraph A["Dominio A – scuola"]
    REG["Registro elettronico"] -- "CSV export" --> S["Scrinium<br/>tabella di transcodifica"]
    S -- "foglio di consegna<br/>(stampa tracciata)" --> ST(("Studente"))
  end
  subgraph B["Dominio B – sistema IA"]
    IA["Piattaforma IA"]
  end
  S -- "CSV di soli pseudonimi<br/>scaricato da una persona" --> IA
  ST -- "accede con id_ia" --> IA
  IA -. "nessun canale di ritorno" .-x S
```

## Requisiti normativi per la tabella

Fonte: DM 215/2026, art. 6, e Allegato Tecnico, §§4, 10–12, 15.

| ID | Area | Requisito | Riferimento | Dove si soddisfa |
|---|---|---|---|---|
| R01 | Campi della tabella | id_pseudonimo_ia, id_studente_registro, iniziativa_ia, data_attivazione/data_scadenza, stato (Attiva, Sospesa, Revocata, Cancellata) | All. §11.1 | [04](04-modello-dati.md) `CREDENZIALE` |
| R02 | Generazione pseudonimi | Token casuali non parlanti, CSPRNG ≥ 128 bit, diversi per anno e, ove possibile, per iniziativa | All. §11, §7.1 | [03](03-modello-crittografico.md#pseudonimi) |
| R03 | Cosa esce verso il Dominio B | Solo ID pseudonimo e attributi minimi; mai nome, classe specifica, matricola, data di nascita, e-mail nominativa | All. §4 p.1 | US-21, controllo export |
| R04 | Nessun ricongiungimento | Nessuna API, vista, query, export, job ETL verso il Dominio B; verifica con elenco endpoint e test negativo | All. §4 p.3, §10 | [06](06-api.md#endpoint-vietati), `test/nonrejoin` |
| R05 | Chi accede | Solo DS e docenti interessati, autorizzazione nominativa, limitata nel tempo, riesaminata; esclusi ATA e fornitori IA | DM art. 6 c. 11–12; All. §4 p.4 | `ABILITAZIONE`, US-04…08 |
| R06 | Autenticazione | MFA obbligatoria (o misura equivalente) | All. §10, §15.4 | [12](12-autenticazione-oidc.md), [09](09-sicurezza-e-conformita.md#autenticazione) |
| R07 | Protezione a riposo | Cifratura della tabella e dei backup «secondo misure ACN»; backup isolati | All. §7.1, §10 | [03](03-modello-crittografico.md), US-32 |
| R08 | Log | Ogni consultazione: utente, ruolo, ID coinvolti, causale, esito, data/ora, IP/dispositivo; immodificabili; mai prompt o output | All. §4 p.5, §12 | [05](05-audit-e-log.md) |
| R09 | Ciclo di vita | Scadenza entro fine anno; revoca immediata; aggiornamento automatico dello stato | All. §11.1 | [07](07-ciclo-di-vita.md) |
| R10 | Cancellazione | Irreversibile a fine anno, anche dai backup, con verbale e report | DM art. 6 c. 15; All. §12 | US-35, US-36 |
| R11 | Export eccezionale | Da evitare; se necessario cifratura end-to-end e chiave su canale separato; mai verso il Dominio B | All. §12 | Non previsto in fase 1 |
| R12 | Modelli documentali | Verbale di autorizzazione, registro consultazioni, elenco docenti autorizzati, verbale di cancellazione, checklist | All. §6, §15 | [08](08-documenti-e-stampe.md) |
| R13 | Localizzazione | Dati trattati nello Spazio economico europeo | DM art. 6 c. 13 | Installazione locale |
| R14 | Accessibilità | Conformità alla L. 4/2004 (WCAG) | L. 4/2004; il DM art. 6 c. 20 la richiede per gli strumenti di IA | WCAG 2.1 AA, Angular CDK |

## Punti ambigui della norma

Sei passaggi sono in tensione tra loro. Il software resta **configurabile**
su ciascuno.

| # | Tema | Tensione | Default proposto | Configurabile |
|---|---|---|---|---|
| A1 | Dove sta la tabella | All. §4 p.2 «esclusivamente… nel registro elettronico» vs §2 e DM art. 6 c.14 che ammettono file cifrati | Il Decreto prevale: l'installazione locale è legittima; dichiararlo nella documentazione per le scuole | No (scelta di prodotto) |
| A2 | Anagrafica nella tabella | §10 «contiene codice fiscale, nome e cognome» vs §11.1 «non sono presenti» | La tabella contiene solo il riferimento allo studente; nome, cognome, email, external_id in un'anagrafica **separata, cifrata, minima**; **mai il codice fiscale** | Sì: anagrafica opzionale (solo external_id) |
| A3 | Log oltre la cancellazione | I log vanno conservati, la tabella distrutta: log in chiaro la ricostruirebbero | Negli audit gli ID sono HMAC con chiave dell'anno e i valori prima/dopo cifrati con la chiave dell'anno, distrutte a fine anno | No |
| A4 | Consegna dello pseudonimo | La norma non specifica come lo studente riceve l'utenza | Foglio stampato in classe da un docente abilitato, tracciato come reidentificazione | Sì: layout e testi |
| A5 | Iniziative oltre l'anno | DM art. 6 c.15 «in ogni caso, cancellati irreversibilmente» e All. §11 «diversi per anno scolastico» vs All. §4 p.6, che ammette una conservazione ulteriore motivata e documentata | Alla chiusura il DS decide per ogni iniziativa; la proroga con le stesse credenziali è sconsigliata, richiede una motivazione e finisce nel verbale | Sì: scelta del DS |
| A6 | Dichiarazione del partner della scuola | All. §13 la chiede al partner tecnologico della scuola, ma se la scuola installa Scrinium in autonomia quel partner non c'è | Il DS indica chi gestisce Scrinium. Con un partner la scheda tecnica contiene la sua dichiarazione; altrimenti un'auto-attestazione della scuola, da firmare acquisito il parere dell'RPD | Sì: scelta del DS |

## Ruoli

| Ruolo | Chi è | Cosa può fare |
|---|---|---|
| DS | Dirigente Scolastico | Tutto: configurazione, utenti, anni, iniziative, chiavi, audit, cancellazione |
| Docente | Docente abilitato a una o più iniziative | Vedere l'elenco studenti; gestire credenziali e consultare la tabella solo per le proprie iniziative |
| Sistema | L'applicazione, senza intervento umano | Scadenze, promemoria, controlli di integrità, ancoraggio dei log |

Il **personale ATA non ha mai un account**. I fornitori IA non hanno accesso.

## Regole trasversali

- Ogni scrittura produce una riga in `audit_log`; ogni accesso a dati di
  `credential` produce una riga in `consultation`.
- Le operazioni sensibili (reidentificazione, export, stampa, revoca,
  cancellazione, rotazione chiavi) richiedono di ripetere l'MFA se l'ultima
  verifica ha più di **15 minuti** (step-up).
- Nessuna funzione invia dati verso un sistema IA: l'unica uscita verso il
  Dominio B è un file scaricato da una persona.

## Fuori ambito della fase 1

SSO con IdP esterni (Google Workspace,
Microsoft 365) — il protocollo OIDC è già usato nella fase 1 con un provider
incorporato, vedi [12](12-autenticazione-oidc.md); connettori diretti ai registri elettronici; report aggregati per la
Piattaforma Unica (DM art. 7 c. 2); marca temporale qualificata eIDAS; QR di
login sul foglio di consegna.
