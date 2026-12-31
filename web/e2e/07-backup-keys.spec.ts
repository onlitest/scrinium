import { expect, test, type BrowserContext, type Locator, type Page } from '@playwright/test';
import * as fs from 'node:fs';
import * as path from 'node:path';
import {
  SCHOOL,
  currentSchoolYearLabel,
  expectShell,
  loginAsPrincipal,
  unlock,
  writeState,
} from './helpers/app';
import { backupPath, latestBackup, listBackups } from './helpers/backups';
import { findStudent } from './helpers/cards';
import { itDate, stepUpIfAsked, todayRome } from './helpers/initiatives';
import {
  INITIATIVE_ROTATE,
  KEYS_PAGE,
  REGISTRY_KEY,
  REGISTRY_ROTATE,
  answerTo as answerOn,
  keyRow as keyRowOn,
  openKeyChange,
  previousBackupsQuestion,
  type RotationResult,
} from './helpers/keys';
import { NEW_SHEET_VERIFIED } from './helpers/leave';
import { readSheetWords, requireSheetWords } from './helpers/recovery';
import { backupDir } from './helpers/server';
import { openTab } from './helpers/tabs';
import {
  LASTING_TEACHER as TEACHER,
  LOOKUP_PAGE,
  fillPseudonymLookup,
  onboardTeacher,
  openInitiative,
  openSection,
  readPseudonym,
  resultRegion,
  retrievePseudonym,
  search,
  submitLoginAs,
} from './helpers/teachers';

/**
 * Backups, key rotation and a new recovery sheet (US-08, US-11, US-32, US-34) —
 * docs/specs/fetta-4.md §3, §6, §8.1.
 * Runs after 05-teachers, which revoked Moretti Paola (keys of the registry and
 * of «Tutor di scienze»: both rotations are suggested), and after 06-pagination
 * (127 students). SCRINIUM_BACKUP_DIR points to a folder of the run.
 *
 * Two pages live through the serial tests: `ds` (one login) and `teacher`. A
 * rotation and a new sheet close every session but the one that asks for them.
 */
test.describe.configure({ mode: 'serial' });

const PAGE_NAME = KEYS_PAGE;
const REGISTRY = REGISTRY_KEY;
/** Rossi Maria has an active credential here (05). */
const INITIATIVE = 'Tutor di scienze';
const PREFIX = 'tut-';
const NOT_REVOKED_FROM = 'Tutor di inglese';
const REVOKED = 'Moretti Paola';
const SUGGESTION = `Consigliato cambiare una chiave: revocato ${REVOKED}`;
const REMINDER = 'Nessun backup negli ultimi 7 giorni';
const YEAR = currentSchoolYearLabel();
const STUDENTS = 127;

let ds: Page;
let teacherContext: BrowserContext;
let teacher: Page;
let pseudonym = '';

test.beforeAll(async ({ browser }) => {
  ds = await browser.newPage();
  teacherContext = await browser.newContext();
  teacher = await teacherContext.newPage();
  await loginAsPrincipal(ds);
});

test.afterAll(async () => {
  await ds?.close();
  await teacherContext?.close();
});

// ---------- locators and small helpers ----------

const button = (scope: Page | Locator, name: string) =>
  scope.getByRole('button', { name, exact: true });
const navLink = (p: Page, name: string) =>
  p.getByRole('navigation', { name: 'Sezioni' }).getByRole('link', { name, exact: true });
const keyRow = (name: string) => keyRowOn(ds, name);
const answerTo = (method: string, pathname: RegExp) => answerOn(ds, method, pathname);

async function openDashboard(): Promise<void> {
  await navLink(ds, 'Dashboard').click();
  await expect(ds).toHaveURL(/\/dashboard/);
}

async function expectStudents(p: Page): Promise<void> {
  await openSection(p, 'Studenti e classi');
  // Filters stay after a student's page.
  await p.getByLabel('Cognome', { exact: true }).fill('');
  await expect(
    p.getByRole('heading', { level: 2, name: `Tutti gli studenti · ${STUDENTS}`, exact: true }),
  ).toBeVisible();
  await expect(p.getByRole('link', { name: 'Bianchi Luca', exact: true })).toBeVisible();
}

