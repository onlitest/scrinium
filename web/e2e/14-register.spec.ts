import {
  expect,
  test,
  type BrowserContext,
  type Download,
  type Locator,
  type Page,
} from '@playwright/test';
import { createHash } from 'node:crypto';
import * as fs from 'node:fs';
import * as path from 'node:path';
import { enableTeacher } from './helpers/account';
import {
  PRINCIPAL,
  currentSchoolYearLabel,
  expectShell,
  selectOptionMatching,
  selectedOptionText,
  unlock,
} from './helpers/app';
import { findStudent } from './helpers/cards';
import { CONFIRM, RECORDED, confirmAction, expectConfirmation } from './helpers/confirmations';
import { fillDate, itDate, stepUpIfAsked, todayRome } from './helpers/initiatives';
import { answerTo } from './helpers/keys';
import { FakeOts, readProof } from './helpers/ots';
import {
  ANCHORING_FAILED,
  ANCHORING_TEXT,
  ANCHORING_UNAVAILABLE,
  DISABLE_ANCHORING,
  NOTES_WARNING,
  NOT_CHECKED_ON_BITCOIN,
  NOT_READABLE,
  NO_CONSULTATIONS,
  REGISTER_PAGE,
  anchoringSwitch,
  bodyRows,
  cellUnder,
  consultationRows,
  expectRegisterTab,
  filterSelect,
  openRegister,
  operationRow,
  tableWith,
} from './helpers/register';
import { startServer, type ServerProcess } from './helpers/server';
import { setUpSchool } from './helpers/setup';
import {
  LOOKUP_PAGE,
  StaffAccount,
  confirmRetrieval,
  createInitiative,
  credentialRow,
  fillPseudonymLookup,
  generateCredentials,
  onboardTeacher,
  openInitiative,
  openRetrieval,
  openSection,
  readPseudonym,
  reasonSelect,
  search,
  submitLoginAs,
} from './helpers/teachers';
import { action, addDays, fullName, importStudents } from './helpers/years';
import { readZip } from './helpers/zip';

/**
 * «Registro»: consultations, operations, integrity and anchoring (US-29, US-30,
 * US-31) — docs/specs/fetta-7.md §3–§6.
 * A server of its own, with a fake OpenTimestamps calendar and a fake block
 * explorer on 127.0.0.1: this file needs no other.
 *
 * The anchoring job runs when the server starts (there is no school yet), every
 * hour, and when the principal turns the anchoring on: the tests use the last one.
 * The tests are serial; the last two start the server again on the same data.
 */
test.describe.configure({ mode: 'serial' });

const PORT = 18780;
const DS = new StaffAccount(
  PRINCIPAL.lastName,
  PRINCIPAL.firstName,
  PRINCIPAL.username,
  PRINCIPAL.password,
);
const TEACHER = new StaffAccount(
  'Moretti',
  'Paola',
  'p.moretti',
  'Lampada verde sopra 3 tavoli tondi',
);
const INITIATIVE = 'Tutor di scienze';
const PREFIX = 'tut-';
const STUDENT = { lastName: 'Rossi', firstName: 'Maria', code: 'R001' };
const DS_NOTE = 'Tagliando smarrito, richiesta della famiglia Rossi';
const TEACHER_NOTE = 'Segnalazione della piattaforma: verifica con la classe';
const BLOCK = 870;
const BLOCK_TIME = new Date('2026-01-15T09:30:00Z');

interface AuditEntry {
  seq: number;
  actor: { id: string } | null;
  entity: string;
  action: string;
  content: 'none' | 'clear' | 'sealed' | 'destroyed';
}
interface Anchor {
  seq: number;
  hash: string;
  day: string;
}

let ots: FakeOts;
let server: ServerProcess | undefined;
let ds: Page;
let teacherContext: BrowserContext;
let teacher: Page;
let initiativeId = '';
let device = '';
/** Every request of the principal's page since the consultations were made: URL and body. */
let sent: string[] | undefined;
/** Audit keys given to the principal's page; read them through `expectAuditKeys`. */
const auditKeys: string[] = [];

test.beforeAll(async ({ browser }) => {
  ots = await FakeOts.start();
  server = await startServer(PORT, 'register-data', undefined, { env: ots.env });
  ds = await browser.newPage({ baseURL: server.baseURL });
  teacherContext = await browser.newContext({ baseURL: server.baseURL });
  teacher = await teacherContext.newPage();
  ds.on('request', (req) => sent?.push(`${req.method()} ${req.url()} ${req.postData() ?? ''}`));
  ds.on('response', async (res) => {
    if (!isAuditKey(new URL(res.url())) || !res.ok()) return;
    auditKeys.push(((await res.json()) as { key: string }).key);
  });

  await setUpSchool(ds, DS);
  await importStudents(ds, currentSchoolYearLabel(), [STUDENT]);
  await createInitiative(ds, INITIATIVE, PREFIX);
  initiativeId = new URL(ds.url()).pathname.split('/').pop() ?? '';
  await generateCredentials(ds, [fullName(STUDENT)]);
  device = deviceOf(await ds.evaluate(() => navigator.userAgent));
});

test.afterAll(async () => {
  await ds?.close();
  await teacherContext?.close();
  await server?.stop();
  await ots?.stop();
});

