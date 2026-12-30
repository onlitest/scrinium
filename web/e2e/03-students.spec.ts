import { expect, test, type Locator, type Page } from '@playwright/test';
import {
  currentSchoolYearLabel,
  expectShell,
  loginAsPrincipal,
  selectOptionMatching,
  selectedOptionText,
  setControl,
  unlock,
} from './helpers/app';
import { NO_CREDENTIALS, openCard, withUnknownId } from './helpers/cards';
import { expectRequiredFields, requiredNote } from './helpers/required';
import { makeXlsx } from './helpers/xlsx';

/**
 * Students and classes (US-12, US-13, US-14) — docs/specs/fetta-1.md §6 «Studenti» and §8.
 * One page shared by the serial tests below: login once, then build up data.
 */
test.describe.configure({ mode: 'serial' });

interface NewStudent {
  lastName: string;
  firstName: string;
  email?: string;
  externalId?: string;
  /** Existing class to pick, e.g. /\b1A\b/ … */
  classPattern?: RegExp;
  /** … or a class to create from the dialog. */
  newClass?: { grade: string; section: string; track?: string };
}

const STUDENTS: NewStudent[] = [
  // First and without an email: that column appears only with the next student. The class has no track.
  { lastName: 'Bianchi', firstName: 'Luca', externalId: 'R002', newClass: { grade: '2', section: 'B' } },
  {
    lastName: 'Rossi',
    firstName: 'Maria',
    email: 'maria.rossi@example.org',
    externalId: 'R001',
    newClass: { grade: '1', section: 'A', track: 'Informatico' },
  },
  { lastName: 'Èrcoli', firstName: 'Giulia', email: 'giulia.ercoli@example.org', classPattern: /\b1A\b/ },
  // Verdi's class is created after a duplicate attempt (see the test).
  { lastName: 'Verdi', firstName: 'Anna', externalId: 'R004', newClass: { grade: '2', section: 'A', track: 'Linguistico' } },
];

let page: Page;
const postedBodies: string[] = [];
/** Authentication headers of those writes: bearer token only, no cookies or CSRF (spec §3.2). */
const postedAuth: { authorization: string; cookie: string; csrf: string }[] = [];

test.beforeAll(async ({ browser }) => {
  page = await browser.newPage();
  page.on('request', async (req) => {
    if (/\/api\/v1\/students(\/|$|\?)/.test(req.url()) && ['POST', 'PUT', 'PATCH'].includes(req.method())) {
      postedBodies.push(req.postData() ?? '');
      const h = await req.allHeaders();
      postedAuth.push({ authorization: h['authorization'] ?? '', cookie: h['cookie'] ?? '', csrf: h['x-csrf-token'] ?? '' });
    }
  });
  await loginAsPrincipal(page);
});

test.afterAll(async () => {
  await page.close();
});

const h1 = () => page.getByRole('heading', { level: 1, name: 'Studenti e classi', exact: true });
const countHeading = () => page.getByRole('heading', { level: 2, name: /^(Tutti gli studenti|Studenti filtrati) · \d+$/ });
// One row per student, each with the link to the student's page (an empty-state row has none).
const dataRows = () =>
  page.getByRole('table').getByRole('row').filter({ has: page.locator('a[href^="/studenti/"]') });
const rowOf = (name: string) => dataRows().filter({ hasText: name });
/** «Classe» in the list: class and track together, or the class alone. */
const classCell = (student: string, text: string) => rowOf(student).getByRole('cell', { name: text, exact: true });
/** On a student's page, the value next to «Mail» or «Codice registro». */
const contactTerm = (term: string) => page.locator('dl dt').filter({ hasText: new RegExp(`^\\s*${term}\\s*$`) });
const contact = (term: string) => contactTerm(term).locator('xpath=following-sibling::dd[1]');
const ALL_COLUMNS = ['Cognome e nome', 'Classe', 'Mail', 'Codice registro'];
const header = (name: string) => page.getByRole('table').getByRole('columnheader', { name, exact: true });
const sortBy = (name: string) => header(name).getByRole('button', { name, exact: true }).click();
const filter = (name: string) => page.getByRole('combobox', { name, exact: true });
const lastNameSearch = () => page.getByLabel('Cognome', { exact: true });

