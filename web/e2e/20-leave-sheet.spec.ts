import { expect, test, type BrowserContext, type Locator, type Page } from '@playwright/test';
import { PRINCIPAL, SCHOOL, expectShell } from './helpers/app';
import { showNewYearSheet, verifyShownSheet } from './helpers/compliance';
import { KEYS_PAGE, answerTo } from './helpers/keys';
import {
  LEAVE,
  NEW_SHEET_VERIFIED,
  STAY,
  createNewSheet,
  expectCloseAsksFirst,
  expectCloseIsFree,
  expectLeaveQuestion,
  leaveDialog,
  sheetCode,
} from './helpers/leave';
import { readTotpSecret } from './helpers/recovery';
import { startServer, type ServerProcess } from './helpers/server';
import { StaffAccount, choosePassword, openSection, submitLoginAs } from './helpers/teachers';
import { YEAR_PAGE, openYearRow, schoolYearLabel } from './helpers/years';

/**
 * The question before leaving a recovery sheet that is not verified, in the
 * first run, on /backup and on /anno — docs/specs/fetta-4.md §8.1.
 * A server of its own: this file needs no other. The first year is the previous
 * one, so that the current one can be opened on any day.
 */
test.describe.configure({ mode: 'serial' });

const PORT = 18796;
const OLD = schoolYearLabel(-1);
const CURRENT = schoolYearLabel();
const LOGOUT = 'Esci e richiudi le chiavi';
const DS = new StaffAccount(
  PRINCIPAL.lastName,
  PRINCIPAL.firstName,
  PRINCIPAL.username,
  PRINCIPAL.password,
);

let server: ServerProcess | undefined;
let context: BrowserContext;
let ds: Page;

test.beforeAll(async ({ browser }) => {
  server = await startServer(PORT, 'leave-data');
  context = await browser.newContext({ baseURL: server.baseURL });
  ds = await context.newPage();
});

test.afterAll(async () => {
  await context?.close();
  await server?.stop();
});

// ---------- small helpers ----------

const button = (scope: Page | Locator, name: string) =>
  scope.getByRole('button', { name, exact: true });
const field = (name: string) => ds.getByLabel(name, { exact: true });
const h1 = (name: string) => ds.getByRole('heading', { level: 1, name, exact: true });
const navLink = (name: string) =>
  ds.getByRole('navigation', { name: 'Sezioni' }).getByRole('link', { name, exact: true });

/** The ways to another page: each one must ask first. */
const WAYS: [name: string, go: () => Promise<void>][] = [
  ['menu', () => navLink('Studenti e classi').click()],
  // Not page.goBack(), which waits for a navigation that is refused here.
  ['back', () => ds.evaluate(() => history.back())],
  ['logout', () => button(ds, LOGOUT).click()],
];

/** Every way asks first; «Resta qui» and Esc leave the page and the sheet as they are. */
async function expectEveryWayAsks(path: RegExp): Promise<void> {
  const code = ((await sheetCode(ds).textContent()) ?? '').trim();
  expect(code).not.toBe('');
  for (const [name, go] of WAYS) {
    for (const answer of [STAY, 'Esc']) {
      await test.step(`${name}, ${answer}`, async () => {
        await go();
        const dialog = await expectLeaveQuestion(ds);
        if (answer === 'Esc') await ds.keyboard.press('Escape');
        else await button(dialog, answer).click();
        await expect(dialog).toBeHidden();
        await expect(ds).toHaveURL(path);
        await expect(sheetCode(ds)).toHaveText(code);
      });
    }
  }
  await expectCloseAsksFirst(ds);
  await expect(sheetCode(ds)).toHaveText(code);
}

/** Goes to another page with the menu: nobody asks. */
async function expectFreeToGo(): Promise<void> {
  await expectCloseIsFree(ds);
  await openSection(ds, 'Studenti e classi');
  await expect(leaveDialog(ds)).toHaveCount(0);
}

// ---------- first run ----------

test('first run: closing the tab asks first until the sheet is verified', async () => {
  await ds.goto('/');
  await field('Ho letto e compreso').check();
  await button(ds, 'Avanti').click();
  await field('Codice meccanografico').fill(SCHOOL.code);
  await field('Denominazione').fill(SCHOOL.name);
  await button(ds, 'Avanti').click();
  await field('Cognome').fill(DS.lastName);
  await field('Nome').fill(DS.firstName);
  await field('Username').fill(DS.username);
  await choosePassword(ds, DS.password);
  DS.setTotpSecret(await readTotpSecret(ds));
  await field('Codice a 6 cifre').fill(await DS.nextCode());
  await button(ds, 'Attiva').click();
  await button(ds, 'Accedi').click();
  await submitLoginAs(ds, DS);

  await field('Anno scolastico').fill(OLD);
  // No sheet yet: nothing to lose.
  await expectCloseIsFree(ds);
  await button(ds, 'Genera il foglio').click();
  await expect(sheetCode(ds)).toBeVisible({ timeout: 60_000 });
  const code = ((await sheetCode(ds).textContent()) ?? '').trim();
  await expectCloseAsksFirst(ds);
  await expect(sheetCode(ds)).toHaveText(code);

  await verifyShownSheet(ds);
  await expect(h1('Tutto pronto')).toBeVisible();
  await expectCloseIsFree(ds);
  await ds.getByRole('link', { name: 'Vai alla dashboard', exact: true }).click();
  await expectShell(ds);
  await expect(leaveDialog(ds)).toHaveCount(0);
});

