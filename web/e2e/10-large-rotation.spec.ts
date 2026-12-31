import { expect, test, type Page } from '@playwright/test';
import * as fs from 'node:fs';
import * as path from 'node:path';
import { PRINCIPAL, currentSchoolYearLabel, unlock } from './helpers/app';
import { CONFIRM, confirmAction } from './helpers/confirmations';
import { stepUpIfAsked } from './helpers/initiatives';
import {
  INITIATIVE_ROTATE,
  KEYS_PAGE,
  REGISTRY_KEY,
  REGISTRY_ROTATE,
  answerTo,
  openKeyChange,
  previousBackupsQuestion,
  type RotationResult,
} from './helpers/keys';
import { watchPage } from './helpers/responsiveness';
import { e2eDir, startServer, type ServerProcess } from './helpers/server';
import { setUpSchool } from './helpers/setup';
import {
  LOOKUP_PAGE,
  StaffAccount,
  createInitiative,
  fillPseudonymLookup,
  openSection,
  readPseudonym,
  resultRegion,
  retrievePseudonym,
  search,
} from './helpers/teachers';
import { findStudent } from './helpers/cards';
import { makeXlsx } from './helpers/xlsx';

/**
 * Key rotation with a large school (US-11) — docs/specs/fetta-4.md §6, §8.1.
 * A server of its own, with an empty data directory and its own backup folder:
 * this file needs no other and leaves the shared server alone.
 *
 * The measured times are printed with the label [large-rotation]. The bounds are
 * wide on purpose: they catch a blocked page or a change of order of magnitude,
 * not a slow machine.
 */
test.describe.configure({ mode: 'serial' });

const PORT = 18767;
const WORKING = 'Ricifratura in corso';
const INITIATIVE = 'Tutor per tutta la scuola';
const PREFIX = 'gra-';
const MAX_ROTATION_MS = 60_000;
const MAX_GAP_MS = 2_000;

/** 100 classes of 30, in one import (at most 5000 rows, openapi ImportRequest). */
const CLASSES = [1, 2, 3, 4, 5].flatMap((grade) =>
  Array.from({ length: 20 }, (_, i) => ({
    grade,
    section: String.fromCharCode(65 + i),
    track: i % 2 === 0 ? 'Scientifico' : 'Artistico',
  })),
);
const letter = (n: number) => String.fromCharCode(65 + (n % 26));
const STUDENTS = Array.from({ length: 3000 }, (_, i) => {
  const { grade, section, track } = CLASSES[i % CLASSES.length]!;
  const code = `GRA${String(i + 1).padStart(4, '0')}`;
  return {
    lastName: `Prova${letter(Math.floor(i / 676))}${letter(Math.floor(i / 26))}${letter(i)}`,
    firstName: 'Alunno',
    className: `${grade}${section}`,
    track,
    email: `${code.toLowerCase()}@example.org`,
    code,
  };
});
const TOTAL = STUDENTS.length;
/** Spread over the whole list, first and last included. */
const SAMPLE = [0, 749, 1500, 2251, TOTAL - 1].map((i) => STUDENTS[i]!);

const PRINCIPAL_HERE = new StaffAccount(
  PRINCIPAL.lastName,
  PRINCIPAL.firstName,
  PRINCIPAL.username,
  PRINCIPAL.password,
);

const backups = path.join(e2eDir(), 'copie-scuola-grande');
let server: ServerProcess | undefined;
let page: Page;

test.beforeAll(async ({ browser }) => {
  fs.mkdirSync(backups, { recursive: true });
  server = await startServer(PORT, 'large-data', backups);
  page = await browser.newPage({ baseURL: server.baseURL });
});

test.afterAll(async () => {
  await page?.close();
  await server?.stop();
});

const button = (name: string) => page.getByRole('button', { name, exact: true });
const lastNameSearch = () => page.getByLabel('Cognome', { exact: true });
const log = (text: string) => console.log(`[large-rotation] ${text}`);
const ms = (n: number) => `${Math.round(n)} ms`;