async function goToStudents(): Promise<void> {
  await page.getByRole('navigation', { name: 'Sezioni' }).getByRole('link', { name: 'Studenti e classi', exact: true }).click();
  await expect(page).toHaveURL(/\/studenti/);
  await expect(h1()).toBeVisible();
}

async function expectCount(kind: 'Tutti gli studenti' | 'Studenti filtrati', n: number): Promise<void> {
  await expect(page.getByRole('heading', { level: 2, name: `${kind} · ${n}`, exact: true })).toBeVisible();
  await expect(dataRows()).toHaveCount(n);
}

/** The columns of the list, all of them and in order. */
async function expectColumns(names: string[]): Promise<void> {
  await expect(page.getByRole('table').getByRole('columnheader')).toHaveText(names);
}

/** The students in this order, and `aria-sort` on the column in use only. */
async function expectSorted(column: string, direction: 'ascending' | 'descending', names: string[]): Promise<void> {
  await expect(dataRows().locator('a[href^="/studenti/"]')).toHaveText(names);
  await expect(header(column)).toHaveAttribute('aria-sort', direction);
  await expect(page.getByRole('table').locator('[aria-sort]')).toHaveCount(1);
}

/** Arrow next to «Importa da Excel»: its panel holds the link to the template. */
function importMenuButton(): Locator {
  return page.getByRole('button', { name: "Altre opzioni per l'importazione", exact: true });
}

function templateLink(): Locator {
  return page.getByRole('link', { name: 'Scarica il modello Excel', exact: true });
}

async function openImportMenu(): Promise<void> {
  await importMenuButton().click();
  await expect(importMenuButton()).toHaveAttribute('aria-expanded', 'true');
  await expect(templateLink()).toBeVisible();
}

async function expectImportMenuClosed(): Promise<void> {
  await expect(importMenuButton()).toHaveAttribute('aria-expanded', 'false');
  await expect(templateLink()).toBeHidden();
}

async function createClassInDialog(dialog: Locator, c: { grade: string; section: string; track?: string }): Promise<void> {
  const create = dialog.getByRole('button', { name: 'Crea classe', exact: true });
  if (!(await create.isVisible())) {
    await dialog.getByRole('button', { name: 'Nuova classe', exact: true }).click();
  }
  await setControl(dialog.getByLabel('Anno di corso', { exact: true }), c.grade);
  await dialog.getByLabel('Sezione', { exact: true }).fill(c.section);
  await dialog.getByLabel('Indirizzo', { exact: true }).fill(c.track ?? '');
  await create.click();
}

async function fillProfile(dialog: Locator, s: NewStudent): Promise<void> {
  await dialog.getByLabel('Cognome', { exact: true }).fill(s.lastName);
  await dialog.getByLabel('Nome', { exact: true }).fill(s.firstName);
  await dialog.getByLabel('Mail', { exact: true }).fill(s.email ?? '');
  await dialog.getByLabel('Codice registro', { exact: true }).fill(s.externalId ?? '');
}

test('empty list for the new year', async () => {
  await goToStudents();
  await expectColumns(['Cognome e nome']); // the others need at least one student with that datum
  await expect(page.getByRole('heading', { level: 2, name: 'Tutti gli studenti · 0', exact: true })).toBeVisible();
  await expect(dataRows()).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Importa da Excel', exact: true })).toBeVisible();
  await expectImportMenuClosed(); // the template link is inside the menu
});