// ---------- small helpers ----------

const button = (scope: Page | Locator, name: string) =>
  scope.getByRole('button', { name, exact: true });
const h2 = (scope: Page | Locator, name: string) =>
  scope.getByRole('heading', { level: 2, name, exact: true });
const nav = (page: Page) => page.getByRole('navigation', { name: 'Sezioni' });
const identityDialog = () => ds.getByRole('dialog', { name: 'Conferma la tua identità' });
const isAuditKey = (url: URL) => /^\/api\/v1\/school-years\/[^/]+\/audit-key$/.test(url.pathname);
const EXPORT = /^\/api\/v1\/consultations\/export$/;
const ANCHORING = /^\/api\/v1\/audit\/anchoring$/;
const VERIFY = /^\/api\/v1\/audit\/verify$/;

/** §3.1: browser, operating system and network address. */
function deviceOf(userAgent: string): string {
  const system = /Windows/.test(userAgent)
    ? 'Windows'
    : /Macintosh/.test(userAgent)
      ? 'macOS'
      : 'Linux';
  return `Chrome, ${system}, 127.0.0.1`;
}

/** How many times the page has received an audit key so far. */
const expectAuditKeys = (count: number) => expect.poll(() => auditKeys.length).toBe(count);

async function authorization(): Promise<Record<string, string>> {
  const token = await ds.evaluate(() => sessionStorage.getItem('scrinium.session'));
  expect(token).toBeTruthy();
  return { Authorization: `Bearer ${token}` };
}

/** Reads a list of the API outside the page, to know what the page has to show. */
async function apiItems<T>(pathAndQuery: string): Promise<T[]> {
  const res = await ds.request.get(`/api/v1${pathAndQuery}`, { headers: await authorization() });
  expect(res.status()).toBe(200);
  return ((await res.json()) as { items: T[] }).items;
}

/** Clicks a control and waits for the file, with the step-up if the server asks for it. */
async function save(control: Locator): Promise<Download> {
  const started = ds.waitForEvent('download', { timeout: 120_000 });
  await control.click();
  return stepUpIfAsked(ds, started, DS);
}

async function expectPdf(download: Download, name: string): Promise<void> {
  expect(download.suggestedFilename()).toBe(name);
  const file = fs.readFileSync(await download.path());
  expect(file.subarray(0, 5).toString('latin1')).toBe('%PDF-');
  expect(file.subarray(-1024).toString('latin1')).toContain('%%EOF');
}

// ---------- consultations ----------

test('some consultations of a principal and a teacher', async () => {
  // 0: a new initial password.
  await openInitiative(ds, INITIATIVE);
  await button(credentialRow(ds, fullName(STUDENT)), 'Nuova password').click();
  await confirmAction(ds, CONFIRM.newPassword(fullName(STUDENT)));
  const created = ds.getByRole('dialog', { name: 'Nuova password', exact: true });
  await stepUpIfAsked(ds, created.waitFor({ state: 'visible', timeout: 120_000 }), DS);
  await button(created, 'Chiudi').click();
  await expect(created).toBeHidden();

  // 1: from the student to the pseudonym, with a note.
  await findStudent(ds, STUDENT.lastName, fullName(STUDENT));
  const dialog = await openRetrieval(ds, INITIATIVE);
  await reasonSelect(dialog).selectOption({ label: 'Supporto didattico' });
  await dialog.getByLabel('Nota (facoltativa)', { exact: true }).fill(DS_NOTE);
  await confirmRetrieval(ds, dialog, 200, DS);
  const pseudonym = await readPseudonym(ds, PREFIX);

  // 2: a pseudonym nobody has.
  await openSection(ds, LOOKUP_PAGE);
  await fillPseudonymLookup(ds, `${PREFIX}01234-56789-ABCDE-FGHJK-MNPQRS`);
  await reasonSelect(ds).selectOption({ label: 'Sicurezza' });
  await search(ds, 404, DS);

  // 3: without a reason. The page does not send such a request: it goes straight to the API.
  const denied = await ds.request.post('/api/v1/consultations', {
    headers: await authorization(),
    data: {
      kind: 'pseudonym',
      lookups: [
        { initiative_id: initiativeId, ai_id_index: Buffer.alloc(32, 7).toString('base64url') },
      ],
    },
  });
  expect(denied.status()).toBe(400);

  // 4: a teacher, from the pseudonym to the student, with a note.
  await onboardTeacher(ds, teacher, TEACHER);
  await enableTeacher(ds, INITIATIVE, TEACHER);
  await submitLoginAs(teacher, TEACHER);
  await expectShell(teacher);
  await openSection(teacher, LOOKUP_PAGE);
  await fillPseudonymLookup(teacher, pseudonym);
  await teacher.getByLabel('Nota (facoltativa)', { exact: true }).fill(TEACHER_NOTE);
  await search(teacher, 200, TEACHER);

  // From now on nothing readable leaves the principal's page.
  sent = [];
});

