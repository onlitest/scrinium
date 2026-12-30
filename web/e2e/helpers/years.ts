import { expect, type Locator, type Page } from '@playwright/test';
import * as fs from 'node:fs';
import { SCHOOL, currentSchoolYearLabel, expectShell } from './app';
import { CONFIRM, confirmAction } from './confirmations';
import { fillDate } from './initiatives';
import { answerTo } from './keys';
import { readSheetWords, readTotpSecret } from './recovery';
import { openTab } from './tabs';
import { choosePassword, openSection, submitLoginAs, type StaffAccount } from './teachers';
import { makeXlsx } from './xlsx';

/** School years, their closing and the documents of slice 5 (docs/specs/fetta-5.md §7, §8). */

export const YEAR_PAGE = 'Anno scolastico';

/** Label of the current school year moved by `offset` years. */
export function schoolYearLabel(offset = 0): string {
  const first = Number(currentSchoolYearLabel().split('/')[0]) + offset;
  return `${first}/${first + 1}`;
}

export const yearStart = (label: string): number => Number(label.split('/')[0]);
/** 31 August of the year as YYYY-MM-DD. */
export const yearEnd = (label: string): string => `${label.split('/')[1]}-08-31`;

/** YYYY-MM-DD moved by `days`. */
export function addDays(iso: string, days: number): string {
  const day = new Date(`${iso}T00:00:00Z`);
  day.setUTCDate(day.getUTCDate() + days);
  return day.toISOString().slice(0, 10);
}

const button = (scope: Page | Locator, name: string) =>
  scope.getByRole('button', { name, exact: true });

/** A control for which the spec gives the name but not whether it is a button or a link. */
export const action = (scope: Page | Locator, name: string): Locator =>
  button(scope, name).or(scope.getByRole('link', { name, exact: true }));

/** The select of the side bar (and of /attesa-chiavi), present with two open years or more. */
export const yearSelect = (page: Page): Locator =>
  page.getByRole('combobox', { name: 'Anno scolastico', exact: true });

/** Rows of «Anni aperti» for a year. */
export const openYearRow = (page: Page, label: string): Locator =>
  page
    .getByRole('table')
    .filter({ has: page.getByRole('columnheader', { name: 'Fine', exact: true }) })
    .getByRole('row')
    .filter({ hasText: label });

/** Rows of «Verbali di cancellazione» of a type. */
export const reportRow = (page: Page, type: string): Locator =>
  page
    .getByRole('table')
    .filter({ has: page.getByRole('columnheader', { name: 'Eseguita da', exact: true }) })
    .getByRole('row')
    .filter({ hasText: type });

/** Types the check code of the sheet on screen, a wrong one first if asked. */
async function verifySheet(page: Page, wrongFirst = false): Promise<void> {
  const shown = page.getByLabel('Codice di controllo del foglio', { exact: true });
  await expect(shown).toBeVisible({ timeout: 60_000 });
  const code = ((await shown.textContent()) ?? '').replace(/[^0-9A-Za-z]/g, '');
  const field = page.getByLabel('Codice di controllo', { exact: true });
  if (wrongFirst) {
    await field.fill((code[0] === '0' ? '1' : '0') + code.slice(1));
    await button(page, 'Verifica').click();
    await expect(page.getByText('Il codice non corrisponde al foglio')).toBeVisible();
  }
  await field.fill(code);
  await button(page, 'Verifica').click();
}

/**
 * Like `setUpSchool`, but the first year is `label`. A year that is over is the
 * only way to have two open years on any day: the next one can be opened from 60
 * days before the end.
 */
export async function setUpSchoolInYear(
  page: Page,
  principal: StaffAccount,
  label: string,
): Promise<void> {
  const field = (name: string) => page.getByLabel(name, { exact: true });
  await page.goto('/');
  await field('Ho letto e compreso').check();
  await button(page, 'Avanti').click();
  await field('Codice meccanografico').fill(SCHOOL.code);
  await field('Denominazione').fill(SCHOOL.name);
  await button(page, 'Avanti').click();
  await field('Cognome').fill(principal.lastName);
  await field('Nome').fill(principal.firstName);
  await field('Username').fill(principal.username);
  await choosePassword(page, principal.password);
  principal.setTotpSecret(await readTotpSecret(page));
  await field('Codice a 6 cifre').fill(await principal.nextCode());
  await button(page, 'Attiva').click();
  await button(page, 'Accedi').click();
  await submitLoginAs(page, principal);

  await field('Anno scolastico').fill(label);
  await button(page, 'Genera il foglio').click();
  await verifySheet(page);
  await page.getByRole('link', { name: 'Vai alla dashboard', exact: true }).click();
  await expectShell(page);
}

/** Opens a year from /anno and verifies its sheet; ends with the year in «Anni aperti». */
export async function openYear(page: Page, label: string): Promise<void> {
  await page.getByRole('textbox', { name: 'Anno scolastico', exact: true }).fill(label);
  await button(page, "Apri l'anno").click();
  const shown = page.getByLabel('Codice di controllo del foglio', { exact: true });
  await expect(shown).toBeVisible({ timeout: 60_000 });
  await expect(button(page, 'Stampa il foglio')).toBeVisible();
  await readSheetWords(page);
  const verified = page.waitForResponse(
    (r) => /\/school-years\/[^/]+\/recovery\/verify$/.test(new URL(r.url()).pathname) && r.ok(),
  );
  await verifySheet(page, true);
  await verified;
  await expect(openYearRow(page, label)).toHaveCount(1);
}