// ---------- /backup ----------

test('/backup: every way out asks, and staying keeps the sheet', async () => {
  // Pages of the app to go back to.
  for (const name of ['Studenti e classi', 'Iniziative IA', KEYS_PAGE]) await openSection(ds, name);
  await expectCloseIsFree(ds);
  await createNewSheet(ds, OLD, DS);
  await expectEveryWayAsks(/\/backup$/);
});

test('/backup: «Esci comunque» goes to the chosen page and the sheet is lost', async () => {
  await navLink('Studenti e classi').click();
  await button(await expectLeaveQuestion(ds), LEAVE).click();
  await expect(ds).toHaveURL(/\/studenti$/);
  await expect(h1('Studenti e classi')).toBeVisible();
  await expect(leaveDialog(ds)).toHaveCount(0);
  await expectCloseIsFree(ds);

  await openSection(ds, KEYS_PAGE);
  await expect(sheetCode(ds)).toHaveCount(0);
});

test('/backup: «Esci comunque» after the back button goes back', async () => {
  await openSection(ds, 'Iniziative IA');
  await openSection(ds, KEYS_PAGE);
  await createNewSheet(ds, OLD, DS);
  await ds.evaluate(() => history.back());
  await button(await expectLeaveQuestion(ds), LEAVE).click();
  await expect(ds).toHaveURL(/\/iniziative$/);
  await expect(h1('Iniziative IA')).toBeVisible();
});

test('/backup: «Esci comunque» after the logout closes the session', async () => {
  await openSection(ds, KEYS_PAGE);
  await createNewSheet(ds, OLD, DS);
  // The browser must not ask a second time.
  const asked: string[] = [];
  ds.on('dialog', (dialog) => {
    asked.push(dialog.type());
    void dialog.accept();
  });
  try {
    await button(ds, LOGOUT).click();
    const closed = answerTo(ds, 'POST', /^\/auth\/logout$/);
    await button(await expectLeaveQuestion(ds), LEAVE).click();
    expect((await closed).status()).toBe(204);
    await expect(ds).toHaveURL(/\/login\?auth_request=/);
    expect(asked).toEqual([]);
  } finally {
    ds.removeAllListeners('dialog');
  }
  await submitLoginAs(ds, DS);
  await expectShell(ds);
});

test('/backup: once verified nobody asks, and the old sheet waits for a backup', async () => {
  await openSection(ds, KEYS_PAGE);
  await createNewSheet(ds, OLD, DS);
  await expect(ds.getByText(NEW_SHEET_VERIFIED)).toHaveCount(0);
  await verifyShownSheet(ds);
  await expect(ds.getByRole('status').filter({ hasText: NEW_SHEET_VERIFIED })).toBeVisible();
  await expectFreeToGo();
});

// ---------- /anno ----------

test('/anno: the sheet of a new year is protected in the same way', async () => {
  await openSection(ds, YEAR_PAGE);
  await expectCloseIsFree(ds);
  await showNewYearSheet(ds, CURRENT);
  await expectEveryWayAsks(/\/anno$/);
  await verifyShownSheet(ds);
  await expect(openYearRow(ds, CURRENT)).toHaveCount(1);
  await expectFreeToGo();
});

// ---------- session over ----------

test('with the session already over nobody asks', async () => {
  await openSection(ds, KEYS_PAGE);
  await createNewSheet(ds, OLD, DS);
  const token = await ds.evaluate(() => sessionStorage.getItem('scrinium.session'));
  expect(token).toBeTruthy();
  const ended = await ds.request.post('/auth/logout', {
    headers: { Authorization: `Bearer ${token}` },
  });
  expect(ended.status()).toBe(204);

  const asked: string[] = [];
  ds.on('dialog', (dialog) => {
    asked.push(dialog.type());
    void dialog.accept();
  });
  // The page finds out from the first answer of the server.
  await verifyShownSheet(ds);
  await expect(ds).toHaveURL(/\/login\?auth_request=/);
  await expect(leaveDialog(ds)).toHaveCount(0);
  expect(asked).toEqual([]);
});
