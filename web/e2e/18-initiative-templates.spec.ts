import { expect, test, type BrowserContext, type Locator, type Page } from '@playwright/test';
import * as fs from 'node:fs';
import { PRINCIPAL, currentSchoolYearLabel, unlock } from './helpers/app';
import { expectAccessible } from './helpers/axe';
import { CONFIRM, confirmAction } from './helpers/confirmations';
import {
  expectDateValue,
  expectInitialPassword,
  parseExportCsv,
  pseudonymRe,
  schoolYearEndYear,
  stepUpIfAsked,
  todayRome,
} from './helpers/initiatives';
import { answerTo } from './helpers/keys';
import { startServer, type ServerProcess } from './helpers/server';
import { setUpSchool } from './helpers/setup';
import { expectSlipTexts, panel, slipUsername, slips } from './helpers/slips';
import {
  StaffAccount,
  createInitiative,
  credentialRow,
  generateCredentials,
  openInitiative,
  openSection,
} from './helpers/teachers';
import { YEAR_PAGE, action, fullName, importStudents, openYearRow } from './helpers/years';

/**
 * Initiatives from a template, Google Workspace (US-42) —
 * docs/specs/modelli-iniziativa.md.
 * A server of its own: this file needs no other. A request outside the origin is
 * recorded and stopped: Scrinium never contacts the platform.
 *
 * One page lives through the serial tests. The credentials of GOOGLE go on from
 * one test to the next; the comments tell how many are exported or to withdraw.
 */
test.describe.configure({ mode: 'serial' });

const PORT = 18794;
const YEAR = currentSchoolYearLabel();
const TODAY = todayRome();
const DS = new StaffAccount(
  PRINCIPAL.lastName,
  PRINCIPAL.firstName,
  PRINCIPAL.username,
  PRINCIPAL.password,
);

const ROSSI = { lastName: 'Rossi', firstName: 'Maria', code: 'R001' };
const BIANCHI = { lastName: 'Bianchi', firstName: 'Luca', code: 'R002' };
const VERDI = { lastName: 'Verdi', firstName: 'Anna', code: 'R003' };
const PRIMO = { lastName: 'Sintetico', firstName: 'Primo', code: 'R004' };
const TERZO = { lastName: 'Fittizio', firstName: 'Terzo', code: 'R005' };
const STUDENTS = [ROSSI, BIANCHI, VERDI, PRIMO, TERZO];
type Student = (typeof STUDENTS)[number];

/** With an accent: the first file starts with a BOM. */
const GOOGLE = 'Attività di scrittura';
/** Every account that was exported is revoked. */
const NOTEBOOK = 'Quaderni di storia';
const PLAIN = 'Tutor di scienze';
const DOMAIN = 'ia.scuola.example';
const PREFIX = 'lab-';
const UNIT = '/IA/Studenti';
const MAILBOX = 'recupero@scuola.example';
/** Set by the edit test, for the files after it. */
const NEW_UNIT = '/IA/Laboratori';
const NEW_LABEL = 'Laboratorio digitale';
const NEW_MAILBOX = 'recupero-ia@scuola.example';

const ARROW = 'Scegli la piattaforma';
const GENERIC_H1 = 'Nuova iniziativa';
const GOOGLE_H1 = 'Nuova iniziativa con Google Workspace';
const GOOGLE_URL = '/iniziative/nuova?modello=google-workspace';
const SYLLABLES = 'Sillabe, 47 caratteri';
const HEX = 'Esadecimale, 32 caratteri';
const GUIDE = 'Guida per chi amministra Google Workspace';
const DPO_NOTICE =
  'Prima di iniziare valuta con il RPD dove Google tratta i dati: non tutte le edizioni e non tutti i servizi permettono di sceglierlo.';
const UNIT_HINT = 'Deve esistere già in Google, per esempio /IA/Studenti.';
const LABEL_HINT = 'Questo testo arriva a Google: non scrivere classe, sezione o nomi.';
const MAILBOX_HINT =
  'Usa una casella dedicata della scuola, protetta dalla verifica in due passaggi e letta solo dal dirigente o dai docenti abilitati. Mai quella personale di qualcuno.';
const MAILBOX_ERROR = 'Scrivi un solo indirizzo mail, per esempio ia@scuola.edu.it.';
const EDIT_NOTE =
  'Le modifiche valgono per i prossimi file: gli account già creati su Google non cambiano.';

const instructions = (access: string) => [
  'Usa un profilo del browser diverso da quello personale.',
  access,
  "Su Google il tuo nome è l'inizio del nome utente.",
  'Se Google chiede telefono o mail, avvisa il docente.',
];
const GEMINI_STEPS = instructions('Accedi a gemini.google.com');
const NOTEBOOK_STEPS = instructions('Accedi a notebook.google.com');
const BOTH_STEPS = instructions('Accedi a gemini.google.com o notebook.google.com');

const EXPORT = 'Esporta per Google Workspace';
const PLAIN_EXPORT = 'Esporta CSV per la piattaforma';
const WITHDRAW = 'Esporta gli account da sospendere';
const SCOPES = 'Account da esportare';
const ONLY_NEW = 'Solo gli account nuovi o con una nuova password';
const ALL_ACTIVE = 'Tutti gli account attivi';
const ONLY_PENDING = 'Solo gli account non ancora esportati per la sospensione';
const ALL_WITHDRAWN = 'Tutti gli account da sospendere';
const RESET_WARNING = "Google reimposta la password iniziale anche a chi l'ha già cambiata.";
const NOTHING = 'Nessun account da esportare.';
const SAVED = 'File salvato. Cancellalo dopo averlo caricato sulla piattaforma IA.';
const WITHDRAWN = 'File salvato. Caricalo su Google e poi elimina gli account dalla console.';