test('the register lists the consultations, newest first (US-29)', async () => {
  const sections = (await nav(ds).getByRole('link').allInnerTexts()).map((s) => s.trim());
  expect(sections[sections.indexOf('Utenti') + 1]).toBe(REGISTER_PAGE);

  const listed = ds.waitForResponse(
    (r) => new URL(r.url()).pathname === '/api/v1/consultations' && r.ok(),
  );
  await openSection(ds, REGISTER_PAGE);
  const panel = await expectRegisterTab(ds, 'Consultazioni');
  const answer = await (await listed).text();
  for (const note of [DS_NOTE, TEACHER_NOTE]) expect(answer).not.toContain(note);

  expect(await selectedOptionText(filterSelect(panel, 'Anno scolastico'))).toContain(
    currentSchoolYearLabel(),
  );
  const table = tableWith(panel, 'Dispositivo');
  for (const name of [
    'Data e ora',
    'Utente',
    'Iniziativa',
    'Operazione',
    'Causale',
    'Esito',
    'Credenziali coinvolte',
    'Dispositivo',
    'Nota',
  ]) {
    await expect(table.getByRole('columnheader', { name, exact: true })).toBeVisible();
  }

  const expected = [
    {
      who: TEACHER,
      operation: 'Ricerca da pseudonimo',
      reason: 'Supporto didattico',
      outcome: 'Consentita',
      count: '1',
      note: true,
    },
    {
      who: DS,
      operation: 'Ricerca da pseudonimo',
      reason: '',
      outcome: /Negata\s*Causale mancante/,
      count: '0',
      note: false,
    },
    {
      who: DS,
      operation: 'Ricerca da pseudonimo',
      reason: 'Sicurezza',
      outcome: 'Non trovata',
      count: '0',
      note: false,
    },
    {
      who: DS,
      operation: 'Recupero dello pseudonimo',
      reason: 'Supporto didattico',
      outcome: 'Consentita',
      count: '1',
      note: true,
    },
    {
      who: DS,
      operation: 'Nuova password',
      reason: 'Consegna delle credenziali',
      outcome: 'Consentita',
      count: '1',
      note: false,
    },
  ];
  const rows = consultationRows(panel);
  await expect(rows).toHaveCount(expected.length);
  for (const [i, want] of expected.entries()) {
    const row = rows.nth(i);
    const cell = (column: string) => cellUnder(table, row, column);
    await expect(await cell('Data e ora')).toContainText(/\d{2}\/\d{2}\/\d{4},?\s+\d{2}:\d{2}/);
    await expect(await cell('Utente')).toContainText(want.who.fullName);
    await expect(await cell('Iniziativa')).toContainText(INITIATIVE);
    await expect(await cell('Operazione')).toHaveText(want.operation);
    await expect(await cell('Causale')).toContainText(want.reason);
    await expect(await cell('Esito')).toContainText(want.outcome);
    await expect(await cell('Credenziali coinvolte')).toHaveText(want.count);
    await expect(await cell('Dispositivo')).toHaveText(device);
    await expect(button(row, 'Leggi la nota')).toHaveCount(want.note ? 1 : 0);
  }
});

test('the filters of the consultations (US-29)', async () => {
  const panel = await openRegister(ds, 'Consultazioni');
  const rows = consultationRows(panel);
  const reset = async () => {
    await button(panel, 'Azzera i filtri').click();
    await expect(rows).toHaveCount(5);
    await expect(panel.getByText(NO_CONSULTATIONS)).toHaveCount(0);
  };
  const expectEmpty = async () => {
    await expect(panel.getByText(NO_CONSULTATIONS, { exact: true })).toBeVisible();
    await expect(rows).toHaveCount(0);
  };
  await expect(rows).toHaveCount(5);
  // The first option, whose text the spec leaves open, is for all of them.
  const operations = await filterSelect(panel, 'Operazione').locator('option').allInnerTexts();
  expect(
    operations
      .slice(1)
      .map((t) => t.trim())
      .sort(),
  ).toEqual([
    'Export',
    'Nuova password',
    'Recupero dello pseudonimo',
    'Ricerca da pseudonimo',
    'Stampa',
  ]);

  for (const [name, option, count] of [
    ['Utente', TEACHER.fullName, 1],
    ['Utente', DS.fullName, 4],
    ['Iniziativa', INITIATIVE, 5],
    ['Operazione', 'Nuova password', 1],
    ['Operazione', 'Recupero dello pseudonimo', 1],
    ['Operazione', 'Ricerca da pseudonimo', 3],
    ['Esito', 'Consentita', 3],
    ['Esito', 'Negata', 1],
    ['Esito', 'Non trovata', 1],
  ] as const) {
    await selectOptionMatching(filterSelect(panel, name), new RegExp(option));
    await expect(rows, `${name}: ${option}`).toHaveCount(count);
    for (const row of await rows.all()) await expect(row).toContainText(option);
    await reset();
  }

  // Together, down to nothing.
  await selectOptionMatching(filterSelect(panel, 'Utente'), new RegExp(DS.fullName));
  await selectOptionMatching(filterSelect(panel, 'Esito'), /^Consentita$/);
  await expect(rows).toHaveCount(2);
  await selectOptionMatching(filterSelect(panel, 'Operazione'), /^Export$/);
  await expectEmpty();
  await reset();
  expect(await selectedOptionText(filterSelect(panel, 'Anno scolastico'))).toContain(
    currentSchoolYearLabel(),
  );

  // Both days are included.
  const from = panel.getByLabel('Dal', { exact: true });
  const to = panel.getByLabel('Al', { exact: true });
  const today = todayRome();
  await fillDate(from, addDays(today, 1));
  await expectEmpty();
  await reset();
  await fillDate(to, addDays(today, -1));
  await expectEmpty();
  await reset();
  await fillDate(from, today);
  await fillDate(to, today);
  await expect(rows).toHaveCount(5);
});

