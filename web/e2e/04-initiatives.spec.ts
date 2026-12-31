import {
  expect,
  test,
  type Download,
  type Locator,
  type Page,
  type Request,
} from '@playwright/test';
import * as fs from 'node:fs';
import {
  SCHOOL,
  loginAsPrincipal,
  selectOptionMatching,
  selectedOptionText,
  unlock,
} from './helpers/app';
import { cardRow, openStudent } from './helpers/cards';
import {
  CONFIRM,
  confirmAction,
  confirmationDialog,
  expectConfirmation,
} from './helpers/confirmations';
import {
  PASSWORD_ALPHABET,
  expectDateValue,
  expectDigitsBold,
  expectInitialPassword,
  fillDate,
  itDate,
  parseExportCsv,
  pseudonymRe,
  schoolYearEndYear,
  stepUpIfAsked,
  todayRome,
} from './helpers/initiatives';
import { drawnAfterLabel, expectRequiredFields } from './helpers/required';
import {
  AI_WARNING,
  DEFAULT_INSTRUCTIONS,
  DEFAULT_INSTRUCTIONS_NO_PASSWORD,
  expectInstructionsSlot,
  expectPrintedLayout,
  expectSlipTexts,
  instructionSlots,
  lineCount,
  panel,
  slipUsername,
  slips,
  withPrintLayout,
} from './helpers/slips';
import { expectTab, initiativeTab, initiativeTabs, openTab } from './helpers/tabs';
import {
  LOOKUP_PAGE,
  fillPseudonymLookup,
  openSection,
  resultRegion,
  retrieveButton,
  search,
  searchButton,
} from './helpers/teachers';

/**
 * AI initiatives and credentials (US-16, 18, 20–26) — docs/specs/fetta-2.md §6.
 * Runs after 03-students, which leaves these students in the current year:
 *   Rossi Maria 4D Informatico · Bianchi Luca 2A Linguistico · Èrcoli Giulia 1A Informatico ·
 *   Verdi Anna 2A Linguistico · Sintetico Primo, Sintetico Secondo 3C Musicale · Fittizio Terzo (no class).
 * One page shared by the serial tests below. All data is synthetic.
 */
test.describe.configure({ mode: 'serial' });

const END_YEAR = schoolYearEndYear();
const YEAR_END = `${END_YEAR}-08-31`;
const AFTER_YEAR_END = `${END_YEAR}-09-01`;

const A = {
  name: 'Laboratorio di scrittura con IA',
  system: 'Assistente di scrittura',
  partner: 'Fornitore Sintetico Srl',
  purpose: 'Esercitazioni di scrittura argomentativa con supporto di un assistente.',
  cohorts: 'Classi del triennio coinvolte nel laboratorio.',
  description: 'Laboratorio sperimentale di prova.',
  prefix: 'lab-',
  suffix: '@scuola.example.org',
  format: 'base32' as const,
  overrideReason: 'Il laboratorio prosegue nella prima settimana di settembre.',
};
const B = {
  name: 'Assistente di matematica',
  system: 'Tutor di matematica',
  partner: 'Altro Fornitore Sintetico',
  purpose: 'Esercizi guidati di algebra.',
  cohorts: 'Classi seconde.',
  format: 'syllables' as const,
};
/** The longest username allowed (16 + 47 + 64 characters) and a name on two lines. */
const C = {
  name: 'Officina di scrittura creativa e di traduzione assistita per le classi prime',
  system: 'Traduttore di prova',
  partner: 'Terzo Fornitore Sintetico',
  purpose: 'Esercizi di traduzione.',
  cohorts: 'Classi prime.',
  prefix: 'lab.sintetico-26',
  suffix: '@studenti.istituto-comprensivo-sintetico-di-prova.it.example.org',
  format: 'syllables' as const,
};
/** As many and as long as allowed: 4 lines of 60 characters. */
const LONGEST_INSTRUCTIONS = [
  'Accedi dal sito della scuola con il nome utente qui accanto.',
  'Cambia subito la password e non darla a nessun tuo compagno.',
  "Usa l'assistente solo per le attività assegnate dal docente.",
  'Se qualcosa non funziona avvisa subito il docente di classe.',
];
const TOO_MANY_LINES = 'Al massimo 4 righe.';
const lineTooLong = (n: number) => `Riga ${n}: al massimo 60 caratteri.`;

/** Text of «Esporta le utenze», with or without initial passwords. */
const exportText = (passwords: boolean) =>
  `Il file contiene solo i nomi utente IA${passwords ? ' e le password iniziali' : ''} delle credenziali attive. L'esportazione viene registrata.`;

const STUDENT_NAMES = [
  'Rossi',
  'Maria',
  'Bianchi',
  'Luca',
  'Èrcoli',
  'Giulia',
  'Verdi',
  'Anna',
  'Sintetico',
  'Primo',
  'Secondo',
  'Fittizio',
  'Terzo',
];
const PERSONAL_DATA_WARNING =
  'Non inserire nomi o altri dati personali: questo testo viene riportato nel verbale.';
const SUFFIX_ERROR =
  'Solo lettere, cifre e i simboli _ . -, con al massimo una @ seguita dal dominio; al massimo 64 caratteri.';

let page: Page;
/** Username of Rossi Maria in initiative A, from the reprinted slip. */
let rossiUsername = '';
/** Username of Verdi Anna in initiative B, from the CSV export. */
let verdiUsername = '';
/** Pseudonym → initial password, from the CSV export of initiative A. */
const exportedA = new Map<string, string>();
const generationBodies: string[] = [];

test.beforeAll(async ({ browser }) => {
  page = await browser.newPage();
  // Count print requests instead of opening the system dialog.
  await page.addInitScript(() => {
    const w = window as unknown as { __printCalls: number; print: () => void };
    w.__printCalls = 0;
    w.print = () => {
      w.__printCalls++;
    };
  });
  page.on('request', (req) => {
    if (
      req.method() === 'POST' &&
      /\/api\/v1\/initiatives\/[^/]+\/credentials$/.test(new URL(req.url()).pathname)
    ) {
      generationBodies.push(req.postData() ?? '');
    }
  });
  await loginAsPrincipal(page);
});

test.afterAll(async () => {
  await page.close();
});

// ---------- locators and small helpers ----------

const nav = () => page.getByRole('navigation', { name: 'Sezioni' });
const listH1 = () => page.getByRole('heading', { level: 1, name: 'Iniziative IA', exact: true });
const listTable = () =>
  page
    .getByRole('table')
    .filter({ has: page.getByRole('columnheader', { name: 'Sistema IA', exact: true }) });
const listRow = (name: string) =>
  listTable()
    .getByRole('row')
    .filter({ has: page.getByRole('link', { name, exact: true }) });

// «Credenziale» tells it apart from the «Docenti abilitati» table of slice 3.
const credTable = () =>
  page
    .getByRole('table')
    .filter({ has: page.getByRole('columnheader', { name: 'Credenziale', exact: true }) });
const credRows = () =>
  credTable()
    .getByRole('row')
    .filter({ hasNot: page.getByRole('columnheader') });
const credRow = (name: string) => credRows().filter({ hasText: name });
const filter = (name: string) => page.getByRole('combobox', { name, exact: true });
const CLASS_FILTERS = ['Anno di corso', 'Sezione', 'Indirizzo'];
const genButton = () => page.getByRole('button', { name: /^Genera credenziali \(\d+\)$/ });
const printButton = () => page.getByRole('button', { name: /^Stampa tagliandi \(\d+\)$/ });
const exportButton = () =>
  page.getByRole('button', { name: 'Esporta CSV per la piattaforma', exact: true });
const previewH2 = () =>
  page.getByRole('heading', { level: 2, name: 'Tagliandi da consegnare', exact: true });

async function goToList(): Promise<void> {
  await nav().getByRole('link', { name: 'Iniziative IA', exact: true }).click();
  await expect(page).toHaveURL(/\/iniziative$/);
  await expect(listH1()).toBeVisible();
}

async function goToDetail(name: string): Promise<void> {
  await goToList();
  await listRow(name).getByRole('link', { name, exact: true }).click();
  await expect(page).toHaveURL(/\/iniziative\/[^/]+$/);
  await expect(page.getByRole('heading', { level: 1, name, exact: true })).toBeVisible();
  await expect(
    page.getByRole('heading', { level: 2, name: 'Studenti e credenziali', exact: true }),
  ).toBeVisible();
}

/** Shows the students of every class. */
async function showAllClasses(): Promise<void> {
  for (const name of CLASS_FILTERS) await selectOptionMatching(filter(name), /^Tutt[ie]$/);
}