/** §6: header of the template that Google gives. */
const HEADER =
  'First Name [Required],Last Name [Required],Email Address [Required],Password [Required],Password Hash Function [UPLOAD ONLY],Org Unit Path [Required],New Primary Email [UPLOAD ONLY],Recovery Email,Home Secondary Email,Work Secondary Email,Recovery Phone [MUST BE IN THE E.164 FORMAT],Work Phone,Home Phone,Mobile Phone,Work Address,Home Address,Employee ID,Employee Type,Employee Title,Manager Email,Department,Cost Center,Building ID,Floor Name,Floor Section,Change Password at Next Sign-In,New Status [UPLOAD ONLY],New Licenses [UPLOAD ONLY],Advanced Protection Program enrollment';
const COLUMNS = HEADER.split(',');

let server: ServerProcess | undefined;
let context: BrowserContext;
let page: Page;
const outside: string[] = [];
/** Username and initial password on the slips of GOOGLE, by student. */
const accounts = new Map<Student, { username: string; password: string }>();
/** Id of each initiative made from the template. */
const ids = new Map<string, string>();

test.beforeAll(async ({ browser }) => {
  server = await startServer(PORT, 'templates-data');
  const { origin } = new URL(server.baseURL);
  context = await browser.newContext({ baseURL: server.baseURL });
  const leaves = (url: URL) => /^(https?|wss?):$/.test(url.protocol) && url.origin !== origin;
  context.on('request', (req) => {
    if (leaves(new URL(req.url()))) outside.push(`${req.method()} ${req.url()}`);
  });
  await context.route(leaves, (route) => route.abort());
  page = await context.newPage();
  await setUpSchool(page, DS);
  await importStudents(page, YEAR, STUDENTS);
});

test.afterAll(async () => {
  await context?.close();
  await server?.stop();
});

// ---------- locators and small helpers ----------

const button = (scope: Page | Locator, name: string) =>
  scope.getByRole('button', { name, exact: true });
const field = (name: string) => page.getByLabel(name, { exact: true });
const h1 = (name: string) => page.getByRole('heading', { level: 1, name, exact: true });
const h2 = (name: string) => page.getByRole('heading', { level: 2, name, exact: true });
const text = (value: string) => page.getByText(value, { exact: true });
const escapeRe = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

// ---------- menu ----------

const arrow = () => button(page, ARROW);
/** The links are found by role only while the menu is open. */
const menuLinks = () => page.getByRole('link', { name: /^(Google Workspace|Altra piattaforma)/ });
const googleLink = () => page.getByRole('link', { name: /^Google Workspace/ });
const otherLink = () => page.getByRole('link', { name: /^Altra piattaforma/ });

async function openMenu(): Promise<void> {
  await arrow().click();
  await expect(arrow()).toHaveAttribute('aria-expanded', 'true');
  await expect(menuLinks()).toHaveCount(2);
}

async function expectMenuClosed(): Promise<void> {
  await expect(arrow()).toHaveAttribute('aria-expanded', 'false');
  await expect(menuLinks()).toHaveCount(0);
}

async function expectGenericForm(): Promise<void> {
  await expect(h1(GENERIC_H1)).toBeVisible();
  await expect(field('Suffisso (facoltativo)')).toBeVisible();
  await expect(
    page.getByRole('checkbox', { name: 'Serve una password iniziale', exact: true }),
  ).toBeVisible();
  await expect(field('Dominio degli account')).toHaveCount(0);
  await expect(field('Unità organizzativa')).toHaveCount(0);
}

// ---------- form ----------

const services = () => page.getByRole('group', { name: 'Servizi', exact: true });
const service = (name: 'Gemini' | 'Gemini Notebook') =>
  services().getByRole('checkbox', { name, exact: true });
const format = () =>
  page.getByRole('combobox', { name: 'Formato del nome utente IA', exact: true });
const aiSystem = () => field('Sistema IA');
const steps = () => page.getByRole('textbox', { name: 'Istruzioni per lo studente', exact: true });
const label = () => field('Cognome degli account');

/** From the list, through the menu. */
async function openGoogleForm(): Promise<void> {
  await openSection(page, 'Iniziative IA');
  await openMenu();
  await googleLink().click();
  await expect(h1(GOOGLE_H1)).toBeVisible();
}

/** The account as Google will show it: first group of the username, then the last name. */
const example = (last: string, kind: 'syllables' | 'hex' = 'syllables') =>
  page
    .getByText(
      new RegExp(
        `(?<![a-z0-9])${kind === 'hex' ? '[0-9a-f]{8}' : '(?:[bdfghjklmnprstvz][aiou]){2}[bdfghjklmnprstvz]'}\\s+${escapeRe(last)}`,
      ),
    )
    .first();

/** Fills what has no default value. */
async function fillRequired(name: string): Promise<void> {
  await field('Nome').fill(name);
  await field('Finalità').fill('Esercizi guidati di prova.');
  await field('Coorti').fill('Classi coinvolte nella prova.');
  await field('Dominio degli account').fill(DOMAIN);
  await field('Unità organizzativa').fill(UNIT);
}

/** Creates the initiative on screen and returns the body of the request. */
async function submitCreation(name: string): Promise<Record<string, unknown>> {
  const created = answerTo(page, 'POST', /^\/api\/v1\/initiatives$/);
  await button(page, 'Crea iniziativa').click();
  const response = await created;
  expect(response.status()).toBe(201);
  await expect(h1(name)).toBeVisible();
  const id = /\/iniziative\/([^/?]+)$/.exec(page.url())?.[1];
  expect(id, 'id in the address of the detail').toBeTruthy();
  ids.set(name, id!);
  return JSON.parse(response.request().postData() ?? '{}') as Record<string, unknown>;
}

