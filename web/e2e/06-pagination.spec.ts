import { expect, test, type Page } from '@playwright/test';
import { currentSchoolYearLabel, loginAsPrincipal, selectOptionMatching } from './helpers/app';
import { openCard } from './helpers/cards';
import { CONFIRM, confirmAction } from './helpers/confirmations';
import { stepUpIfAsked } from './helpers/initiatives';
import { expectInstructionsSlot, expectPrintedLayout, instructionSlots } from './helpers/slips';
import { createInitiative, openInitiative, openSection } from './helpers/teachers';
import { makeXlsx } from './helpers/xlsx';

/**
 * Lists in pages of 50 rows — docs/specs/fetta-1.md §6 «Elenchi a pagine» and
 * docs/specs/fetta-2.md §6 «Dettaglio».
 * Runs after 05-teachers, with the seven students of 03-students in the current
 * year, and imports 120 more. One page shared by the serial tests: a single
 * login and no reloads. All data is synthetic.
 */
test.describe.configure({ mode: 'serial' });

const INITIATIVE = 'Laboratorio a pagine';

/** 1E: 60 students (two pages), 2E: 40, 3E: 20, spread evenly over the alphabet. */
const CLASS_OF = ['1E', '1E', '1E', '2E', '2E', '3E'];
const IMPORTED = Array.from({ length: 120 }, (_, i) => ({
  lastName: `Prova${String.fromCharCode(65 + Math.floor(i / 26), 65 + (i % 26))}`,
  firstName: 'Alunno',
  className: CLASS_OF[i % CLASS_OF.length]!,
  code: `PAG${String(i + 1).padStart(3, '0')}`,
}));
const fullName = (s: { lastName: string; firstName: string }) => `${s.lastName} ${s.firstName}`;
const namesIn = (className: string) =>
  IMPORTED.filter((s) => s.className === className).map(fullName);

/** Every student of the year, in the order of the list. */
const ALL = [
  'Bianchi Luca',
  'Èrcoli Giulia',
  'Fittizio Terzo',
  ...IMPORTED.map(fullName),
  'Rossi Maria',
  'Sintetico Primo',
  'Sintetico Secondo',
  'Verdi Anna',
];

let page: Page;

test.beforeAll(async ({ browser }) => {
  page = await browser.newPage();
  await loginAsPrincipal(page);
});

test.afterAll(async () => {
  await page?.close();
});

// ---------- locators and small helpers ----------

const button = (name: string) => page.getByRole('button', { name, exact: true });
const filter = (name: string) => page.getByRole('combobox', { name, exact: true });
const lastNameSearch = () => page.getByLabel('Cognome', { exact: true });
const pages = () => page.getByRole('navigation', { name: 'Pagine degli studenti', exact: true });
const previous = () => pages().getByRole('button', { name: 'Precedente', exact: true });
const next = () => pages().getByRole('button', { name: 'Successiva', exact: true });

/** Links to the students' pages in the table of /studenti, one per row. */
const nameLinks = () => page.getByRole('table').locator('a[href^="/studenti/"]');

/** Student rows of the initiative detail. */
const credRows = () =>
  page
    .getByRole('table')
    .filter({ has: page.getByRole('columnheader', { name: 'Credenziale', exact: true }) })
    .getByRole('row')
    .filter({ hasNot: page.getByRole('columnheader') })
    .filter({ has: page.getByRole('checkbox') });
const credBox = (name: string) => credRows().filter({ hasText: name }).getByRole('checkbox');
const selected = (n: number, of: number) =>
  page.getByText(`Selezionati: ${n} di ${of}`, { exact: true });

async function expectPosition(text: string, atStart: boolean, atEnd: boolean): Promise<void> {
  await expect(pages()).toContainText(text);
  if (atStart) await expect(previous()).toBeDisabled();
  else await expect(previous()).toBeEnabled();
  if (atEnd) await expect(next()).toBeDisabled();
  else await expect(next()).toBeEnabled();
}

/** Shows one of the imported classes (1E, 2E, 3E), by year and section. */
async function showClass(name: string): Promise<void> {
  await selectOptionMatching(filter('Anno di corso'), new RegExp(`^\\D*${name[0]}\\D*$`));
  await selectOptionMatching(filter('Sezione'), new RegExp(`^${name[1]}$`));
}

async function expectHeading(text: string): Promise<void> {
  await expect(page.getByRole('heading', { level: 2, name: text, exact: true })).toBeVisible();
}

// ---------- /studenti ----------