/** The session of the teacher is over: any page leads to the login. */
async function expectTeacherLoggedOut(): Promise<void> {
  await teacher.goto('/dashboard');
  await expect(teacher).toHaveURL(/\/login\?auth_request=/);
}

/**
 * Changes the key of a row up to the question about the previous backups;
 * returns the dialog and the number of records that were encrypted again.
 */
async function changeKey(name: string, api: RegExp): Promise<{ dialog: Locator; records: number }> {
  const before = listBackups();
  const { dialog, confirm } = await openKeyChange(ds, name);
  await expect(button(dialog, 'Annulla')).toBeVisible();
  // Every other holder has a valid attestation: no fingerprint to compare.
  await expect(dialog.getByRole('checkbox')).toHaveCount(0);

  const answered = answerTo('POST', api);
  await confirm.click();
  const response = await stepUpIfAsked(ds, answered);
  expect(response.status()).toBe(200);
  const result = (await response.json()) as RotationResult;
  const question = await previousBackupsQuestion(ds);

  // One verified backup before the change and one after it.
  const added = listBackups().filter((file) => !before.includes(file));
  expect(added).toHaveLength(2);
  expect(result.backup?.file_name).toBe(latestBackup().name);
  return { dialog: question, records: result.records };
}

// ---------- backup ----------

test('the dashboard points to the backups and to the keys to change (US-08, US-32)', async () => {
  // An automatic backup may already have run (at start-up there was no open year).
  if (listBackups().length === 0) await expect(ds.getByText(REMINDER)).toBeVisible();
  await expect(ds.getByText(SUGGESTION).first()).toBeVisible();

  // The first link is the one in «Sezioni»: a notice has its own.
  const links = ds.locator('a[href="/backup"]:visible');
  await expect(links.nth(1)).toBeVisible();
  await links.nth(1).click();
  await expect(ds).toHaveURL(/\/backup$/);
  await expect(ds.getByRole('heading', { level: 1, name: PAGE_NAME, exact: true })).toBeVisible();
});

test('a manual backup is written, verified and listed (US-32)', async () => {
  await openDashboard();
  await openSection(ds, PAGE_NAME);
  for (const name of ['Backup', 'Rotazione delle chiavi', 'Foglio di recupero']) {
    await expect(ds.getByRole('heading', { level: 2, name, exact: true })).toBeVisible();
  }
  // The folder comes from the configuration of the server.
  const body = ds.locator('body');
  await expect(body).toContainText(path.basename(backupDir()));
  await expect(body).toContainText('La cartella è impostata da chi gestisce il server.');
  await expect(button(ds, 'Scegli la cartella')).toHaveCount(0);
  await expect(body).toContainText(
    "Ogni giorno in cui usi l'app viene salvato un backup, se la cartella è raggiungibile. Scrinium conserva i backup degli ultimi 30 giorni e cancella quelli più vecchi, ma ne tiene sempre almeno 10.",
  );
  await expect(body).toContainText('Per ripristinarlo su un altro PC serve il foglio di recupero.');

  const before = listBackups();
  await expect(body).toContainText(
    before.length === 0 ? /Ultimo backup\s*:?\s*Mai/ : /Ultimo backup\s*:?\s*\d{2}\/\d{2}\/\d{4}/,
  );
  const answered = answerTo('POST', /^\/api\/v1\/backups$/);
  await button(ds, 'Fai un backup ora').click();
  const response = await answered;
  expect(response.status()).toBe(201);
  const created = (await response.json()) as { file_name: string; size: number };
  await expect(
    ds.getByRole('status').filter({ hasText: 'Backup salvato e verificato.' }),
  ).toBeVisible();
  await expect(body).toContainText(
    new RegExp(`Ultimo backup\\s*:?\\s*${itDate(todayRome())}\\D+\\d{2}:\\d{2}`),
  );

  expect(listBackups()).toEqual([...before, created.file_name].sort());
  expect(fs.statSync(backupPath(created.file_name)).size).toBe(created.size);
  const { header } = latestBackup();
  expect(header.version).toBe(1);
  expect(header.school_code.toLowerCase()).toBe(SCHOOL.code.toLowerCase());
  expect(header.school_name).toBe(SCHOOL.name);
  expect(header.school_years.map((y) => y.label)).toEqual([YEAR]);

  await openDashboard();
  await expect(ds.getByText(SUGGESTION).first()).toBeVisible();
  await expect(ds.getByText(REMINDER)).toHaveCount(0);
});