test('add dialog validates the profile', async () => {
  await page.getByRole('button', { name: 'Aggiungi studente', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: 'Nuovo studente' });
  await expect(dialog).toBeVisible();

  // One field among four is enough: the rule is written, no field is required by itself.
  await expect(
    dialog.getByText('Compila almeno un campo tra cognome, nome, mail e codice registro.', { exact: true }),
  ).toBeVisible();
  await expect(requiredNote(dialog)).toHaveCount(0);
  await expect(dialog.locator('[aria-required]')).toHaveCount(0);

  // Nothing filled in.
  await dialog.getByRole('button', { name: 'Salva', exact: true }).click();
  await expect(dialog.getByText('Inserisci almeno uno tra cognome, nome, mail e codice registro')).toBeVisible();
  await expect(dialog).toBeVisible();

  // Invalid email: error next to the field, nothing saved.
  await dialog.getByLabel('Cognome', { exact: true }).fill('Prova');
  const email = dialog.getByLabel('Mail', { exact: true });
  await email.fill('prova@');
  await dialog.getByRole('button', { name: 'Salva', exact: true }).click();
  await expect(email).toHaveAttribute('aria-invalid', 'true');
  await expect(
    dialog.getByText('Scrivi un indirizzo mail valido, per esempio nome@scuola.it'),
  ).toBeVisible();
  await expect(dialog).toBeVisible();

  // A new class needs its section.
  await dialog.getByRole('button', { name: 'Nuova classe', exact: true }).click();
  await expectRequiredFields(dialog, ['Sezione'], ['Indirizzo', 'Cognome']);

  await dialog.getByRole('button', { name: 'Annulla', exact: true }).click();
  await expect(dialog).toBeHidden();
  await expectCount('Tutti gli studenti', 0);
});

test('add students, creating classes from the dialog', async () => {
  for (const [i, s] of STUDENTS.entries()) {
    await page.getByRole('button', { name: 'Aggiungi studente', exact: true }).click();
    const dialog = page.getByRole('dialog', { name: 'Nuovo studente' });
    await expect(dialog).toBeVisible();
    await fillProfile(dialog, s);
    const classSelect = dialog.getByRole('combobox', { name: 'Classe', exact: true });

    if (s.newClass) {
      if (s.lastName === 'Verdi') {
        // Duplicate of 1A Informatico (section typed lowercase: normalised to uppercase).
        await createClassInDialog(dialog, { grade: '1', section: 'a', track: 'Informatico' });
        await expect(dialog.getByText('Questa classe esiste già')).toBeVisible();
      }
      await createClassInDialog(dialog, s.newClass);
      const name = `${s.newClass.grade}${s.newClass.section}`;
      await expect.poll(() => selectedOptionText(classSelect)).toMatch(new RegExp(`\\b${name}\\b`));
    } else if (s.classPattern) {
      await selectOptionMatching(classSelect, s.classPattern);
    }

    await dialog.getByRole('button', { name: 'Salva', exact: true }).click();
    await expect(dialog).toBeHidden();
    await expectCount('Tutti gli studenti', i + 1);
    // Nobody has an email yet after the first student.
    await expectColumns(i === 0 ? ALL_COLUMNS.filter((c) => c !== 'Mail') : ALL_COLUMNS);
  }

  // «Cognome e nome» is "Cognome Nome"; class with track, email and register code are shown.
  await expect(rowOf('Rossi Maria')).toHaveCount(1);
  await expect(classCell('Rossi Maria', '1A · Informatico')).toHaveCount(1);
  await expect(rowOf('Rossi Maria')).toContainText('maria.rossi@example.org');
  await expect(rowOf('Rossi Maria')).toContainText('R001');
  await expect(classCell('Bianchi Luca', '2B')).toHaveCount(1); // no track, no separator
  await expect(rowOf('Èrcoli Giulia')).toContainText('1A');
  await expect(rowOf('Verdi Anna')).toContainText('2A');
  await expect(rowOf('Verdi Anna')).toContainText('Linguistico');

  // The register code of Rossi Maria is refused for another student.
  await page.getByRole('button', { name: 'Aggiungi studente', exact: true }).click();
  const duplicate = page.getByRole('dialog', { name: 'Nuovo studente' });
  await fillProfile(duplicate, { lastName: 'Doppione', firstName: 'Prova', externalId: 'R001' });
  await duplicate.getByRole('button', { name: 'Salva', exact: true }).click();
  await expect(
    duplicate.getByText('Esiste già uno studente con questo codice registro o questa mail'),
  ).toBeVisible();
  await duplicate.getByRole('button', { name: 'Annulla', exact: true }).click();
  await expect(duplicate).toBeHidden();
  await expectCount('Tutti gli studenti', STUDENTS.length);
});

