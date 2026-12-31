import { expect, test, type BrowserContext, type Locator, type Page } from '@playwright/test';
import { PRINCIPAL, expectShell, loginAsPrincipal, unlock } from './helpers/app';
import {
  NO_CREDENTIALS,
  NO_GRANTS,
  cardRow,
  cardTable,
  expectCardInitiatives,
  openCard,
  openStudent,
  withUnknownId,
} from './helpers/cards';
import { CONFIRM, confirmAction } from './helpers/confirmations';
import {
  expectDateValue,
  expectDigitsBold,
  fillDate,
  itDate,
  schoolYearEndYear,
  stepUpIfAsked,
  todayRome,
} from './helpers/initiatives';
import { expectRequiredFields } from './helpers/required';
import { SECOND_FACTOR } from './helpers/recovery';
import { expectTab, initiativeTabs, openTab } from './helpers/tabs';
import {
  LOOKUP_PAGE,
  NO_MATCH,
  StaffAccount,
  confirmRetrieval,
  createInitiative,
  credentialRow,
  expectReasonOptions,
  fillPseudonymLookup,
  fingerprintOf,
  generateCredentials,
  openInitiative,
  openRetrieval,
  openSection,
  readFingerprint,
  readPseudonym,
  reasonSelect,
  resultRegion,
  retrieveButton,
  retrievePseudonym,
  search,
  searchButton,
  submitLoginAs,
  takeActivationCode,
} from './helpers/teachers';

/**
 * Teachers, grants, the pages of a teacher and a student, and lookup (US-04…08, US-26, US-27) — docs/specs/fetta-3.md §6.
 * Runs after 04-initiatives, which leaves the seven students of 03-students
 * (Rossi Maria is in 4D) and two initiatives. This file creates its own
 * initiatives, so the state of those two does not matter.
 *
 * Two pages live through the serial tests: `ds` (the principal) and `teacher`,
 * in a separate browser context. Keys are in memory, so moving around uses the
 * navigation; a `goto` is a reload and needs an unlock. All data is synthetic.
 */
test.describe.configure({ mode: 'serial' });

const TEACHER = new StaffAccount(
  'Moretti',
  'Paola',
  'p.moretti',
  'Lampada verde sopra 3 tavoli tondi',
);
const PRINCIPAL_NAME = `${PRINCIPAL.lastName} ${PRINCIPAL.firstName}`;
const YEAR_END = `${schoolYearEndYear()}-08-31`;
const AFTER_YEAR_END = `${schoolYearEndYear()}-09-01`;
/** Same prefix and format: a pseudonym of OTHER is well formed for GRANTED too. */
const PREFIX = 'tut-';
const GRANTED = 'Tutor di scienze';
const OTHER = 'Tutor di inglese';
const INITIATIVES_OF_04 = [
  'Laboratorio di scrittura con IA',
  'Assistente di matematica',
  'Officina di scrittura creativa e di traduzione assistita per le classi prime',
];
const STUDENTS = [
  'Rossi Maria',
  'Bianchi Luca',
  'Èrcoli Giulia',
  'Verdi Anna',
  'Sintetico Primo',
  'Sintetico Secondo',
  'Fittizio Terzo',
];

let ds: Page;
let teacherContext: BrowserContext;
let teacher: Page;

let replacedCode = '';
let activationCode = '';
let teacherFingerprint = '';
/** Latest public keys in the principal's `GET /users`, by username. */
const publicKeys = new Map<string, string>();
/** Bodies of the teacher's lookup requests. */
const lookupBodies: string[] = [];
/** Path of the teacher's page, seen by the principal. */
let teacherPath = '';
let rossiPseudonym = '';
let otherPseudonym = '';

test.beforeAll(async ({ browser }) => {
  ds = await browser.newPage();
  ds.on('response', async (res) => {
    if (res.request().method() !== 'GET' || new URL(res.url()).pathname !== '/api/v1/users') return;
    const body = (await res.json().catch(() => null)) as {
      items?: { username: string | null; public_key: string | null }[];
    } | null;
    for (const u of body?.items ?? []) {
      if (u.username && u.public_key) publicKeys.set(u.username, u.public_key);
    }
  });
  teacherContext = await browser.newContext();
  teacher = await teacherContext.newPage();
  teacher.on('request', (req) => {
    if (req.method() === 'POST' && new URL(req.url()).pathname === '/api/v1/consultations') {
      lookupBodies.push(req.postData() ?? '');
    }
  });
  await loginAsPrincipal(ds);
});

test.afterAll(async () => {
  await ds?.close();
  await teacherContext?.close();
});

// ---------- locators and small helpers ----------

const h1 = (p: Page, name: string) => p.getByRole('heading', { level: 1, name, exact: true });
const button = (scope: Page | Locator, name: string) =>
  scope.getByRole('button', { name, exact: true });
const status = (p: Page, text: string) => p.getByRole('status').filter({ hasText: text });
const navLink = (p: Page, name: string) =>
  p.getByRole('navigation', { name: 'Sezioni' }).getByRole('link', { name, exact: true });

const tableWith = (column: string) =>
  ds
    .getByRole('table')
    .filter({ has: ds.getByRole('columnheader', { name: column, exact: true }) });
const teacherRow = (name: string) =>
  tableWith('Accesso ai dati').getByRole('row').filter({ hasText: name });
const grantRow = (name: string) => tableWith('Dal').getByRole('row').filter({ hasText: name });