// ---------- export dialogs ----------

/**
 * The choice of «Account da esportare», the default one first. The spec does not
 * say whether it is a select or a group of radio buttons.
 */
interface Scope {
  text: string;
  count: number;
}

const scopeSelect = (dialog: Locator) =>
  dialog.getByRole('combobox', { name: SCOPES, exact: true });
const scopeGroup = (dialog: Locator) =>
  dialog
    .getByRole('group', { name: SCOPES, exact: true })
    .or(dialog.getByRole('radiogroup', { name: SCOPES, exact: true }));
const scopeRe = ({ text: name, count }: Scope) =>
  new RegExp(`^\\s*${escapeRe(`${name} (${count})`)}`);

async function expectScopes(dialog: Locator, wanted: [Scope, Scope]): Promise<void> {
  await expect(scopeSelect(dialog).or(scopeGroup(dialog)).first()).toBeVisible();
  if ((await scopeSelect(dialog).count()) > 0) {
    await expect(scopeSelect(dialog).locator('option')).toHaveText(wanted.map(scopeRe));
    await expect(scopeSelect(dialog).locator('option:checked')).toHaveText(scopeRe(wanted[0]));
    return;
  }
  const radios = scopeGroup(dialog).getByRole('radio');
  await expect(radios).toHaveCount(2);
  for (const [i, scope] of wanted.entries()) {
    await expect(radios.nth(i)).toHaveAccessibleName(scopeRe(scope));
    await expect(radios.nth(i)).toBeChecked({ checked: i === 0 });
  }
}

async function chooseSecondScope(dialog: Locator): Promise<void> {
  if ((await scopeSelect(dialog).count()) > 0) {
    await scopeSelect(dialog).selectOption({ index: 1 });
  } else {
    await scopeGroup(dialog).getByRole('radio').nth(1).check();
  }
}

/** Opens the export of the accounts; `fresh` are new or with a new password. */
async function openExport(fresh: number, active: number): Promise<Locator> {
  await button(page, EXPORT).click();
  const dialog = page.getByRole('dialog', { name: EXPORT, exact: true });
  await expect(dialog).toBeVisible();
  await expectScopes(dialog, [
    { text: ONLY_NEW, count: fresh },
    { text: ALL_ACTIVE, count: active },
  ]);
  return dialog;
}

/** Opens the export of the accounts to suspend. */
async function openWithdrawal(pending: number, all: number): Promise<Locator> {
  await withdrawButton(pending).click();
  const dialog = page.getByRole('dialog', { name: WITHDRAW, exact: true });
  await expect(dialog).toBeVisible();
  await expectScopes(dialog, [
    { text: ONLY_PENDING, count: pending },
    { text: ALL_WITHDRAWN, count: all },
  ]);
  return dialog;
}

const withdrawButton = (count: number) => button(page, `${WITHDRAW} (${count})`);
const anyWithdrawButton = () => page.getByRole('button', { name: new RegExp(`^${WITHDRAW}`) });

interface ExportedFile {
  name: string;
  csv: string;
  request: { reason?: string; scope?: string; note?: string };
}

/** Presses «Esporta» in the dialog; the file must be saved. */
async function saveFile(dialog: Locator, outcome: string): Promise<ExportedFile> {
  const answered = answerTo(page, 'POST', /^\/api\/v1\/initiatives\/[^/]+\/export$/);
  const started = page.waitForEvent('download', { timeout: 120_000 });
  await button(dialog, 'Esporta').click();
  const download = await stepUpIfAsked(page, started, DS);
  const response = await answered;
  expect(response.status()).toBe(200);
  await expect(dialog).toBeHidden();
  await expect(text(outcome)).toBeVisible();
  return {
    name: download.suggestedFilename(),
    csv: fs.readFileSync(await download.path(), 'utf8'),
    request: JSON.parse(response.request().postData() ?? '{}') as ExportedFile['request'],
  };
}

/**
 * The rows of a file for Google, by address, with the columns that are not empty.
 * Checks what holds for every file: BOM, header, 29 columns, no data of students.
 */
function readGoogleFile(csv: string): Map<string, Record<string, string>> {
  const body = csv.replace(/^\uFEFF/, '');
  expect(csv.startsWith('\uFEFF'), 'BOM only with characters outside ASCII').toBe(
    /[^\u0000-\u007f]/.test(body),
  );
  expect(body).not.toContain('\uFEFF');
  expect(body).not.toContain('"');
  for (const s of STUDENTS) {
    expect(body).not.toContain(s.lastName);
    expect(body).not.toContain(s.code);
  }
  const { header, rows } = parseExportCsv(body);
  expect(header).toBe(HEADER);
  const found = new Map<string, Record<string, string>>();
  for (const row of rows) {
    expect(row).toHaveLength(29);
    const cells = Object.fromEntries(
      COLUMNS.map((column, i) => [column, row[i]!] as const).filter(([, value]) => value !== ''),
    );
    found.set(cells['Email Address [Required]']!, cells);
  }
  expect(found.size, 'distinct addresses').toBe(rows.length);
  return found;
}

/** The first group of a username of GOOGLE, which has a prefix. */
const firstGroup = (username: string) => username.slice(PREFIX.length).split('-')[0]!;

const accountCells = (
  { username, password }: { username: string; password: string },
  params: { label: string; unit: string; mailbox: string },
) => ({
  'First Name [Required]': firstGroup(username),
  'Last Name [Required]': params.label,
  'Email Address [Required]': username,
  'Password [Required]': password,
  'Org Unit Path [Required]': params.unit,
  'Recovery Email': params.mailbox,
  'Change Password at Next Sign-In': 'TRUE',
});