test('personal data is encrypted in the browser before it is sent (US-13)', async () => {
  expect(postedBodies.length).toBeGreaterThanOrEqual(STUDENTS.length);
  for (const body of postedBodies) {
    for (const plain of ['Rossi', 'Maria', 'maria.rossi@example.org', 'R001', 'Bianchi', 'Verdi', 'giulia.ercoli']) {
      expect(body).not.toContain(plain);
    }
  }
  for (const a of postedAuth) {
    expect(a.authorization).toMatch(/^Bearer [A-Za-z0-9_-]{43,}$/);
    expect(a.cookie).toBe('');
    expect(a.csrf).toBe('');
  }
});

test('filters narrow the list (AND) and «Azzera filtri» restores it', async () => {
  const reset = page.getByRole('button', { name: 'Azzera filtri', exact: true });

  // Year, section and track already tell the class: there is no filter of its own.
  for (const name of ['Anno di corso', 'Sezione', 'Indirizzo']) await expect(filter(name)).toBeVisible();
  await expect(filter('Classe')).toHaveCount(0);

  await selectOptionMatching(filter('Anno di corso'), /^\D*1\D*$/);
  await expectCount('Studenti filtrati', 2);
  await expect(rowOf('Rossi Maria')).toHaveCount(1);
  await expect(rowOf('Èrcoli Giulia')).toHaveCount(1);

  // AND with the last-name search.
  await lastNameSearch().fill('bia');
  await expectCount('Studenti filtrati', 0);

  await reset.click();
  await expectCount('Tutti gli studenti', 4);
  await expect(lastNameSearch()).toHaveValue('');

  await selectOptionMatching(filter('Sezione'), /^B$/);
  await expectCount('Studenti filtrati', 1);
  await expect(rowOf('Bianchi Luca')).toHaveCount(1);
  await reset.click();

  await selectOptionMatching(filter('Indirizzo'), /^Linguistico$/);
  await expectCount('Studenti filtrati', 1);
  await expect(rowOf('Verdi Anna')).toHaveCount(1);
  await expectColumns(ALL_COLUMNS); // Verdi has no email, but other students of the year do
  await reset.click();

  // One class: year and section together (2A and 2B share the year).
  await selectOptionMatching(filter('Anno di corso'), /^\D*2\D*$/);
  await expectCount('Studenti filtrati', 2);
  await selectOptionMatching(filter('Sezione'), /^B$/);
  await expectCount('Studenti filtrati', 1);
  await expect(rowOf('Bianchi Luca')).toHaveCount(1);
  await reset.click();

  // Prefix, case- and accent-insensitive.
  await lastNameSearch().fill('ERC');
  await expectCount('Studenti filtrati', 1);
  await expect(rowOf('Èrcoli Giulia')).toHaveCount(1);
  await expectColumns(ALL_COLUMNS); // Èrcoli has no register code
  await lastNameSearch().fill('ercoli');
  await expectCount('Studenti filtrati', 1);
  await lastNameSearch().fill('ossi'); // not a prefix
  await expectCount('Studenti filtrati', 0);
  await lastNameSearch().fill('ros');
  await expectCount('Studenti filtrati', 1);
  await expect(rowOf('Rossi Maria')).toHaveCount(1);

  await reset.click();
  await expectCount('Tutti gli studenti', 4);
});