/** Opens «Utenti», leaving it first so that the list is loaded again. */
async function openTeachers(): Promise<void> {
  await navLink(ds, 'Dashboard').click();
  await expect(ds).toHaveURL(/\/dashboard/);
  await openSection(ds, 'Utenti');
}

/** The open «Codice di attivazione» dialog says who the code is for and what to do next, in order. */
async function expectActivationSteps(name: string): Promise<void> {
  const dialog = ds.getByRole('dialog', { name: 'Codice di attivazione', exact: true });
  await expect(dialog).toContainText(`Per ${name}`);
  await expect(
    dialog.getByRole('heading', { level: 3, name: 'Che cosa fare adesso', exact: true }),
  ).toBeVisible();
  await expect(dialog.locator('ol').getByRole('listitem')).toHaveText([
    `Consegna il codice di persona a ${name}, su un foglio. Non inviarlo per email o in chat.`,
    `${name} apre Scrinium, sceglie «Ho un codice di attivazione» nella pagina di accesso e segue i passi.`,
    "Alla fine ti comunica l'impronta della sua chiave. Premi «Consegna le chiavi» in questa pagina e confrontala: fino ad allora non vede i dati.",
  ]);
}

/** «Copia il codice» in the open dialog: success, then failure. The system clipboard is left alone. */
async function expectCopyCode(): Promise<void> {
  type FakeWindow = Window & { copiedTexts?: string[]; copyFails?: boolean };
  const dialog = ds.getByRole('dialog', { name: 'Codice di attivazione', exact: true });
  const shown = (
    await dialog.getByLabel('Codice di attivazione', { exact: true }).innerText()
  ).trim();
  expect(shown, 'groups of 4 with dashes').toMatch(/^[0-9A-Z]{4}(-[0-9A-Z]{1,4})+$/i);
  const copied = dialog.getByRole('status').filter({ hasText: 'Codice copiato.' });
  const failed = dialog.getByRole('alert').filter({
    hasText: 'Non è stato possibile copiare il codice: scrivilo a mano.',
  });

  await ds.evaluate(() => {
    const win = window as FakeWindow;
    win.copiedTexts = [];
    // An own property hides the browser's method; deleting it brings that back.
    Object.defineProperty(navigator.clipboard, 'writeText', {
      configurable: true,
      value: async (text: string) => {
        if (win.copyFails) throw new DOMException('Synthetic refusal', 'NotAllowedError');
        win.copiedTexts?.push(text);
      },
    });
  });
  try {
    await button(dialog, 'Copia il codice').click();
    await expect(copied).toBeVisible();
    await expect(failed).toHaveCount(0);
    expect(await ds.evaluate(() => (window as FakeWindow).copiedTexts)).toEqual([shown]);

    await ds.evaluate(() => {
      (window as FakeWindow).copyFails = true;
    });
    await button(dialog, 'Copia il codice').click();
    await expect(failed).toBeVisible();
    await expect(copied).toHaveCount(0);
  } finally {
    await ds.evaluate(() => {
      const win = window as FakeWindow;
      Reflect.deleteProperty(navigator.clipboard, 'writeText');
      delete win.copiedTexts;
      delete win.copyFails;
    });
  }
}

/** Tomorrow in Europe/Rome as YYYY-MM-DD. */
function tomorrow(): string {
  const day = new Date(`${todayRome()}T00:00:00Z`);
  day.setUTCDate(day.getUTCDate() + 1);
  return day.toISOString().slice(0, 10);
}

/** Opens the page of the teacher (or of the principal) from «Utenti». */
async function openTeacher(name: string): Promise<string> {
  await openTeachers();
  return openCard(ds, name);
}

/** Reloads the teacher's page at `path` and unlocks the keys. */
async function teacherReloads(path: string): Promise<void> {
  await teacher.goto(path);
  await unlock(teacher, TEACHER.password);
}

/** Dates and state of the grant for GRANTED on the teacher's page; the initiative is active. */
async function expectGrantOnCard(from: string, to: string, state: string): Promise<void> {
  await expect(cardRow(ds, GRANTED)).toContainText(
    new RegExp(`Attiva\\s*${itDate(from)}\\s*${itDate(to)}\\s*${state}`),
  );
}

/** Confirms a revocation dialog and waits for the server to accept it. */
async function confirmRevocation(dialog: Locator, path: RegExp, reason: string): Promise<void> {
  await expect(dialog).toBeVisible();
  const field = dialog.getByLabel('Motivo della revoca', { exact: true });
  await expectRequiredFields(dialog, ['Motivo della revoca']);
  await button(dialog, 'Revoca').click();
  await expect(field).toHaveAttribute('aria-invalid', 'true');
  await field.fill(reason);
  const revoked = ds.waitForResponse(
    (r) =>
      r.request().method() === 'POST' && path.test(new URL(r.url()).pathname) && r.status() !== 401, // step-up asked: the request is repeated
    { timeout: 120_000 },
  );
  await button(dialog, 'Revoca').click();
  expect((await stepUpIfAsked(ds, revoked)).status()).toBe(204);
  await expect(dialog).toBeHidden();
}

// ---------- invitation, activation, keys ----------