const withdrawalCells = (username: string) => ({
  'First Name [Required]': firstGroup(username),
  'Last Name [Required]': NEW_LABEL,
  'Email Address [Required]': username,
  'Password [Required]': '****',
  'Org Unit Path [Required]': NEW_UNIT,
  'New Status [UPLOAD ONLY]': 'Suspended',
});

const FIRST_PARAMS = { label: GOOGLE, unit: UNIT, mailbox: MAILBOX };
const NEW_PARAMS = { label: NEW_LABEL, unit: NEW_UNIT, mailbox: NEW_MAILBOX };

// ---------- credentials ----------

async function revoke(student: Student): Promise<void> {
  const row = credentialRow(page, fullName(student));
  await button(row, 'Revoca').click();
  const dialog = page.getByRole('dialog', { name: 'Revoca la credenziale', exact: true });
  await dialog.getByLabel('Motivo della revoca', { exact: true }).fill('Prova di revoca.');
  await button(dialog, 'Revoca').click();
  await stepUpIfAsked(page, row.getByText('Revocata').waitFor({ state: 'visible' }), DS);
  await expect(dialog).toBeHidden();
}

/** Prints the slips of the students and reads username and password of each one. */
async function readSlips(students: Student[]): Promise<void> {
  for (const s of STUDENTS) {
    await credentialRow(page, fullName(s)).getByRole('checkbox').setChecked(students.includes(s));
  }
  await button(page, `Stampa tagliandi (${students.length})`).click();
  await confirmAction(page, CONFIRM.print(students.length));
  const preview = h2('Tagliandi da consegnare');
  await stepUpIfAsked(page, preview.waitFor({ state: 'visible' }), DS);
  await expect(slips(page)).toHaveCount(students.length);
  for (const s of students) {
    const slip = slips(page).filter({ hasText: fullName(s) });
    await expect(slip).toHaveCount(1);
    await expectSlipTexts(slip, GEMINI_STEPS);
    const password = await panel(slip, 'access')
      .getByLabel('Password iniziale', { exact: true })
      .innerText();
    accounts.set(s, { username: await slipUsername(slip), password: password.replace(/\s/g, '') });
  }
  await button(page, 'Chiudi').click();
  await expect(preview).toHaveCount(0);
}

// ---------- menu ----------

test('the arrow opens the platforms, in order; Esc and a click outside close them', async () => {
  await openSection(page, 'Iniziative IA');
  await expect(button(page, 'Nuova iniziativa')).toBeVisible();
  await expectMenuClosed();

  await openMenu();
  await expect(menuLinks()).toHaveText(
    [/^\s*Google Workspace\s*Gemini e Gemini Notebook\s*$/, /^\s*Altra piattaforma/],
    { useInnerText: true },
  );
  await expect(googleLink()).toHaveAttribute('href', GOOGLE_URL);
  await expect(otherLink()).toHaveAttribute('href', '/iniziative/nuova');

  await googleLink().focus(); // so that focus has to come back to the arrow
  await page.keyboard.press('Escape');
  await expectMenuClosed();
  await expect(arrow()).toBeFocused();

  await openMenu();
  await h1('Iniziative IA').click();
  await expectMenuClosed();
  await expect(page).toHaveURL(/\/iniziative$/);
});

test('main button, «Altra piattaforma» and an unknown template: the generic form', async () => {
  await button(page, 'Nuova iniziativa').click();
  await expect(page).toHaveURL(/\/iniziative\/nuova$/);
  await expectGenericForm();

  await openSection(page, 'Iniziative IA');
  await openMenu();
  await otherLink().click();
  await expect(page).toHaveURL(/\/iniziative\/nuova$/);
  await expectGenericForm();

  await page.goto('/iniziative/nuova?modello=inesistente');
  await unlock(page, DS.password);
  await expectGenericForm();

  // The address of the template works after a reload too.
  await page.goto(GOOGLE_URL);
  await unlock(page, DS.password);
  await expect(h1(GOOGLE_H1)).toBeVisible();
});

// ---------- form ----------

test('the form of Google Workspace: proposed values and fixed texts', async () => {
  await openGoogleForm();
  await expect(page).toHaveURL(new RegExp(`${escapeRe(GOOGLE_URL)}$`));

  await expect(services().getByRole('checkbox')).toHaveCount(2);
  await expect(service('Gemini')).toBeChecked();
  await expect(service('Gemini Notebook')).not.toBeChecked();
  await expect(aiSystem()).toHaveValue('Gemini');
  await expect(field('Partner IA')).toHaveValue('Google');
  for (const name of [
    'Nome',
    'Finalità',
    'Coorti',
    'Dominio degli account',
    'Unità organizzativa',
    'Cognome degli account',
    'Mail di recupero (facoltativa)',
    'Prefisso (facoltativo)',
  ]) {
    await expect(field(name)).toBeVisible();
    await expect(field(name)).toHaveValue('');
  }
  await expectDateValue(field('Scadenza'), `${schoolYearEndYear()}-08-31`);
  await expect(steps()).toHaveValue(GEMINI_STEPS.join('\n'));

  // Google turns uppercase letters into lowercase ones: no base32.
  const formats = (await format().locator('option').allInnerTexts()).map((t) => t.trim());
  expect(formats.sort()).toEqual([HEX, SYLLABLES].sort());
  await expect(format().locator('option:checked')).toHaveText(SYLLABLES);
  // The initial password is always there, and the domain is the suffix.
  await expect(page.getByRole('checkbox', { name: /password/i })).toHaveCount(0);
  await expect(field('Suffisso (facoltativo)')).toHaveCount(0);

  for (const fixed of [DPO_NOTICE, UNIT_HINT, LABEL_HINT, MAILBOX_HINT]) {
    await expect(page.getByText(fixed).first()).toBeVisible();
  }
  // The page of the guide does not exist yet.
  await expect(page.getByRole('link', { name: GUIDE })).toHaveCount(0);
});