test('import enough students for three pages', async () => {
  await openSection(page, 'Studenti e classi');
  await expectHeading('Tutti gli studenti · 7');
  await expect(nameLinks()).toHaveCount(7);
  await expect(pages()).toHaveCount(0);

  const yearStart = Number(currentSchoolYearLabel().split('/')[0]);
  const xlsx = makeXlsx({
    DATI_CLASSI: [
      ['ANNO_SCOLASTICO', 'INDIRIZZO', 'CLASSE', 'SEZIONE', 'IDENTIFICATIVO_UNIVOCO'],
      [yearStart, 'Scientifico', 1, 'E', '1E'],
      [yearStart, 'Scientifico', 2, 'E', '2E'],
      [yearStart, 'Artistico', 3, 'E', '3E'],
    ],
    DATI_STUDENTI: [
      ['IDENTIFICATIVO_CLASSE', 'COGNOME', 'NOME', 'MAIL', 'CODICE_REGISTRO'],
      // Last to first: the order of the list is not the order of the file.
      ...IMPORTED.map((s) => [
        s.className,
        s.lastName,
        s.firstName,
        `${s.code.toLowerCase()}@example.org`,
        s.code,
      ]).reverse(),
    ],
  });
  await button('Importa da Excel').click();
  const dialog = page.getByRole('dialog', { name: 'Importa studenti da Excel' });
  await dialog.getByLabel('File Excel', { exact: true }).setInputFiles({
    name: 'studenti-a-pagine.xlsx',
    mimeType: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
    buffer: xlsx,
  });
  await expect(dialog).toContainText(/Righe non valide:\s*0(?!\d)/);
  await dialog.getByRole('button', { name: 'Importa 120 studenti', exact: true }).click();
  await expect(
    page.getByText(/Importati: 120 creati, 0 aggiornati, 3 classi create/),
  ).toBeVisible();
  if (await dialog.isVisible()) {
    await dialog.getByRole('button', { name: /^(Annulla|Chiudi)$/ }).click();
  }
  await expectHeading('Tutti gli studenti · 127');
});

test('pages of 50 students in alphabetical order', async () => {
  await expectPosition('1–50 di 127 · Pagina 1 di 3', true, false);
  await expect(nameLinks()).toHaveText(ALL.slice(0, 50));

  // The button is under the table: a new page starts from its first row.
  await next().scrollIntoViewIfNeeded();
  await expect(nameLinks().first()).not.toBeInViewport();
  await next().click();
  await expectPosition('51–100 di 127 · Pagina 2 di 3', false, false);
  await expect(nameLinks()).toHaveText(ALL.slice(50, 100));
  await expect(nameLinks().first()).toBeInViewport();

  await next().click();
  await expectPosition('101–127 di 127 · Pagina 3 di 3', false, true);
  await expect(nameLinks()).toHaveText(ALL.slice(100));

  await previous().click();
  await expectPosition('51–100 di 127 · Pagina 2 di 3', false, false);
  await expect(nameLinks()).toHaveText(ALL.slice(50, 100));
  await expectHeading('Tutti gli studenti · 127');
});

test('the order covers every page and changing it goes back to the first', async () => {
  // From page 2 of the previous test.
  const sortBy = (name: string) =>
    page.getByRole('columnheader', { name, exact: true }).getByRole('button', { name, exact: true }).click();
  await sortBy('Cognome e nome');
  await expectPosition('1–50 di 127 · Pagina 1 di 3', true, false);
  await expect(nameLinks()).toHaveText([...ALL].reverse().slice(0, 50));

  await next().click();
  await expectPosition('51–100 di 127 · Pagina 2 di 3', false, false);
  await sortBy('Classe');
  await expectPosition('1–50 di 127 · Pagina 1 di 3', true, false);
  await expect(nameLinks()).toHaveText(['Èrcoli Giulia', ...namesIn('1E').slice(0, 49)]);

  // Descending: 4D, 3E, 3C, 2E, 2A, 1E, 1A, then who has no class.
  await sortBy('Classe');
  const byClass = [
    'Rossi Maria',
    ...namesIn('3E'),
    'Sintetico Primo',
    'Sintetico Secondo',
    ...namesIn('2E'),
    'Bianchi Luca',
    'Verdi Anna',
    ...namesIn('1E'),
    'Èrcoli Giulia',
    'Fittizio Terzo',
  ];
  await expect(nameLinks()).toHaveText(byClass.slice(0, 50));
  await next().click();
  await next().click();
  await expectPosition('101–127 di 127 · Pagina 3 di 3', false, true);
  await expect(nameLinks()).toHaveText(byClass.slice(100));

  // Back to the initial order, on page 2 for the next test.
  await sortBy('Cognome e nome');
  await expect(nameLinks()).toHaveText(ALL.slice(0, 50));
  await next().click();
  await expectPosition('51–100 di 127 · Pagina 2 di 3', false, false);
});

test('a filter covers every page and goes back to the first', async () => {
  // From page 2 of the previous test.
  await showClass('1E');
  await expectHeading('Studenti filtrati · 60');
  await expectPosition('1–50 di 60 · Pagina 1 di 2', true, false);
  await expect(nameLinks()).toHaveText(namesIn('1E').slice(0, 50));

  // 50 rows or fewer: no pages.
  await next().click();
  await expectPosition('51–60 di 60 · Pagina 2 di 2', false, true);
  await showClass('2E');
  await expectHeading('Studenti filtrati · 40');
  await expect(nameLinks()).toHaveText(namesIn('2E'));
  await expect(pages()).toHaveCount(0);

  await button('Azzera filtri').click();
  await expectHeading('Tutti gli studenti · 127');
  await expectPosition('1–50 di 127 · Pagina 1 di 3', true, false);

  await next().click();
  await expectPosition('51–100 di 127 · Pagina 2 di 3', false, false);
  await lastNameSearch().fill('prova');
  await expectHeading('Studenti filtrati · 120');
  await expectPosition('1–50 di 120 · Pagina 1 di 3', true, false);
  await button('Azzera filtri').click();
});