/** Shows the students of one class, by year and section. */
async function showClass(grade: number, section: string): Promise<void> {
  await selectOptionMatching(filter('Anno di corso'), new RegExp(`^\\D*${grade}\\D*$`));
  await selectOptionMatching(filter('Sezione'), new RegExp(`^${section}$`));
}

/** Shows all classes and selects exactly the given students. */
async function selectOnly(names: string[]): Promise<void> {
  await showAllClasses();
  await expect(credRows()).toHaveCount(7);
  const boxes = credRows().getByRole('checkbox');
  for (let i = 0; i < (await boxes.count()); i++) await boxes.nth(i).setChecked(false);
  for (const n of names) await credRow(n).getByRole('checkbox').check();
}

const instructionsField = () =>
  page.getByRole('textbox', { name: 'Istruzioni per lo studente', exact: true });
const needsPassword = () =>
  page.getByRole('checkbox', { name: 'Serve una password iniziale', exact: true });
const slipPreview = () =>
  page.getByRole('region', { name: 'Anteprima del tagliando', exact: true });

/** Fills invalid instructions, then checks each error after pressing `submit`. */
async function expectInstructionErrors(submit: string): Promise<void> {
  const field = instructionsField();
  const url = page.url();
  for (const [text, message, other] of [
    ['Uno\nDue\nTre\nQuattro\nCinque', TOO_MANY_LINES, lineTooLong(1)],
    [`Uno\n\n${'a'.repeat(61)}\n${'b'.repeat(61)}`, lineTooLong(2), TOO_MANY_LINES],
  ]) {
    await field.fill(text);
    await page.getByRole('button', { name: submit, exact: true }).click();
    await expect(field).toHaveAttribute('aria-invalid', 'true');
    await expect(page.getByText(message, { exact: true })).toBeVisible();
    await expect(page.getByText(other, { exact: true })).toHaveCount(0);
    await expect(page).toHaveURL(url);
  }
}

/** Opens «Modifica» of the initiative on screen. */
async function openEdit(): Promise<void> {
  await page.getByRole('button', { name: 'Modifica', exact: true }).click();
  await expect(
    page.getByRole('heading', { level: 1, name: 'Modifica iniziativa', exact: true }),
  ).toBeVisible();
}

/** Presses «Salva» and returns the instructions sent to the server (absent = ''). */
async function saveEdit(): Promise<string> {
  const saved = page.waitForResponse(
    (r) =>
      r.request().method() === 'PUT' &&
      /\/api\/v1\/initiatives\/[^/]+$/.test(new URL(r.url()).pathname),
  );
  await page.getByRole('button', { name: 'Salva', exact: true }).click();
  const response = await saved;
  expect(response.ok()).toBe(true);
  await expect(page).toHaveURL(/\/iniziative\/[^/]+$/);
  const body = JSON.parse(response.request().postData() ?? '{}') as {
    student_instructions?: string;
  };
  return body.student_instructions ?? '';
}

/** First print of the selected students: opens the preview of the slips. */
async function openFirstPrint(count: number): Promise<void> {
  await expect(printButton()).toHaveAccessibleName(`Stampa tagliandi (${count})`);
  await printButton().click();
  await confirmAction(page, CONFIRM.print(count));
  await stepUpIfAsked(page, previewH2().waitFor({ state: 'visible' }));
}

async function closePreview(): Promise<void> {
  await page.getByRole('button', { name: 'Chiudi', exact: true }).click();
  await expect(previewH2()).toHaveCount(0);
  await expect(page.getByLabel('Nome utente', { exact: true })).toHaveCount(0);
}

async function expectNoPseudonymsOnPage(): Promise<void> {
  const body = (await page.locator('body').innerText()) ?? '';
  for (const id of exportedA.keys()) expect(body).not.toContain(id);
}

// ---------- tests ----------

