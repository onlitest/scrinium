import { expect, test, type BrowserContext, type Locator, type Page } from '@playwright/test';
import {
  PRINCIPAL,
  expectShell,
  selectOptionMatching,
  selectedOptionText,
  setControl,
} from './helpers/app';
import { expectAccessible } from './helpers/axe';
import { expectDateValue, fillDate, schoolYearEndYear } from './helpers/initiatives';
import { answerTo } from './helpers/keys';
import { startServer, type ServerProcess } from './helpers/server';
import { setUpSchool } from './helpers/setup';
import { StaffAccount, openSection, submitLoginAs } from './helpers/teachers';

/**
 * Keys locked after 15 minutes without activity and the dialog that unlocks them
 * over the open page — docs/specs/fetta-1.md §6 «Sblocco dopo l'inattività».
 * A server of its own: this file needs no other.
 *
 * Every test logs in again in a new context. Only the clock of the page jumps
 * ahead; the server (so its session) and the TOTP helper keep the real time.
 */

const PORT = 18795;
const MINUTE = 60_000;
const DIALOG = 'Sblocca le chiavi';
const DIALOG_TEXT =
  'Le chiavi si sono richiuse dopo 15 minuti di inattività. Inserisci la password per riaprirle.';
const WRONG_PASSWORD = 'non è la mia password davvero';

let server: ServerProcess | undefined;
let ds: StaffAccount;
let context: BrowserContext;
let page: Page;

test.beforeAll(async ({ browser }) => {
  server = await startServer(PORT, 'inactivity-data');
  ds = new StaffAccount(
    PRINCIPAL.lastName,
    PRINCIPAL.firstName,
    PRINCIPAL.username,
    PRINCIPAL.password,
  );
  const setup = await browser.newContext({ baseURL: server.baseURL });
  await setUpSchool(await setup.newPage(), ds);
  await setup.close();
});

test.afterAll(async () => {
  await server?.stop();
});

test.beforeEach(async ({ browser }) => {
  context = await browser.newContext({ baseURL: server!.baseURL });
  page = await context.newPage();
  // Before the page loads, so that the inactivity timer is on this clock from the start.
  await page.clock.install();
  await page.goto('/');
  await submitLoginAs(page, ds);
  await expectShell(page);
});

test.afterEach(async () => {
  await context?.close();
});

// ---------- locators and small helpers ----------

const button = (scope: Page | Locator, name: string) =>
  scope.getByRole('button', { name, exact: true });
const field = (name: string) => page.getByLabel(name, { exact: true });
const unlockDialog = () => page.getByRole('dialog', { name: DIALOG, exact: true });
const dialogPassword = () => unlockDialog().getByLabel('Password', { exact: true });

/** Moves the clock of the page and checks that it still runs afterwards. */
async function passTime(ms: number): Promise<void> {
  await page.clock.fastForward(ms);
  const now = () => page.evaluate(() => Date.now());
  const before = await now();
  await expect.poll(now, { message: 'the clock of the page runs' }).toBeGreaterThan(before);
}

/** 15 minutes without activity: nothing happens before, then the dialog appears by itself. */
async function waitForInactivityLock(): Promise<void> {
  await passTime(14 * MINUTE);
  await expect(unlockDialog()).toHaveCount(0);
  await passTime(MINUTE + 1000);
  await expect(unlockDialog()).toBeVisible();
}

async function unlockInDialog(password: string): Promise<void> {
  await dialogPassword().fill(password);
  await button(unlockDialog(), 'Sblocca').click();
}

/** Presses `submit`, which must log out, and waits for the login page. */
async function expectLogout(submit: Locator): Promise<void> {
  const loggedOut = answerTo(page, 'POST', /^\/auth\/logout$/);
  await submit.click();
  expect((await loggedOut).status()).toBe(204);
  await expect(page).toHaveURL(/\/login\?auth_request=/);
  await expect(page.getByRole('heading', { level: 1, name: 'Accedi', exact: true })).toBeVisible();
  await expect(unlockDialog()).toHaveCount(0);
}

// ---------- tests ----------