test('the principal invites a teacher and gets a one-time code (US-04)', async () => {
  await openSection(ds, 'Utenti');
  await expect(ds).toHaveURL(/\/utenti$/);
  await expect(h1(ds, 'Utenti')).toBeVisible();
  await expect(ds).toHaveTitle('Utenti · Scrinium');
  for (const col of ['Cognome e nome', 'Ruolo', 'Stato', 'Accesso ai dati', 'Azioni']) {
    await expect(ds.getByRole('columnheader', { name: col, exact: true })).toBeVisible();
  }
  // The principal's own row: active, with the keys, and no actions.
  const own = teacherRow(PRINCIPAL_NAME);
  await expect(own).toContainText('Attivo');
  await expect(own).toContainText('Consegnato');
  await expect(own.getByRole('button')).toHaveCount(0);

  await button(ds, 'Invita un utente').click();
  const dialog = ds.getByRole('dialog', { name: 'Invita un utente', exact: true });
  await expect(dialog).toBeVisible();
  const role = dialog.getByRole('combobox', { name: 'Ruolo', exact: true });
  for (const label of ['Docente', 'Dirigente']) {
    await expect(role.locator('option').filter({ hasText: label })).toHaveCount(1);
  }
  await expect(button(dialog, 'Annulla')).toBeVisible();
  await expectRequiredFields(dialog, ['Cognome', 'Nome'], ['Ruolo']);
  await expect(dialog).toContainText("Dopo l'invito vedrai un codice da consegnare di persona.");
  await dialog.getByLabel('Cognome', { exact: true }).fill(TEACHER.lastName);
  await dialog.getByLabel('Nome', { exact: true }).fill(TEACHER.firstName);
  await role.selectOption({ label: 'Docente' });
  await button(dialog, 'Invita').click();
  await expectActivationSteps(TEACHER.fullName);
  replacedCode = await takeActivationCode(ds);

  const row = teacherRow(TEACHER.fullName);
  await expect(row).toHaveCount(1);
  await expect(row).toContainText('Docente');
  await expect(row).toContainText('Invitato');
  await expect(row).toContainText('—');
  await expect(button(row, 'Consegna le chiavi')).toHaveCount(0);
  await expect(button(row, 'Revoca')).toBeVisible();
});

test('a new code replaces the first one (US-04)', async () => {
  await button(teacherRow(TEACHER.fullName), 'Nuovo codice').click();
  const confirmation = await confirmAction(ds, CONFIRM.newCode(TEACHER.fullName));
  await expectActivationSteps(TEACHER.fullName);
  await expectCopyCode();
  activationCode = await takeActivationCode(ds);
  await expect(confirmation).toBeHidden();
  expect(activationCode).not.toBe(replacedCode);
  await expect(teacherRow(TEACHER.fullName)).toContainText('Invitato');
});

test('the teacher activates the account at /attiva (US-05)', async () => {
  await teacher.goto('/');
  await expect(teacher).toHaveURL(/\/login\?auth_request=/);
  await teacher.getByRole('link', { name: 'Ho un codice di attivazione', exact: true }).click();
  await expect(teacher).toHaveURL(/\/attiva/);

  // Step 1: the replaced code is refused, the new one works in lowercase and in groups.
  await expect(h1(teacher, 'Attiva il tuo account')).toBeVisible();
  const code = teacher.getByLabel('Codice di attivazione', { exact: true });
  await code.fill(replacedCode);
  await button(teacher, 'Avanti').click();
  await expect(teacher.getByRole('alert')).toContainText(
    'Codice non valido o scaduto: chiedine uno nuovo al dirigente.',
  );
  await expect(h1(teacher, 'Attiva il tuo account')).toBeVisible();
  await code.fill(
    ` ${activationCode
      .toLowerCase()
      .match(/.{1,4}/g)!
      .join('- ')} `,
  );
  await button(teacher, 'Avanti').click();

  // Step 2: the name comes from the invitation and cannot be changed.
  await expect(h1(teacher, 'Il tuo account')).toBeVisible();
  await expect(teacher.getByText(/Moretti\s+Paola|Paola\s+Moretti/).first()).toBeVisible();
  await expect(teacher.getByRole('textbox', { name: 'Cognome', exact: true })).toHaveCount(0);
  await teacher.getByLabel('Username', { exact: true }).fill(TEACHER.username);
  // The rules of the first run, checked one by one in 01-first-run.
  await teacher.getByLabel('Password', { exact: true }).fill('lampada verde sopra il tavolo');
  await teacher
    .getByLabel('Ripeti la password', { exact: true })
    .fill('lampada verde sopra il tavolo');
  await expect(teacher.getByText('Manca una maiuscola e un numero', { exact: true })).toBeVisible();
  await expect(button(teacher, 'Avanti')).toBeDisabled();
  await teacher.getByLabel('Password', { exact: true }).fill(TEACHER.password);
  await expect(teacher.getByText('Robusta', { exact: true })).toBeVisible();
  await teacher.getByLabel('Ripeti la password', { exact: true }).fill(TEACHER.password);
  await button(teacher, 'Avanti').click();

  // Step 3: second factor.
  await expect(h1(teacher, SECOND_FACTOR)).toBeVisible();
  const secretEl = teacher.getByLabel('Chiave segreta TOTP', { exact: true });
  await expect(secretEl).toHaveText(/[A-Z2-7]{4}/i);
  const secret = (await secretEl.innerText()).replace(/[\s-]/g, '').toUpperCase();
  expect(secret).toMatch(/^[A-Z2-7]{16,}=*$/);
  TEACHER.setTotpSecret(secret);
  await teacher.getByLabel('Codice a 6 cifre', { exact: true }).fill(await TEACHER.nextCode());
  await button(teacher, 'Attiva').click();

  // Step 4: the fingerprint to tell the principal.
  await expect(h1(teacher, 'Account attivato')).toBeVisible();
  teacherFingerprint = await readFingerprint(
    teacher.getByLabel('Impronta della tua chiave', { exact: true }),
  );
  await expect(
    teacher.getByText(
      'Comunica questa impronta al dirigente: la confronterà prima di darti accesso ai dati.',
    ),
  ).toBeVisible();
  await button(teacher, 'Accedi').click();
  await expect(teacher).toHaveURL(/\/login\?auth_request=/);
});

