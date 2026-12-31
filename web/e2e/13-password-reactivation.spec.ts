import { expect, test, type BrowserContext, type Locator, type Page } from '@playwright/test';
import * as fs from 'node:fs';
import * as path from 'node:path';
import { PRINCIPAL, currentSchoolYearLabel, expectShell } from './helpers/app';
import {
  ACCOUNT_ERRORS,
  ACCOUNT_PAGE,
  BACKUP_NOTE,
  ChangingAccount,
  FORGOTTEN,
  KEY_MISSING,
  NEW_PASSWORD_HINT,
  REACTIVATE,
  REACTIVATING,
  TEACHER_NOTE,
  accountForm,
  enableTeacher,
  expectAccountPage,
  expectFixedUsername,
  expectGrant,
  expectLoginRefused,
  expectPasswordChanged,
  finishActivation,
  invite,
  openAccount,
  reopenStaff,
  staffRow,
  submitActivationCode,
  submitLoginWith,
  submitPasswordChange,
} from './helpers/account';
import { cardRow, findStudent, openCard } from './helpers/cards';
import { CONFIRM, confirmAction, expectConfirmation } from './helpers/confirmations';
import { itDate, schoolYearEndYear, stepUpIfAsked, todayRome } from './helpers/initiatives';
import {
  INITIATIVE_ROTATE,
  KEYS_PAGE,
  answerTo,
  openKeyChange,
  previousBackupsQuestion,
} from './helpers/keys';
import { e2eDir, startServer, type ServerProcess } from './helpers/server';
import { setUpSchool } from './helpers/setup';
import {
  LOOKUP_PAGE,
  createInitiative,
  fillPseudonymLookup,
  generateCredentials,
  onboardTeacher,
  openSection,
  readFingerprint,
  readPseudonym,
  resultRegion,
  retrievePseudonym,
  search,
  submitLoginAs,
  takeActivationCode,
} from './helpers/teachers';
import { fullName, importStudents } from './helpers/years';

/**
 * Change of one's own password (US-37) and reactivation of a teacher who
 * forgot it (US-38) — docs/specs/fetta-6.md §5.
 * A server of its own, with its own backup folder: this file needs no other.
 *
 * Two pages live through the serial tests: `ds` and `teacher`, in a separate
 * browser context. Keys are in memory, so moving around uses the navigation.
 */
test.describe.configure({ mode: 'serial' });

const PORT = 18770;
const DS = new ChangingAccount(
  PRINCIPAL.lastName,
  PRINCIPAL.firstName,
  PRINCIPAL.username,
  PRINCIPAL.password,
);
const NEW_DS_PASSWORD = 'Quaderno rosso sotto 6 gocce di pioggia';
const TEACHER = new ChangingAccount(
  'Moretti',
  'Paola',
  'p.moretti',
  'Lampada verde sopra 3 tavoli tondi',
);
const SECOND_DS = new ChangingAccount(
  'Conti',
  'Sara',
  's.conti',
  'Mongolfiera bianca oltre 8 colline',
);
const INITIATIVE = 'Tutor di scienze';
const PREFIX = 'tut-';
const STUDENT = { lastName: 'Rossi', firstName: 'Maria', code: 'R001' };
const PERIOD: [string, string] = [todayRome(), `${schoolYearEndYear()}-08-31`];
const CHANGE = /^\/api\/v1\/me\/password$/;

let server: ServerProcess | undefined;
let ds: Page;
let teacherContext: BrowserContext;
let teacher: Page;
let pseudonym = '';
let activationCode = '';
let fingerprint = '';
/** «METHOD path» of every API request of the principal's page that changes something. */
const dsWrites: string[] = [];
/** Bodies of the principal's requests to change the password. */
const changeBodies: string[] = [];