test('a note is read in the row, after confirming the identity (US-29)', async () => {
  let panel = await openRegister(ds, 'Consultazioni');
  let rows = consultationRows(panel);
  await expect(rows).toHaveCount(5);
  await expect(panel).not.toContainText(DS_NOTE);

  // The session is recent: the first answer pretends that it is not.
  await ds.route(
    isAuditKey,
    (route) =>
      route.fulfill({
        status: 401,
        json: { error: { code: 'step_up_required', message: 'step-up required' } },
      }),
    { times: 1 },
  );
  await button(rows.nth(3), 'Leggi la nota').click();
  await expect(identityDialog()).toBeVisible();
  await expect(panel).not.toContainText(DS_NOTE);
  await stepUpIfAsked(ds, rows.nth(3).getByText(DS_NOTE).waitFor({ timeout: 120_000 }), DS);
  await expectAuditKeys(1);

  // The key stays in memory for the rest of the page.
  await button(rows.nth(0), 'Leggi la nota').click();
  await expect(rows.nth(0)).toContainText(TEACHER_NOTE);
  await expect(rows).toHaveCount(5);
  await expectAuditKeys(1);

  // Leaving the page drops both the notes and the key.
  panel = await openRegister(ds, 'Consultazioni');
  rows = consultationRows(panel);
  await expect(rows).toHaveCount(5);
  for (const note of [DS_NOTE, TEACHER_NOTE]) await expect(panel).not.toContainText(note);
  await button(rows.nth(3), 'Leggi la nota').click();
  await stepUpIfAsked(ds, rows.nth(3).getByText(DS_NOTE).waitFor({ timeout: 120_000 }), DS);
  await expectAuditKeys(2);
});

test('rows of the past: no device, a note that cannot be read any more', async () => {
  // As the API gives the rows of a closed year and those written before slice 7.
  const isList = (url: URL) => url.pathname === '/api/v1/consultations';
  await ds.route(isList, async (route) => {
    const response = await route.fetch();
    const list = (await response.json()) as { items: Record<string, unknown>[] };
    Object.assign(list.items[0]!, { device: null, note_enc: null });
    await route.fulfill({ response, json: list });
  });
  try {
    const panel = await openRegister(ds, 'Consultazioni');
    const row = consultationRows(panel).nth(0);
    await expect(row).toContainText('Non registrato');
    await expect(row).toContainText(NOT_READABLE);
    await expect(button(row, 'Leggi la nota')).toHaveCount(0);
  } finally {
    await ds.unroute(isList);
  }
});

test('the PDF of the register, with and without the notes (US-29)', async () => {
  const panel = await openRegister(ds, 'Consultazioni');
  await expect(consultationRows(panel)).toHaveCount(5);
  const name = `registro-consultazioni-${currentSchoolYearLabel().replace('/', '-')}.pdf`;
  const dialog = ds.getByRole('dialog', { name: 'Scarica il registro in PDF', exact: true });
  const notes = dialog.getByRole('checkbox', {
    name: 'Includi le note scritte dagli utenti',
    exact: true,
  });
  const exports = () => sent!.filter((line) => line.includes('/api/v1/consultations/export'));

  await button(panel, 'Scarica il PDF').click();
  await expect(dialog).toContainText(/Righe:\s*5(?!\d)/);
  await expect(dialog).toContainText(RECORDED);
  await expect(notes).not.toBeChecked();
  await expect(notes).toHaveAccessibleDescription(
    'Sono i testi del campo «Nota», compilato da chi ha fatto la consultazione.',
  );
  await expect(dialog.getByText(NOTES_WARNING)).toHaveCount(0);
  await button(dialog, 'Annulla').click();
  await expect(dialog).toBeHidden();
  expect(exports()).toEqual([]);

  await button(panel, 'Scarica il PDF').click();
  let answered = answerTo(ds, 'POST', EXPORT);
  await expectPdf(await save(button(dialog, 'Scarica')), name);
  await expect(dialog).toBeHidden();
  const [year] = await apiItems<{ id: string }>('/school-years');
  expect((await answered).request().postDataJSON()).toEqual({
    school_year_id: year!.id,
    include_notes: false,
  });

  // With the filters of the page and the notes.
  await selectOptionMatching(filterSelect(panel, 'Esito'), /^Consentita$/);
  await selectOptionMatching(filterSelect(panel, 'Iniziativa'), new RegExp(INITIATIVE));
  await fillDate(panel.getByLabel('Dal', { exact: true }), todayRome());
  await expect(consultationRows(panel)).toHaveCount(3);
  await button(panel, 'Scarica il PDF').click();
  await expect(dialog).toContainText(/Righe:\s*3(?!\d)/);
  // Off again at every opening.
  await expect(notes).not.toBeChecked();
  await notes.check();
  await expect(dialog.getByText(NOTES_WARNING)).toBeVisible();
  answered = answerTo(ds, 'POST', EXPORT);
  await expectPdf(await save(button(dialog, 'Scarica')), name);
  expect((await answered).request().postDataJSON()).toEqual({
    school_year_id: year!.id,
    initiative_id: initiativeId,
    outcome: 'allowed',
    from: todayRome(),
    include_notes: true,
  });
});