async function expectHeading(text: string): Promise<void> {
  await expect(page.getByRole('heading', { level: 2, name: text, exact: true })).toBeVisible({
    timeout: 60_000,
  });
}

/** Every record opens: the count comes from the server, the filter reads the decrypted names. */
async function expectStudentsReadable(): Promise<void> {
  await openSection(page, 'Studenti e classi');
  await lastNameSearch().fill('');
  await expectHeading(`Tutti gli studenti · ${TOTAL}`);
  await lastNameSearch().fill('prova');
  await expectHeading(`Studenti filtrati · ${TOTAL}`);
  for (const s of SAMPLE) {
    await lastNameSearch().fill(s.lastName);
    await expectHeading('Studenti filtrati · 1');
    const row = page.getByRole('row').filter({
      has: page.getByRole('link', { name: `${s.lastName} ${s.firstName}`, exact: true }),
    });
    for (const text of [s.className, s.track, s.email, s.code]) {
      await expect(row).toContainText(text);
    }
  }
  await lastNameSearch().fill('');
}

/**
 * Changes a key, checks that the page kept working and prints the times. The
 * request leaves when the encryption is over; its answer comes after the two
 * backups and the transaction.
 */
async function rotateAndMeasure(name: string, api: RegExp, list: string): Promise<void> {
  await openSection(page, KEYS_PAGE);
  const before = fs.readdirSync(backups);
  const { confirm } = await openKeyChange(page, name, PRINCIPAL_HERE);

  const stopWatching = await watchPage(page, WORKING);
  const sent = page
    .waitForRequest((r) => r.method() === 'POST' && api.test(new URL(r.url()).pathname), {
      timeout: 120_000,
    })
    .then((request) => ({ request, at: performance.now() }));
  const answered = answerTo(page, 'POST', api);
  const start = performance.now();
  await confirm.click();
  const response = await stepUpIfAsked(page, answered, PRINCIPAL_HERE);
  const answeredAt = performance.now();
  expect(response.status()).toBe(200);
  const question = await previousBackupsQuestion(page);
  const total = performance.now() - start;
  const watch = await stopWatching();
  const { request, at: sentAt } = await sent;

  const body = request.postData() ?? '';
  log(
    `${name}, ${TOTAL} records: ${ms(total)} from the click to the outcome ` +
      `(${ms(sentAt - start)} in the browser before the request, ` +
      `${ms(answeredAt - sentAt)} for the server; ` +
      `request of ${(body.length / 2 ** 20).toFixed(1)} MiB; ` +
      `longest gap of the timer ${ms(watch.longestGapMs)}, ` +
      `«${WORKING}» seen at ${watch.ticksWithText} ticks)`,
  );

  // All the records, and one backup on each side of the change.
  const result = (await response.json()) as RotationResult;
  expect(result.records).toBe(TOTAL);
  expect((JSON.parse(body) as Record<string, unknown[]>)[list]).toHaveLength(TOTAL);
  const added = fs.readdirSync(backups).filter((file) => !before.includes(file));
  expect(added).toHaveLength(2);
  expect(added).toContain(result.backup?.file_name);

  expect(watch.ticksWithText, `«${WORKING}» on screen`).toBeGreaterThan(0);
  expect(watch.longestGapMs, 'the page never stops for long').toBeLessThan(MAX_GAP_MS);
  expect(total, 'time of the whole rotation').toBeLessThan(MAX_ROTATION_MS);

  await question.getByRole('button', { name: 'Conserva i backup', exact: true }).click();
  await expect(question).toBeHidden();
}