test("edit a student from the student's page and change the class", async () => {
  // The list has no buttons in its rows: the data are edited on the student's page.
  await expect(dataRows()).toHaveCount(4);
  await expect(dataRows().getByRole('button')).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Modifica', exact: true })).toHaveCount(0);

  const path = await openCard(page, 'Bianchi Luca');
  const shown = (text: RegExp) => page.getByText(text).filter({ visible: true });
  await expect(shown(/\b2B\b/)).not.toHaveCount(0);
  await expect(contact('Codice registro')).toHaveText('R002');
  await expect(contactTerm('Mail')).toHaveCount(0); // missing data are left out

  const edit = page.getByRole('button', { name: 'Modifica', exact: true });
  const dialog = page.getByRole('dialog', { name: 'Modifica studente' });
  const classSelect = dialog.getByRole('combobox', { name: 'Classe', exact: true });
  const openPrefilled = async () => {
    await edit.click();
    await expect(dialog).toBeVisible();
    await expect(dialog.getByLabel('Cognome', { exact: true })).toHaveValue('Bianchi');
    await expect(dialog.getByLabel('Nome', { exact: true })).toHaveValue('Luca');
    await expect(dialog.getByLabel('Mail', { exact: true })).toHaveValue('');
    await expect(dialog.getByLabel('Codice registro', { exact: true })).toHaveValue('R002');
    await expect.poll(() => selectedOptionText(classSelect)).toMatch(/\b2B\b/);
  };
  const writes = postedBodies.length;

  // «Annulla» changes nothing, and the next dialog starts again from the saved data.
  await openPrefilled();
  await dialog.getByLabel('Cognome', { exact: true }).fill('Annullato');
  await dialog.getByLabel('Mail', { exact: true }).fill('annullato@example.org');
  await selectOptionMatching(classSelect, /\b2A\b/);
  await dialog.getByRole('button', { name: 'Annulla', exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole('heading', { level: 1, name: 'Bianchi Luca', exact: true })).toBeVisible();
  await expect(shown(/\b2B\b/)).not.toHaveCount(0);
  await expect(contactTerm('Mail')).toHaveCount(0);
  expect(postedBodies).toHaveLength(writes);

  // «Salva»: the page shows the new data at once, without a reload. The register
  // code stays R002, as later files expect.
  let reloads = 0;
  const onLoad = () => reloads++;
  page.on('load', onLoad);
  await openPrefilled();
  await dialog.getByLabel('Mail', { exact: true }).fill('luca.bianchi@example.org');
  await selectOptionMatching(classSelect, /\b2A\b/);
  await dialog.getByRole('button', { name: 'Salva', exact: true }).click();
  await expect(dialog).toBeHidden();
  expect(new URL(page.url()).pathname).toBe(path);
  await expect(page.getByRole('heading', { level: 1, name: 'Bianchi Luca', exact: true })).toBeVisible();
  await expect(shown(/\b2A\b/)).not.toHaveCount(0);
  await expect(shown(/\b2B\b/)).toHaveCount(0);
  await expect(contact('Mail')).toHaveText('luca.bianchi@example.org');
  await expect(contact('Codice registro')).toHaveText('R002');

  // The edit is encrypted in the browser too (US-13).
  const sent = postedBodies.slice(writes);
  expect(sent.length).toBeGreaterThan(0);
  for (const body of sent) {
    for (const plain of ['Bianchi', 'Luca', 'luca.bianchi', 'R002']) expect(body).not.toContain(plain);
  }

  // The list has the new data as well.
  await page.getByRole('link', { name: 'Torna agli studenti', exact: true }).click();
  await expect(page).toHaveURL(/\/studenti$/);
  await expectCount('Tutti gli studenti', 4);
  await expect(classCell('Bianchi Luca', '2A · Linguistico')).toHaveCount(1);
  await expect(rowOf('Bianchi Luca')).toContainText('luca.bianchi@example.org');
  await expect(rowOf('Bianchi Luca')).toContainText('R002');
  expect(reloads).toBe(0);
  page.off('load', onLoad);
});

test('data survives a reload (stored encrypted, decrypted after unlock)', async () => {
  await page.reload();
  await unlock(page);
  await expectShell(page);
  if (!/\/studenti/.test(page.url())) await goToStudents();
  await expect(h1()).toBeVisible();
  await expectCount('Tutti gli studenti', 4);
  await expect(rowOf('Rossi Maria')).toContainText('1A');
  await expect(rowOf('Bianchi Luca')).toContainText('2A');
  await expect(rowOf('Èrcoli Giulia')).toHaveCount(1);
  await expect(rowOf('Verdi Anna')).toContainText('Linguistico');
});

test('pseudonyms are never shown (US-14)', async () => {
  await expect(countHeading()).toBeVisible();
  await expect(page.locator('body')).not.toContainText(/AI_STU_/);
});

test('the import menu closes with Escape and with a click outside (§6)', async () => {
  await expectImportMenuClosed();

  await openImportMenu();
  await templateLink().focus(); // so that focus has to come back to the arrow
  await page.keyboard.press('Escape');
  await expectImportMenuClosed();
  await expect(importMenuButton()).toBeFocused();

  await openImportMenu();
  await h1().click();
  await expectImportMenuClosed();
});

test('the Excel template can be downloaded (§8)', async () => {
  await openImportMenu();
  const href = await templateLink().getAttribute('href');
  expect(href).toMatch(/modello-import-studenti\.xlsx$/);
  const res = await page.request.get(new URL(href!, page.url()).toString());
  expect(res.status()).toBe(200);
  // Not the SPA fallback page: an .xlsx is a ZIP archive.
  expect(res.headers()['content-type'] ?? '').not.toMatch(/text\/html/);
  const body = await res.body();
  expect(body.subarray(0, 2).toString('latin1')).toBe('PK');

  // Choosing the link downloads the file and closes the menu.
  const download = page.waitForEvent('download');
  await templateLink().click();
  expect((await download).suggestedFilename()).toMatch(/\.xlsx$/);
  await expectImportMenuClosed();
});

test('import students and classes from Excel (US-12, §8)', async () => {
  // ANNO_SCOLASTICO is the first year of the school year selected in the app
  // (the current one, see currentSchoolYearLabel), not the calendar year.
  const yearStart = Number(currentSchoolYearLabel().split('/')[0]);
  const xlsx = makeXlsx({
    ISTRUZIONI: [['Foglio ignorato dall\'import']],
    DATI_CLASSI: [
      ['ANNO_SCOLASTICO', 'INDIRIZZO', 'CLASSE', 'SEZIONE', 'IDENTIFICATIVO_UNIVOCO', 'NOTE'],
      [yearStart, 'Musicale', 3, 'c', 'IMPCLS-MUS-3C-A', 'nota interna riservata'],
      [String(yearStart), 'Musicale', '3', 'C', 'IMPCLS-MUS-3C-B', ''], // same class, another identifier
      [yearStart, 'Informatico', 4, 'D', 'IMPCLS-INF-4D', ''],
    ],
    DATI_STUDENTI: [
      // Columns in another order, plus one extra column that must be discarded.
      ['COGNOME', 'NOME', 'MAIL', 'CODICE_REGISTRO', 'IDENTIFICATIVO_CLASSE', 'CODICE_FISCALE'],
      ['Sintetico', 'Primo', 'primo.sintetico@example.org', 'IMP001', 'IMPCLS-MUS-3C-A', 'SNTPRM00A00A000X'],
      ['Sintetico', 'Secondo', '', 'IMP002', 'impcls-mus-3c-b', ''],
      ['Fittizio', 'Terzo', 'terzo.fittizio@example.org', '', '', ''],
      // Already present (same register code): updated, not duplicated.
      ['Rossi', 'Maria', 'maria.rossi@example.org', 'R001', 'IMPCLS-INF-4D', ''],
      // Invalid: bad email.
      ['Errato', 'Quinto', 'non-una-mail', '', 'IMPCLS-MUS-3C-A', ''],
    ],
  });

  await page.getByRole('button', { name: 'Importa da Excel', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: 'Importa studenti da Excel' });
  await expect(dialog).toBeVisible();
  await dialog.getByLabel('File Excel', { exact: true }).setInputFiles({
    name: 'studenti-sintetici.xlsx',
    mimeType: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
    buffer: xlsx,
  });

  await expect(dialog).toContainText(/Classi da creare:\s*2(?!\d)/);
  await expect(dialog).toContainText(/Studenti validi:\s*4(?!\d)/);
  await expect(dialog).toContainText(/Righe non valide:\s*1(?!\d)/);
  // The invalid row is listed with its sheet and Excel row number (header = row 1).
  const invalid = dialog.getByRole('row').filter({ hasText: 'DATI_STUDENTI' });
  await expect(invalid).toHaveCount(1);
  await expect(invalid).toContainText('6');

  const importRequest = page.waitForRequest(
    (r) => r.method() === 'POST' && /\/api\/v1\/students\/import(\?|$)/.test(r.url()),
  );
  const submit = dialog.getByRole('button', { name: 'Importa 4 studenti', exact: true });
  await expect(submit).toBeEnabled();
  await submit.click();
  const body = (await importRequest).postData() ?? '';

  await expect(page.getByText(/Importati: 3 creati, 1 aggiornati, 2 classi create/)).toBeVisible();
  if (await dialog.isVisible()) {
    await dialog.getByRole('button', { name: /^(Annulla|Chiudi)$/ }).click();
  }

  // The list is reloaded: 4 + 3 new students, Rossi updated, the invalid row not imported.
  await expectCount('Tutti gli studenti', 7);
  await expect(rowOf('Sintetico Primo')).toContainText('3C');
  await expect(rowOf('Sintetico Primo')).toContainText('Musicale');
  await expect(rowOf('Sintetico Primo')).toContainText('primo.sintetico@example.org');
  await expect(rowOf('Sintetico Primo')).toContainText('IMP001');
  await expect(rowOf('Sintetico Secondo')).toContainText('3C');
  await expect(rowOf('Fittizio Terzo')).toHaveCount(1);
  await expect(rowOf('Fittizio Terzo')).not.toContainText(/\b\d[A-Z]{1,3}\b/);
  await expect(rowOf('Rossi Maria')).toHaveCount(1);
  await expect(rowOf('Rossi Maria')).toContainText('4D');
  await expect(rowOf('Errato Quinto')).toHaveCount(0);
  await expect(page.locator('body')).not.toContainText('SNTPRM00A00A000X');

  // Only ciphertexts, lookup HMACs and class attributes reach the server.
  const sent = JSON.parse(body) as {
    school_year_id: string;
    rows: { encrypted_profile: string; lookup_hmac: string | null; class: unknown }[];
  };
  expect(sent.rows).toHaveLength(4);
  for (const r of sent.rows) expect(Object.keys(r).sort()).toEqual(['class', 'encrypted_profile', 'lookup_hmac']);
  expect(sent.rows.filter((r) => r.class === null)).toHaveLength(1);
  expect(sent.rows.filter((r) => r.lookup_hmac === null)).toHaveLength(0);
  for (const r of sent.rows.filter((r) => r.class !== null)) {
    expect([
      { grade: 3, section: 'C', track: 'Musicale' },
      { grade: 4, section: 'D', track: 'Informatico' },
    ]).toContainEqual(r.class);
  }
  for (const plain of [
    'Sintetico',
    'Primo',
    'Secondo',
    'Fittizio',
    'Terzo',
    'Rossi',
    'Errato',
    'example.org',
    'IMP001',
    'IMP002',
    'R001',
    'IMPCLS',
    'SNTPRM00A00A000X',
    'nota interna',
    'CODICE_FISCALE',
  ]) {
    expect(body).not.toContain(plain);
  }
});

test('sort by name or class; the order stays with the filters and after a visit to a student', async () => {
  const byName = [
    'Bianchi Luca',
    'Èrcoli Giulia',
    'Fittizio Terzo',
    'Rossi Maria',
    'Sintetico Primo',
    'Sintetico Secondo',
    'Verdi Anna',
  ];
  // 4D, 3C, 2A, 1A: by name inside a class, and who has no class is last.
  const byClassDescending = [
    'Rossi Maria',
    'Sintetico Primo',
    'Sintetico Secondo',
    'Bianchi Luca',
    'Verdi Anna',
    'Èrcoli Giulia',
    'Fittizio Terzo',
  ];
  await expectSorted('Cognome e nome', 'ascending', byName);
  for (const name of ['Mail', 'Codice registro']) await expect(header(name).getByRole('button')).toHaveCount(0);

  await sortBy('Cognome e nome');
  await expectSorted('Cognome e nome', 'descending', [...byName].reverse());
  await sortBy('Classe');
  await expectSorted('Classe', 'ascending', [
    'Èrcoli Giulia',
    'Bianchi Luca',
    'Verdi Anna',
    'Sintetico Primo',
    'Sintetico Secondo',
    'Rossi Maria',
    'Fittizio Terzo',
  ]);
  await sortBy('Classe');
  await expectSorted('Classe', 'descending', byClassDescending);

  await selectOptionMatching(filter('Indirizzo'), /^Informatico$/);
  await expectSorted('Classe', 'descending', ['Rossi Maria', 'Èrcoli Giulia']);
  await openCard(page, 'Èrcoli Giulia');
  await page.getByRole('link', { name: 'Torna agli studenti', exact: true }).click();
  await expectSorted('Classe', 'descending', ['Rossi Maria', 'Èrcoli Giulia']);
  await page.getByRole('button', { name: 'Azzera filtri', exact: true }).click();
  await expectSorted('Classe', 'descending', byClassDescending);

  // Another column starts again from ascending.
  await sortBy('Cognome e nome');
  await expectSorted('Cognome e nome', 'ascending', byName);
});

// ---------- page of a student and side bar (docs/specs/fetta-3.md §6) ----------

test('the page of a student; going back keeps the filters', async () => {
  await selectOptionMatching(filter('Indirizzo'), /^Informatico$/);
  await lastNameSearch().fill('ros');
  await expectCount('Studenti filtrati', 1);

  const path = await openCard(page, 'Rossi Maria');
  expect(path).toMatch(/^\/studenti\/[^/]+$/);
  await expect(page.locator('body')).toContainText('4D');
  await expect(page.getByRole('heading', { level: 2, name: 'Iniziative IA', exact: true })).toBeVisible();
  await expect(page.getByText(NO_CREDENTIALS, { exact: true })).toBeVisible();

  await page.getByRole('link', { name: 'Torna agli studenti', exact: true }).click();
  await expect(page).toHaveURL(/\/studenti$/);
  await expectCount('Studenti filtrati', 1);
  await expect(lastNameSearch()).toHaveValue('ros');
  expect(await selectedOptionText(filter('Indirizzo'))).toBe('Informatico');

  // Unknown id. The reload also drops the keys, and the filters with them.
  await page.goto(withUnknownId(path));
  await unlock(page);
  await expect(page.getByRole('alert').filter({ hasText: 'Studente non trovato.' })).toBeVisible();
  await goToStudents();
  await expectCount('Tutti gli studenti', 7);
  await expect(lastNameSearch()).toHaveValue('');
});

test('the side bar and the page scroll separately', async () => {
  const firstLink = page
    .getByRole('navigation', { name: 'Sezioni' })
    .getByRole('link', { name: 'Dashboard', exact: true });
  const top = async (l: Locator) => (await l.boundingBox())!.y;
  const wheel = async (x: number, y: number, deltaY: number) => {
    await page.mouse.move(x, y);
    await page.mouse.wheel(0, deltaY);
  };
  const viewport = page.viewportSize()!;
  try {
    // The page scrolls, the side bar does not move.
    await page.setViewportSize({ width: 1280, height: 400 });
    await wheel(900, 200, -5000); // start from the top
    await page.waitForTimeout(300);
    let linkTop = await top(firstLink);
    let titleTop = await top(h1());
    await wheel(900, 200, 250);
    await expect.poll(() => top(h1())).toBeLessThan(titleTop - 50);
    // At the end of a page of fractional height the bar moves by a fraction of a pixel.
    expect(await top(firstLink)).toBeCloseTo(linkTop, 0);
    await wheel(900, 200, -2000);
    await expect.poll(() => top(h1())).toBe(titleTop);

    // Too low for the side bar: it scrolls on its own, down to its last control.
    await page.setViewportSize({ width: 1280, height: 200 });
    linkTop = await top(firstLink);
    titleTop = await top(h1());
    const linkX = (await firstLink.boundingBox())!.x + 10;
    await wheel(linkX, 100, 2000);
    await expect.poll(() => top(firstLink)).toBeLessThan(linkTop);
    await expect(page.getByRole('button', { name: 'Esci e richiudi le chiavi', exact: true })).toBeInViewport();
    expect(await top(h1())).toBe(titleTop);
    // At its end, a new wheel gesture (the pause ends the first) does not pass to the page.
    await page.waitForTimeout(700);
    await wheel(linkX, 100, 500);
    await page.waitForTimeout(300);
    expect(await top(h1())).toBe(titleTop);

    // Under 48rem it is above the content and scrolls with it.
    await page.setViewportSize({ width: 700, height: 400 });
    await wheel(350, 200, -5000);
    await expect.poll(() => top(firstLink)).toBeGreaterThanOrEqual(0);
    linkTop = await top(firstLink);
    titleTop = await top(h1());
    expect(linkTop).toBeLessThan(titleTop);
    await wheel(350, 200, 150);
    await expect.poll(() => top(firstLink)).toBeLessThan(linkTop - 50);
    const together = async () => Math.abs(linkTop - (await top(firstLink)) - (titleTop - (await top(h1()))));
    await expect.poll(together).toBeLessThanOrEqual(1);
  } finally {
    await page.setViewportSize(viewport);
  }
});