test.beforeAll(async ({ browser }) => {
  const backups = fs.mkdtempSync(path.join(e2eDir(), 'copie-riattivazione-'));
  server = await startServer(PORT, 'reactivation-data', backups);
  ds = await browser.newPage({ baseURL: server.baseURL });
  teacherContext = await browser.newContext({ baseURL: server.baseURL });
  teacher = await teacherContext.newPage();
  ds.on('request', (req) => {
    const { pathname } = new URL(req.url());
    if (req.method() === 'GET' || !pathname.startsWith('/api/v1/')) return;
    dsWrites.push(`${req.method()} ${pathname}`);
    if (CHANGE.test(pathname)) changeBodies.push(req.postData() ?? '');
  });

  await setUpSchool(ds, DS);
  await importStudents(ds, currentSchoolYearLabel(), [STUDENT]);
  await createInitiative(ds, INITIATIVE, PREFIX);
  await generateCredentials(ds, [fullName(STUDENT)]);
  pseudonym = await principalReadsPseudonym();
});

test.afterAll(async () => {
  await ds?.close();
  await teacherContext?.close();
  await server?.stop();
});

// ---------- locators and small helpers ----------

const button = (scope: Page | Locator, name: string) =>
  scope.getByRole('button', { name, exact: true });
const h1 = (p: Page, name: string) => p.getByRole('heading', { level: 1, name, exact: true });
const alert = (p: Page, text: string) => p.getByRole('alert').filter({ hasText: text });
const writesTo = (pathname: RegExp) =>
  dsWrites.filter((write) => pathname.test(write.split(' ')[1]!));
const LOGOUT = 'Esci e richiudi le chiavi';

/** The names of the students and the keys of the initiatives are readable. */
async function principalReadsPseudonym(): Promise<string> {
  await findStudent(ds, STUDENT.lastName, fullName(STUDENT));
  await retrievePseudonym(ds, INITIATIVE, 200, DS);
  return readPseudonym(ds, PREFIX);
}

async function teacherFindsStudent(): Promise<void> {
  await openSection(teacher, LOOKUP_PAGE);
  await fillPseudonymLookup(teacher, pseudonym);
  await search(teacher, 200, TEACHER);
  await expect(resultRegion(teacher)).toContainText(fullName(STUDENT));
  await expect(resultRegion(teacher)).toContainText(INITIATIVE);
}

// ---------- change of the password ----------

test('the form explains what is wrong and sends nothing (US-37)', async () => {
  await openAccount(ds, DS);
  await expect(ds.locator('body')).toContainText(
    'Le tue chiavi e i tuoi accessi non cambiano. Le altre sessioni aperte si chiudono.',
  );
  const current = DS.password;
  const next = NEW_DS_PASSWORD;
  const code = '000000';

  await expect(ds.getByText("Lo trovi nell'app di autenticazione del telefono.")).toBeVisible();

  await expect(ds.getByText(NEW_PASSWORD_HINT)).toBeVisible();

  // The strength indicator of the first run.
  const form = accountForm(ds);
  await form.next.fill('tredici carat');
  await expect(ds.getByText('Troppo corta', { exact: true })).toBeVisible();
  const incomplete = 'quaderno rosso sotto la pioggia';
  await form.next.fill(incomplete);
  await expect(ds.getByText('Manca una maiuscola e un numero', { exact: true })).toBeVisible();
  await form.next.fill(next);
  await expect(ds.getByText('Robusta', { exact: true })).toBeVisible();

  await submitPasswordChange(ds, { current, next: 'tredici carat', code });
  await expect(alert(ds, ACCOUNT_ERRORS.tooShort)).toBeVisible();
  await submitPasswordChange(ds, { current, next: incomplete, code });
  await expect(alert(ds, ACCOUNT_ERRORS.incomplete)).toBeVisible();
  await expect(alert(ds, ACCOUNT_ERRORS.tooShort)).toHaveCount(0);
  // Only what is missing.
  await submitPasswordChange(ds, { current, next: `${incomplete} 6`, code });
  await expect(alert(ds, 'Nella nuova password manca una maiuscola.')).toBeVisible();
  await submitPasswordChange(ds, { current, next, repeat: `${next}!`, code });
  await expect(alert(ds, ACCOUNT_ERRORS.different)).toBeVisible();
  await expect(alert(ds, 'Nella nuova password manca')).toHaveCount(0);
  await submitPasswordChange(ds, { current, next: current, code });
  await expect(alert(ds, ACCOUNT_ERRORS.same)).toBeVisible();
  // The browser finds out by itself: the private key does not open.
  await submitPasswordChange(ds, { current: 'non è la mia password', next, code });
  await expect(alert(ds, ACCOUNT_ERRORS.refused)).toBeVisible();

  expect(writesTo(/\/me\/password/)).toEqual([]);
});