test("coming back from a student's page keeps the page and the filters", async () => {
  await showClass('1E');
  await next().click();
  await expectPosition('51–60 di 60 · Pagina 2 di 2', false, true);

  const names = namesIn('1E').slice(50);
  await openCard(page, names[0]!);
  await page.getByRole('link', { name: 'Torna agli studenti', exact: true }).click();
  await expect(page).toHaveURL(/\/studenti$/);
  await expectHeading('Studenti filtrati · 60');
  await expectPosition('51–60 di 60 · Pagina 2 di 2', false, true);
  await expect(nameLinks()).toHaveText(names);
});

// ---------- detail of an initiative ----------

test('a selection survives a change of page', async () => {
  await createInitiative(page, INITIATIVE, 'pag-');
  // /studenti was left on page 2 of 1E: this list has its own filters and page.
  await expectPosition('1–50 di 127 · Pagina 1 di 3', true, false);
  await expect(credRows()).toContainText(ALL.slice(0, 50));
  await expect(selected(0, 127)).toBeVisible();

  const onFirst = 'Bianchi Luca';
  const onSecond = ALL.slice(50, 100).find((n) => namesIn('2E').includes(n))!;
  await credBox(onFirst).check();
  await expect(selected(1, 127)).toBeVisible();

  await next().click();
  await expectPosition('51–100 di 127 · Pagina 2 di 3', false, false);
  await expect(credRows()).toContainText(ALL.slice(50, 100));
  await expect(credRows().getByRole('checkbox', { checked: true })).toHaveCount(0);
  await credBox(onSecond).check();
  await expect(selected(2, 127)).toBeVisible();
  await expect(button('Genera credenziali (2)')).toBeEnabled();

  await previous().click();
  await expectPosition('1–50 di 127 · Pagina 1 di 3', true, false);
  await expect(credRows().getByRole('checkbox', { checked: true })).toHaveCount(1);
  await expect(credBox(onFirst)).toBeChecked();
});

test('«Seleziona tutti» and the generation cover every page of the filtered list', async () => {
  // From page 2, with two students of other classes still selected.
  await next().click();
  await expectPosition('51–100 di 127 · Pagina 2 di 3', false, false);
  await showClass('1E');
  await expectPosition('1–50 di 60 · Pagina 1 di 2', true, false);
  await expect(selected(0, 60)).toBeVisible();

  await page.getByRole('checkbox', { name: 'Seleziona tutti', exact: true }).check();
  await expect(selected(60, 60)).toBeVisible();
  await next().click();
  await expect(credRows()).toHaveCount(10);
  await expect(credRows().getByRole('checkbox', { checked: true })).toHaveCount(10);
  await previous().click();
  await expect(credRows()).toHaveCount(50);

  await button('Genera credenziali (60)').click();
  const confirmation = await confirmAction(page, CONFIRM.generate(60));
  await expect(page.getByText('Credenziali generate: 60', { exact: true })).toBeVisible();
  await expect(confirmation).toBeHidden();
  const active = credRows().filter({ hasText: 'Attiva' });
  await expect(active).toHaveCount(50);
  await next().click();
  await expect(credRows()).toHaveCount(10);
  await expect(active).toHaveCount(10);

  // The two selected students hidden by the filter got nothing.
  await openSection(page, 'Iniziative IA');
  const row = page
    .getByRole('row')
    .filter({ has: page.getByRole('link', { name: INITIATIVE, exact: true }) });
  await expect(row.getByRole('cell').last()).toHaveText('60');
  await expect(
    page.getByRole('navigation', { name: 'Pagine delle iniziative', exact: true }),
  ).toHaveCount(0);
});

test('60 slips of one class fill 13 sheets, without a blank one (US-22)', async () => {
  await openInitiative(page, INITIATIVE);
  await showClass('1E');
  await page.getByRole('checkbox', { name: 'Seleziona tutti', exact: true }).check();
  await expect(selected(60, 60)).toBeVisible();
  await button('Stampa tagliandi (60)').click();
  await confirmAction(page, CONFIRM.print(60));
  const preview = page.getByRole('heading', { level: 2, name: 'Tagliandi da consegnare', exact: true });
  await stepUpIfAsked(page, preview.waitFor({ state: 'visible' }));

  // The instructions take the first of the 61 places, five on each sheet.
  await expect(instructionSlots(page)).toHaveCount(1);
  await expectInstructionsSlot(instructionSlots(page), {
    heading: /Classe 1E\b/,
    count: 60,
    initiative: INITIATIVE,
  });
  await expect(page.locator('[data-page]').first().locator('[data-slot]')).toHaveCount(5);
  await expectPrintedLayout(page, { initiative: INITIATIVE, sheets: 13, slips: 60 });
  await button('Chiudi').click();
  await expect(preview).toHaveCount(0);
});