export interface ImportedStudent {
  lastName: string;
  firstName: string;
  code: string;
  /** Without a class when false; 1A otherwise. */
  enrolled?: boolean;
}

export const fullName = (s: { lastName: string; firstName: string }): string =>
  `${s.lastName} ${s.firstName}`;

/** Imports the students into class 1A of the year `label`, the one chosen in the page. */
export async function importStudents(
  page: Page,
  label: string,
  students: ImportedStudent[],
): Promise<void> {
  await openSection(page, 'Studenti e classi');
  await button(page, 'Importa da Excel').click();
  const dialog = page.getByRole('dialog', { name: 'Importa studenti da Excel' });
  await dialog.getByLabel('File Excel', { exact: true }).setInputFiles({
    name: 'studenti.xlsx',
    mimeType: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
    buffer: makeXlsx({
      DATI_CLASSI: [
        ['ANNO_SCOLASTICO', 'INDIRIZZO', 'CLASSE', 'SEZIONE', 'IDENTIFICATIVO_UNIVOCO'],
        [yearStart(label), 'Scientifico', 1, 'A', '1A'],
      ],
      DATI_STUDENTI: [
        ['IDENTIFICATIVO_CLASSE', 'COGNOME', 'NOME', 'MAIL', 'CODICE_REGISTRO'],
        ...students.map((s) => [
          s.enrolled === false ? '' : '1A',
          s.lastName,
          s.firstName,
          `${s.code.toLowerCase()}@example.org`,
          s.code,
        ]),
      ],
    }),
  });
  await expect(dialog).toContainText(/Righe non valide:\s*0(?!\d)/);
  await dialog
    .getByRole('button', { name: `Importa ${students.length} studenti`, exact: true })
    .click();
  await expect(page.getByText(/Importati: \d+ creati, \d+ aggiornati/)).toBeVisible();
  if (await dialog.isVisible()) {
    await dialog.getByRole('button', { name: /^(Annulla|Chiudi)$/ }).click();
  }
}

/** Like `createInitiative`, but beyond the end of the school year and with a reason. */
export async function createInitiativeUntil(
  page: Page,
  name: string,
  prefix: string,
  expiresOn: string,
): Promise<void> {
  const field = (label: string) => page.getByLabel(label, { exact: true });
  await openSection(page, 'Iniziative IA');
  await button(page, 'Nuova iniziativa').click();
  await field('Nome').fill(name);
  await field('Sistema IA').fill('Tutor sintetico');
  await field('Partner IA').fill('Fornitore Sintetico Srl');
  await field('Finalità').fill('Esercizi guidati di prova.');
  await field('Coorti').fill('Classi coinvolte nella prova.');
  await fillDate(field('Scadenza'), expiresOn);
  await field('Motivo della proroga').fill('Corso estivo di prova.');
  await page.getByRole('checkbox', { name: 'Serve una password iniziale', exact: true }).check();
  await page
    .getByRole('combobox', { name: 'Formato del nome utente IA', exact: true })
    .selectOption({ label: 'Base32, 26 caratteri' });
  await field('Prefisso (facoltativo)').fill(prefix);
  await button(page, 'Crea iniziativa').click();
  await expect(page.getByRole('heading', { level: 1, name, exact: true })).toBeVisible();
}

/** Enables a teacher for the initiative on screen, until its expiry; ends on the «Docenti» tab. */
export async function enableTeacher(page: Page, who: StaffAccount): Promise<void> {
  await openTab(page, 'Docenti');
  await button(page, 'Abilita un docente').click();
  const dialog = page.getByRole('dialog', { name: 'Abilita un docente', exact: true });
  await dialog
    .getByRole('combobox', { name: 'Docente', exact: true })
    .selectOption({ label: who.fullName });
  await button(dialog, 'Abilita').click();
  await expect(dialog).toBeHidden();
}

/** Clicks a download control and checks that the file is a complete PDF with a content. */
export async function downloadPdf(page: Page, control: Locator, fileName: RegExp): Promise<void> {
  const started = page.waitForEvent('download');
  await control.click();
  const download = await started;
  expect(download.suggestedFilename()).toMatch(fileName);
  const file = fs.readFileSync(await download.path());
  expect(file.subarray(0, 5).toString('latin1')).toBe('%PDF-');
  expect(file.subarray(-1024).toString('latin1')).toContain('%%EOF');
  expect(file.length, 'size of the PDF').toBeGreaterThan(2048);
}

/** «Ho distrutto il foglio» for the year `label`, confirmed and accepted by the server. */
export async function confirmSheetDestroyed(page: Page, label: string): Promise<void> {
  const answered = answerTo(page, 'POST', /^\/api\/v1\/school-years\/[^/]+\/sheet-destroyed$/);
  await button(page, 'Ho distrutto il foglio').click();
  const confirmation = await confirmAction(page, CONFIRM.sheetDestroyed(label));
  expect((await answered).status()).toBe(200);
  await expect(confirmation).toBeHidden();
}