test('without keys every page leads to /attesa-chiavi (US-05, US-06)', async () => {
  await submitLoginAs(teacher, TEACHER);
  await expect(teacher).toHaveURL(/\/attesa-chiavi/);
  await expect(h1(teacher, 'In attesa delle chiavi')).toBeVisible();
  const shown = teacher.getByLabel('Impronta della tua chiave', { exact: true });
  expect(await readFingerprint(shown)).toBe(teacherFingerprint);
  await expect(button(teacher, 'Esci e richiudi le chiavi')).toBeVisible();

  await button(teacher, 'Controlla di nuovo').click();
  await expect(status(teacher, 'Le chiavi non sono ancora arrivate.')).toBeVisible();
  await expect(teacher).toHaveURL(/\/attesa-chiavi/);

  await teacherReloads('/studenti');
  await expect(teacher).toHaveURL(/\/attesa-chiavi/);
  await expect(h1(teacher, 'In attesa delle chiavi')).toBeVisible();
});

test('no teacher can be enabled before the keys are delivered (US-07)', async () => {
  await createInitiative(ds, OTHER, PREFIX);
  await createInitiative(ds, GRANTED, PREFIX);

  await openTab(ds, 'Docenti');
  await expect(
    ds.getByRole('heading', { level: 2, name: 'Docenti abilitati', exact: true }),
  ).toBeVisible();
  for (const col of ['Cognome e nome', 'Dal', 'Al', 'Stato', 'Azioni']) {
    await expect(
      tableWith('Dal').getByRole('columnheader', { name: col, exact: true }),
    ).toBeVisible();
  }
  // The principal who manages the initiative: no dates, no actions.
  const own = grantRow(PRINCIPAL_NAME);
  await expect(own).toContainText('—');
  await expect(own.getByRole('button')).toHaveCount(0);
  await expect(button(ds, 'Ho riesaminato le abilitazioni')).toHaveCount(0);

  await button(ds, 'Abilita un docente').click();
  await expect(
    ds.getByText('Nessun docente disponibile: consegna prima le chiavi dalla pagina Utenti.'),
  ).toBeVisible();
  const dialog = ds.getByRole('dialog', { name: 'Abilita un docente', exact: true });
  await button(dialog, 'Annulla').click();
  await expect(dialog).toBeHidden();
});

test('the principal compares the fingerprint and delivers the keys (US-06)', async () => {
  await openTeachers();
  const row = teacherRow(TEACHER.fullName);
  await expect(row).toContainText('Attivo');
  await expect(row).toContainText('Da consegnare');
  await expect(button(row, 'Nuovo codice')).toHaveCount(0);

  await button(row, 'Consegna le chiavi').click();
  const dialog = ds.getByRole('dialog', {
    name: `Consegna le chiavi a ${TEACHER.fullName}`,
    exact: true,
  });
  await expect(dialog).toBeVisible();
  // Same fingerprint on both sides, and the one §5.1 defines for the registered key.
  const shown = dialog.getByLabel('Impronta della chiave', { exact: true });
  expect(await readFingerprint(shown)).toBe(teacherFingerprint);
  await expect.poll(() => publicKeys.has(TEACHER.username)).toBe(true);
  expect(fingerprintOf(publicKeys.get(TEACHER.username)!)).toBe(teacherFingerprint);

  const deliver = button(dialog, 'Consegna');
  const same = dialog.getByRole('checkbox', {
    name: "L'impronta è uguale a quella mostrata al docente",
    exact: true,
  });
  await expect(same).not.toBeChecked();
  await expect(deliver).toBeDisabled();
  await same.check();
  await expect(deliver).toBeEnabled();
  await same.uncheck();
  await expect(deliver).toBeDisabled();
  await same.check();
  await deliver.click();

  await expect(status(ds, 'Chiavi consegnate.')).toBeVisible();
  await expect(dialog).toBeHidden();
  await expect(row).toContainText('Consegnato');
  await expect(button(row, 'Consegna le chiavi')).toHaveCount(0);
});

test('the page of a teacher: role, status and grants (US-07)', async () => {
  // Unknown id: a reload, so the keys are unlocked again.
  teacherPath = await openTeacher(TEACHER.fullName);
  expect(teacherPath).toMatch(/^\/utenti\/[^/]+$/);
  await ds.goto(withUnknownId(teacherPath));
  await unlock(ds);
  await expect(ds.getByRole('alert').filter({ hasText: 'Utente non trovato.' })).toBeVisible();

  // No grants yet.
  await openTeacher(TEACHER.fullName);
  await expect(ds.locator('body')).toContainText(/Docente\s*·\s*Attivo/);
  await expect(
    ds.getByRole('heading', { level: 2, name: 'Abilitazioni', exact: true }),
  ).toBeVisible();
  await expect(ds.getByText(NO_GRANTS, { exact: true })).toBeVisible();
  await ds.getByRole('link', { name: 'Torna agli utenti', exact: true }).click();
  await expect(ds).toHaveURL(/\/utenti$/);
  await expect(h1(ds, 'Utenti')).toBeVisible();

  // The principal: every initiative of the year by name, without dates; read only.
  await openCard(ds, PRINCIPAL_NAME);
  for (const col of ['Iniziativa', 'Stato iniziativa', 'Dal', 'Al', 'Stato']) {
    await expect(cardTable(ds).getByRole('columnheader', { name: col, exact: true })).toBeVisible();
  }
  await expectCardInitiatives(ds, [
    'Assistente di matematica',
    'Laboratorio di scrittura con IA',
    'Officina di scrittura creativa e di traduzione assistita per le classi prime',
    OTHER,
    GRANTED,
  ]);
  await expect(cardRow(ds, GRANTED)).toContainText(/Attiva\s*—\s*—\s*Attiva/);
  await expect(cardTable(ds).getByRole('button')).toHaveCount(0);
});