test('the principal changes the password and keeps working (US-37)', async () => {
  const old = DS.password;
  const code = await DS.nextCode();
  await submitPasswordChange(ds, { current: old, next: NEW_DS_PASSWORD, code });
  await expectPasswordChanged(ds);
  DS.setPassword(NEW_DS_PASSWORD);
  await expect(ds.locator('body')).toContainText(BACKUP_NOTE);
  await expect(ds.locator('body')).not.toContainText(TEACHER_NOTE);

  // The link of the note, not the one of the side bar. The keys are still open.
  await ds.locator('xpath=//a[not(ancestor::nav)]').filter({ hasText: KEYS_PAGE }).click();
  await expect(ds).toHaveURL(/\/backup$/);
  await expect(h1(ds, KEYS_PAGE)).toBeVisible();
  expect(await principalReadsPseudonym()).toBe(pseudonym);

  // The same code again: refused, and the password just chosen stays valid (next test).
  await openAccount(ds, DS);
  const refused = answerTo(ds, 'POST', CHANGE);
  await submitPasswordChange(ds, {
    current: NEW_DS_PASSWORD,
    next: 'Altra password che non serve 2',
    code,
  });
  expect((await refused).status()).toBe(403);
  await expect(alert(ds, ACCOUNT_ERRORS.refused)).toBeVisible();

  expect(changeBodies).toHaveLength(2);
  for (const body of changeBodies) {
    expect(body).not.toContain(old);
    expect(body).not.toContain(NEW_DS_PASSWORD);
  }
});

test('the old password is refused, the new one opens the same data (US-37)', async () => {
  await button(ds, LOGOUT).click();
  await expect(ds.getByRole('navigation', { name: 'Sezioni' })).toHaveCount(0);
  await ds.goto('/');
  // A failed attempt does not use up the code.
  const code = await DS.nextCode();
  await submitLoginWith(ds, DS, PRINCIPAL.password, code);
  await expectLoginRefused(ds);
  await ds.goto('/');
  await submitLoginWith(ds, DS, DS.password, code);
  await expectShell(ds);
  expect(await principalReadsPseudonym()).toBe(pseudonym);
});

test('a teacher changes the password and reads another note (US-37)', async () => {
  await onboardTeacher(ds, teacher, TEACHER);
  await enableTeacher(ds, INITIATIVE, TEACHER);
  await expectGrant(ds, INITIATIVE, TEACHER, PERIOD, 'Attiva');
  await submitLoginAs(teacher, TEACHER);
  await expectShell(teacher);
  await teacherFindsStudent();

  await openAccount(teacher, TEACHER);
  await expect(teacher.locator('body')).toContainText('Docente');
  const next = 'Biblioteca aperta fino alle 23 di sera';
  await submitPasswordChange(teacher, {
    current: TEACHER.password,
    next,
    code: await TEACHER.nextCode(),
  });
  await expectPasswordChanged(teacher);
  TEACHER.setPassword(next);
  await expect(teacher.locator('body')).toContainText(TEACHER_NOTE);
  await expect(teacher.locator('body')).not.toContainText(BACKUP_NOTE);
  await expect(teacher.getByRole('link').filter({ hasText: KEYS_PAGE })).toHaveCount(0);
  await teacherFindsStudent();
});