test('«Sistema IA» and the instructions follow the services until edited', async () => {
  await service('Gemini Notebook').check();
  await expect(aiSystem()).toHaveValue('Gemini e Gemini Notebook');
  await expect(steps()).toHaveValue(BOTH_STEPS.join('\n'));
  await service('Gemini').uncheck();
  await expect(aiSystem()).toHaveValue('Gemini Notebook');
  await expect(steps()).toHaveValue(NOTEBOOK_STEPS.join('\n'));

  // Each one stops on its own.
  await aiSystem().fill('Assistente della scuola');
  await service('Gemini').check();
  await expect(steps()).toHaveValue(BOTH_STEPS.join('\n'));
  await expect(aiSystem()).toHaveValue('Assistente della scuola');
  await steps().fill('Chiedi aiuto al docente.');
  await service('Gemini Notebook').uncheck();
  await expect(service('Gemini Notebook')).not.toBeChecked();
  await expect(steps()).toHaveValue('Chiedi aiuto al docente.');
  await expect(aiSystem()).toHaveValue('Assistente della scuola');
});

test('the last name follows the name until edited, with an example of the account', async () => {
  await field('Nome').fill('Laboratorio di lettura');
  await expect(label()).toHaveValue('Laboratorio di lettura');
  await expect(example('Laboratorio di lettura')).toBeVisible();
  // Without what Google would not take.
  await field('Nome').fill('Lab <IA>, "prova"');
  await expect(label()).toHaveValue('Lab IA prova');

  await format().selectOption({ label: HEX });
  await expect(example('Lab IA prova', 'hex')).toBeVisible();
  await format().selectOption({ label: SYLLABLES });
  await expect(example('Lab IA prova')).toBeVisible();

  await label().fill('Lettura guidata');
  await expect(example('Lettura guidata')).toBeVisible();
  await field('Nome').fill('Un altro nome');
  await expect(label()).toHaveValue('Lettura guidata');
});

test('wrong values are marked and nothing is sent', async () => {
  const requests: string[] = [];
  const count = (r: { method(): string; url(): string }) => {
    if (r.method() === 'POST' && new URL(r.url()).pathname === '/api/v1/initiatives') {
      requests.push(r.url());
    }
  };
  page.on('request', count);
  try {
    await openGoogleForm();
    const submit = async () => {
      await button(page, 'Crea iniziativa').click();
    };
    const marked = (name: string) => expect(field(name)).toHaveAttribute('aria-invalid', 'true');
    const clean = (name: string) => expect(field(name)).not.toHaveAttribute('aria-invalid', 'true');

    // Everything that is required and empty.
    await submit();
    for (const name of [
      'Nome',
      'Finalità',
      'Coorti',
      'Dominio degli account',
      'Unità organizzativa',
      'Cognome degli account',
    ]) {
      await marked(name);
    }
    for (const name of ['Mail di recupero (facoltativa)', 'Prefisso (facoltativo)']) {
      await clean(name);
    }

    await fillRequired('Iniziativa di prova');
    for (const [name, good, wrong] of [
      ['Dominio degli account', DOMAIN, ['scuola', `@${DOMAIN}`, `${'a'.repeat(56)}.example`]],
      ['Unità organizzativa', UNIT, ['IA/Studenti', '/IA,Studenti', `/${'a'.repeat(200)}`]],
      ['Cognome degli account', 'Prova', ['', 'Uno, due', '=Prova', 'a'.repeat(61)]],
      ['Mail di recupero (facoltativa)', MAILBOX, ['recupero', 'a@scuola', `${MAILBOX},x`]],
      ['Prefisso (facoltativo)', PREFIX, ['Lab-', 'lab.', 'a'.repeat(17)]],
    ] as const) {
      for (const value of wrong) {
        await field(name).fill(value);
        // A field may not let more characters in than allowed.
        if ((await field(name).inputValue()) !== value) continue;
        await submit();
        await marked(name);
        if (name === 'Mail di recupero (facoltativa)') {
          await expect(page.getByText(MAILBOX_ERROR)).toBeVisible();
        }
        await expect(h1(GOOGLE_H1)).toBeVisible();
      }
      // Another field is still wrong, so the good value is checked without creating.
      await field('Finalità').fill('');
      await field(name).fill(good);
      await submit();
      await clean(name);
      await marked('Finalità');
      await field('Finalità').fill('Esercizi guidati di prova.');
    }

    // At least one service.
    await service('Gemini').uncheck();
    await submit();
    await expect(
      services()
        .locator('[aria-invalid="true"]')
        .or(services().and(page.locator('[aria-invalid="true"]')))
        .first(),
    ).toBeVisible();
    await expect(h1(GOOGLE_H1)).toBeVisible();
    expect(requests).toEqual([]);
  } finally {
    page.off('request', count);
  }
});

// ---------- creation, detail and edit ----------