test('the teacher gets in: students yes, teachers and initiatives no (US-06)', async () => {
  await button(teacher, 'Controlla di nuovo').click();
  await expect(teacher).toHaveURL(/\/dashboard/);
  await expectShell(teacher);
  await expect(teacher.getByText(`${TEACHER.fullName} · Docente`, { exact: true })).toBeVisible();
  await expect(navLink(teacher, 'Iniziative IA')).toBeVisible();
  await expect(navLink(teacher, LOOKUP_PAGE)).toBeVisible();
  await expect(navLink(teacher, 'Utenti')).toHaveCount(0);

  await openSection(teacher, 'Studenti e classi');
  await expect(
    teacher.getByRole('heading', { level: 2, name: 'Tutti gli studenti · 7', exact: true }),
  ).toBeVisible();
  for (const s of STUDENTS) {
    await expect(teacher.getByRole('row').filter({ hasText: s })).toHaveCount(1);
  }

  await openSection(teacher, 'Iniziative IA');
  await expect(teacher.getByText('Non sei abilitato a nessuna iniziativa.')).toBeVisible();
  await expect(button(teacher, 'Nuova iniziativa')).toHaveCount(0);

  // Pages of the principal only.
  for (const path of ['/utenti', teacherPath]) {
    await teacherReloads(path);
    await expect(teacher).toHaveURL(/\/dashboard/);
  }
  await teacherReloads('/iniziative/nuova');
  await expect(teacher).toHaveURL(/\/iniziative$/);
});

// ---------- grant ----------

test('the principal enables the teacher for a period (US-07)', async () => {
  await openInitiative(ds, GRANTED);
  await openTab(ds, 'Docenti');
  await button(ds, 'Abilita un docente').click();
  const dialog = ds.getByRole('dialog', { name: 'Abilita un docente', exact: true });
  await expect(dialog).toBeVisible();
  const from = dialog.getByLabel('Dal', { exact: true });
  const to = dialog.getByLabel('Al', { exact: true });
  await expectRequiredFields(dialog, ['Docente', 'Dal', 'Al']);
  await expectDateValue(from, todayRome());
  await expectDateValue(to, YEAR_END);
  await dialog
    .getByRole('combobox', { name: 'Docente', exact: true })
    .selectOption({ label: TEACHER.fullName });

  // Not beyond the expiry of the initiative.
  await fillDate(to, AFTER_YEAR_END);
  await button(dialog, 'Abilita').click();
  await expect(to).toHaveAttribute('aria-invalid', 'true');
  await expect(dialog).toBeVisible();

  await fillDate(to, YEAR_END);
  await button(dialog, 'Abilita').click();
  await expect(dialog).toBeHidden();
  const row = grantRow(TEACHER.fullName);
  await expect(row).toHaveCount(1);
  await expect(row).toContainText(itDate(todayRome()));
  await expect(row).toContainText(itDate(YEAR_END));
  await expect(row).toContainText('Attiva');

  // The same period on the teacher's page, whose link leads back here.
  await openTeacher(TEACHER.fullName);
  await expectCardInitiatives(ds, [GRANTED]);
  await expectGrantOnCard(todayRome(), YEAR_END, 'Attiva');
  await expect(cardTable(ds).getByRole('button')).toHaveCount(0);
  await cardRow(ds, GRANTED).getByRole('link', { name: GRANTED, exact: true }).click();
  await expect(ds).toHaveURL(/\/iniziative\/[^/]+$/);
  await expect(h1(ds, GRANTED)).toBeVisible();
});

test('the teacher works on the credentials of that initiative only (US-07, US-20, US-23)', async () => {
  // The new initiative key arrives with the next unlock.
  await teacherReloads('/iniziative');
  await expect(teacher.getByRole('link', { name: GRANTED, exact: true })).toBeVisible();
  for (const name of [OTHER, ...INITIATIVES_OF_04]) {
    await expect(teacher.getByRole('link', { name, exact: true })).toHaveCount(0);
  }
  await expect(button(teacher, 'Nuova iniziativa')).toHaveCount(0);

  await openInitiative(teacher, GRANTED);
  await expect(credentialRow(teacher, 'Rossi Maria')).toContainText('Nessuna');
  for (const name of ['Modifica', 'Sospendi', 'Riattiva', 'Abilita un docente']) {
    await expect(button(teacher, name)).toHaveCount(0);
  }
  // Only the students, without tabs, whatever the address says.
  const expectNoTabs = async () => {
    await expect(
      teacher.getByRole('heading', { level: 2, name: 'Studenti e credenziali', exact: true }),
    ).toBeVisible();
    await expect(initiativeTabs(teacher)).toHaveCount(0);
    await expect(teacher.getByRole('tab')).toHaveCount(0);
    for (const name of [
      'Docenti abilitati',
      'Verbale di autorizzazione',
      "Fascicolo dell'iniziativa",
    ]) {
      await expect(teacher.getByRole('heading', { name })).toHaveCount(0);
    }
  };
  await expectNoTabs();
  await teacherReloads(`${new URL(teacher.url()).pathname}?scheda=docenti`);
  await expect(h1(teacher, GRANTED)).toBeVisible();
  await expectNoTabs();

  await generateCredentials(teacher, ['Rossi Maria', 'Verdi Anna']);

  await button(credentialRow(teacher, 'Verdi Anna'), 'Nuova password').click();
  await confirmAction(teacher, CONFIRM.newPassword('Verdi Anna'));
  const dialog = teacher.getByRole('dialog', { name: 'Nuova password', exact: true });
  await stepUpIfAsked(teacher, dialog.waitFor({ state: 'visible', timeout: 120_000 }), TEACHER);
  await expect(dialog).toContainText('Verdi Anna');
  await button(dialog, 'Chiudi').click();
  await expect(dialog).toBeHidden();
});

