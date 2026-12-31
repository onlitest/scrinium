import { type Locator, type Page } from '@playwright/test';
import * as http from 'node:http';
import type { AddressInfo } from 'node:net';
import type { Confirmation } from './confirmations';

/** Newer versions and notices (docs/specs/aggiornamenti.md): a fake website and the texts of the spec. */

export interface FeedVersion {
  version: string;
  date: string;
  changes: { title: string; items: string[] }[];
}

export interface FeedNotice {
  id: string;
  severity: string;
  title: string;
  text: string;
  affected?: { from?: string; before?: string };
}

export interface SiteRequest {
  method: string;
  url: string;
  headers: http.IncomingHttpHeaders;
  body: string;
}

/** Serves `updates.json` on a free port of 127.0.0.1. */
export class FakeSite {
  /** When false the connection is closed without an answer. */
  up = true;
  versions: FeedVersion[] = [];
  notices: FeedNotice[] = [];
  /** Every request received, also while switched off. */
  readonly requests: SiteRequest[] = [];
  private readonly server = http.createServer((req, res) => {
    let body = '';
    req.on('data', (chunk) => (body += String(chunk)));
    req.on('end', () => {
      this.requests.push({
        method: req.method ?? '',
        url: req.url ?? '',
        headers: req.headers,
        body,
      });
      if (!this.up) {
        req.socket.destroy();
        return;
      }
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ schema: 1, versions: this.versions, notices: this.notices }));
    });
  });

  static async start(): Promise<FakeSite> {
    const site = new FakeSite();
    await new Promise<void>((resolve, reject) => {
      site.server.once('error', reject);
      site.server.listen(0, '127.0.0.1', resolve);
    });
    return site;
  }

  async stop(): Promise<void> {
    this.server.closeAllConnections();
    await new Promise<void>((resolve) => this.server.close(() => resolve()));
  }

  /** Environment of a server that asks only this site. */
  get env(): Record<string, string> {
    const { port } = this.server.address() as AddressInfo;
    return { SCRINIUM_UPDATES_URL: `http://127.0.0.1:${port}/updates.json` };
  }
}

export const DOWNLOAD = 'Scarica la nuova versione';
export const DOWNLOAD_URL = 'https://scrinium.onlitest.it/scarica/';
export const ALL_VERSIONS = 'Tutte le versioni';
export const ALL_VERSIONS_URL = 'https://scrinium.onlitest.it/docs/riferimento/versioni/';
export const SETTINGS = 'Impostazioni di questo avviso';
export const NOTICES_ONLY = 'Avviso sulla versione in uso';
export const DETAILS = 'Leggi i dettagli';
export const CHECK_NOW = 'Controlla adesso';
export const UPDATES_TEXT =
  "Una volta al giorno Scrinium scarica dal suo sito l'elenco delle versioni e controlla se ce n'è una nuova. Non invia la versione in uso né dati della scuola: il sito vede solo l'indirizzo di rete. Non scarica e non installa nulla da solo.";
export const UP_TO_DATE = 'Scrinium è aggiornato.';
export const NEVER_CHECKED = 'Nessun controllo ancora riuscito.';
export const LAST_CHECK = /Ultimo controllo: \d{2}\/\d{2}\/\d{4}, \d{2}:\d{2}\./;
export const CHECK_FAILED =
  'Non è stato possibile controllare. Verifica il collegamento a Internet o riprova più tardi.';
export const LAST_ATTEMPT_FAILED = "L'ultimo tentativo non è riuscito.";
export const UPDATES_UNAVAILABLE =
  'Il controllo delle versioni non è disponibile in questa installazione.';

export const DISABLE_UPDATES: Confirmation = {
  title: 'Disattiva gli avvisi',
  text: 'Non saprai da Scrinium se una nuova versione corregge un problema di sicurezza.',
  confirm: 'Disattiva',
};

export const newVersionDialog = (page: Page, version: string): Locator =>
  page.getByRole('dialog', { name: `È disponibile Scrinium ${version}`, exact: true });

export const noticesDialog = (page: Page): Locator =>
  page.getByRole('dialog', { name: NOTICES_ONLY, exact: true });

/** The notice of the dashboard. */
export const updatesNotice = (page: Page): Locator =>
  page.getByRole('region', { name: 'Aggiornamenti di Scrinium', exact: true });

/** The section of «Informazioni». */
export const updatesSection = (page: Page): Locator =>
  page.getByRole('region', { name: 'Aggiornamenti', exact: true });

/** «Avvisami delle nuove versioni»: a switch, or a checkbox that looks like one. */
export const updatesSwitch = (scope: Page | Locator): Locator => {
  const name = { name: 'Avvisami delle nuove versioni', exact: true };
  return scope.getByRole('switch', name).or(scope.getByRole('checkbox', name));
};