test('the new initiative form survives the lock and can be saved after the unlock', async () => {
  const name = 'Laboratorio di scrittura';
  const expiry = `${schoolYearEndYear()}-09-01`;
  const texts: [label: string, value: string][] = [
    ['Nome', name],
    ['Sistema IA', 'Tutor sintetico'],
    ['Partner IA', 'Fornitore Sintetico Srl'],
    ['Finalità', 'Esercizi guidati di prova.'],
    ['Coorti', 'Classi coinvolte nella prova.'],
    ['Descrizione (facoltativa)', 'Laboratorio sperimentale di prova.'],
    // Shown only with an expiry after 31 August.
    ['Motivo della proroga', 'Il laboratorio prosegue a settembre.'],
    ['Prefisso (facoltativo)', 'lab-'],
    ['Suffisso (facoltativo)', '@scuola.example.org'],
    ['Istruzioni per lo studente', 'Porta il tablet.\nChiedi aiuto al docente.'],
  ];
  const needsPassword = page.getByRole('checkbox', {
    name: 'Serve una password iniziale',
    exact: true,
  });
  const format = page.getByRole('combobox', { name: 'Formato del nome utente IA', exact: true });

  await openSection(page, 'Iniziative IA');
  await button(page, 'Nuova iniziativa').click();
  await expect(page).toHaveURL(/\/iniziative\/nuova$/);
  await fillDate(field('Scadenza'), expiry);
  for (const [label, value] of texts) await field(label).fill(value);
  // The opposite of what the form proposes.
  const checked = !(await needsPassword.isChecked());
  await needsPassword.setChecked(checked);
  await format.selectOption({ label: 'Sillabe, 47 caratteri' });

  const expectFormUntouched = async () => {
    await expect(page).toHaveURL(/\/iniziative\/nuova$/);
    for (const [label, value] of texts) await expect(field(label)).toHaveValue(value);
    await expectDateValue(field('Scadenza'), expiry);
    await expect(needsPassword).toBeChecked({ checked });
    expect(await selectedOptionText(format)).toBe('Sillabe, 47 caratteri');
  };
  await expectFormUntouched();
  const url = page.url();

  await waitForInactivityLock();
  await expect(unlockDialog()).toContainText(DIALOG_TEXT);
  await expect(button(unlockDialog(), 'Esci')).toBeVisible();
  expect(page.url()).toBe(url);

  // A browser may close a modal dialog at the second Escape in a row.
  await dialogPassword().click();
  for (let i = 0; i < 5; i++) {
    await page.keyboard.press('Escape');
    await expect(unlockDialog()).toBeVisible();
  }

  await unlockInDialog(WRONG_PASSWORD);
  await expect(unlockDialog().getByRole('alert')).toContainText('Password errata');
  await expect(unlockDialog()).toBeVisible();
  expect(page.url()).toBe(url);

  await unlockInDialog(PRINCIPAL.password);
  await expect(unlockDialog()).toHaveCount(0);
  await expectFormUntouched();

  const created = answerTo(page, 'POST', /^\/api\/v1\/initiatives$/);
  await button(page, 'Crea iniziativa').click();
  expect((await created).status()).toBe(201);
  await expect(page.getByRole('heading', { level: 1, name, exact: true })).toBeVisible();
  await expect(page).toHaveURL(/\/iniziative\/(?!nuova)[^/]+$/);
});

test('an open dialog is still there after the unlock, with its data', async () => {
  await openSection(page, 'Studenti e classi');
  await button(page, 'Aggiungi studente').click();
  const student = page.getByRole('dialog', { name: 'Nuovo studente' });
  const inStudent = (label: string) => student.getByLabel(label, { exact: true });
  const classSelect = student.getByRole('combobox', { name: 'Classe', exact: true });
  const profile: [label: string, value: string][] = [
    ['Cognome', 'Rossi'],
    ['Nome', 'Maria'],
    ['Mail', 'maria.rossi@example.org'],
    ['Codice registro', 'R001'],
  ];
  for (const [label, value] of profile) await inStudent(label).fill(value);
  const createClass = button(student, 'Crea classe');
  if (!(await createClass.isVisible())) await button(student, 'Nuova classe').click();
  await setControl(inStudent('Anno di corso'), '1');
  await inStudent('Sezione').fill('A');
  await createClass.click();
  await expect.poll(() => selectedOptionText(classSelect)).toMatch(/\b1A\b/);

  await waitForInactivityLock();
  await unlockInDialog(PRINCIPAL.password);
  await expect(unlockDialog()).toHaveCount(0);

  await expect(student).toBeVisible();
  for (const [label, value] of profile) await expect(inStudent(label)).toHaveValue(value);
  expect(await selectedOptionText(classSelect)).toMatch(/\b1A\b/);
  // Still usable, not only drawn: the choice of the class can change and come back.
  await classSelect.selectOption({ index: 0 });
  await selectOptionMatching(classSelect, /\b1A\b/);

  await button(student, 'Salva').click();
  await expect(student).toBeHidden();
  const row = page.getByRole('table').getByRole('row').filter({ hasText: 'Rossi Maria' });
  await expect(row).toHaveCount(1);
  await expect(row).toContainText('1A');
  await expect(row).toContainText('maria.rossi@example.org');
});

test('«Esci» in the dialog logs out', async () => {
  await openSection(page, 'Studenti e classi');
  await waitForInactivityLock();
  await expectLogout(button(unlockDialog(), 'Esci'));

  // The session is closed: the application asks for the login again.
  await page.goto('/studenti');
  await expect(page).toHaveURL(/\/login\?auth_request=/);
  await expect(unlockDialog()).toHaveCount(0);
});

test('a normal logout shows no dialog, not even 15 minutes later', async () => {
  await expectLogout(button(page, 'Esci e richiudi le chiavi'));
  await passTime(15 * MINUTE + 1000);
  await expect(page.getByRole('heading', { level: 1, name: 'Accedi', exact: true })).toBeVisible();
  await expect(unlockDialog()).toHaveCount(0);
});

test('the dialog is accessible, with and without an error', async () => {
  await waitForInactivityLock();
  await expectAccessible(page, 'Sblocca le chiavi (dialogo)');
  await unlockInDialog(WRONG_PASSWORD);
  await expect(unlockDialog().getByRole('alert')).toContainText('Password errata');
  await expectAccessible(page, 'Sblocca le chiavi (dialogo), password errata');
});