// ---------- lookup ----------

test('the principal retrieves a pseudonym the teacher cannot use (US-27)', async () => {
  await openInitiative(ds, OTHER);
  await generateCredentials(ds, ['Verdi Anna']);
  await openStudent(ds, 'Verdi Anna');
  // Every initiative of the year where the student has a credential, whoever made it.
  await expectCardInitiatives(ds, ['Assistente di matematica', OTHER, GRANTED]);
  await retrievePseudonym(ds, OTHER, 200);
  await expect(resultRegion(ds)).toContainText('Verdi Anna');
  otherPseudonym = await readPseudonym(ds, PREFIX);
});

test("the teacher's view of a student: only the granted initiatives (US-27)", async () => {
  // Bianchi has a credential only in an initiative of 04.
  await openStudent(teacher, 'Bianchi Luca');
  await expect(teacher.getByText(NO_CREDENTIALS, { exact: true })).toBeVisible();
  await expect(retrieveButton(teacher)).toHaveCount(0);

  await teacher.getByRole('link', { name: 'Torna agli studenti', exact: true }).click();
  await expect(teacher).toHaveURL(/\/studenti$/);
  await openCard(teacher, 'Rossi Maria');
  await expect(teacher.locator('body')).toContainText('4D');
  await expect(
    teacher.getByRole('heading', { level: 2, name: 'Iniziative IA', exact: true }),
  ).toBeVisible();
  await expect(
    teacher.getByText('Ogni recupero di uno pseudonimo viene registrato.'),
  ).toBeVisible();
  await expectCardInitiatives(teacher, [GRANTED]);
  await expect(cardRow(teacher, GRANTED)).toContainText(/Attiva\s*Attiva/);
  for (const name of [OTHER, ...INITIATIVES_OF_04]) {
    await expect(teacher.locator('body')).not.toContainText(name);
  }

  await cardRow(teacher, GRANTED).getByRole('link', { name: GRANTED, exact: true }).click();
  await expect(teacher).toHaveURL(/\/iniziative\/[^/]+$/);
  await expect(h1(teacher, GRANTED)).toBeVisible();
});

test('from the student to the pseudonym, with a reason (US-27)', async () => {
  await openStudent(teacher, 'Rossi Maria');

  // «Annulla» and a missing reason: no request.
  let dialog = await openRetrieval(teacher, GRANTED);
  await expectReasonOptions(dialog);
  await button(dialog, 'Annulla').click();
  await expect(dialog).toBeHidden();
  dialog = await openRetrieval(teacher, GRANTED);
  await button(dialog, 'Mostra').click();
  await expect(dialog.getByText('Scegli una causale', { exact: true })).toBeVisible();
  await expect(dialog).toBeVisible();
  expect(lookupBodies).toHaveLength(0);

  await reasonSelect(dialog).selectOption({ label: 'Supporto didattico' });
  await dialog.getByLabel('Nota (facoltativa)', { exact: true }).fill('Verifica di prova');
  await confirmRetrieval(teacher, dialog, 200, TEACHER);
  expect(lookupBodies).toHaveLength(1);
  const sent = lookupBodies[0]!;
  expect(JSON.parse(sent)).toMatchObject({
    kind: 'student',
    reason: 'teaching_support',
    note: 'Verifica di prova',
  });

  const result = resultRegion(teacher);
  rossiPseudonym = await readPseudonym(teacher, PREFIX);
  for (const secret of ['Rossi', 'Maria', rossiPseudonym.slice(PREFIX.length)]) {
    expect(sent).not.toContain(secret);
  }
  for (const text of [
    'Studente',
    'Rossi Maria',
    'Classe',
    '4D',
    'Iniziativa',
    GRANTED,
    'Nome utente IA',
    'Stato della credenziale',
    'Attiva',
  ]) {
    await expect(result).toContainText(text);
  }
  await expect(result).toContainText(/Sparisce tra (2:00|1:[0-5]\d)/);
  const value = result.getByText(rossiPseudonym, { exact: true });
  await expectDigitsBold(value);
  await expect(value).toHaveCSS('user-select', 'none');

  await button(result, 'Nascondi subito').click();
  await expect(result).toHaveCount(0);
  await expect(teacher.locator('body')).not.toContainText(rossiPseudonym);
});