// ---------- reactivation ----------

test('«Password dimenticata» is for active teachers only, and can be cancelled (US-38)', async ({
  browser,
}) => {
  // Another principal, active: without the action, like any principal.
  const code = await invite(ds, SECOND_DS, 'Dirigente');
  const other = await browser.newPage({ baseURL: server!.baseURL });
  await other.goto('/attiva');
  await submitActivationCode(other, code);
  await other.getByLabel('Username', { exact: true }).fill(SECOND_DS.username);
  await finishActivation(other, SECOND_DS);
  await other.close();

  await reopenStaff(ds);
  await expect(staffRow(ds, SECOND_DS)).toContainText('Attivo');
  await expect(button(staffRow(ds, SECOND_DS), 'Revoca')).toBeVisible();
  for (const principal of [DS, SECOND_DS]) {
    await expect(button(staffRow(ds, principal), FORGOTTEN)).toHaveCount(0);
  }

  const row = staffRow(ds, TEACHER);
  await expect(row).toContainText('Attivo');
  for (const close of ['Annulla', 'Esc']) {
    await button(row, FORGOTTEN).click();
    const dialog = await expectConfirmation(ds, REACTIVATE(TEACHER.fullName));
    if (close === 'Esc') await ds.keyboard.press('Escape');
    else await button(dialog, close).click();
    await expect(dialog).toBeHidden();
  }
  expect(writesTo(/\/reactivation$/)).toEqual([]);
  await expect(row).toContainText('Attivo');
  // The teacher is still at work.
  await teacherFindsStudent();
});

test('the principal reactivates the account and the old credentials stop working (US-38)', async () => {
  const row = staffRow(ds, TEACHER);
  await button(row, FORGOTTEN).click();
  const confirmation = await confirmAction(ds, REACTIVATE(TEACHER.fullName));
  await stepUpIfAsked(
    ds,
    ds
      .getByRole('dialog', { name: 'Codice di attivazione', exact: true })
      .waitFor({ state: 'visible', timeout: 120_000 }),
    DS,
  );
  const replacedCode = await takeActivationCode(ds);
  await expect(confirmation).toBeHidden();

  await expect(row).toContainText(REACTIVATING);
  await expect(row).toContainText('—');
  await expect(button(row, 'Revoca')).toBeVisible();
  for (const name of [FORGOTTEN, 'Consegna le chiavi']) {
    await expect(button(row, name)).toHaveCount(0);
  }

  // Same action as for an invitation: the first code is replaced.
  await button(row, 'Nuovo codice').click();
  await confirmAction(ds, CONFIRM.newCode(TEACHER.fullName));
  activationCode = await takeActivationCode(ds);
  expect(activationCode).not.toBe(replacedCode);
  await expect(row).toContainText(REACTIVATING);

  // The open session is over, and the right credentials are like those of a stranger.
  await teacher.goto('/dashboard');
  await submitLoginAs(teacher, TEACHER);
  await expectLoginRefused(teacher);

  await teacher.getByRole('link', { name: 'Ho un codice di attivazione', exact: true }).click();
  await submitActivationCode(teacher, replacedCode);
  await expect(alert(teacher, 'Codice non valido o scaduto')).toBeVisible();
});