// ---------- operations ----------

test('the operations and their details, opened in the browser (US-29)', async () => {
  const items = await apiItems<AuditEntry>('/audit?per_page=50');
  const panel = await openRegister(ds, 'Operazioni');
  await selectOptionMatching(filterSelect(panel, 'Anno scolastico'), /^Tutti/);
  const table = tableWith(panel, 'Dettagli');
  for (const name of ['N.', 'Data e ora', 'Utente', 'Operazione', 'Dettagli']) {
    await expect(table.getByRole('columnheader', { name, exact: true })).toBeVisible();
  }
  await expect(bodyRows(table)).toHaveCount(items.length);
  // The two PDFs are on record.
  expect(items.filter((e) => e.action === 'exported' && e.entity === 'consultations')).toHaveLength(
    2,
  );

  for (const entry of items) {
    const row = operationRow(panel, entry.seq);
    await expect(row).toHaveCount(1);
    const details = await cellUnder(table, row, 'Dettagli');
    const readable = entry.content === 'clear' || entry.content === 'sealed';
    await expect(button(details, 'Mostra')).toHaveCount(readable ? 1 : 0);
    if (!readable) await expect(details).toHaveText('—');
    if (!entry.actor) await expect(await cellUnder(table, row, 'Utente')).toContainText('Sistema');
    // Italian text, not the name of the event.
    await expect(await cellUnder(table, row, 'Operazione')).not.toContainText(/_|^\s*$/);
  }

  // Before the first year the values are not encrypted: no key is needed.
  const keysBefore = auditKeys.length;
  const clear = items.find((e) => e.content === 'clear');
  expect(clear, 'a row written before the first year').toBeDefined();
  await button(operationRow(panel, clear!.seq), 'Mostra').click();
  await expect(panel.getByText(/^(Prima|Dopo)\b/).first()).toBeVisible();
  await expectAuditKeys(keysBefore);

  // The device of a consultation is in the encrypted value only.
  const recorded = items.find((e) => e.entity === 'consultation' && e.action === 'recorded');
  expect(recorded?.content).toBe('sealed');
  await expect(panel).not.toContainText(device);
  await button(operationRow(panel, recorded!.seq), 'Mostra').click();
  await stepUpIfAsked(ds, panel.getByText(device).first().waitFor({ timeout: 120_000 }), DS);
  await expect(panel.getByText(/^Dopo\b/).first()).toBeVisible();
  await expectAuditKeys(keysBefore + 1);
});

test('the filters of the operations (US-29)', async () => {
  const users = await apiItems<{ id: string; username: string | null }>('/users');
  const teacherId = users.find((u) => u.username === TEACHER.username)!.id;
  const byTeacher = await apiItems<AuditEntry>(`/audit?user_id=${teacherId}&per_page=50`);
  expect(byTeacher.length).toBeGreaterThan(0);

  const panel = await openRegister(ds, 'Operazioni');
  const rows = bodyRows(tableWith(panel, 'Dettagli'));
  await selectOptionMatching(filterSelect(panel, 'Utente'), new RegExp(TEACHER.fullName));
  await selectOptionMatching(filterSelect(panel, 'Anno scolastico'), /^Tutti/);
  await expect(rows).toHaveCount(byTeacher.length);
  for (const row of await rows.all()) await expect(row).toContainText(TEACHER.fullName);

  await openRegister(ds, 'Operazioni');
  await expect(rows.first()).toBeVisible();
  // The spec leaves the names of the types open: take the first one after «all».
  const answered = ds.waitForResponse((r) => {
    const url = new URL(r.url());
    return url.pathname === '/api/v1/audit' && url.searchParams.has('entity');
  });
  await filterSelect(panel, 'Tipo').selectOption({ index: 1 });
  const filtered = (await (await answered).json()) as { items: AuditEntry[] };
  await expect(rows).toHaveCount(filtered.items.length);
  for (const entry of filtered.items) await expect(operationRow(panel, entry.seq)).toHaveCount(1);

  await openRegister(ds, 'Operazioni');
  await expect(rows.first()).toBeVisible();
  await fillDate(panel.getByLabel('Dal', { exact: true }), addDays(todayRome(), 1));
  await expect(rows).toHaveCount(0);
});

test('an operation of a closed year cannot be read any more', async () => {
  const isList = (url: URL) => url.pathname === '/api/v1/audit';
  let seq = 0;
  await ds.route(isList, async (route) => {
    const response = await route.fetch();
    const list = (await response.json()) as { items: AuditEntry[] };
    const entry = list.items.find((e) => e.content === 'sealed')!;
    seq = entry.seq;
    Object.assign(entry, { content: 'destroyed', before_data: null, after_data: null });
    await route.fulfill({ response, json: list });
  });
  try {
    const panel = await openRegister(ds, 'Operazioni');
    await expect(panel.getByText(NOT_READABLE, { exact: true })).toHaveCount(1);
    const row = operationRow(panel, seq);
    await expect(row).toContainText(NOT_READABLE);
    await expect(button(row, 'Mostra')).toHaveCount(0);
  } finally {
    await ds.unroute(isList);
  }
});

