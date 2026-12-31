import { expect, test, type BrowserContext, type Locator, type Page } from '@playwright/test';
import * as fs from 'node:fs';
import * as path from 'node:path';
import { PRINCIPAL, expectShell, unlock } from './helpers/app';
import { expectCardInitiatives, findStudent } from './helpers/cards';
import { itDate, stepUpIfAsked, todayRome } from './helpers/initiatives';
import { answerTo } from './helpers/keys';
import { e2eDir, startServer, type ServerProcess } from './helpers/server';
import {
  LOOKUP_PAGE,
  NO_MATCH,
  StaffAccount,
  fillPseudonymLookup,
  generateCredentials,
  onboardTeacher,
  openInitiative,
  openSection,
  readPseudonym,
  resultRegion,
  retrievePseudonym,
  search,
  submitLoginAs,
} from './helpers/teachers';
import {
  YEAR_PAGE,
  action,
  addDays,
  confirmSheetDestroyed,
  createInitiativeUntil,
  downloadPdf,
  enableTeacher,
  fullName,
  importStudents,
  openYear,
  openYearRow,
  reportRow,
  schoolYearLabel,
  setUpSchoolInYear,
  yearEnd,
  yearSelect,
  yearStart,
} from './helpers/years';

/**
 * Opening the next year, closing a year and the deletion report (US-09, US-35,
 * US-36) — docs/specs/fetta-5.md §3, §4, §7, §8.1, §8.4.
 * A server of its own, with its own backup folder: this file needs no other.
 *
 * The clock of the server cannot be moved, so the first year is the previous
 * one: it is over, the current one can be opened on any day, and an initiative
 * that expires in a few weeks is beyond the end of its year. Two pages live
 * through the serial tests: `ds` and `teacher`.
 */
test.describe.configure({ mode: 'serial' });

const PORT = 18768;
const OLD = schoolYearLabel(-1);
const CURRENT = schoolYearLabel();
const NEXT = schoolYearLabel(1);
const TODAY = todayRome();
/** After the end of OLD, never after the end of CURRENT. */
const EXPIRY = [addDays(TODAY, 40), yearEnd(CURRENT)].sort()[0]!;

const DS = new StaffAccount(
  PRINCIPAL.lastName,
  PRINCIPAL.firstName,
  PRINCIPAL.username,
  PRINCIPAL.password,
);
const TEACHER = new StaffAccount(
  'Galli',
  'Marco',
  'm.galli',
  'Finestra gialla davanti a 2 mari calmi',
);
const ROSSI = { lastName: 'Rossi', firstName: 'Maria', code: 'R001' };
const BIANCHI = { lastName: 'Bianchi', firstName: 'Luca', code: 'R002' };
const STUDENTS = [ROSSI, BIANCHI];

const PREFIX = 'tut-';
const CLOSED = 'Laboratorio da chiudere';
const EXTENDED = 'Tutor da prorogare';
const REPLACED = 'Tutor da rinnovare';

const STEP_1 = 'Che cosa viene distrutto';
const STEP_2 = "Iniziative oltre la fine dell'anno";
const STEP_3 = 'Conferma';
const CLOSE = 'Chiudi in anticipo';
const EXTEND = 'Proroga con le stesse credenziali';
const REPLACE = 'Proroga con credenziali nuove';
const NO_OTHER_YEAR =
  "Non c'è un altro anno aperto. Finché non ne apri uno non potrai fare backup né recuperare l'accesso con il foglio: se puoi, apri prima il nuovo anno.";
const NEEDS_TARGET = 'Per prorogare apri prima il nuovo anno.';
const BACKUP_FAILED = 'Il nuovo backup non è riuscito';
const overNotice = (label: string) =>
  `L'anno ${label} è finito: chiudilo per cancellare i dati, come chiede il DM 215/2026.`;
const sheetNotice = (label: string) => `Distruggi il foglio di recupero dell'anno ${label}`;
const closingReport = (label: string) => `Chiusura dell'anno ${label}`;