test('the retrieved pseudonym goes away with a new dialog or page (US-27)', async () => {
  await retrievePseudonym(teacher, GRANTED, 200, TEACHER);
  expect(await readPseudonym(teacher, PREFIX)).toBe(rossiPseudonym);
  const dialog = await openRetrieval(teacher, GRANTED);
  await expect(teacher.locator('body')).not.toContainText(rossiPseudonym);
  await button(dialog, 'Annulla').click();
  await expect(dialog).toBeHidden();
  await expect(resultRegion(teacher)).toHaveCount(0);

  await retrievePseudonym(teacher, GRANTED, 200, TEACHER);
  await expect(resultRegion(teacher)).toBeVisible();
  await openStudent(teacher, 'Rossi Maria');
  await expect(cardRow(teacher, GRANTED)).toBeVisible();
  await expect(resultRegion(teacher)).toHaveCount(0);
});

test('from the pseudonym back to the same student (US-26)', async () => {
  await openSection(teacher, LOOKUP_PAGE);
  await expect(teacher).toHaveURL(/\/ricerca$/);
  await expect(teacher).toHaveTitle(/Ricerca pseudonimo/);
  await expect(teacher.getByText('Ogni ricerca viene registrata.')).toBeVisible();
  // Only this direction: no choice, no initiative or student to pick.
  await expect(teacher.getByRole('radio')).toHaveCount(0);
  for (const name of ['Iniziativa', 'Studente']) {
    await expect(teacher.getByRole('combobox', { name, exact: true })).toHaveCount(0);
  }
  await expectReasonOptions(teacher);
  await expectRequiredFields(teacher, ['Nome utente IA', 'Causale'], ['Nota (facoltativa)']);

  await fillPseudonymLookup(teacher, rossiPseudonym);
  await reasonSelect(teacher).selectOption({ label: 'Scegli…' });
  const before = lookupBodies.length;
  await searchButton(teacher).click();
  await expect(teacher.getByText('Scegli una causale', { exact: true })).toBeVisible();
  expect(lookupBodies).toHaveLength(before);

  await reasonSelect(teacher).selectOption({ label: 'Sicurezza' });
  await search(teacher, 200, TEACHER);
  const result = resultRegion(teacher);
  await expect(result).toContainText('Rossi Maria');
  await expect(result).toContainText('4D');
  await expect(result).toContainText(GRANTED);
  expect(await readPseudonym(teacher, PREFIX)).toBe(rossiPseudonym);

  // Only an index leaves the browser: neither the pseudonym nor the name.
  const sent = lookupBodies.at(-1)!;
  expect(JSON.parse(sent)).toMatchObject({ kind: 'pseudonym', reason: 'security' });
  const digits = rossiPseudonym.slice(PREFIX.length);
  for (const secret of [digits, digits.replace(/-/g, ''), 'Rossi', 'Maria']) {
    expect(sent).not.toContain(secret);
  }

  // Leaving the page clears the result.
  await openSection(teacher, 'Studenti e classi');
  await openSection(teacher, LOOKUP_PAGE);
  await expect(resultRegion(teacher)).toHaveCount(0);

  // Copied by hand: no prefix, lowercase, no hyphens.
  await fillPseudonymLookup(teacher, digits.replace(/-/g, '').toLowerCase());
  await search(teacher, 200, TEACHER);
  await expect(resultRegion(teacher)).toContainText('Rossi Maria');
});

test('no match and malformed pseudonyms (US-26)', async () => {
  // A well-formed pseudonym nobody has: the previous result goes away too.
  await fillPseudonymLookup(teacher, `${PREFIX}01234-56789-ABCDE-FGHJK-MNPQRS`);
  await search(teacher, 404, TEACHER);
  await expect(status(teacher, NO_MATCH)).toBeVisible();
  await expect(resultRegion(teacher)).toHaveCount(0);

  // One of an initiative the teacher is not enabled for: exactly the same answer.
  await fillPseudonymLookup(teacher, otherPseudonym);
  await search(teacher, 404, TEACHER);
  await expect(status(teacher, NO_MATCH)).toBeVisible();
  await expect(teacher.locator('body')).not.toContainText(OTHER);

  // Not a pseudonym: nothing is sent.
  const before = lookupBodies.length;
  await fillPseudonymLookup(teacher, 'non-un-nome-utente');
  await searchButton(teacher).click();
  await expect(teacher.getByText('Il nome utente IA non ha un formato valido.')).toBeVisible();
  await expect(resultRegion(teacher)).toHaveCount(0);
  expect(lookupBodies).toHaveLength(before);
});

test('the result disappears after two minutes (US-26, US-27)', async () => {
  // Only this page's clock moves; the server and the TOTP helper keep the real time.
  await teacher.clock.install({ time: new Date() });
  const result = resultRegion(teacher);
  const expectExpiry = async () => {
    await expect(result).toBeVisible();
    await teacher.clock.runFor(60_000);
    await expect(result).toContainText(/Sparisce tra (1:00|0:[0-5]\d)/);
    await teacher.clock.runFor(61_000);
    await expect(result).toHaveCount(0);
  };
  await fillPseudonymLookup(teacher, rossiPseudonym);
  await search(teacher, 200, TEACHER);
  await expectExpiry();

  await openStudent(teacher, 'Rossi Maria');
  await retrievePseudonym(teacher, GRANTED, 200, TEACHER);
  await expectExpiry();
  await expect(teacher.locator('body')).not.toContainText(rossiPseudonym);
});

// ---------- review and revocation ----------