test('a folder that is not there is reported, then works again (US-32)', async () => {
  await openSection(ds, PAGE_NAME);
  const files = listBackups();
  const away = `${backupDir()}-scollegata`;
  fs.renameSync(backupDir(), away);
  try {
    await button(ds, 'Fai un backup ora').click();
    await expect(
      ds.getByRole('alert').filter({
        hasText: 'La cartella non è raggiungibile. Collega la chiavetta o controlla la rete.',
      }),
    ).toBeVisible();
  } finally {
    fs.renameSync(away, backupDir());
  }
  expect(listBackups()).toEqual(files);
});

// ---------- teachers ----------

test('a teacher does not see the page (US-32)', async () => {
  await onboardTeacher(ds, teacher, TEACHER);
  await submitLoginAs(teacher, TEACHER);
  await expectShell(teacher);
  await expect(navLink(teacher, 'Utenti')).toHaveCount(0);
  await expect(navLink(teacher, PAGE_NAME)).toHaveCount(0);
  await expect(teacher.getByText(/Consigliato cambiare una chiave|Nessun backup/)).toHaveCount(0);
  await teacher.goto('/backup');
  await unlock(teacher, TEACHER.password);
  await expect(teacher).toHaveURL(/\/dashboard/);
  await expect(teacher.getByRole('heading', { name: PAGE_NAME })).toHaveCount(0);

  // A second holder for both keys.
  await openInitiative(ds, INITIATIVE);
  await openTab(ds, 'Docenti');
  await button(ds, 'Abilita un docente').click();
  const dialog = ds.getByRole('dialog', { name: 'Abilita un docente', exact: true });
  await dialog
    .getByRole('combobox', { name: 'Docente', exact: true })
    .selectOption({ label: TEACHER.fullName });
  await button(dialog, 'Abilita').click();
  await expect(dialog).toBeHidden();
});

// ---------- rotation ----------

test('the page suggests the keys of the revoked teacher (US-08)', async () => {
  // The pseudonym before any rotation, compared afterwards and, once restored, in 08.
  await findStudent(ds, 'Rossi', 'Rossi Maria');
  await retrievePseudonym(ds, INITIATIVE, 200);
  pseudonym = await readPseudonym(ds, PREFIX);
  writeState({ pseudonymBeforeRotation: pseudonym });

  await openSection(ds, PAGE_NAME);
  await expect(ds.locator('body')).toContainText(
    "Cambia una chiave quando chi l'aveva non deve più leggere i dati. Gli altri continuano a entrare come sempre.",
  );
  for (const column of ['Chiave', 'Motivo', 'Azioni']) {
    await expect(ds.getByRole('columnheader', { name: column, exact: true })).toBeVisible();
  }
  for (const name of [REGISTRY, INITIATIVE]) {
    await expect(keyRow(name)).toContainText(`Consigliata: revocato ${REVOKED}`);
    await expect(button(keyRow(name), 'Cambia chiave')).toBeEnabled();
  }
  await expect(keyRow(NOT_REVOKED_FROM)).toContainText('—');
  await expect(keyRow(NOT_REVOKED_FROM)).not.toContainText('Consigliata');

  // «Annulla» changes nothing.
  const files = listBackups();
  const { dialog } = await openKeyChange(ds, REGISTRY);
  await button(dialog, 'Annulla').click();
  await expect(dialog).toBeHidden();
  await expect(keyRow(REGISTRY)).toContainText(`Consigliata: revocato ${REVOKED}`);
  expect(listBackups()).toEqual(files);
});

test('changing the registry key keeps every student readable (US-11)', async () => {
  const { dialog, records } = await changeKey(REGISTRY, REGISTRY_ROTATE);
  expect(records).toBe(STUDENTS);
  const files = listBackups();
  await button(dialog, 'Conserva i backup').click();
  await expect(dialog).toBeHidden();
  expect(listBackups()).toEqual(files);
  await expect(keyRow(REGISTRY)).not.toContainText('Consigliata');
  await expect(keyRow(REGISTRY)).toContainText('—');
  // The other key is still to change.
  await expect(keyRow(INITIATIVE)).toContainText(`Consigliata: revocato ${REVOKED}`);

  // Same page and session, with the new key in memory.
  await expectStudents(ds);
  await expectTeacherLoggedOut();
});