test('the initiative is created with its template and the detail shows it', async () => {
  await openGoogleForm();
  await fillRequired(GOOGLE);
  // Uppercase letters are converted.
  await field('Dominio degli account').fill('IA.Scuola.Example');
  await field('Mail di recupero (facoltativa)').fill('Recupero@Scuola.Example');
  await field('Prefisso (facoltativo)').fill(PREFIX);
  expect(await submitCreation(GOOGLE)).toMatchObject({
    name: GOOGLE,
    ai_system: 'Gemini',
    ai_partner: 'Google',
    requires_initial_password: true,
    id_format: 'syllables',
    id_prefix: PREFIX,
    id_suffix: `@${DOMAIN}`,
    student_instructions: GEMINI_STEPS.join('\n'),
    template_id: 'google-workspace',
    template_params: { services: ['gemini'], org_unit: UNIT, account_label: GOOGLE },
  });

  await expect(page.locator('body')).toContainText(/Modello\s*:?\s*Google Workspace/);
  await expect(button(page, EXPORT)).toBeVisible();
  await expect(button(page, PLAIN_EXPORT)).toHaveCount(0);
  await expect(anyWithdrawButton()).toHaveCount(0);
  await expect(page.getByRole('link', { name: GUIDE })).toHaveCount(0);
});

// ---------- export of the accounts ----------

test('first export: the file for Google, only pseudonyms and texts of the initiative', async () => {
  await generateCredentials(page, [ROSSI, BIANCHI, VERDI].map(fullName));
  const dialog = await openExport(3, 3);
  const reason = dialog.getByRole('combobox', { name: 'Causale', exact: true });
  await expect(reason.locator('option')).toHaveCount(3);
  await expect(reason.locator('option:checked')).toHaveText(
    'Creazione delle utenze sulla piattaforma IA',
  );
  await expect(reason).not.toContainText('Sospensione');
  await dialog.getByLabel('Nota (facoltativa)', { exact: true }).fill('Primo caricamento');

  const file = await saveFile(dialog, SAVED);
  expect(file.request).toMatchObject({ reason: 'platform_provisioning', scope: 'new' });
  expect(file.name).toBe(`utenze-attivita-di-scrittura-${TODAY}.csv`);
  expect(file.csv.startsWith('\uFEFF'), 'the last name has an accent').toBe(true);
  const rows = readGoogleFile(file.csv);
  expect(rows.size).toBe(3);

  // The same usernames and passwords as on the slips.
  await readSlips([ROSSI, BIANCHI, VERDI]);
  expect(accounts.size).toBe(3);
  for (const account of accounts.values()) {
    expect(account.username).toMatch(pseudonymRe('syllables', PREFIX, `@${DOMAIN}`));
    expectInitialPassword(account.password);
    expect(rows.get(account.username)).toEqual(accountCells(account, FIRST_PARAMS));
  }
});

test('nothing to export: a message and no file', async () => {
  const downloads: string[] = [];
  const count = (d: { suggestedFilename(): string }) => downloads.push(d.suggestedFilename());
  page.on('download', count);
  try {
    const dialog = await openExport(0, 3);
    const confirm = button(dialog, 'Esporta');
    if (await confirm.isEnabled()) await confirm.click();
    await stepUpIfAsked(page, text(NOTHING).first().waitFor({ state: 'visible' }), DS);
    if (await dialog.isVisible()) await button(dialog, 'Annulla').click();
    await expect(dialog).toBeHidden();
    expect(downloads).toEqual([]);
  } finally {
    page.off('download', count);
  }
});

test('edit: no domain, format or prefix; the new values are for the next files', async () => {
  await button(page, 'Modifica').click();
  await expect(page).toHaveURL(/\/iniziative\/[^/]+\/modifica$/);
  await expect(field('Nome')).toHaveValue(GOOGLE);
  await expect(service('Gemini')).toBeChecked();
  await expect(service('Gemini Notebook')).not.toBeChecked();
  await expect(field('Unità organizzativa')).toHaveValue(UNIT);
  await expect(label()).toHaveValue(GOOGLE);
  await expect(field('Mail di recupero (facoltativa)')).toHaveValue(MAILBOX);
  await expect(steps()).toHaveValue(GEMINI_STEPS.join('\n'));
  await expect(page.getByText(EDIT_NOTE)).toBeVisible();
  for (const name of [
    'Dominio degli account',
    'Suffisso (facoltativo)',
    'Prefisso (facoltativo)',
  ]) {
    await expect(field(name)).toHaveCount(0);
  }
  await expect(format()).toHaveCount(0);
  await expect(page.getByRole('checkbox', { name: /password/i })).toHaveCount(0);

  // The last name does not follow the name any more.
  await field('Nome').fill('Un altro nome');
  await expect(label()).toHaveValue(GOOGLE);
  await field('Nome').fill(GOOGLE);

  await field('Unità organizzativa').fill(NEW_UNIT);
  await label().fill(NEW_LABEL);
  await field('Mail di recupero (facoltativa)').fill(NEW_MAILBOX);
  const saved = answerTo(page, 'PUT', /^\/api\/v1\/initiatives\/[^/]+$/);
  await button(page, 'Salva').click();
  const response = await saved;
  expect(response.status()).toBe(200);
  expect(await response.json()).toMatchObject({
    template_id: 'google-workspace',
    id_suffix: `@${DOMAIN}`,
    template_params: {
      services: ['gemini'],
      org_unit: NEW_UNIT,
      account_label: NEW_LABEL,
      recovery_email: NEW_MAILBOX,
    },
  });
  await expect(h1(GOOGLE)).toBeVisible();
});