test(`a school with ${TOTAL} imported students`, async () => {
  await setUpSchool(page, PRINCIPAL_HERE);
  await openSection(page, 'Studenti e classi');
  await expectHeading('Tutti gli studenti · 0');

  const yearStart = Number(currentSchoolYearLabel().split('/')[0]);
  await button('Importa da Excel').click();
  const dialog = page.getByRole('dialog', { name: 'Importa studenti da Excel' });
  await dialog.getByLabel('File Excel', { exact: true }).setInputFiles({
    name: 'scuola-grande.xlsx',
    mimeType: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
    buffer: makeXlsx({
      DATI_CLASSI: [
        ['ANNO_SCOLASTICO', 'INDIRIZZO', 'CLASSE', 'SEZIONE', 'IDENTIFICATIVO_UNIVOCO'],
        ...CLASSES.map((c) => [yearStart, c.track, c.grade, c.section, `${c.grade}${c.section}`]),
      ],
      DATI_STUDENTI: [
        ['IDENTIFICATIVO_CLASSE', 'COGNOME', 'NOME', 'MAIL', 'CODICE_REGISTRO'],
        ...STUDENTS.map((s) => [s.className, s.lastName, s.firstName, s.email, s.code]),
      ],
    }),
  });
  await expect(dialog).toContainText(/Righe non valide:\s*0(?!\d)/);
  await dialog.getByRole('button', { name: `Importa ${TOTAL} studenti`, exact: true }).click();
  await expect(
    page.getByText(`Importati: ${TOTAL} creati, 0 aggiornati, ${CLASSES.length} classi create`),
  ).toBeVisible({ timeout: 60_000 });
  if (await dialog.isVisible()) {
    await dialog.getByRole('button', { name: /^(Annulla|Chiudi)$/ }).click();
  }
  await expectStudentsReadable();
});

test(`the registry key changes with ${TOTAL} students, and the page keeps working`, async () => {
  await rotateAndMeasure(REGISTRY_KEY, REGISTRY_ROTATE, 'students');
  await expectStudentsReadable();

  // Again with the key read from the server, not the one left in memory.
  await page.reload();
  await unlock(page, PRINCIPAL_HERE.password);
  await expectStudentsReadable();
});

test(`the key of an initiative changes with ${TOTAL} credentials`, async () => {
  await createInitiative(page, INITIATIVE, PREFIX);
  await page.getByRole('checkbox', { name: 'Seleziona tutti', exact: true }).check();
  const sizes: number[] = [];
  page.on('request', (r) => {
    if (
      r.method() === 'POST' &&
      /\/initiatives\/[^/]+\/credentials$/.test(new URL(r.url()).pathname)
    ) {
      sizes.push((r.postDataJSON() as { credentials: unknown[] }).credentials.length);
    }
  });
  await button(`Genera credenziali (${TOTAL})`).click();
  const start = performance.now();
  const confirmation = await confirmAction(page, CONFIRM.generate(TOTAL));
  await expect(page.getByText(`Credenziali generate: ${TOTAL}`, { exact: true })).toBeVisible({
    timeout: 60_000,
  });
  await expect(confirmation).toBeHidden();
  // One request takes at most 2000 (docs/specs/fetta-2.md §4.5): the page splits them.
  expect(sizes.reduce((sum, n) => sum + n, 0)).toBe(TOTAL);
  expect(Math.max(...sizes)).toBeLessThanOrEqual(2000);
  log(`${TOTAL} credentials generated in ${ms(performance.now() - start)}`);

  const { lastName, firstName } = SAMPLE[2]!;
  const fullName = `${lastName} ${firstName}`;
  await findStudent(page, lastName, fullName);
  await retrievePseudonym(page, INITIATIVE, 200, PRINCIPAL_HERE);
  const pseudonym = await readPseudonym(page, PREFIX);

  await rotateAndMeasure(INITIATIVE, INITIATIVE_ROTATE, 'credentials');

  await findStudent(page, lastName, fullName);
  await retrievePseudonym(page, INITIATIVE, 200, PRINCIPAL_HERE);
  expect(await readPseudonym(page, PREFIX)).toBe(pseudonym);
  await openSection(page, LOOKUP_PAGE);
  await fillPseudonymLookup(page, pseudonym);
  await search(page, 200, PRINCIPAL_HERE);
  await expect(resultRegion(page)).toContainText(fullName);
});