const backups = path.join(e2eDir(), 'copie-chiusura');
let server: ServerProcess | undefined;
let ds: Page;
let teacherContext: BrowserContext;
let teacher: Page;
/** Pseudonyms of Rossi Maria in OLD. */
let extendedPseudonym = '';
let replacedPseudonym = '';

interface CloseRequest {
  label: string;
  decisions: {
    action: string;
    reason: string;
    renewal?: { credentials: unknown[]; holders: unknown[] };
  }[];
}
interface CloseResult {
  school_year: { status: string };
  renewed: { id: string; name: string }[];
  backup: { file_name: string } | null;
}

test.beforeAll(async ({ browser }) => {
  fs.mkdirSync(backups, { recursive: true });
  server = await startServer(PORT, 'closing-data', backups);
  ds = await browser.newPage({ baseURL: server.baseURL });
  teacherContext = await browser.newContext({ baseURL: server.baseURL });
  teacher = await teacherContext.newPage();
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
const h2 = (name: string) => ds.getByRole('heading', { level: 2, name, exact: true });
const alert = (text: string) => ds.getByRole('alert').filter({ hasText: text });
const navLink = (p: Page, name: string) =>
  p.getByRole('navigation', { name: 'Sezioni' }).getByRole('link', { name, exact: true });
const initiativeGroup = (name: string) => ds.getByRole('group', { name, exact: true });
/** The explanation may be part of the label. */
const choice = (group: Locator, name: string) =>
  group.getByRole('radio', { name: new RegExp(`^\\s*${name}`) });
const reason = (group: Locator) => group.getByLabel('Motivazione', { exact: true });
const earlyWarning = (label: string) =>
  alert(
    `L'anno finisce il ${itDate(yearEnd(label))}: se lo chiudi ora le credenziali smettono di esistere da subito.`,
  );

async function openDashboard(): Promise<void> {
  await navLink(ds, 'Dashboard').click();
  await expect(ds).toHaveURL(/\/dashboard/);
}

/** From /anno to the first step of the closing. */
async function startClosing(label: string): Promise<void> {
  await openSection(ds, YEAR_PAGE);
  await action(openYearRow(ds, label), `Chiudi l'anno ${label}`).click();
  await expect(ds).toHaveURL(/\/anno\/[^/]+\/chiudi$/);
  await expect(h1(ds, `Chiudi l'anno ${label}`)).toBeVisible();
  await expect(h2(STEP_1)).toBeVisible();
}

async function cancelClosing(): Promise<void> {
  await action(ds, 'Annulla').click();
  await expect(ds).toHaveURL(/\/anno$/);
  await expect(h1(ds, YEAR_PAGE)).toBeVisible();
}

async function choose(initiative: string, option: string, why: string): Promise<void> {
  const group = initiativeGroup(initiative);
  await choice(group, option).check();
  await reason(group).fill(why);
}

/** Types the label on the last step, closes the year and returns the request and its answer. */
async function confirmClosing(
  label: string,
): Promise<{ request: CloseRequest; body: string; result: CloseResult }> {
  await expect(ds.getByText("L'operazione non si può annullare.")).toBeVisible();
  const typed = ds.getByLabel(`Scrivi ${label} per confermare`, { exact: true });
  const confirm = button(ds, "Chiudi l'anno e distruggi le chiavi");
  await expect(confirm).toBeDisabled();
  await typed.fill(NEXT);
  await expect(confirm).toBeDisabled();
  await typed.fill(label);
  await expect(confirm).toBeEnabled();

  const answered = answerTo(ds, 'POST', /^\/api\/v1\/school-years\/[^/]+\/close$/);
  await confirm.click();
  const response = await stepUpIfAsked(ds, answered, DS);
  expect(response.status()).toBe(200);
  await expect(h1(ds, `Anno ${label} chiuso`)).toBeVisible();
  const body = response.request().postData() ?? '';
  return {
    request: JSON.parse(body) as CloseRequest,
    body,
    result: (await response.json()) as CloseResult,
  };
}

async function expectSheetToDestroy(label: string): Promise<void> {
  await expect(
    ds.getByRole('status').filter({
      hasText: `${sheetNotice(label)}: con quel foglio i vecchi backup si aprono ancora.`,
    }),
  ).toBeVisible();
}

// ---------- an only year, already over ----------

test('the dashboard asks to close a year that is over (US-35)', async () => {
  await setUpSchoolInYear(ds, DS, OLD);
  await expect(ds.getByText(overNotice(OLD)).first()).toBeVisible();
  // The first link is the one in «Sezioni»: the notice has its own.
  const links = ds.locator('a[href="/anno"]:visible');
  await expect(links.nth(1)).toBeVisible();
  await links.nth(1).click();
  await expect(ds).toHaveURL(/\/anno$/);
  await expect(h1(ds, YEAR_PAGE)).toBeVisible();

  for (const name of ['Anni aperti', 'Apri il nuovo anno', 'Verbali di cancellazione']) {
    await expect(h2(name)).toBeVisible();
  }
  for (const name of ['Anno', 'Inizio', 'Fine']) {
    await expect(ds.getByRole('columnheader', { name, exact: true })).toBeVisible();
  }
  const row = openYearRow(ds, OLD);
  await expect(row).toContainText(`01/09/${yearStart(OLD)}`);
  await expect(row).toContainText(itDate(yearEnd(OLD)));
  await expect(ds.getByText('Nessun verbale.', { exact: true })).toBeVisible();
  // One open year: its label, no choice.
  await expect(yearSelect(ds)).toHaveCount(0);
});

test('students, initiatives and a teacher in that year', async () => {
  await importStudents(ds, OLD, STUDENTS);
  await onboardTeacher(ds, teacher, TEACHER);
  await createInitiativeUntil(ds, CLOSED, PREFIX, EXPIRY);
  await generateCredentials(ds, [fullName(ROSSI)]);
  for (const name of [EXTENDED, REPLACED]) {
    await createInitiativeUntil(ds, name, PREFIX, EXPIRY);
    await generateCredentials(ds, STUDENTS.map(fullName));
    await enableTeacher(ds, TEACHER);
  }

  await findStudent(ds, ROSSI.lastName, fullName(ROSSI));
  await retrievePseudonym(ds, EXTENDED, 200, DS);
  extendedPseudonym = await readPseudonym(ds, PREFIX);
  await findStudent(ds, ROSSI.lastName, fullName(ROSSI));
  await retrievePseudonym(ds, REPLACED, 200, DS);
  await expect(resultRegion(ds)).not.toContainText(extendedPseudonym);
  replacedPseudonym = await readPseudonym(ds, PREFIX);
});

test('without another open year an initiative can only be closed (US-35)', async () => {
  await startClosing(OLD);
  // Five credentials in three initiatives.
  const items = ds.getByRole('listitem');
  await expect(
    items.filter({ hasText: /credenziali/i }).filter({ hasText: /\b5\b/ }),
  ).not.toHaveCount(0);
  await expect(
    items.filter({ hasText: /iniziativ/i }).filter({ hasText: /\b3\b/ }),
  ).not.toHaveCount(0);
  await expect(
    ds.getByText(
      'Restano gli studenti, le classi e il registro. Nel registro si leggono ancora date, utenti, operazioni e causali, e lo si può sempre verificare. Le note e i dettagli delle operazioni non si potranno più leggere.',
    ),
  ).toBeVisible();
  await expect(
    ds.getByText('Ricorda di disattivare le utenze anche sulla piattaforma IA.'),
  ).toBeVisible();
  await expect(alert(NO_OTHER_YEAR)).toBeVisible();
  await expect(alert('se lo chiudi ora')).toHaveCount(0);

  await button(ds, 'Avanti').click();
  await expect(h2(STEP_2)).toBeVisible();
  await expect(ds.getByText(NEEDS_TARGET).first()).toBeVisible();
  for (const name of [CLOSED, EXTENDED, REPLACED]) {
    const group = initiativeGroup(name);
    await expect(group.getByRole('radio')).toHaveCount(3);
    await expect(choice(group, CLOSE)).toBeEnabled();
    await expect(choice(group, EXTEND)).toBeDisabled();
    await expect(choice(group, REPLACE)).toBeDisabled();
  }
  await cancelClosing();
  await expect(openYearRow(ds, OLD)).toHaveCount(1);
});

// ---------- the next year ----------

test('the next year is opened from /anno, with its sheet (US-09, US-10)', async () => {
  await openSection(ds, YEAR_PAGE);
  await openYear(ds, CURRENT);
  await expect(openYearRow(ds, CURRENT)).toContainText(itDate(yearEnd(CURRENT)));
  await expect(openYearRow(ds, OLD)).toHaveCount(1);
});

test('the chosen year holds for every page until a reload (US-09)', async () => {
  const options = yearSelect(ds).locator('option');
  await expect(options).toHaveCount(2);
  expect((await options.allInnerTexts()).map((t) => t.trim()).sort()).toEqual([OLD, CURRENT]);

  await yearSelect(ds).selectOption({ label: CURRENT });
  await openSection(ds, 'Iniziative IA');
  await expect(ds.getByText('Nessuna iniziativa per questo anno')).toBeVisible();
  // The same students, now in a class of the new year.
  await importStudents(ds, CURRENT, STUDENTS);

  await yearSelect(ds).selectOption({ label: OLD });
  await openSection(ds, 'Iniziative IA');
  await expect(ds.getByRole('link', { name: EXTENDED, exact: true })).toBeVisible();
  await expect(yearSelect(ds).locator('option:checked')).toHaveText(OLD);

  // At start-up: the year of today.
  await ds.reload();
  await unlock(ds, DS.password);
  await expect(yearSelect(ds).locator('option:checked')).toHaveText(CURRENT);
  await expect(ds.getByText('Nessuna iniziativa per questo anno')).toBeVisible();
});

test('a teacher without the key of the new year can choose the other one', async () => {
  // A new request: the one left on the login page may be too old.
  await teacher.goto('/');
  await submitLoginAs(teacher, TEACHER);
  await expect(teacher).toHaveURL(/\/attesa-chiavi/);
  await yearSelect(teacher).selectOption({ label: OLD });
  await expectShell(teacher);
  await openSection(teacher, 'Iniziative IA');
  await expect(teacher.getByRole('link', { name: EXTENDED, exact: true })).toBeVisible();
});

// ---------- closing ----------

test('every initiative beyond the end needs a choice and a reason (US-35)', async () => {
  await startClosing(OLD);
  await expect(alert(NO_OTHER_YEAR)).toHaveCount(0);
  await button(ds, 'Avanti').click();
  await expect(h2(STEP_2)).toBeVisible();
  await button(ds, 'Indietro').click();
  await expect(h2(STEP_1)).toBeVisible();
  await button(ds, 'Avanti').click();

  await expect(ds.getByText(NEEDS_TARGET)).toHaveCount(0);
  for (const name of [CLOSED, EXTENDED, REPLACED]) {
    const group = initiativeGroup(name);
    for (const option of [CLOSE, EXTEND, REPLACE]) {
      await expect(choice(group, option)).toBeEnabled();
      await expect(choice(group, option)).not.toBeChecked();
    }
    for (const text of [
      "Le credenziali vengono distrutte insieme all'anno.",
      "L'iniziativa passa nel nuovo anno. Gli studenti continuano a usare le utenze di adesso.",
      "Il DM 215/2026 chiede pseudonimi diversi ogni anno e la cancellazione a fine anno: scegli questa strada solo se è necessario e dopo aver chiesto il parere dell'RPD. La motivazione viene riportata nel verbale.",
      'Parte oggi una nuova iniziativa con gli stessi studenti. Dovrai creare le nuove utenze sulla piattaforma e consegnare i nuovi fogli.',
    ]) {
      await expect(group).toContainText(text);
    }
  }

  // A missing choice or reason keeps the page on this step.
  const next = button(ds, 'Avanti');
  const expectBlocked = async () => {
    if (await next.isEnabled()) await next.click();
    await expect(h2(STEP_2)).toBeVisible();
    await expect(h2(STEP_3)).toHaveCount(0);
  };
  await expectBlocked();
  await choose(CLOSED, CLOSE, 'Il laboratorio è concluso.');
  await choose(REPLACED, REPLACE, 'Il corso continua.');
  await choice(initiativeGroup(EXTENDED), EXTEND).check();
  await expectBlocked();

  // The teacher has no key of the new year and would lose both initiatives.
  await choose(EXTENDED, EXTEND, 'Le utenze non si possono ricreare.');
  const skipped = ds
    .getByText(
      new RegExp(
        `Non riceveranno la nuova chiave:.*${TEACHER.lastName}.*Consegna loro prima le chiavi del nuovo anno dalla pagina «Utenti»`,
      ),
    )
    .first();
  await stepUpIfAsked(ds, skipped.waitFor({ state: 'visible' }), DS);
  await cancelClosing();
});

test('the teacher gets the key of the new year (US-06, US-09)', async () => {
  await expect(yearSelect(ds).locator('option:checked')).toHaveText(CURRENT);
  await openSection(ds, 'Utenti');
  const row = ds.getByRole('row').filter({ hasText: TEACHER.fullName });
  await expect(row).toContainText('Da consegnare');
  await button(row, 'Consegna le chiavi').click();
  const dialog = ds.getByRole('dialog', {
    name: `Consegna le chiavi a ${TEACHER.fullName}`,
    exact: true,
  });
  await button(dialog, 'Consegna').click();
  await expect(dialog).toBeHidden();
  await expect(row).toContainText('Consegnato');
});

test('the year is closed after typing its label (US-35)', async () => {
  const before = fs.readdirSync(backups);
  await startClosing(OLD);
  await button(ds, 'Avanti').click();
  await expect(h2(STEP_2)).toBeVisible();
  await choose(CLOSED, CLOSE, 'Il laboratorio è concluso.');
  await choose(EXTENDED, EXTEND, 'Le utenze non si possono ricreare.');
  await choose(REPLACED, REPLACE, 'Il corso continua.');
  await button(ds, 'Avanti').click();
  await stepUpIfAsked(ds, h2(STEP_3).waitFor({ state: 'visible' }), DS);
  await expect(ds.getByText(/Non riceveranno la nuova chiave/)).toHaveCount(0);
  for (const name of [CLOSED, EXTENDED, REPLACED]) {
    await expect(ds.getByText(name).first()).toBeVisible();
  }

  const { request, body, result } = await confirmClosing(OLD);
  expect(request.label).toBe(OLD);
  const sent = request.decisions.map((d) => ({
    action: d.action,
    reason: d.reason,
    credentials: d.renewal?.credentials.length ?? 0,
    holders: d.renewal?.holders.length ?? 0,
  }));
  expect(sent.sort((a, b) => a.action.localeCompare(b.action))).toEqual([
    { action: 'close', reason: 'Il laboratorio è concluso.', credentials: 0, holders: 0 },
    { action: 'extend', reason: 'Le utenze non si possono ricreare.', credentials: 2, holders: 2 },
    { action: 'replace', reason: 'Il corso continua.', credentials: 2, holders: 2 },
  ]);
  for (const plain of [extendedPseudonym, replacedPseudonym, ROSSI.lastName, BIANCHI.lastName]) {
    expect(body).not.toContain(plain);
  }
  expect(['closed', 'shredded']).toContain(result.school_year.status);
  expect(result.renewed.map((r) => r.name).sort()).toEqual([EXTENDED, REPLACED]);

  // A backup of the new year.
  const added = fs.readdirSync(backups).filter((file) => !before.includes(file));
  expect(result.backup).not.toBeNull();
  expect(added).toContain(result.backup!.file_name);
  await expect(ds.getByText(BACKUP_FAILED)).toHaveCount(0);

  await downloadPdf(ds, action(ds, 'Scarica il verbale'), /^verbale-cancellazione-.*\.pdf$/);
  await expect(button(ds, 'Ho distrutto il foglio')).toBeVisible();
  // The cleanup of the students is a separate choice.
  await expect(ds.getByText(/Pulisci gli studenti/)).toHaveCount(0);
  await expect(ds.getByRole('link', { name: CLOSED })).toHaveCount(0);
  await expect(ds.getByRole('link', { name: REPLACED })).toBeVisible();
  await ds.getByRole('link', { name: EXTENDED }).click();
  const { id } = result.renewed.find((r) => r.name === EXTENDED)!;
  await expect(ds).toHaveURL(new RegExp(`/iniziative/${id}$`));
  await expect(h1(ds, EXTENDED)).toBeVisible();
  // One open year is left.
  await expect(yearSelect(ds)).toHaveCount(0);
});

test('the report stays on /anno and the sheet is still to destroy (US-35, US-36)', async () => {
  await openDashboard();
  await expect(ds.getByText(sheetNotice(OLD)).first()).toBeVisible();
  await expect(ds.getByText(overNotice(OLD))).toHaveCount(0);

  await openSection(ds, YEAR_PAGE);
  await expectSheetToDestroy(OLD);
  await expect(openYearRow(ds, CURRENT)).toHaveCount(1);
  await expect(openYearRow(ds, OLD)).toHaveCount(0);
  const report = reportRow(ds, closingReport(OLD));
  await expect(report).toHaveCount(1);
  await expect(report).toContainText(itDate(TODAY));
  await expect(report).toContainText(PRINCIPAL.lastName);
  await downloadPdf(ds, action(report, 'Scarica il PDF'), /^verbale-cancellazione-.*\.pdf$/);

  await confirmSheetDestroyed(ds, OLD);
  await expect(ds.getByText(sheetNotice(OLD))).toHaveCount(0);
  await openDashboard();
  await expect(navLink(ds, YEAR_PAGE)).toBeVisible();
  await expect(ds.getByText(sheetNotice(OLD))).toHaveCount(0);
});

test('extended: same pseudonym; replaced: a new one (US-35)', async () => {
  await findStudent(ds, ROSSI.lastName, fullName(ROSSI));
  await expectCardInitiatives(ds, [EXTENDED, REPLACED]);
  await retrievePseudonym(ds, EXTENDED, 200, DS);
  expect(await readPseudonym(ds, PREFIX)).toBe(extendedPseudonym);
  await findStudent(ds, ROSSI.lastName, fullName(ROSSI));
  await retrievePseudonym(ds, REPLACED, 200, DS);
  await expect(resultRegion(ds)).not.toContainText(extendedPseudonym);
  expect(await readPseudonym(ds, PREFIX)).not.toBe(replacedPseudonym);

  await openSection(ds, LOOKUP_PAGE);
  await fillPseudonymLookup(ds, replacedPseudonym);
  await search(ds, 404, DS);
  await expect(ds.getByText(NO_MATCH)).toBeVisible();
});

test('the teacher comes back and still works on the renewed initiatives (US-35)', async () => {
  // The closing ended the other sessions; /anno is only for the principal.
  await teacher.goto('/anno');
  await submitLoginAs(teacher, TEACHER);
  await expectShell(teacher);
  await expect(teacher).toHaveURL(/\/dashboard/);
  await expect(navLink(teacher, YEAR_PAGE)).toHaveCount(0);
  await expect(teacher.getByText(/foglio di recupero/)).toHaveCount(0);

  await openSection(teacher, 'Studenti e classi');
  await expect(teacher.getByRole('link', { name: fullName(ROSSI), exact: true })).toBeVisible();
  await expect(button(teacher, 'Pulisci gli studenti')).toHaveCount(0);
  await openInitiative(teacher, REPLACED);
  await openInitiative(teacher, EXTENDED);
  await expect(
    teacher.getByRole('heading', { name: 'Verbale di autorizzazione', exact: true }),
  ).toHaveCount(0);
  await openSection(teacher, LOOKUP_PAGE);
  await fillPseudonymLookup(teacher, extendedPseudonym);
  await search(teacher, 200, TEACHER);
  await expect(resultRegion(teacher)).toContainText(fullName(ROSSI));
});

// ---------- no open year ----------

test('closing the only year, before its end, warns twice (US-35)', async () => {
  await openDashboard();
  const ending = ds.getByText(`L'anno ${CURRENT} finisce il 31 agosto: preparane la chiusura.`);
  if (TODAY >= `${yearEnd(CURRENT).slice(0, 4)}-08-01`) await expect(ending.first()).toBeVisible();
  else await expect(ending).toHaveCount(0);

  await openSection(ds, YEAR_PAGE);
  const canOpenFrom = addDays(yearEnd(CURRENT), -60);
  if (TODAY < canOpenFrom) {
    await expect(
      ds.getByText(
        `Potrai aprire il nuovo anno dal ${itDate(canOpenFrom)} (60 giorni prima della fine del corrente) o dopo aver chiuso quello in corso.`,
      ),
    ).toBeVisible();
    await expect(button(ds, "Apri l'anno")).toHaveCount(0);
  } else {
    await expect(button(ds, "Apri l'anno")).toBeVisible();
  }

  await startClosing(CURRENT);
  await expect(earlyWarning(CURRENT)).toBeVisible();
  await expect(alert(NO_OTHER_YEAR)).toBeVisible();
  // Every initiative expires within the year: nothing to choose.
  await button(ds, 'Avanti').click();
  await expect(h2(STEP_3)).toBeVisible();
  await expect(h2(STEP_2)).toHaveCount(0);

  const { request, result } = await confirmClosing(CURRENT);
  expect(request.decisions).toEqual([]);
  expect(result.renewed).toEqual([]);
  // No open year, so no backup and no complaint about it.
  expect(result.backup).toBeNull();
  await expect(ds.getByText(BACKUP_FAILED)).toHaveCount(0);
  await confirmSheetDestroyed(ds, CURRENT);
});

test('without an open year the principal gets to /anno, not to the first run', async () => {
  for (const url of ['/', '/primo-avvio']) {
    await ds.goto(url);
    await unlock(ds, DS.password);
    await expect(ds).toHaveURL(/\/anno$/);
    await expect(h1(ds, YEAR_PAGE)).toBeVisible();
  }
  await expect(ds.getByText('Nessun anno aperto.', { exact: true })).toBeVisible();
  for (const label of [OLD, CURRENT]) {
    await expect(reportRow(ds, closingReport(label))).toHaveCount(1);
    await expect(ds.getByText(sheetNotice(label))).toHaveCount(0);
  }
});

test('without an open year a teacher waits', async () => {
  await teacher.goto('/dashboard');
  await submitLoginAs(teacher, TEACHER);
  await expect(teacher).toHaveURL(/\/attesa-chiavi/);
  await expect(
    teacher.getByText(
      'Nessun anno scolastico aperto. Rientra quando il dirigente avrà aperto il nuovo anno.',
    ),
  ).toBeVisible();
});

test('the principal opens a new year and works again (US-09)', async () => {
  await openYear(ds, NEXT);
  await openDashboard();
  await expectShell(ds);
  await openSection(ds, 'Iniziative IA');
  await expect(ds.getByText('Nessuna iniziativa per questo anno')).toBeVisible();
});