test('second export: only the new account and the one with a new password', async () => {
  await openInitiative(page, GOOGLE);
  await generateCredentials(page, [fullName(PRIMO)]);

  await button(credentialRow(page, fullName(VERDI)), 'Nuova password').click();
  await confirmAction(page, CONFIRM.newPassword(fullName(VERDI)));
  const created = page.getByRole('dialog', { name: 'Nuova password', exact: true });
  await stepUpIfAsked(page, created.waitFor({ state: 'visible' }), DS);
  const shown = await created.getByLabel('Password iniziale', { exact: true }).innerText();
  await button(created, 'Chiudi').click();
  await expect(created).toBeHidden();
  const verdi = { ...accounts.get(VERDI)!, password: shown.replace(/\s/g, '') };
  expect(verdi.password).not.toBe(accounts.get(VERDI)!.password);
  accounts.set(VERDI, verdi);

  const file = await saveFile(await openExport(2, 4), SAVED);
  expect(file.request.scope).toBe('new');
  expect(file.csv.startsWith('\uFEFF'), 'only ASCII characters').toBe(false);
  const rows = readGoogleFile(file.csv);
  expect(rows.size).toBe(2);
  expect(rows.get(verdi.username)).toEqual(accountCells(verdi, NEW_PARAMS));
  rows.delete(verdi.username);
  const [username, cells] = [...rows][0]!;
  expect([...accounts.values()].map((a) => a.username)).not.toContain(username);
  const primo = { username, password: cells['Password [Required]'] ?? '' };
  expect(username).toMatch(pseudonymRe('syllables', PREFIX, `@${DOMAIN}`));
  expectInitialPassword(primo.password);
  expect(cells).toEqual(accountCells(primo, NEW_PARAMS));
  accounts.set(PRIMO, primo);
});

test('«Tutti gli account attivi» gives every account again, with a warning', async () => {
  const dialog = await openExport(0, 4);
  await chooseSecondScope(dialog);
  await expect(dialog.getByText(RESET_WARNING)).toBeVisible();
  const file = await saveFile(dialog, SAVED);
  expect(file.request.scope ?? 'all').toBe('all');
  const rows = readGoogleFile(file.csv);
  expect(rows.size).toBe(4);
  for (const account of accounts.values()) {
    expect(rows.get(account.username)).toEqual(accountCells(account, NEW_PARAMS));
  }
});

// ---------- accounts to suspend ----------

test('a revoked account that was exported goes into the file to suspend it', async () => {
  // Never exported: there is nothing to suspend on Google.
  await generateCredentials(page, [fullName(TERZO)]);
  await revoke(TERZO);
  await expect(anyWithdrawButton()).toHaveCount(0);

  await revoke(ROSSI);
  await expect(withdrawButton(1)).toBeVisible();
  const dialog = await openWithdrawal(1, 1);
  // There is only one reason.
  await expect(dialog.getByRole('combobox', { name: 'Causale', exact: true })).toHaveCount(0);
  await dialog.getByLabel('Nota (facoltativa)', { exact: true }).fill('Prova di sospensione');

  const file = await saveFile(dialog, WITHDRAWN);
  expect(file.request).toMatchObject({ reason: 'platform_withdrawal', scope: 'withdraw' });
  expect(file.name).toBe(`sospensione-attivita-di-scrittura-${TODAY}.csv`);
  const { username } = accounts.get(ROSSI)!;
  expect([...readGoogleFile(file.csv)]).toEqual([[username, withdrawalCells(username)]]);
});

test('then none is left, and «Tutti gli account da sospendere» gives the file again', async () => {
  await expect(withdrawButton(0)).toBeVisible();
  const dialog = await openWithdrawal(0, 1);
  await chooseSecondScope(dialog);
  const file = await saveFile(dialog, WITHDRAWN);
  expect(file.request).toMatchObject({ reason: 'platform_withdrawal', scope: 'withdraw_all' });
  const { username } = accounts.get(ROSSI)!;
  expect([...readGoogleFile(file.csv)]).toEqual([[username, withdrawalCells(username)]]);
  await expect(withdrawButton(0)).toBeVisible();
});

test('a replaced account: the old one to suspend, the new one to create', async () => {
  await button(credentialRow(page, fullName(BIANCHI)), 'Sostituisci').click();
  await confirmAction(page, CONFIRM.replace(fullName(BIANCHI)));
  await stepUpIfAsked(page, withdrawButton(1).waitFor({ state: 'visible' }), DS);

  const accountsDialog = await openExport(1, 3);
  await button(accountsDialog, 'Annulla').click();
  await expect(accountsDialog).toBeHidden();
  const withdrawal = await openWithdrawal(1, 2);
  await button(withdrawal, 'Annulla').click();
  await expect(withdrawal).toBeHidden();
  // Cancelled: nothing counts as exported.
  await expect(withdrawButton(1)).toBeVisible();
});

// ---------- without a template ----------

test('an initiative without a template still has the CSV of slice 2', async () => {
  await createInitiative(page, PLAIN, 'tut-');
  await expect(page.locator('body')).not.toContainText('Google Workspace');
  await expect(button(page, EXPORT)).toHaveCount(0);
  await generateCredentials(page, [fullName(ROSSI)]);

  await button(page, PLAIN_EXPORT).click();
  const dialog = page.getByRole('dialog', { name: 'Esporta le utenze', exact: true });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByText(SCOPES)).toHaveCount(0);
  const file = await saveFile(dialog, SAVED);
  expect(file.request.scope ?? 'all').toBe('all');
  expect(file.name).toBe(`utenze-tutor-di-scienze-${TODAY}.csv`);
  const { header, rows } = parseExportCsv(file.csv);
  expect(header).toBe('NOME_UTENTE_IA,PASSWORD_INIZIALE');
  expect(rows).toHaveLength(1);
  expect(rows[0]).toHaveLength(2);
  expect(rows[0]![0]).toMatch(pseudonymRe('base32', 'tut-'));
  expectInitialPassword(rows[0]![1]!);

  await revoke(ROSSI);
  await expect(anyWithdrawButton()).toHaveCount(0);
});

// ---------- closing of the year ----------