test('nothing that was decrypted leaves the browser (US-29)', async () => {
  expect(auditKeys.length).toBeGreaterThan(0);
  expect(sent!.length).toBeGreaterThan(0);
  const secrets = [DS_NOTE, TEACHER_NOTE, device, STUDENT.lastName, ...auditKeys];
  for (const line of sent!) {
    for (const text of secrets) {
      expect(line).not.toContain(text);
      expect(line).not.toContain(encodeURIComponent(text));
    }
  }
});

// ---------- integrity ----------

const checked = (confirmed: number, verified: number) =>
  `Prove OpenTimestamps confermate: ${confirmed}, di cui ${verified} controllate su Bitcoin`;
const OK = 'Nessuna alterazione rilevata.';
const BROKEN = 'Alterazione rilevata.';

/** Presses «Verifica adesso» and waits for the answer. */
async function verify(panel: Locator): Promise<void> {
  const answered = answerTo(ds, 'POST', VERIFY);
  await button(panel, 'Verifica adesso').click();
  expect((await answered).status()).toBe(200);
}

test('the verification finds nothing wrong and gives a signed report (US-30)', async () => {
  const panel = await openRegister(ds, 'Integrità');
  await expect(h2(panel, 'Verifica')).toBeVisible();
  await expect(panel).toContainText(
    'Controlla che nessuno abbia modificato o cancellato righe del registro.',
  );
  await expect(h2(panel, 'Report di integrità')).toHaveCount(0);

  // Slow enough to see the message.
  let release = (): void => undefined;
  const held = new Promise<void>((resolve) => (release = resolve));
  const isVerify = (url: URL) => VERIFY.test(url.pathname);
  await ds.route(isVerify, async (route) => {
    await held;
    await route.continue();
  });
  await button(panel, 'Verifica adesso').click();
  await expect(panel.getByRole('status').filter({ hasText: 'Verifica in corso…' })).toBeVisible();
  release();
  await expect(panel.getByRole('status').filter({ hasText: OK })).toBeVisible();
  await ds.unroute(isVerify);
  await expect(panel.getByText('Verifica in corso…')).toHaveCount(0);
  await expect(panel.getByRole('alert')).toHaveCount(0);
  await expect(panel).toContainText(/Righe controllate:\s*[1-9]\d*/);
  await expect(panel).toContainText(/Consultazioni controllate:\s*5(?!\d)/);
  await expect(panel).toContainText(checked(0, 0));
  await expect(panel).not.toContainText('Primo punto di rottura');
  await expect(panel).not.toContainText(NOT_CHECKED_ON_BITCOIN);

  const name = `report-integrita-${todayRome()}.pdf`;
  const created = answerTo(ds, 'POST', /^\/api\/v1\/audit\/integrity-reports$/);
  await expectPdf(await save(button(panel, 'Scarica il report PDF')), name);
  expect((await created).status()).toBe(201);

  await expect(h2(panel, 'Report di integrità')).toBeVisible();
  const again = action(panel, 'Scarica il PDF');
  await expect(again).toHaveCount(1);
  const [report] = await apiItems<{ actor_name: string }>('/audit/integrity-reports');
  await expect(panel).toContainText(report!.actor_name);
  await expect(panel).toContainText(itDate(todayRome()));
  await expectPdf(await save(again), name);
  expect(await apiItems('/audit/integrity-reports')).toHaveLength(1);
});

// ---------- anchoring ----------

const anchorsTable = (panel: Locator) => tableWith(panel, 'Fino alla riga');

async function turnOff(panel: Locator): Promise<void> {
  const answered = answerTo(ds, 'PUT', ANCHORING);
  await anchoringSwitch(panel).click();
  const dialog = await confirmAction(ds, DISABLE_ANCHORING);
  expect((await answered).status()).toBe(200);
  await expect(dialog).toBeHidden();
  await expect(anchoringSwitch(panel)).not.toBeChecked();
}

/** Turning it on starts the job at once; there is nothing to confirm. */
async function turnOn(panel: Locator): Promise<void> {
  const answered = answerTo(ds, 'PUT', ANCHORING);
  await anchoringSwitch(panel).click();
  expect((await answered).status()).toBe(200);
  await expect(ds.getByRole('dialog')).toHaveCount(0);
  await expect(anchoringSwitch(panel)).toBeChecked();
}

/**
 * The job works in the background: opens the page again until the anchor has this
 * state and the last sending is shown as failed, or not.
 */
async function waitForAnchor(state: string, failed = false): Promise<Locator> {
  let panel!: Locator;
  await expect(async () => {
    panel = await openRegister(ds, 'Integrità');
    await expect(bodyRows(anchorsTable(panel)).first()).toContainText(state, { timeout: 2_000 });
    await expect(panel.getByText(ANCHORING_FAILED)).toHaveCount(failed ? 1 : 0, { timeout: 1_000 });
  }).toPass({ timeout: 60_000 });
  return panel;
}