test('the notice of a review to do leads to the «Docenti» tab (US-07)', async () => {
  await openInitiative(ds, GRANTED);
  const id = new URL(ds.url()).pathname.split('/').pop()!;
  // A review is due after 90 days: the server's answer is completed here.
  const isNotices = (url: URL) => url.pathname === '/api/v1/initiatives/notices';
  await ds.route(isNotices, async (route) => {
    const response = await route.fetch();
    const notices = (await response.json()) as Record<string, unknown>;
    const reviews_due = [{ id, name: GRANTED, due_since: todayRome() }];
    await route.fulfill({ response, json: { ...notices, reviews_due } });
  });
  try {
    await navLink(ds, 'Dashboard').click();
    await status(ds, 'Abilitazioni da riesaminare')
      .getByRole('link')
      .filter({ hasText: GRANTED })
      .click();
    await expect(h1(ds, GRANTED)).toBeVisible();
    await expect(ds).toHaveURL(new RegExp(`/iniziative/${id}\\?scheda=docenti$`));
    await expectTab(ds, 'Docenti');
  } finally {
    await ds.unroute(isNotices);
  }
});

test('review the grants and change the period (US-07)', async () => {
  await openInitiative(ds, GRANTED);
  await openTab(ds, 'Docenti');
  await button(ds, 'Ho riesaminato le abilitazioni').click();
  const confirmation = await confirmAction(ds, CONFIRM.review);
  await expect(ds.getByText('Riesame registrato.')).toBeVisible();
  await expect(confirmation).toBeHidden();

  const row = grantRow(TEACHER.fullName);
  /** Changes the period, whose current dates must be `was`. */
  const changePeriod = async (was: [string, string], [from, to]: [string, string]) => {
    await button(row, 'Modifica periodo').click();
    const dialog = ds.getByRole('dialog', { name: 'Modifica periodo', exact: true });
    await expect(dialog).toBeVisible();
    const fromField = dialog.getByLabel('Dal', { exact: true });
    const toField = dialog.getByLabel('Al', { exact: true });
    await expectDateValue(fromField, was[0]);
    await expectDateValue(toField, was[1]);
    await expect(button(dialog, 'Annulla')).toBeVisible();
    await fillDate(fromField, from);
    await fillDate(toField, to);
    await button(dialog, 'Salva').click();
    await expect(dialog).toBeHidden();
  };

  // Not started yet (tomorrow is a valid start on every day but 31/08).
  await changePeriod([todayRome(), YEAR_END], [tomorrow(), YEAR_END]);
  await expect(row).toContainText('Non ancora iniziata');
  // The student's page the teacher has open still offers the pseudonym, but the
  // server refuses (first of the two denied attempts of this file; five lock the account).
  await retrievePseudonym(teacher, GRANTED, 404, TEACHER);
  await expect(status(teacher, NO_MATCH)).toBeVisible();
  await expect(resultRegion(teacher)).toHaveCount(0);

  await openTeacher(TEACHER.fullName);
  await expectGrantOnCard(tomorrow(), YEAR_END, 'Non ancora iniziata');
  await cardRow(ds, GRANTED).getByRole('link', { name: GRANTED, exact: true }).click();
  await openTab(ds, 'Docenti');

  // Up to today included: always a valid date, and the grant is active again.
  await changePeriod([tomorrow(), YEAR_END], [todayRome(), todayRome()]);
  await expect(row.getByText(itDate(todayRome()), { exact: true })).toHaveCount(2);
  await expect(row).toContainText('Attiva');
  // /ricerca loads the initiatives when it opens: ready for the next test.
  await openSection(teacher, LOOKUP_PAGE);
});

test('revoking the grant takes effect at once (US-08)', async () => {
  const row = grantRow(TEACHER.fullName);
  await button(row, 'Revoca').click();
  await confirmRevocation(
    ds.getByRole('dialog', { name: "Revoca l'abilitazione", exact: true }),
    /^\/api\/v1\/initiatives\/[^/]+\/grants\/[^/]+\/revoke$/,
    'Cambio di incarico nella prova',
  );
  await expect(row).toHaveCount(0);
  await expect(button(ds, 'Ho riesaminato le abilitazioni')).toHaveCount(0);

  // The teacher's page still holds the key, but the server refuses
  // (second denied attempt, far from the five that lock the account).
  await fillPseudonymLookup(teacher, rossiPseudonym);
  await search(teacher, 404, TEACHER);
  await expect(status(teacher, NO_MATCH)).toBeVisible();

  await teacherReloads('/iniziative');
  await expect(teacher.getByText('Non sei abilitato a nessuna iniziativa.')).toBeVisible();
  await expect(teacher.getByRole('link', { name: GRANTED, exact: true })).toHaveCount(0);
});

test('a revoked account cannot log in any more (US-08)', async () => {
  await openTeachers();
  const row = teacherRow(TEACHER.fullName);
  await button(row, 'Revoca').click();
  await confirmRevocation(
    ds.getByRole('dialog', { name: "Revoca l'account", exact: true }),
    /^\/api\/v1\/users\/[^/]+\/revoke$/,
    'Fine del servizio nella prova',
  );
  await expect(ds.getByText('Account revocato. Non può più accedere.')).toBeVisible();
  await expect(row).toContainText('Revocato');
  await expect(row).toContainText('—');
  await expect(row.getByRole('button')).toHaveCount(0);
  await openCard(ds, TEACHER.fullName);
  await expect(ds.locator('body')).toContainText(/Docente\s*·\s*Revocato/);
  await expect(ds.getByText(NO_GRANTS, { exact: true })).toBeVisible();

  // The open session is gone, and the right credentials no longer work.
  await teacher.goto('/dashboard');
  await submitLoginAs(teacher, TEACHER);
  await expect(teacher.getByRole('alert')).toContainText('Credenziali non valide');
  await expect(teacher.getByRole('navigation', { name: 'Sezioni' })).toHaveCount(0);
});