test('Gemini Notebook, hexadecimal, no prefix and no recovery email', async () => {
  await openGoogleForm();
  await fillRequired(NOTEBOOK);
  await service('Gemini Notebook').check();
  await service('Gemini').uncheck();
  await format().selectOption({ label: HEX });
  expect(await submitCreation(NOTEBOOK)).toMatchObject({
    ai_system: 'Gemini Notebook',
    id_format: 'hex',
    student_instructions: NOTEBOOK_STEPS.join('\n'),
    template_params: { services: ['gemini-notebook'], org_unit: UNIT, account_label: NOTEBOOK },
  });

  await generateCredentials(page, [VERDI, PRIMO].map(fullName));
  const rows = readGoogleFile((await saveFile(await openExport(2, 2), SAVED)).csv);
  expect(rows.size).toBe(2);
  for (const [username, cells] of rows) {
    expect(username).toMatch(pseudonymRe('hex', '', `@${DOMAIN}`));
    expectInitialPassword(cells['Password [Required]'] ?? '');
    expect(cells).toEqual({
      'First Name [Required]': username.split('-')[0],
      'Last Name [Required]': NOTEBOOK,
      'Email Address [Required]': username,
      'Password [Required]': cells['Password [Required]'],
      'Org Unit Path [Required]': UNIT,
      'Change Password at Next Sign-In': 'TRUE',
    });
  }
  // All of them to suspend, none still active.
  for (const s of [VERDI, PRIMO]) await revoke(s);
  await expect(withdrawButton(2)).toBeVisible();
});

test('the first step of the closing tells the accounts still on Google', async () => {
  const TO_WITHDRAW = 'Account da sospendere su Google';
  const STILL_ACTIVE = 'Account ancora attivi su Google';
  const link = (scope: Page | Locator, name: string) =>
    scope.locator(`a[href*="/iniziative/${ids.get(name)!}"]`);
  const notice = (title: string, count: number) => new RegExp(`${title}:\\s*${count}(?!\\d)`);
  /** The smallest element with the notice and the link to the initiative. */
  const noticeOf = (title: string, count: number, name: string) =>
    page
      .locator('body *')
      .filter({ hasText: notice(title, count) })
      .filter({ has: link(page, name) })
      .last();

  const startClosing = async () => {
    await openSection(page, YEAR_PAGE);
    await action(openYearRow(page, YEAR), `Chiudi l'anno ${YEAR}`).click();
    await expect(h2('Che cosa viene distrutto')).toBeVisible();
  };
  await startClosing();

  // GOOGLE: the old account of Bianchi; Verdi and Sintetico are still active.
  // NOTEBOOK: both accounts are revoked, so there is no second notice.
  for (const [title, count, name, other] of [
    [TO_WITHDRAW, 1, GOOGLE, NOTEBOOK],
    [STILL_ACTIVE, 2, GOOGLE, NOTEBOOK],
    [TO_WITHDRAW, 2, NOTEBOOK, GOOGLE],
  ] as const) {
    const found = noticeOf(title, count, name);
    await expect(found, `«${title}» of ${name}`).toBeVisible();
    await expect(link(found, name).first()).toBeVisible();
    await expect(link(found, other)).toHaveCount(0);
  }
  await expect(page.getByText(new RegExp(`${STILL_ACTIVE}:`))).toHaveCount(1);
  await expect(
    page.getByText(
      'Se non continua nel nuovo anno con gli stessi account, prima di chiudere porta la scadenza a oggi: da domani puoi esportare il file per sospenderli.',
    ),
  ).toBeVisible();
  // Only the initiatives with a template.
  await expect(page.locator('body')).not.toContainText(PLAIN);

  await link(noticeOf(TO_WITHDRAW, 1, GOOGLE), GOOGLE)
    .first()
    .click();
  await expect(page).toHaveURL(new RegExp(`/iniziative/${ids.get(GOOGLE)!}`));
  await expect(h1(GOOGLE)).toBeVisible();
  await expect(withdrawButton(1)).toBeVisible();

  // They do not stop the closing. Every initiative expires within the year.
  await startClosing();
  await button(page, 'Avanti').click();
  await expect(h2('Conferma')).toBeVisible();
});

// ---------- accessibility and network ----------

// The violations are soft failures and a failure skips the serial tests after it: these are last.
test('axe: menu, form, errors and the export dialogs', async () => {
  await openSection(page, 'Iniziative IA');
  await openMenu();
  await expectAccessible(page, 'Scegli la piattaforma');
  await googleLink().click();
  await expect(h1(GOOGLE_H1)).toBeVisible();
  await expectAccessible(page, GOOGLE_H1);
  await button(page, 'Crea iniziativa').click();
  await expect(field('Dominio degli account')).toHaveAttribute('aria-invalid', 'true');
  await expectAccessible(page, `${GOOGLE_H1}, con errori`);

  await openInitiative(page, GOOGLE);
  await button(page, 'Modifica').click();
  await expect(page.getByText(EDIT_NOTE)).toBeVisible();
  await expectAccessible(page, 'Modifica iniziativa con Google Workspace');

  await openInitiative(page, GOOGLE);
  const accountsDialog = await openExport(1, 3);
  await chooseSecondScope(accountsDialog);
  await expectAccessible(page, EXPORT);
  await button(accountsDialog, 'Annulla').click();
  await expect(accountsDialog).toBeHidden();
  const withdrawal = await openWithdrawal(1, 2);
  await expectAccessible(page, WITHDRAW);
  await button(withdrawal, 'Annulla').click();
  await expect(withdrawal).toBeHidden();
});

test('no request has left the server of the school', () => {
  expect(outside).toEqual([]);
});