test('the grant stays, without its key, through a rotation (US-38)', async () => {
  await expectGrant(ds, INITIATIVE, TEACHER, PERIOD, KEY_MISSING);
  await openSection(ds, 'Utenti');
  await openCard(ds, TEACHER.fullName);
  await expect(cardRow(ds, INITIATIVE)).toContainText(
    new RegExp(`${itDate(PERIOD[0])}\\s*${itDate(PERIOD[1])}\\s*${KEY_MISSING}`),
  );

  await openSection(ds, KEYS_PAGE);
  const { dialog, confirm } = await openKeyChange(ds, INITIATIVE, DS);
  const rotated = answerTo(ds, 'POST', INITIATIVE_ROTATE);
  await confirm.click();
  expect((await stepUpIfAsked(ds, rotated, DS)).status()).toBe(200);
  await button(await previousBackupsQuestion(ds), 'Conserva i backup').click();
  await expect(dialog).toBeHidden();
  await expectGrant(ds, INITIATIVE, TEACHER, PERIOD, KEY_MISSING);
});

test('the teacher activates again with the same user name and waits for the keys (US-38)', async () => {
  await submitActivationCode(teacher, activationCode);
  await expectFixedUsername(teacher, TEACHER.username);
  await expect(teacher.locator('body')).toContainText(/Moretti\s+Paola|Paola\s+Moretti/);
  TEACHER.setPassword('Ombrello giallo vicino a 2 fontane');
  fingerprint = await finishActivation(teacher, TEACHER);

  await submitLoginAs(teacher, TEACHER);
  await expect(teacher).toHaveURL(/\/attesa-chiavi/);
  await expect(h1(teacher, 'In attesa delle chiavi')).toBeVisible();
  expect(
    await readFingerprint(teacher.getByLabel('Impronta della tua chiave', { exact: true })),
  ).toBe(fingerprint);

  // The account page can be reached without the keys.
  await teacher.getByRole('link', { name: ACCOUNT_PAGE, exact: true }).click();
  await expectAccountPage(teacher, TEACHER);
  await expect(accountForm(teacher).current).toBeVisible();
  await teacher.goBack();
  await expect(h1(teacher, 'In attesa delle chiavi')).toBeVisible();
});

test('delivering the keys gives back the initiative too (US-38)', async () => {
  await reopenStaff(ds);
  const row = staffRow(ds, TEACHER);
  await expect(row).toContainText('Attivo');
  await expect(row).toContainText('Da consegnare');
  await button(row, 'Consegna le chiavi').click();
  const dialog = ds.getByRole('dialog', {
    name: `Consegna le chiavi a ${TEACHER.fullName}`,
    exact: true,
  });
  expect(await readFingerprint(dialog.getByLabel('Impronta della chiave', { exact: true }))).toBe(
    fingerprint,
  );
  await dialog
    .getByRole('checkbox', {
      name: "L'impronta è uguale a quella mostrata al docente",
      exact: true,
    })
    .check();
  const writesBefore = dsWrites.length;
  const delivered = answerTo(ds, 'PUT', /^\/api\/v1\/users\/[^/]+\/keys$/);
  await button(dialog, 'Consegna').click();
  const response = await stepUpIfAsked(ds, delivered, DS);
  expect(response.status()).toBe(204);
  const sent = JSON.parse(response.request().postData() ?? '{}') as { initiatives?: unknown[] };
  expect(sent.initiatives).toHaveLength(1);

  const outcome = ds.getByRole('status').filter({ hasText: 'Chiavi consegnate.' });
  await expect(outcome).toBeVisible();
  await expect(outcome).not.toContainText('non hai la chiave');
  await expect(dialog).toBeHidden();
  await expect(row).toContainText('Consegnato');
  // Nobody created or changed the grant.
  expect(dsWrites.slice(writesBefore).filter((write) => write.includes('/grants'))).toEqual([]);
  await expectGrant(ds, INITIATIVE, TEACHER, PERIOD, 'Attiva');
});

test('the teacher reads the pseudonyms of the initiative again (US-38)', async () => {
  await button(teacher, 'Controlla di nuovo').click();
  await expect(teacher).toHaveURL(/\/dashboard/);
  await expectShell(teacher);
  await openSection(teacher, 'Iniziative IA');
  await expect(teacher.getByRole('link', { name: INITIATIVE, exact: true })).toBeVisible();
  await teacherFindsStudent();
});