test('changing the key of an initiative keeps the pseudonyms (US-11)', async () => {
  await openSection(ds, PAGE_NAME);
  const { dialog, records } = await changeKey(INITIATIVE, INITIATIVE_ROTATE);
  expect(records).toBeGreaterThanOrEqual(2);

  // Only the backup made with the new key stays.
  const last = latestBackup().name;
  const answered = answerTo('POST', /^\/api\/v1\/backups\/cleanup$/);
  await button(dialog, 'Cancella i backup precedenti').click();
  expect((await stepUpIfAsked(ds, answered)).status()).toBe(200);
  await expect(dialog).toBeHidden();
  expect(listBackups()).toEqual([last]);
  await expect(keyRow(INITIATIVE)).not.toContainText('Consigliata');

  await openDashboard();
  await expect(navLink(ds, PAGE_NAME)).toBeVisible();
  await expect(ds.getByText(/Consigliato cambiare una chiave/)).toHaveCount(0);

  // Both ways, for the principal who changed the keys.
  await findStudent(ds, 'Rossi', 'Rossi Maria');
  await retrievePseudonym(ds, INITIATIVE, 200);
  expect(await readPseudonym(ds, PREFIX)).toBe(pseudonym);
  await openSection(ds, LOOKUP_PAGE);
  await fillPseudonymLookup(ds, pseudonym);
  await search(ds, 200);
  await expect(resultRegion(ds)).toContainText('Rossi Maria');
  await expect(resultRegion(ds)).toContainText(INITIATIVE);
});

test('the others come back with their usual credentials (US-11)', async () => {
  await expectTeacherLoggedOut();
  await submitLoginAs(teacher, TEACHER);
  await expectShell(teacher);
  await expectStudents(teacher);
  await openSection(teacher, LOOKUP_PAGE);
  await fillPseudonymLookup(teacher, pseudonym);
  await search(teacher, 200, TEACHER);
  await expect(resultRegion(teacher)).toContainText('Rossi Maria');
  expect(await readPseudonym(teacher, PREFIX)).toBe(pseudonym);
});

// ---------- recovery sheet ----------

test('a new recovery sheet replaces the first one, with the same epoch key (US-34)', async () => {
  const old = requireSheetWords();
  await openSection(ds, PAGE_NAME);
  await button(ds, `Crea un nuovo foglio per l'anno ${YEAR}`).click();
  const dialog = ds.getByRole('dialog').filter({
    hasText:
      "Il foglio precedente non servirà più a recuperare l'accesso: distruggilo dopo aver stampato quello nuovo.",
  });
  await expect(dialog).toBeVisible();
  // The spec does not name the button that confirms.
  const confirm = dialog.getByRole('button').filter({ hasNotText: /^\s*(Annulla|Chiudi)\s*$/ });
  await expect(confirm).toHaveCount(1);
  const replaced = answerTo('PUT', /^\/api\/v1\/school-years\/[^/]+\/recovery$/);
  await confirm.click();
  expect((await stepUpIfAsked(ds, replaced)).status()).toBe(204);

  const shownCode = ds.getByLabel('Codice di controllo del foglio', { exact: true });
  await expect(shownCode).toBeVisible();
  await expect(button(ds, 'Stampa il foglio')).toBeVisible();
  const words = await readSheetWords(ds);
  expect(words.epochWords).toEqual(old.epochWords);
  expect(words.recoveryWords).not.toEqual(old.recoveryWords);
  writeState({ ...words, replacedRecoveryWords: old.recoveryWords });

  // In lowercase and without the dash; 01-first-run types it with the dash.
  const code = ((await shownCode.textContent()) ?? '').replace(/[^0-9A-Za-z]/g, '').toLowerCase();
  expect(code).toHaveLength(8);
  await ds.getByLabel('Codice di controllo', { exact: true }).fill(code);
  const verified = answerTo('POST', /^\/api\/v1\/school-years\/[^/]+\/recovery\/verify$/);
  await button(ds, 'Verifica').click();
  expect((await verified).status()).toBe(204);
  await expect(ds.getByRole('status').filter({ hasText: NEW_SHEET_VERIFIED })).toBeVisible();

  await expectTeacherLoggedOut();
});
