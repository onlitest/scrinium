import { expect, type Locator, type Page } from '@playwright/test';
import type { Confirmation } from './confirmations';
import { openSection } from './teachers';

/** «Registro»: consultations, operations and integrity (docs/specs/fetta-7.md §6). */

export const REGISTER_PAGE = 'Registro';
export const REGISTER_TABS = ['Consultazioni', 'Operazioni', 'Integrità'] as const;
export type RegisterTab = (typeof REGISTER_TABS)[number];

export const NO_CONSULTATIONS = 'Nessuna consultazione con questi filtri.';
export const NOT_READABLE = 'Non più leggibile';
export const NOTES_WARNING =
  'Le note possono contenere nomi o altri dati personali: conserva il PDF con la stessa cura.';
export const ANCHORING_TEXT =
  "Ogni giorno Scrinium invia ai server pubblici di OpenTimestamps solo l'impronta del registro: nessun nome e nessun dato della scuola. Così si può dimostrare a che data esisteva.";
export const ANCHORING_FAILED =
  /Ultimo invio non riuscito il \d{2}\/\d{2}\/\d{4}, \d{2}:\d{2}: le impronte restano in coda e partono appena torna Internet\./;
export const ANCHORING_UNAVAILABLE = "L'ancoraggio non è disponibile in questa installazione.";
export const NOT_CHECKED_ON_BITCOIN =
  'Le conferme su Bitcoin non sono state controllate: riprova con Internet.';

export const DISABLE_ANCHORING: Confirmation = {
  title: "Disattiva l'ancoraggio",
  text: 'Senza ancoraggio non potrai dimostrare con una prova esterna che il registro non è stato riscritto.',
  confirm: 'Disattiva',
};

export const registerTab = (page: Page, name: RegisterTab): Locator =>
  page.getByRole('tab', { name, exact: true });

/** `name` is the selected tab; returns its panel, the only one shown. */
export async function expectRegisterTab(page: Page, name: RegisterTab): Promise<Locator> {
  for (const tab of REGISTER_TABS) {
    await expect(registerTab(page, tab)).toHaveAttribute('aria-selected', String(tab === name));
  }
  const panel = page.getByRole('tabpanel');
  await expect(panel).toHaveCount(1);
  return panel;
}

/** Opens «Registro» again, leaving it first: the lists are read again and the audit key is gone. */
export async function openRegister(page: Page, tab: RegisterTab): Promise<Locator> {
  await openSection(page, 'Studenti e classi');
  await openSection(page, REGISTER_PAGE);
  await registerTab(page, tab).click();
  return expectRegisterTab(page, tab);
}

/** The table that has a column with this name. */
export const tableWith = (panel: Locator, column: string): Locator =>
  panel
    .getByRole('table')
    .filter({ has: panel.page().getByRole('columnheader', { name: column, exact: true }) });

/** Rows of a table without its header. */
export const bodyRows = (table: Locator): Locator =>
  table.getByRole('row').filter({ has: table.page().getByRole('cell') });

/** The cell of a row under a column. */
export async function cellUnder(table: Locator, row: Locator, column: string): Promise<Locator> {
  const names = (await table.getByRole('columnheader').allInnerTexts()).map((s) => s.trim());
  expect(names).toContain(column);
  return row.locator('xpath=./*').nth(names.indexOf(column));
}

export const consultationRows = (panel: Locator): Locator =>
  bodyRows(tableWith(panel, 'Dispositivo'));

/** The row of an operation, found by its number. */
export const operationRow = (panel: Locator, seq: number): Locator => {
  const page = panel.page();
  const number = { name: String(seq), exact: true };
  return tableWith(panel, 'Dettagli')
    .getByRole('row')
    .filter({ has: page.getByRole('cell', number).or(page.getByRole('rowheader', number)) });
};

export const filterSelect = (panel: Locator, name: string): Locator =>
  panel.getByRole('combobox', { name, exact: true });

/** «Ancora il registro ogni giorno»: a switch, or a checkbox that looks like one. */
export const anchoringSwitch = (panel: Locator): Locator => {
  const name = { name: 'Ancora il registro ogni giorno', exact: true };
  return panel.getByRole('switch', name).or(panel.getByRole('checkbox', name));
};