test('the anchoring is on; turning it off asks for a confirmation (US-31)', async () => {
  const panel = await openRegister(ds, 'Integrità');
  await expect(h2(panel, 'Ancoraggio')).toBeVisible();
  await expect(panel).toContainText(ANCHORING_TEXT);
  await expect(anchoringSwitch(panel)).toBeChecked();
  await expect(panel).not.toContainText(ANCHORING_UNAVAILABLE);

  const puts = () => sent!.filter((line) => /^PUT .*\/audit\/anchoring /.test(line));
  for (const close of ['Annulla', 'Esc']) {
    await anchoringSwitch(panel).click();
    const dialog = await expectConfirmation(ds, DISABLE_ANCHORING);
    if (close === 'Esc') await ds.keyboard.press('Escape');
    else await button(dialog, close).click();
    await expect(dialog).toBeHidden();
    await expect(anchoringSwitch(panel)).toBeChecked();
  }
  expect(puts()).toEqual([]);

  await turnOff(panel);
  await expect(anchoringSwitch(await openRegister(ds, 'Integrità'))).not.toBeChecked();
  expect(ots.requests, 'nothing was sent: no school when the server started, then off').toEqual([]);
});

test('without Internet the anchor waits in the queue (US-31)', async () => {
  ots.calendarUp = false;
  await turnOn(await openRegister(ds, 'Integrità'));
  const panel = await waitForAnchor('In coda', true);
  const table = anchorsTable(panel);
  for (const name of ['Giorno', 'Fino alla riga', 'Stato', 'Prova']) {
    await expect(table.getByRole('columnheader', { name, exact: true })).toBeVisible();
  }
  await expect(bodyRows(table)).toHaveCount(1);
  const row = bodyRows(table).first();
  const [anchor] = await apiItems<Anchor>('/audit/anchors');
  await expect(await cellUnder(table, row, 'Giorno')).toContainText(itDate(anchor!.day));
  await expect(await cellUnder(table, row, 'Fino alla riga')).toHaveText(String(anchor!.seq));
  await expect(await cellUnder(table, row, 'Prova')).toHaveText('—');
  await expect(panel).toContainText('Conserva le prove e i report anche fuori da questo computer.');
  // «Ultimo invio non riuscito» comes from a real attempt.
  expect(ots.linesTo('calendar')).toContain('POST /calendar/digest');
});

test('the anchor is sent, then confirmed in a block (US-31)', async () => {
  const [queued] = await apiItems<Anchor>('/audit/anchors');
  ots.calendarUp = true;
  let panel = await openRegister(ds, 'Integrità');
  await turnOff(panel);
  await turnOn(panel);
  panel = await waitForAnchor('In attesa di conferma');
  await expect(action(panel, 'Scarica la prova')).toHaveCount(1);

  ots.confirmAt(BLOCK, BLOCK_TIME);
  await turnOff(panel);
  await turnOn(panel);
  panel = await waitForAnchor(`Confermata, blocco n. ${BLOCK}`);
  await expect(bodyRows(anchorsTable(panel))).toHaveCount(1);
  await expect(action(panel, 'Scarica la prova')).toHaveCount(1);

  // Always the same anchor, and only its digest ever left.
  const [confirmed] = await apiItems<Anchor>('/audit/anchors');
  expect([confirmed!.seq, confirmed!.hash]).toEqual([queued!.seq, queued!.hash]);
  const posts = ots.requests.filter((r) => r.line.startsWith('POST'));
  expect(new Set(posts.map((r) => r.body.toString('hex'))).size).toBe(1);
  expect(posts[0]!.body).toHaveLength(32);
  expect(ots.requests.filter((r) => r.line.startsWith('GET') && r.body.length > 0)).toEqual([]);
});

test('the proof can be checked without Scrinium (US-31)', async () => {
  const panel = await openRegister(ds, 'Integrità');
  const [anchor] = await apiItems<Anchor>('/audit/anchors');
  const download = await save(action(panel, 'Scarica la prova'));
  expect(download.suggestedFilename()).toBe(`ancora-registro-${anchor!.seq}.zip`);
  const files = readZip(fs.readFileSync(await download.path()));
  const statementName = `registro-${anchor!.seq}.txt`;
  expect([...files.keys()].sort()).toEqual([statementName, `${statementName}.ots`]);

  const statement = files.get(statementName)!;
  expect(statement.toString('utf8')).toBe(
    `Scrinium audit log anchor v1\nseq: ${anchor!.seq}\nsha256: ${anchor!.hash}\n`,
  );
  const digest = createHash('sha256').update(statement).digest('hex');
  const proof = readProof(files.get(`${statementName}.ots`)!);
  expect(proof.digest).toBe(digest);
  expect(proof.attestations).toContainEqual(
    expect.objectContaining({ kind: 'bitcoin', height: BLOCK }),
  );
  const posted = ots.requests.find((r) => r.line === 'POST /calendar/digest')!;
  expect(posted.body.toString('hex')).toBe(digest);
});