test('«Iniziative IA» in the navigation, empty list', async () => {
  const links = await nav().getByRole('link').allInnerTexts();
  const names = links.map((t) => t.trim());
  const students = names.indexOf('Studenti e classi');
  expect(students).toBeGreaterThanOrEqual(0);
  expect(names[students + 1]).toBe('Iniziative IA');

  await goToList();
  await expect(page.getByText('Nessuna iniziativa per questo anno')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Nuova iniziativa', exact: true })).toBeVisible();
});

test('creation form: student instructions and preview of the slip (US-16)', async () => {
  await page.getByRole('button', { name: 'Nuova iniziativa', exact: true }).click();
  await expect(
    page.getByRole('heading', { level: 1, name: 'Nuova iniziativa', exact: true }),
  ).toBeVisible();
  const field = instructionsField();
  const preview = slipPreview();
  // The spec does not say whether the box starts checked.
  await needsPassword().check();
  await expect(field).toHaveValue(DEFAULT_INSTRUCTIONS.join('\n'));
  await expect(
    page.getByText(
      'Stampate sul tagliando, un punto per riga: al massimo 4 righe di 60 caratteri. Se lasci vuoto si usa il testo predefinito.',
    ),
  ).toBeVisible();

  await expect(preview).toBeVisible();
  await expect(preview).toContainText('Cognome Nome');
  await expect(preview).toContainText('3A', { useInnerText: true });
  const points = preview.getByRole('listitem');
  await expect(points).toHaveText(DEFAULT_INSTRUCTIONS);

  // The preview follows the text, trimmed and without empty lines; the warning stays.
  const expectWarning = async () => {
    for (const s of AI_WARNING) await expect(preview).toContainText(s);
  };
  await expectWarning();
  await field.fill('  Porta il tablet.  \n\nChiedi aiuto al docente.\n');
  await expect(points).toHaveText(['Porta il tablet.', 'Chiedi aiuto al docente.']);
  await expectWarning();
  await field.fill('');
  await expect(points).toHaveText(DEFAULT_INSTRUCTIONS);
  await expectWarning();

  // Name, expiry, password and username format.
  await page.getByLabel('Nome', { exact: true }).fill('Iniziativa in anteprima');
  await expect(preview).toContainText('Iniziativa in anteprima');
  const expiry = page.getByLabel('Scadenza', { exact: true });
  await expect(preview).toContainText(`Valida fino al ${itDate(YEAR_END)}`);
  await fillDate(expiry, AFTER_YEAR_END);
  await expect(preview).toContainText(`Valida fino al ${itDate(AFTER_YEAR_END)}`);
  const password = needsPassword();
  await password.setChecked(true);
  await expect(preview.getByLabel('Password iniziale', { exact: true })).toBeVisible();
  await password.setChecked(false);
  await expect(preview.getByLabel('Password iniziale', { exact: true })).toHaveCount(0);
  for (const [label, format] of [
    ['Esadecimale, 32 caratteri', 'hex'],
    ['Sillabe, 47 caratteri', 'syllables'],
    ['Base32, 26 caratteri', 'base32'],
  ] as const) {
    await page
      .getByRole('combobox', { name: 'Formato del nome utente IA', exact: true })
      .selectOption({ label });
    await expect.poll(() => slipUsername(preview)).toMatch(pseudonymRe(format, ''));
  }

  await expectInstructionErrors('Crea iniziativa');
  // Empty lines do not count; the form stays open for the other missing fields.
  await field.fill('Uno\n\nDue\n\nTre\n\nQuattro\n');
  await page.getByRole('button', { name: 'Crea iniziativa', exact: true }).click();
  await expect(page.getByLabel('Sistema IA', { exact: true })).toHaveAttribute(
    'aria-invalid',
    'true',
  );
  await expect(field).not.toHaveAttribute('aria-invalid', 'true');
  for (const message of [TOO_MANY_LINES, lineTooLong(1), lineTooLong(2)]) {
    await expect(page.getByText(message, { exact: true })).toHaveCount(0);
  }
  await page.getByRole('button', { name: 'Annulla', exact: true }).click();
  await expect(listH1()).toBeVisible();
  await expect(page.getByText('Nessuna iniziativa per questo anno')).toBeVisible();
});

test('the default instructions follow «Serve una password iniziale», another text stays (US-16)', async () => {
  await goToList();
  await page.getByRole('button', { name: 'Nuova iniziativa', exact: true }).click();
  const field = instructionsField();
  const points = slipPreview().getByRole('listitem');
  const withPassword = DEFAULT_INSTRUCTIONS;
  const without = DEFAULT_INSTRUCTIONS_NO_PASSWORD;
  // Untouched, the text is the one for the box as proposed.
  await expect(field).toHaveValue(
    ((await needsPassword().isChecked()) ? withPassword : without).join('\n'),
  );

  await needsPassword().check();
  await expect(field).toHaveValue(withPassword.join('\n'));
  await needsPassword().uncheck();
  await expect(field).toHaveValue(without.join('\n'));
  await expect(points).toHaveText(without);
  for (const point of await points.all()) await expect(point).not.toContainText(/password/i);
  await needsPassword().check();
  await expect(field).toHaveValue(withPassword.join('\n'));
  await expect(points).toHaveText(withPassword);

  // An empty field takes the other default text too.
  await field.fill('');
  await needsPassword().uncheck();
  await expect(field).toHaveValue(without.join('\n'));

  const own = 'Porta il tablet.\nChiedi aiuto al docente.';
  await field.fill(own);
  for (const checked of [true, false]) {
    await needsPassword().setChecked(checked);
    await expect(field).toHaveValue(own);
    await expect(points).toHaveText(own.split('\n'));
  }
  await page.getByRole('button', { name: 'Annulla', exact: true }).click();
  await expect(listH1()).toBeVisible();
});

test('create form: fields, warnings, username example, override reason only after 31/08 (US-16)', async () => {
  await page.getByRole('button', { name: 'Nuova iniziativa', exact: true }).click();
  await expect(page).toHaveURL(/\/iniziative\/nuova$/);
  await expect(
    page.getByRole('heading', { level: 1, name: 'Nuova iniziativa', exact: true }),
  ).toBeVisible();

  for (const label of [
    'Nome',
    'Sistema IA',
    'Partner IA',
    'Finalità',
    'Coorti',
    'Descrizione (facoltativa)',
    'Scadenza',
    'Prefisso (facoltativo)',
    'Suffisso (facoltativo)',
  ]) {
    await expect(page.getByLabel(label, { exact: true })).toBeVisible();
  }
  await expect(
    page.getByRole('checkbox', { name: 'Serve una password iniziale', exact: true }),
  ).toBeVisible();
  const format = page.getByRole('combobox', { name: 'Formato del nome utente IA', exact: true });
  await expect(format.locator('option')).toHaveText([
    'Esadecimale, 32 caratteri',
    'Base32, 26 caratteri',
    'Sillabe, 47 caratteri',
  ]);
  // Under «Finalità», «Coorti» and «Descrizione».
  await expect(page.getByText(PERSONAL_DATA_WARNING, { exact: true })).toHaveCount(3);
  await expect(page.getByText(PERSONAL_DATA_WARNING, { exact: true }).first()).toBeVisible();

  // Expiry prefilled with the end of the school year; no override reason.
  const expiry = page.getByLabel('Scadenza', { exact: true });
  await expectDateValue(expiry, YEAR_END);
  const reason = page.getByLabel('Motivo della proroga', { exact: true });
  await expect(reason).toBeHidden();

  // Required fields are marked before saving; the asterisk is only drawn.
  await expectRequiredFields(
    page,
    ['Nome', 'Sistema IA', 'Partner IA', 'Finalità', 'Coorti', 'Scadenza'],
    [
      'Descrizione (facoltativa)',
      'Prefisso (facoltativo)',
      'Suffisso (facoltativo)',
      'Formato del nome utente IA',
    ],
  );
  await expect(page.getByRole('textbox', { name: 'Nome', exact: true })).toBeVisible();
  expect(await drawnAfterLabel(page.getByLabel('Nome', { exact: true }))).toContain('*');
  expect(
    await drawnAfterLabel(page.getByLabel('Descrizione (facoltativa)', { exact: true })),
  ).not.toContain('*');

  // Empty form: errors next to the fields.
  await page.getByRole('button', { name: 'Crea iniziativa', exact: true }).click();
  await expect(page.getByLabel('Nome', { exact: true })).toHaveAttribute('aria-invalid', 'true');
  await expect(page).toHaveURL(/\/iniziative\/nuova$/);

  // The suffix is optional, but must be well formed.
  const suffix = page.getByLabel('Suffisso (facoltativo)', { exact: true });
  const suffixError = page.getByText(SUFFIX_ERROR, { exact: true });
  await expect(
    page.getByText('Per esempio @scuola.edu.it, se la piattaforma vuole un indirizzo mail.'),
  ).toBeVisible();
  await expect(suffix).toHaveValue('');
  await expect(suffixError).toHaveCount(0);
  for (const invalid of ['@scuola@example.org', '@', 'a b', 'a'.repeat(65)]) {
    await suffix.fill(invalid);
    await page.getByRole('button', { name: 'Crea iniziativa', exact: true }).click();
    await expect(suffix).toHaveAttribute('aria-invalid', 'true');
    await expect(suffixError).toBeVisible();
  }
  await expect(page).toHaveURL(/\/iniziative\/nuova$/);
  await suffix.fill('');

  // Username example follows the format, the prefix and the suffix.
  const example = page.getByText(/^Esempio: /);
  const exampleValue = async () => (await example.innerText()).replace(/^Esempio:\s*/, '').trim();
  await format.selectOption({ label: 'Esadecimale, 32 caratteri' });
  await page.getByLabel('Prefisso (facoltativo)', { exact: true }).fill('');
  await expect.poll(exampleValue).toMatch(pseudonymRe('hex', ''));
  await format.selectOption({ label: 'Sillabe, 47 caratteri' });
  await expect.poll(exampleValue).toMatch(pseudonymRe('syllables', ''));
  await format.selectOption({ label: 'Base32, 26 caratteri' });
  await page.getByLabel('Prefisso (facoltativo)', { exact: true }).fill(A.prefix);
  await expect.poll(exampleValue).toMatch(pseudonymRe('base32', A.prefix));
  await suffix.fill(A.suffix);
  await expect.poll(exampleValue).toMatch(pseudonymRe('base32', A.prefix, A.suffix));

  // A date after 31/08 needs a reason; back to 31/08 it disappears.
  await fillDate(expiry, AFTER_YEAR_END);
  await expect(reason).toBeVisible();
  await fillDate(expiry, YEAR_END);
  await expect(reason).toBeHidden();
  await fillDate(expiry, AFTER_YEAR_END);
  await expect(reason).toBeVisible();
  await expect(reason).toHaveAttribute('aria-required', 'true');

  await page.getByLabel('Nome', { exact: true }).fill(A.name);
  await page.getByLabel('Sistema IA', { exact: true }).fill(A.system);
  await page.getByLabel('Partner IA', { exact: true }).fill(A.partner);
  await page.getByLabel('Finalità', { exact: true }).fill(A.purpose);
  await page.getByLabel('Coorti', { exact: true }).fill(A.cohorts);
  await page.getByLabel('Descrizione (facoltativa)', { exact: true }).fill(A.description);
  await page.getByRole('checkbox', { name: 'Serve una password iniziale', exact: true }).check();

  // Reason required when visible.
  await page.getByRole('button', { name: 'Crea iniziativa', exact: true }).click();
  await expect(reason).toHaveAttribute('aria-invalid', 'true');
  await expect(suffix).not.toHaveAttribute('aria-invalid', 'true');
  await expect(suffixError).toHaveCount(0);
  await expect(page).toHaveURL(/\/iniziative\/nuova$/);

  await reason.fill(A.overrideReason);
  const created = page.waitForResponse(
    (r) => r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/v1/initiatives',
  );
  await page.getByRole('button', { name: 'Crea iniziativa', exact: true }).click();
  const response = await created;
  expect(response.status()).toBe(201);
  const sent = JSON.parse(response.request().postData() ?? '{}') as {
    student_instructions?: string;
  };
  expect(sent).toMatchObject({ id_prefix: A.prefix, id_suffix: A.suffix });
  // Default instructions are stored as an empty text.
  expect(sent.student_instructions ?? '').toBe('');
  await expect(page).not.toHaveURL(/\/iniziative\/nuova$/);
});

test('second initiative: syllables, no password, no prefix or suffix', async () => {
  await goToList();
  await page.getByRole('button', { name: 'Nuova iniziativa', exact: true }).click();
  await expect(
    page.getByRole('heading', { level: 1, name: 'Nuova iniziativa', exact: true }),
  ).toBeVisible();
  await page.getByLabel('Nome', { exact: true }).fill(B.name);
  await page.getByLabel('Sistema IA', { exact: true }).fill(B.system);
  await page.getByLabel('Partner IA', { exact: true }).fill(B.partner);
  await page.getByLabel('Finalità', { exact: true }).fill(B.purpose);
  await page.getByLabel('Coorti', { exact: true }).fill(B.cohorts);
  await page
    .getByRole('checkbox', { name: 'Serve una password iniziale', exact: true })
    .setChecked(false);
  await page
    .getByRole('combobox', { name: 'Formato del nome utente IA', exact: true })
    .selectOption({ label: 'Sillabe, 47 caratteri' });
  await page.getByLabel('Prefisso (facoltativo)', { exact: true }).fill('');
  await expect(page.getByLabel('Suffisso (facoltativo)', { exact: true })).toHaveValue('');
  await expectDateValue(page.getByLabel('Scadenza', { exact: true }), YEAR_END);
  await expect(instructionsField()).toHaveValue(DEFAULT_INSTRUCTIONS_NO_PASSWORD.join('\n'));
  const created = page.waitForRequest(
    (r) => r.method() === 'POST' && new URL(r.url()).pathname === '/api/v1/initiatives',
  );
  await page.getByRole('button', { name: 'Crea iniziativa', exact: true }).click();
  // This default text is stored as an empty one too.
  const sent = (await created).postDataJSON() as { student_instructions?: string };
  expect(sent.student_instructions ?? '').toBe('');
  await expect(page).not.toHaveURL(/\/iniziative\/nuova$/);
});

test('list rows', async () => {
  await goToList();
  for (const col of ['Nome', 'Sistema IA', 'Scadenza', 'Stato', 'Credenziali attive']) {
    await expect(page.getByRole('columnheader', { name: col, exact: true })).toBeVisible();
  }
  await expect(page.getByText('Nessuna iniziativa per questo anno')).toHaveCount(0);
  const a = listRow(A.name);
  await expect(a).toHaveCount(1);
  await expect(a).toContainText(A.system);
  await expect(a).toContainText(itDate(AFTER_YEAR_END));
  await expect(a).toContainText('Attiva');
  await expect(a.getByRole('cell').last()).toHaveText('0');
  const b = listRow(B.name);
  await expect(b).toHaveCount(1);
  await expect(b).toContainText(itDate(YEAR_END));
  await expect(b).toContainText('Attiva');
});

test('detail page and edit (US-16)', async () => {
  await goToDetail(A.name);
  const main = page.locator('body');
  await expect(main).toContainText('Attiva');
  await expect(main).toContainText(A.system);
  await expect(main).toContainText(A.partner);
  await expect(main).toContainText('Nome utente IA');
  await expect(main).toContainText(itDate(AFTER_YEAR_END));
  await expect(page.getByRole('button', { name: 'Sospendi', exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Riattiva', exact: true })).toHaveCount(0);

  await page.getByRole('button', { name: 'Modifica', exact: true }).click();
  await expect(page).toHaveURL(/\/iniziative\/[^/]+\/modifica$/);
  await expect(
    page.getByRole('heading', { level: 1, name: 'Modifica iniziativa', exact: true }),
  ).toBeVisible();
  await expect(page.getByLabel('Nome', { exact: true })).toHaveValue(A.name);
  await expect(page.getByLabel('Partner IA', { exact: true })).toHaveValue(A.partner);
  await expect(page.getByLabel('Motivo della proroga', { exact: true })).toBeVisible();
  // Format, prefix, suffix and password cannot change after creation.
  await expect(
    page.getByRole('combobox', { name: 'Formato del nome utente IA', exact: true }),
  ).toHaveCount(0);
  await expect(page.getByLabel('Prefisso (facoltativo)', { exact: true })).toHaveCount(0);
  await expect(page.getByLabel('Suffisso (facoltativo)', { exact: true })).toHaveCount(0);
  await expect(
    page.getByRole('checkbox', { name: 'Serve una password iniziale', exact: true }),
  ).toHaveCount(0);

  A.system = 'Assistente di scrittura v2';
  await page.getByLabel('Sistema IA', { exact: true }).fill(A.system);
  await page.getByRole('button', { name: 'Salva', exact: true }).click();
  await expect(page).not.toHaveURL(/\/modifica$/);

  await goToDetail(A.name);
  await expect(page.locator('body')).toContainText(A.system);
});

test('the detail has four tabs, and the address tells the open one', async () => {
  const scheda = () => new URL(page.url()).searchParams.get('scheda');
  await goToDetail(A.name);
  await expect(initiativeTabs(page).getByRole('tab')).toHaveText([
    'Studenti',
    'Docenti',
    'Verbale',
    'Fascicolo',
  ]);
  await expectTab(page, 'Studenti');
  expect(scheda()).toBeNull();

  await openTab(page, 'Docenti');
  await expect.poll(scheda).toBe('docenti');
  await openTab(page, 'Verbale');
  await expect.poll(scheda).toBe('verbale');
  await openTab(page, 'Fascicolo');
  await expect.poll(scheda).toBe('fascicolo');
  // No history entries: «back» leaves the initiative.
  await page.goBack();
  await expect(page).toHaveURL(/\/iniziative$/);
  await expect(listH1()).toBeVisible();

  // The open tab survives a reload; an unknown one is «Studenti».
  await goToDetail(A.name);
  await openTab(page, 'Fascicolo');
  await expect.poll(scheda).toBe('fascicolo');
  const path = new URL(page.url()).pathname;
  await page.reload();
  await unlock(page);
  await expectTab(page, 'Fascicolo');
  expect(scheda()).toBe('fascicolo');
  await page.goto(`${path}?scheda=inesistente`);
  await unlock(page);
  await expectTab(page, 'Studenti');
});

test('arrows, Home and End change tab', async () => {
  await goToDetail(A.name);
  await initiativeTab(page, 'Studenti').focus();
  for (const [key, name] of [
    ['ArrowRight', 'Docenti'],
    ['ArrowRight', 'Verbale'],
    ['ArrowRight', 'Fascicolo'],
    ['ArrowLeft', 'Verbale'],
    ['Home', 'Studenti'],
    ['End', 'Fascicolo'],
  ] as const) {
    await page.keyboard.press(key);
    await expectTab(page, name);
    await expect(initiativeTab(page, name)).toBeFocused();
  }
});

test('filters and selection of the students stay while visiting the other tabs', async () => {
  await goToDetail(A.name);
  await showClass(3, 'C');
  await expect(credRows()).toHaveCount(2);
  await credRow('Sintetico Primo').getByRole('checkbox').check();
  await expect(genButton()).toHaveAccessibleName('Genera credenziali (1)');

  for (const other of ['Docenti', 'Verbale', 'Fascicolo'] as const) {
    await openTab(page, other);
    await expect(credTable()).toHaveCount(0);
    await openTab(page, 'Studenti');
    await expect(credRows()).toHaveCount(2);
    expect(await selectedOptionText(filter('Anno di corso'))).toMatch(/^\D*3\D*$/);
    expect(await selectedOptionText(filter('Sezione'))).toBe('C');
    await expect(credRow('Sintetico Primo').getByRole('checkbox')).toBeChecked();
    await expect(credRow('Sintetico Secondo').getByRole('checkbox')).not.toBeChecked();
    await expect(genButton()).toHaveAccessibleName('Genera credenziali (1)');
  }

  // The next test starts from the whole list, with nobody selected.
  await selectOnly([]);
});

test('students table: all students of the year, no credentials yet', async () => {
  for (const col of ['Seleziona', 'Cognome e nome', 'Classe', 'Credenziale', 'Azioni']) {
    await expect(credTable().getByRole('columnheader', { name: col, exact: true })).toBeVisible();
  }
  for (const name of CLASS_FILTERS) {
    const firstOption = await filter(name).locator('option').first().innerText();
    expect(firstOption.trim()).toMatch(/^Tutt[ie]$/);
    expect(await selectedOptionText(filter(name))).toMatch(/^Tutt[ie]$/);
  }
  await expect(filter('Classe')).toHaveCount(0); // the three filters above already tell the class
  await expect(credRows()).toHaveCount(7);
  for (const n of [
    'Rossi Maria',
    'Bianchi Luca',
    'Èrcoli Giulia',
    'Verdi Anna',
    'Sintetico Primo',
    'Sintetico Secondo',
    'Fittizio Terzo',
  ]) {
    await expect(credRow(n)).toHaveCount(1);
    await expect(credRow(n)).toContainText('Nessuna');
  }
});

test('generate credentials for a class and for single students (US-20)', async () => {
  await showClass(3, 'C');
  await expect(credRows()).toHaveCount(2);
  await page.getByRole('checkbox', { name: 'Seleziona tutti', exact: true }).check();
  await expect(genButton()).toHaveAccessibleName('Genera credenziali (2)');
  await genButton().click();
  const first = await confirmAction(page, CONFIRM.generate(2));
  await expect(page.getByText('Credenziali generate: 2', { exact: true })).toBeVisible();
  await expect(first).toBeHidden();
  await expect(credRow('Sintetico Primo')).toContainText('Attiva');
  await expect(credRow('Sintetico Secondo')).toContainText('Attiva');

  // A student who already has an active credential is not counted again.
  await selectOnly(['Sintetico Primo', 'Rossi Maria', 'Fittizio Terzo', 'Bianchi Luca']);
  await expect(genButton()).toHaveAccessibleName('Genera credenziali (3)');
  await genButton().click();
  const second = await confirmAction(page, CONFIRM.generate(3));
  await expect(page.getByText('Credenziali generate: 3', { exact: true })).toBeVisible();
  await expect(second).toBeHidden();
  for (const n of [
    'Rossi Maria',
    'Fittizio Terzo',
    'Bianchi Luca',
    'Sintetico Primo',
    'Sintetico Secondo',
  ]) {
    await expect(credRow(n)).toContainText('Attiva');
  }
  for (const n of ['Èrcoli Giulia', 'Verdi Anna'])
    await expect(credRow(n)).toContainText('Nessuna');

  // Pseudonyms and passwords are encrypted in the browser; names never leave it.
  expect(generationBodies.length).toBeGreaterThanOrEqual(2);
  for (const body of generationBodies) for (const s of STUDENT_NAMES) expect(body).not.toContain(s);
});

test('the filters of the students page, combined; hidden students are not counted', async () => {
  const lastName = page.getByLabel('Cognome', { exact: true });
  const reset = page.getByRole('button', { name: 'Azzera filtri', exact: true });
  const selected = (n: number, of: number) =>
    page.getByText(`Selezionati: ${n} di ${of}`, { exact: true });

  // Rossi and Bianchi have an active credential, Èrcoli and Verdi have none.
  await selectOnly(['Rossi Maria', 'Bianchi Luca', 'Èrcoli Giulia', 'Verdi Anna']);
  await expect(selected(4, 7)).toBeVisible();
  await expect(genButton()).toHaveAccessibleName('Genera credenziali (2)');
  await expect(printButton()).toHaveAccessibleName('Stampa tagliandi (2)');

  await selectOptionMatching(filter('Sezione'), /^A$/);
  await expect(credRows()).toHaveCount(3);
  await expect(credRow('Rossi Maria')).toHaveCount(0); // 4D: selected but hidden
  await expect(selected(3, 3)).toBeVisible();
  await expect(genButton()).toHaveAccessibleName('Genera credenziali (2)');
  await expect(printButton()).toHaveAccessibleName('Stampa tagliandi (1)');

  await selectOptionMatching(filter('Anno di corso'), /^\D*2\D*$/);
  await expect(credRows()).toHaveCount(2);
  await expect(credRow('Èrcoli Giulia')).toHaveCount(0); // 1A
  await selectOptionMatching(filter('Indirizzo'), /^Linguistico$/);
  await expect(credRows()).toHaveCount(2);
  await lastName.fill('VER');
  await expect(credRows()).toHaveCount(1);
  await expect(credRow('Verdi Anna')).toHaveCount(1);
  await expect(selected(1, 1)).toBeVisible();
  await expect(genButton()).toHaveAccessibleName('Genera credenziali (1)');
  await expect(printButton()).toHaveAccessibleName('Stampa tagliandi (0)');

  await lastName.fill('ros'); // Rossi exists, but in another class
  await expect(page.getByText('Nessuno studente corrisponde ai filtri')).toBeVisible();
  await expect(genButton()).toHaveAccessibleName('Genera credenziali (0)');

  // «Azzera filtri» shows everybody again, with the same selection.
  await reset.click();
  await expect(credRows()).toHaveCount(7);
  await expect(lastName).toHaveValue('');
  for (const name of CLASS_FILTERS) {
    expect(await selectedOptionText(filter(name))).toMatch(/^Tutt[ie]$/);
  }
  await expect(selected(4, 7)).toBeVisible();

  // The track alone: 1A and 4D.
  await selectOptionMatching(filter('Indirizzo'), /^Informatico$/);
  await expect(credRows()).toHaveCount(2);
  await expect(credRow('Èrcoli Giulia')).toHaveCount(1);
  await expect(credRow('Rossi Maria')).toHaveCount(1);
  await reset.click();
  await selectOnly([]);
  await expect(selected(0, 7)).toBeVisible();
});

test('export the CSV for the platform with a reason (US-21)', async () => {
  await exportButton().click();
  const dialog = page.getByRole('dialog', { name: 'Esporta le utenze' });
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText(exportText(true));
  const reason = dialog.getByRole('combobox', { name: 'Causale', exact: true });
  await expect(reason.locator('option')).toHaveCount(3);
  await expect(reason.locator('option').first()).toHaveText(
    'Creazione delle utenze sulla piattaforma IA',
  );
  const labels = (await reason.locator('option').allInnerTexts()).map((t) => t.trim()).sort();
  expect(labels).toEqual(
    ['Creazione delle utenze sulla piattaforma IA', 'Sicurezza', 'Verifica (audit)'].sort(),
  );
  expect(await selectedOptionText(reason)).toBe('Creazione delle utenze sulla piattaforma IA');
  await dialog
    .getByLabel('Nota (facoltativa)', { exact: true })
    .fill('Caricamento iniziale sulla piattaforma');

  const exportRequest = page.waitForRequest(
    (r) =>
      r.method() === 'POST' &&
      /\/api\/v1\/initiatives\/[^/]+\/export$/.test(new URL(r.url()).pathname),
  );
  const download = page.waitForEvent('download', { timeout: 120_000 });
  await dialog.getByRole('button', { name: 'Esporta', exact: true }).click();
  const file: Download = await stepUpIfAsked(page, download);

  const sent = JSON.parse((await exportRequest).postData() ?? '{}') as {
    reason?: string;
    note?: string;
  };
  expect(sent.reason).toBe('platform_provisioning');

  expect(file.suggestedFilename()).toBe(
    `utenze-laboratorio-di-scrittura-con-ia-${todayRome()}.csv`,
  );
  const csv = fs.readFileSync((await file.path())!, 'utf8');
  const { header, rows } = parseExportCsv(csv);
  expect(header).toBe('NOME_UTENTE_IA,PASSWORD_INIZIALE');
  expect(rows).toHaveLength(5);
  for (const [username, password, ...rest] of rows) {
    expect(rest).toEqual([]);
    expect(username).toMatch(pseudonymRe('base32', A.prefix, A.suffix));
    expectInitialPassword(password);
    exportedA.set(username, password);
  }
  expect(exportedA.size, 'distinct pseudonyms').toBe(5);
  // The suffix is an email domain: without it, no trace of the students' emails.
  const withoutSuffix = csv.replaceAll(A.suffix, '');
  for (const s of [...STUDENT_NAMES, '@', 'example.org', 'R001', 'IMP001', 'Musicale']) {
    expect(withoutSuffix).not.toContain(s);
  }
  // Classes only as whole words: random pseudonyms and passwords may contain «4D».
  expect(csv).not.toMatch(/\b(3C|4D)\b/);

  await expect(
    page.getByText('File salvato. Cancellalo dopo averlo caricato sulla piattaforma IA.'),
  ).toBeVisible();
  await expect(
    page.getByRole('alert').filter({ hasText: 'Il file non è stato salvato' }),
  ).toHaveCount(0);
  await expectNoPseudonymsOnPage();
});

test('print delivery slips: one block per class, instructions first (US-22)', async () => {
  // «Seleziona tutti» on all 7 rows: only the 5 with an active credential are printed.
  await showAllClasses();
  await page.getByRole('checkbox', { name: 'Seleziona tutti', exact: true }).check();
  await expect(printButton()).toHaveAccessibleName('Stampa tagliandi (5)');

  const printRequest = page.waitForRequest(
    (r) =>
      r.method() === 'POST' &&
      /\/api\/v1\/initiatives\/[^/]+\/print$/.test(new URL(r.url()).pathname),
  );
  await printButton().click();
  await expectConfirmation(page, CONFIRM.print(5));
  await expect(page.getByRole('dialog', { name: 'Ristampa' })).toHaveCount(0);
  const confirmation = await confirmAction(page, CONFIRM.print(5));
  await stepUpIfAsked(page, previewH2().waitFor({ state: 'visible' }));
  await expect(confirmation).toBeHidden();
  expect((await printRequest).postData() ?? '').not.toMatch(/Rossi|Sintetico|Fittizio|Bianchi/);

  // Four blocks, ordered by class (Italian collation), students without class last.
  const blocks = [
    { heading: /Classe 2A\b/, students: ['Bianchi Luca'] },
    { heading: /Classe 3C\b/, students: ['Sintetico Primo', 'Sintetico Secondo'] },
    { heading: /Classe 4D\b/, students: ['Rossi Maria'] },
    { heading: /Studenti senza classe/, students: ['Fittizio Terzo'] },
  ];
  await expect(instructionSlots(page)).toHaveCount(4);
  await expect(page.getByText('Istruzioni per la consegna', { exact: true })).toHaveCount(4);
  await expect(page.locator('[data-page]')).toHaveCount(4);
  for (const [i, block] of blocks.entries()) {
    const slots = page.locator('[data-page]').nth(i).locator('[data-slot]');
    await expect(slots).toHaveCount(1 + block.students.length);
    await expect(slots.first()).toHaveAttribute('data-slot', 'instructions');
    await expectInstructionsSlot(slots.first(), {
      heading: block.heading,
      count: block.students.length,
      initiative: A.name,
    });
    for (const [j, student] of block.students.entries()) {
      await expect(panel(slots.nth(j + 1), 'stub')).toContainText(student);
    }
  }

  // Slip contents.
  await expect(slips(page)).toHaveCount(5);
  for (const slip of await slips(page).all()) {
    await expect(panel(slip, 'stub')).toContainText(SCHOOL.name);
    await expect(panel(slip, 'stub')).toContainText('Taglia questa parte e restituiscila');
    await expect(panel(slip, 'username')).toContainText(`Valida fino al ${itDate(AFTER_YEAR_END)}`);
    await expect(panel(slip, 'access')).toContainText(A.name);
    await expectSlipTexts(slip, DEFAULT_INSTRUCTIONS);
    // Folded, only the stub shows; once cut, the rest does not tell the student.
    await expect(panel(slip, 'stub')).not.toContainText(await slipUsername(slip));
    await expect(panel(slip, 'stub').getByLabel('Password iniziale', { exact: true })).toHaveCount(
      0,
    );
    for (const name of ['username', 'access', 'notes'] as const) {
      await expect(panel(slip, name)).not.toContainText(
        /Rossi|Bianchi|Sintetico (Primo|Secondo)|Fittizio/,
      );
    }
  }
  for (const n of [
    'Rossi Maria',
    'Bianchi Luca',
    'Sintetico Primo',
    'Sintetico Secondo',
    'Fittizio Terzo',
  ]) {
    await expect(page.getByText(n, { exact: true }).last()).toBeVisible();
  }

  // Username and password: accessible names, same values as the export, digits in bold.
  const usernames = page.getByLabel('Nome utente', { exact: true });
  const passwords = page.getByLabel('Password iniziale', { exact: true });
  await expect(usernames).toHaveCount(5);
  await expect(passwords).toHaveCount(5);
  const seen = new Set<string>();
  for (let i = 0; i < 5; i++) {
    // The longest usernames take two lines.
    const id = (await usernames.nth(i).innerText()).replace(/\s/g, '');
    expect(id).toMatch(pseudonymRe('base32', A.prefix, A.suffix));
    expect(exportedA.has(id), `slip pseudonym ${id} was exported`).toBe(true);
    seen.add(id);
    const pwText = await passwords.nth(i).innerText();
    expect(pwText.trim()).toMatch(
      new RegExp(
        `^[${PASSWORD_ALPHABET}]{4}\\s*[${PASSWORD_ALPHABET}]{4}\\s*[${PASSWORD_ALPHABET}]{4}$`,
      ),
    );
    expect(pwText.replace(/\s/g, '')).toBe(exportedA.get(id));
    await expectDigitsBold(usernames.nth(i));
    await expectDigitsBold(passwords.nth(i));
  }
  expect(seen.size).toBe(5);

  // Every page but the last breaks after itself: 4 blocks of at most 5 slots → 4 pages.
  await page.emulateMedia({ media: 'print' });
  const breaks = await page.evaluate(
    () =>
      Array.from(document.querySelectorAll('body *')).filter(
        (e) => getComputedStyle(e).breakAfter === 'page',
      ).length,
  );
  await page.emulateMedia({ media: null });
  expect(breaks).toBe(3);
  await expectPrintedLayout(page, { initiative: A.name, sheets: 4, slips: 5 });
  // Over 47 characters the text shrinks to stay on one line.
  await withPrintLayout(page, async () => {
    for (let i = 0; i < 5; i++) expect(await lineCount(usernames.nth(i))).toBe(1);
  });

  await page.getByRole('button', { name: 'Stampa', exact: true }).click();
  await expect
    .poll(() => page.evaluate(() => (window as unknown as { __printCalls: number }).__printCalls))
    .toBe(1);

  await page.getByRole('button', { name: 'Chiudi', exact: true }).click();
  await expect(previewH2()).toHaveCount(0);
  await expect(page.getByLabel('Nome utente', { exact: true })).toHaveCount(0);
  await expect(page.getByLabel('Password iniziale', { exact: true })).toHaveCount(0);
  await expectNoPseudonymsOnPage();
});

test('reprint asks for a reason (US-22)', async () => {
  await selectOnly(['Rossi Maria']);
  await expect(printButton()).toHaveAccessibleName('Stampa tagliandi (1)');
  await printButton().click();
  const dialog = page.getByRole('dialog', { name: 'Ristampa' });
  await expect(dialog).toBeVisible();
  // This dialog already confirms: the one of the first print never shows up.
  const firstPrint = confirmationDialog(page, CONFIRM.print(1));
  await expect(firstPrint).toHaveCount(0);
  const reason = dialog.getByLabel('Motivo della ristampa', { exact: true });
  const confirm = dialog.getByRole('button', { name: 'Ristampa', exact: true });

  // Required.
  await confirm.click();
  await expect(dialog).toBeVisible();
  await expect(previewH2()).toHaveCount(0);

  const printRequest = page.waitForRequest(
    (r) =>
      r.method() === 'POST' &&
      /\/api\/v1\/initiatives\/[^/]+\/print$/.test(new URL(r.url()).pathname),
  );
  await reason.fill('Tagliando smarrito dallo studente');
  await confirm.click();
  await stepUpIfAsked(page, previewH2().waitFor({ state: 'visible' }));
  await expect(firstPrint).toHaveCount(0);
  const sent = JSON.parse((await printRequest).postData() ?? '{}') as {
    credential_ids?: string[];
    note?: string;
  };
  expect(sent.credential_ids).toHaveLength(1);
  expect(sent.note).toBe('Tagliando smarrito dallo studente');

  await expect(instructionSlots(page)).toHaveCount(1);
  await expectInstructionsSlot(instructionSlots(page), {
    heading: /Classe 4D\b/,
    count: 1,
    initiative: A.name,
  });
  const username = page.getByLabel('Nome utente', { exact: true });
  await expect(username).toHaveCount(1);
  rossiUsername = await slipUsername(slips(page));
  expect(exportedA.has(rossiUsername), 'same username as in the export').toBe(true);
  await page.getByRole('button', { name: 'Chiudi', exact: true }).click();
  await expect(previewH2()).toHaveCount(0);
});

test('custom student instructions: saved, printed, and back to the default (US-16, US-22)', async () => {
  const custom = LONGEST_INSTRUCTIONS.join('\n');
  for (const line of LONGEST_INSTRUCTIONS) expect([...line]).toHaveLength(60);

  await goToDetail(A.name);
  await openEdit();
  await expect(instructionsField()).toHaveValue(DEFAULT_INSTRUCTIONS.join('\n'));
  await expectInstructionErrors('Salva');
  await instructionsField().fill(`\n  ${LONGEST_INSTRUCTIONS.join('  \n\n')}\n`);
  await expect(slipPreview().getByRole('listitem')).toHaveText(LONGEST_INSTRUCTIONS);
  for (const s of AI_WARNING) await expect(slipPreview()).toContainText(s);
  expect(await saveEdit()).toBe(custom);

  await page.reload();
  await unlock(page);
  await expect(page.getByRole('heading', { level: 1, name: A.name, exact: true })).toBeVisible();
  await openEdit();
  await expect(instructionsField()).toHaveValue(custom);
  await expect(slipPreview().getByRole('listitem')).toHaveText(LONGEST_INSTRUCTIONS);

  // On every slip of every class.
  await goToDetail(A.name);
  await showAllClasses();
  await expect(credRows()).toHaveCount(7);
  await page.getByRole('checkbox', { name: 'Seleziona tutti', exact: true }).check();
  await expect(printButton()).toHaveAccessibleName('Stampa tagliandi (5)');
  await printButton().click();
  const dialog = page.getByRole('dialog', { name: 'Ristampa' });
  await dialog
    .getByLabel('Motivo della ristampa', { exact: true })
    .fill('Istruzioni per lo studente cambiate');
  await dialog.getByRole('button', { name: 'Ristampa', exact: true }).click();
  await stepUpIfAsked(page, previewH2().waitFor({ state: 'visible' }));
  await expect(slips(page)).toHaveCount(5);
  for (const slip of await slips(page).all()) await expectSlipTexts(slip, LONGEST_INSTRUCTIONS);
  await expectPrintedLayout(page, { initiative: A.name, sheets: 4, slips: 5 });
  await closePreview();

  // The default text again: stored empty.
  await openEdit();
  await instructionsField().fill(DEFAULT_INSTRUCTIONS.join('\n'));
  expect(await saveEdit()).toBe('');
  await openEdit();
  await expect(instructionsField()).toHaveValue(DEFAULT_INSTRUCTIONS.join('\n'));
  await goToDetail(A.name);
});

test('new initial password (US-23)', async () => {
  const row = credRow('Sintetico Primo');
  await row.getByRole('button', { name: 'Nuova password', exact: true }).click();
  const confirmation = await confirmAction(page, CONFIRM.newPassword('Sintetico Primo'));
  const dialog = page.getByRole('dialog', { name: 'Nuova password', exact: true });
  await stepUpIfAsked(page, dialog.waitFor({ state: 'visible' }));
  await expect(confirmation).toBeHidden();
  await expect(dialog).toContainText('Sintetico Primo');
  await expect(dialog).toContainText('Aggiorna la password anche sulla piattaforma IA.');

  const text = await dialog.innerText();
  const sym = `[${PASSWORD_ALPHABET}]`;
  const candidates = (
    text.match(
      new RegExp(`(?<![A-Za-z0-9])${sym}{4}(?:[ \\u00a0-]?${sym}{4}){2}(?![A-Za-z0-9])`, 'g'),
    ) ?? []
  )
    .map((c) => c.replace(/[\s\u00a0-]/g, ''))
    .filter((c) => /[0-9]/.test(c) && /[A-Z]/.test(c) && /[a-z]/.test(c));
  expect(candidates, `one password in groups in: ${JSON.stringify(text)}`).toHaveLength(1);
  const pw = candidates[0];
  expectInitialPassword(pw);
  expect([...exportedA.values()]).not.toContain(pw);

  await dialog.getByRole('button', { name: 'Chiudi', exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(page.locator('body')).not.toContainText(pw);
  await expect(credRow('Sintetico Primo')).toContainText('Attiva');
});

test('revoke a credential with a reason (US-24)', async () => {
  const row = credRow('Fittizio Terzo');
  await row.getByRole('button', { name: 'Revoca', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: 'Revoca la credenziale' });
  await expect(dialog).toBeVisible();
  const reason = dialog.getByLabel('Motivo della revoca', { exact: true });

  await dialog.getByRole('button', { name: 'Revoca', exact: true }).click();
  await expect(reason).toHaveAttribute('aria-invalid', 'true');
  await expect(dialog).toBeVisible();

  await reason.fill('Lo studente non partecipa più al laboratorio');
  const done = page.getByText(
    "Credenziale revocata. Disattiva l'utenza anche sulla piattaforma IA.",
  );
  await dialog.getByRole('button', { name: 'Revoca', exact: true }).click();
  await stepUpIfAsked(page, done.waitFor({ state: 'visible' }));
  await expect(dialog).toBeHidden();
  await expect(credRow('Fittizio Terzo')).toContainText('Revocata');
  await expect(
    credRow('Fittizio Terzo').getByRole('button', { name: 'Revoca', exact: true }),
  ).toHaveCount(0);
  await expect(
    credRow('Fittizio Terzo').getByRole('button', { name: 'Sostituisci', exact: true }),
  ).toHaveCount(0);
});

test('replace a credential (US-25)', async () => {
  await credRow('Bianchi Luca').getByRole('button', { name: 'Sostituisci', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: 'Sostituisci la credenziale' });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole('button', { name: 'Annulla', exact: true })).toBeVisible();
  const done = page.getByText(
    'Nuova credenziale creata. Disattiva la vecchia utenza sulla piattaforma IA e crea la nuova.',
  );
  await confirmAction(page, CONFIRM.replace('Bianchi Luca'));
  await stepUpIfAsked(page, done.waitFor({ state: 'visible' }));
  await expect(dialog).toBeHidden();
  await expect(credRow('Bianchi Luca')).toContainText('Attiva');

  // 5 generated − 1 revoked − 1 replaced + 1 new = 4 active.
  await goToList();
  await expect(listRow(A.name).getByRole('cell').last()).toHaveText('4');
});

test('looking up a username typed with its suffix finds the student (US-26)', async () => {
  const digits = rossiUsername.slice(A.prefix.length, -A.suffix.length);
  // As exported, then copied by hand: no prefix, lowercase digits without hyphens, uppercase suffix.
  for (const typed of [
    rossiUsername,
    `${digits.replace(/-/g, '').toLowerCase()} ${A.suffix.toUpperCase()}`,
  ]) {
    await openSection(page, 'Studenti e classi');
    await openSection(page, LOOKUP_PAGE);
    await expect(resultRegion(page)).toHaveCount(0);
    await fillPseudonymLookup(page, typed);
    await search(page, 200);
    await expect(resultRegion(page)).toContainText('Rossi Maria');
    await expect(resultRegion(page)).toContainText(A.name);
    await expect(resultRegion(page).getByText(rossiUsername, { exact: true })).toBeVisible();
  }

  // Another suffix is not a username of any initiative.
  await fillPseudonymLookup(page, `${A.prefix}${digits}@altra.example.org`);
  await searchButton(page).click();
  await expect(page.getByText('Il nome utente IA non ha un formato valido.')).toBeVisible();
  await expect(resultRegion(page)).toHaveCount(0);
});

test('initiative without password: CSV has only usernames, no «Nuova password»', async () => {
  await goToDetail(B.name);
  await expect(page.locator('body')).toContainText('Sillabe, 47 caratteri');
  await showClass(2, 'A');
  await selectOptionMatching(filter('Indirizzo'), /^Linguistico$/);
  // 03-students moves Bianchi Luca into 2A, next to Verdi Anna.
  await expect(credRows()).toHaveCount(2);
  await credRow('Verdi Anna').getByRole('checkbox').check();
  await expect(genButton()).toHaveAccessibleName('Genera credenziali (1)');
  await genButton().click();
  const generation = await confirmAction(page, CONFIRM.generate(1));
  await expect(page.getByText('Credenziali generate: 1', { exact: true })).toBeVisible();
  await expect(generation).toBeHidden();
  await expect(credRow('Verdi Anna')).toContainText('Attiva');
  await expect(
    credRow('Verdi Anna').getByRole('button', { name: 'Nuova password', exact: true }),
  ).toHaveCount(0);
  await expect(
    credRow('Verdi Anna').getByRole('button', { name: 'Revoca', exact: true }),
  ).toBeVisible();

  await exportButton().click();
  const dialog = page.getByRole('dialog', { name: 'Esporta le utenze' });
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText(exportText(false));
  const download = page.waitForEvent('download', { timeout: 120_000 });
  await dialog.getByRole('button', { name: 'Esporta', exact: true }).click();
  const file = await stepUpIfAsked(page, download);
  expect(file.suggestedFilename()).toBe(`utenze-assistente-di-matematica-${todayRome()}.csv`);
  const { header, rows } = parseExportCsv(fs.readFileSync((await file.path())!, 'utf8'));
  expect(header).toBe('NOME_UTENTE_IA');
  expect(rows).toHaveLength(1);
  expect(rows[0]).toHaveLength(1);
  verdiUsername = rows[0][0];
  expect(verdiUsername).toMatch(pseudonymRe(B.format, ''));
  await expect(
    page.getByText('File salvato. Cancellalo dopo averlo caricato sulla piattaforma IA.'),
  ).toBeVisible();
});

test('looking up a username in syllables finds the student (US-26)', async () => {
  // As exported, then copied by hand: uppercase, with spaces instead of hyphens.
  for (const typed of [verdiUsername, verdiUsername.toUpperCase().replaceAll('-', ' ')]) {
    await openSection(page, 'Studenti e classi');
    await openSection(page, LOOKUP_PAGE);
    await expect(resultRegion(page)).toHaveCount(0);
    await fillPseudonymLookup(page, typed);
    await search(page, 200);
    await expect(resultRegion(page)).toContainText('Verdi Anna');
    await expect(resultRegion(page)).toContainText(B.name);
    await expect(resultRegion(page).getByText(verdiUsername, { exact: true })).toBeVisible();
  }
});

test('suspending: cancelled or failed, the initiative stays active (US-18)', async () => {
  const SUSPEND = /\/api\/v1\/initiatives\/[^/]+\/suspend$/;
  const isSuspend = (url: URL) => SUSPEND.test(url.pathname);
  let requests = 0;
  const count = (r: Request) => {
    if (isSuspend(new URL(r.url()))) requests++;
  };
  const suspend = page.getByRole('button', { name: 'Sospendi', exact: true });
  const expectStillActive = async () => {
    await expect(suspend).toBeVisible();
    await expect(page.getByRole('button', { name: 'Riattiva', exact: true })).toHaveCount(0);
    await expect(page.getByText('Iniziativa sospesa.')).toHaveCount(0);
    await expect(credRow('Verdi Anna')).toContainText('Attiva');
  };

  await goToDetail(B.name);
  page.on('request', count);
  try {
    for (const cancel of [
      (dialog: Locator) => dialog.getByRole('button', { name: 'Annulla', exact: true }).click(),
      () => page.keyboard.press('Escape'),
    ]) {
      await suspend.click();
      const dialog = await expectConfirmation(page, CONFIRM.suspend);
      await cancel(dialog);
      await expect(dialog).toBeHidden();
      await expectStillActive();
    }
    // Read again from the server.
    await goToList();
    await expect(listRow(B.name)).toContainText('Attiva');
    expect(requests, 'requests sent by a cancelled confirmation').toBe(0);

    // A failure is told in the dialog, which stays open.
    await goToDetail(B.name);
    await page.route(isSuspend, (route) =>
      route.fulfill({
        status: 500,
        json: { error: { code: 'internal', message: 'Synthetic failure' } },
      }),
    );
    await suspend.click();
    const dialog = await confirmAction(page, CONFIRM.suspend);
    await expect(dialog.getByRole('alert')).toBeVisible();
    await expect(dialog.getByRole('alert')).toHaveText(/\S/);
    await expect(dialog).toBeVisible();
    expect(requests).toBeGreaterThan(0);
    await dialog.getByRole('button', { name: 'Annulla', exact: true }).click();
    await expect(dialog).toBeHidden();
    await expectStillActive();
  } finally {
    page.off('request', count);
    await page.unroute(isSuspend);
  }
});

test('suspend and resume an initiative (US-18)', async () => {
  await goToDetail(B.name);
  await page.getByRole('button', { name: 'Sospendi', exact: true }).click();
  const suspension = await confirmAction(page, CONFIRM.suspend);
  await expect(
    page
      .getByRole('status')
      .filter({ hasText: 'Iniziativa sospesa. Sospendi le utenze anche sulla piattaforma IA.' }),
  ).toBeVisible();
  await expect(suspension).toBeHidden();
  await expect(page.getByRole('button', { name: 'Riattiva', exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Sospendi', exact: true })).toHaveCount(0);
  await expect(page.locator('body')).toContainText('Sospesa');
  await expect(credRow('Verdi Anna')).toContainText('Sospesa');
  await expect(exportButton()).toBeDisabled();
  await expect(genButton()).toBeDisabled();
  await expect(printButton()).toBeDisabled();

  // Student pages (slice 3): no pseudonym from a suspended initiative, while a
  // revoked credential of an active one can still be looked up.
  await openStudent(page, 'Verdi Anna');
  await expect(cardRow(page, B.name)).toContainText(/Sospesa\s*Sospesa/);
  await expect(retrieveButton(page)).toHaveCount(0);
  await openStudent(page, 'Fittizio Terzo');
  await expect(cardRow(page, A.name)).toContainText(/Attiva\s*Revocata/);
  await expect(retrieveButton(cardRow(page, A.name))).toBeVisible();

  await goToList();
  await expect(listRow(B.name)).toContainText('Sospesa');
  await expect(listRow(A.name)).toContainText('Attiva');

  await goToDetail(B.name);
  await page.getByRole('button', { name: 'Riattiva', exact: true }).click();
  const resumption = await confirmAction(page, CONFIRM.resume);
  await expect(
    page
      .getByRole('status')
      .filter({ hasText: 'Iniziativa riattivata. Riattiva le utenze anche sulla piattaforma IA.' }),
  ).toBeVisible();
  await expect(resumption).toBeHidden();
  await expect(page.getByRole('button', { name: 'Sospendi', exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Riattiva', exact: true })).toHaveCount(0);
  await expect(credRow('Verdi Anna')).toContainText('Attiva');
  await expect(exportButton()).toBeEnabled();

  await goToList();
  await expect(listRow(B.name)).toContainText('Attiva');
  await expect(listRow(B.name).getByRole('cell').last()).toHaveText('1');
});

test('slips with the longest username and instructions stay in their place (US-22)', async () => {
  expect(C.prefix).toHaveLength(16);
  expect(C.suffix).toHaveLength(64);
  await goToList();
  await page.getByRole('button', { name: 'Nuova iniziativa', exact: true }).click();
  await expect(
    page.getByRole('heading', { level: 1, name: 'Nuova iniziativa', exact: true }),
  ).toBeVisible();
  await page.getByLabel('Nome', { exact: true }).fill(C.name);
  await page.getByLabel('Sistema IA', { exact: true }).fill(C.system);
  await page.getByLabel('Partner IA', { exact: true }).fill(C.partner);
  await page.getByLabel('Finalità', { exact: true }).fill(C.purpose);
  await page.getByLabel('Coorti', { exact: true }).fill(C.cohorts);
  await page.getByRole('checkbox', { name: 'Serve una password iniziale', exact: true }).check();
  await page
    .getByRole('combobox', { name: 'Formato del nome utente IA', exact: true })
    .selectOption({ label: 'Sillabe, 47 caratteri' });
  await page.getByLabel('Prefisso (facoltativo)', { exact: true }).fill(C.prefix);
  await page.getByLabel('Suffisso (facoltativo)', { exact: true }).fill(C.suffix);
  await instructionsField().fill(LONGEST_INSTRUCTIONS.join('\n'));
  await page.getByRole('button', { name: 'Crea iniziativa', exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: C.name, exact: true })).toBeVisible();

  await selectOnly(['Èrcoli Giulia']);
  await expect(genButton()).toHaveAccessibleName('Genera credenziali (1)');
  await genButton().click();
  const generation = await confirmAction(page, CONFIRM.generate(1));
  await expect(page.getByText('Credenziali generate: 1', { exact: true })).toBeVisible();
  await expect(generation).toBeHidden();
  await selectOnly(['Èrcoli Giulia']);
  await openFirstPrint(1);

  const slip = slips(page);
  await expect(slip).toHaveCount(1);
  expect(await slipUsername(slip)).toMatch(pseudonymRe(C.format, C.prefix, C.suffix));
  await expectSlipTexts(slip, LONGEST_INSTRUCTIONS);
  await expect(slip.getByLabel('Password iniziale', { exact: true })).toBeVisible();
  await withPrintLayout(page, async () => {
    expect(await lineCount(slip.getByLabel('Nome utente', { exact: true }))).toBe(2);
  });
  await expectPrintedLayout(page, { initiative: C.name, sheets: 1, slips: 1 });
  await closePreview();
});

test('slip without password: 47 characters on one line, no «password» in the instructions (US-22)', async () => {
  await goToDetail(B.name);
  await openEdit();
  await expect(instructionsField()).toHaveValue(DEFAULT_INSTRUCTIONS_NO_PASSWORD.join('\n'));
  await expect(slipPreview().getByRole('listitem')).toHaveText(DEFAULT_INSTRUCTIONS_NO_PASSWORD);
  await goToDetail(B.name);
  await selectOnly(['Verdi Anna']);
  await openFirstPrint(1);
  const slip = slips(page);
  await expect(slip).toHaveCount(1);
  expect(await slipUsername(slip)).toBe(verdiUsername);
  await expect(slip.getByLabel('Password iniziale', { exact: true })).toHaveCount(0);
  await expectSlipTexts(slip, DEFAULT_INSTRUCTIONS_NO_PASSWORD);
  await expect(panel(slip, 'notes')).not.toContainText(/password/i);
  await withPrintLayout(page, async () => {
    expect(await lineCount(slip.getByLabel('Nome utente', { exact: true }))).toBe(1);
  });
  await expectPrintedLayout(page, { initiative: B.name, sheets: 1, slips: 1 });
  await closePreview();
});