test('the verification checks the proofs on Bitcoin when it can (US-30)', async () => {
  const panel = await openRegister(ds, 'Integrità');
  const ok = panel.getByRole('status').filter({ hasText: OK });

  // An explorer that does not answer is not an alteration.
  ots.explorerUp = false;
  await verify(panel);
  await expect(ok).toBeVisible();
  await expect(panel).toContainText(checked(1, 0));
  await expect(panel).toContainText(NOT_CHECKED_ON_BITCOIN);
  expect(ots.linesTo('explorer').length).toBeGreaterThan(0);

  ots.explorerUp = true;
  await verify(panel);
  await expect(panel).toContainText(checked(1, 1));
  await expect(ok).toBeVisible();
  await expect(panel).not.toContainText(NOT_CHECKED_ON_BITCOIN);

  // Turned off, no request leaves, not even for the verification.
  await turnOff(panel);
  const before = ots.requests.length;
  await verify(panel);
  await expect(panel).toContainText(checked(1, 0));
  await expect(ok).toBeVisible();
  expect(ots.requests).toHaveLength(before);
});

// ---------- teacher ----------

test('a teacher does not see the register', async () => {
  await expect(nav(teacher).getByRole('link', { name: 'Dashboard', exact: true })).toBeVisible();
  await expect(nav(teacher).getByRole('link', { name: REGISTER_PAGE, exact: true })).toHaveCount(0);
  await teacher.goto('/registro');
  await unlock(teacher, TEACHER.password);
  await expect(teacher).toHaveURL(/\/dashboard/);
  await expect(teacher.getByRole('heading', { name: REGISTER_PAGE, exact: true })).toHaveCount(0);
});

// ---------- the same data on a server started again ----------

/**
 * Starts the server again without calendars and explorers, after `change` has
 * worked on the stopped one, and opens the register.
 */
async function restart(change?: (dataDir: string) => void): Promise<Locator> {
  const { dataDir } = server!;
  await server!.stop();
  change?.(dataDir);
  server = await startServer(PORT, 'register-data', undefined, { dataDir });

  await ds.goto('/registro');
  const heading = (name: string) => ds.getByRole('heading', { level: 1, name, exact: true });
  const register = heading(REGISTER_PAGE);
  const locked = heading('Sblocca le chiavi');
  const login = heading('Accedi');
  // The spec does not say whether the session outlives the server.
  await expect(register.or(locked).or(login)).toBeVisible();
  if (await login.isVisible()) await submitLoginAs(ds, DS);
  else if (await locked.isVisible()) await unlock(ds, DS.password);
  await expect(register).toBeVisible();
  return openRegister(ds, 'Integrità');
}

test('without calendars the anchoring is not available, the past proofs stay (US-31)', async () => {
  const before = ots.requests.length;
  const panel = await restart();
  await expect(panel).toContainText(ANCHORING_UNAVAILABLE);
  await expect(anchoringSwitch(panel)).toHaveCount(0);
  await expect(bodyRows(anchorsTable(panel)).first()).toContainText(
    `Confermata, blocco n. ${BLOCK}`,
  );
  await verify(panel);
  await expect(panel.getByRole('status').filter({ hasText: OK })).toBeVisible();
  await expect(panel).toContainText(checked(1, 0));
  expect(ots.requests).toHaveLength(before);
});

test('a log changed outside the app is detected (US-30)', async () => {
  // Not in every version of Node.js; the API tests cover the same cases.
  const sqlite = process.getBuiltinModule('node:sqlite');
  test.skip(!sqlite, 'node:sqlite is not available');

  const panel = await restart((dataDir) => {
    const db = new sqlite.DatabaseSync(path.join(dataDir, 'scrinium.db'));
    const triggers = db
      .prepare(
        "SELECT name, sql FROM sqlite_master WHERE type = 'trigger' AND tbl_name IN ('audit_log', 'consultation')",
      )
      .all() as { name: string; sql: string }[];
    for (const { name } of triggers) db.exec(`DROP TRIGGER "${name}"`);
    const row = db.prepare("UPDATE audit_log SET action = 'forged' WHERE seq = 2").run();
    const consultation = db
      .prepare(
        "UPDATE consultation SET credential_count = 9 WHERE outcome = 'allowed' AND operation = 'read'",
      )
      .run();
    for (const { sql } of triggers) db.exec(sql);
    db.close();
    expect([Number(row.changes), Number(consultation.changes)]).toEqual([1, 1]);
  });

  await verify(panel);
  await expect(panel.getByRole('alert').filter({ hasText: BROKEN })).toBeVisible();
  await expect(panel).toContainText(/Primo punto di rottura: riga n\. 2(?!\d)/);
  await expect(panel).toContainText(/Consultazioni controllate:\s*5(?!\d)/);
  await expect(panel).toContainText(/Differenze:\s*1(?!\d)/);
  await expect(panel.getByRole('status').filter({ hasText: OK })).toHaveCount(0);

  // The report is given all the same, and says so.
  await expectPdf(
    await save(button(panel, 'Scarica il report PDF')),
    `report-integrita-${todayRome()}.pdf`,
  );
  await expect(action(panel, 'Scarica il PDF')).toHaveCount(2);
  const reports = await apiItems<{ status: string }>('/audit/integrity-reports');
  expect(reports.map((r) => r.status)).toEqual(['broken', 'ok']);
});
