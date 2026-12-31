import {
  expect,
  test,
  type BrowserContext,
  type Locator,
  type Page,
  type Request,
} from '@playwright/test';
import { enableTeacher } from './helpers/account';
import { PRINCIPAL, expectShell, selectOptionMatching, unlock } from './helpers/app';
import {
  DOSSIER,
  TECHNICAL_SHEET,
  documentHeading,
  downloadDocument,
  expectDocument,
  expectFailureThenRetry,
  expectNoDocument,
  showNewYearSheet,
  verifyShownSheet,
} from './helpers/compliance';
import { stepUpIfAsked, todayRome } from './helpers/initiatives';
import {
  MANAGEMENT_OPERATION,
  NO_PARTNER,
  PARTNER_FIELDS,
  REQUIRED_FIELD,
  WRONG_EMAIL,
  WRONG_TAX_CODE,
  expectLoadFailureThenRetry,
  expectManagement,
  expectPartner,
  expectPartnerError,
  expectSheetState,
  fillPartner,
  managementOption,
  partnerField,
  saveButton,
  saveManagement,
  type Partner,
} from './helpers/management';
import { bodyRows, cellUnder, filterSelect, openRegister, tableWith } from './helpers/register';
import { expectRequiredFields } from './helpers/required';
import { startServer, type ServerProcess } from './helpers/server';
import { initiativeTabs, openTab } from './helpers/tabs';
import {
  StaffAccount,
  onboardTeacher,
  openInitiative,
  openSection,
  submitLoginAs,
} from './helpers/teachers';
import {
  YEAR_PAGE,
  action,
  addDays,
  createInitiativeUntil,
  openYearRow,
  schoolYearLabel,
  setUpSchoolInYear,
  yearEnd,
} from './helpers/years';

/**
 * «Fascicolo» of an initiative (US-39) and «Scheda tecnica» on /anno (US-40) —
 * docs/specs/fetta-8.md §2.7.
 * A server of its own: this file needs no other. The first year is the previous
 * one, so that the current one can be opened on any day. What the PDFs say is
 * checked by the tests of the API and of internal/docs.
 */
test.describe.configure({ mode: 'serial' });

const PORT = 18791;
const OLD = schoolYearLabel(-1);
const CURRENT = schoolYearLabel();
/** After the end of OLD, never after the end of CURRENT. */
const EXPIRY = [addDays(todayRome(), 40), yearEnd(CURRENT)].sort()[0]!;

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
const PARTNER: Partner = {
  name: 'Assistenza Fittizia Srl',
  taxCode: 'IT00000000000',
  address: 'Via Inventata 1, 00100 Roma',
  representative: 'Ildefonso Perlotti',
  email: 'pec@assistenza.example',
};
const SCIENCE = 'Tutor di scienze';
const ENGLISH = 'Tutor di inglese';
/** The spec does not say how the spaces of the name are written in the file name. */
const SCIENCE_PDF = /^fascicolo-tutor[ _-]di[ _-]scienze\.pdf$/i;
const ENGLISH_PDF = /^fascicolo-tutor[ _-]di[ _-]inglese\.pdf$/i;

let server: ServerProcess | undefined;
let ds: Page;
let teacherContext: BrowserContext;
let teacher: Page;
let sciencePath = '';

test.beforeAll(async ({ browser }) => {
  server = await startServer(PORT, 'compliance-data');
  ds = await browser.newPage({ baseURL: server.baseURL });
  teacherContext = await browser.newContext({ baseURL: server.baseURL });
  teacher = await teacherContext.newPage();
  await setUpSchoolInYear(ds, DS, OLD);
  await createInitiativeUntil(ds, SCIENCE, 'sci-', EXPIRY);
  await createInitiativeUntil(ds, ENGLISH, 'ing-', EXPIRY);
});

test.afterAll(async () => {
  await ds?.close();
  await teacherContext?.close();
  await server?.stop();
});

const button = (scope: Page | Locator, name: string) =>
  scope.getByRole('button', { name, exact: true });
/** The day in the name is today's; read when used, in case midnight passes. */
const sheetPdf = () => new RegExp(`^scheda-tecnica-${todayRome()}\\.pdf$`);

/** /anno as the server knows it: nothing is left of what was typed. */
async function reloadYearPage(): Promise<void> {
  await ds.reload();
  await unlock(ds, DS.password);
  await openSection(ds, YEAR_PAGE);
}

/** Closes a year, and with it the initiatives that go beyond its end. */
async function closeYear(label: string, initiatives: string[] = []): Promise<void> {
  await openSection(ds, YEAR_PAGE);
  await action(openYearRow(ds, label), `Chiudi l'anno ${label}`).click();
  await button(ds, 'Avanti').click();
  for (const name of initiatives) {
    const group = ds.getByRole('group', { name, exact: true });
    await group.getByRole('radio', { name: /^\s*Chiudi in anticipo/ }).check();
    await group.getByLabel('Motivazione', { exact: true }).fill('Il progetto è concluso.');
  }
  if (initiatives.length > 0) await button(ds, 'Avanti').click();
  const typed = ds.getByLabel(`Scrivi ${label} per confermare`, { exact: true });
  await stepUpIfAsked(ds, typed.waitFor({ timeout: 120_000 }), DS);
  await typed.fill(label);
  const closed = ds.getByRole('heading', { level: 1, name: `Anno ${label} chiuso`, exact: true });
  await button(ds, "Chiudi l'anno e distruggi le chiavi").click();
  await stepUpIfAsked(ds, closed.waitFor({ timeout: 120_000 }), DS);
}

// ---------- dossier ----------

test('the dossier is in its own tab, for each initiative (US-39)', async () => {
  await openInitiative(ds, SCIENCE);
  sciencePath = new URL(ds.url()).pathname;
  await expectNoDocument(ds, DOSSIER);
  await openTab(ds, 'Fascicolo');
  await expectDocument(ds, DOSSIER);
  const science = await downloadDocument(ds, DOSSIER, SCIENCE_PDF);
  expect(science).toContain(`/${sciencePath.split('/').at(-1)}/`);

  await openInitiative(ds, ENGLISH);
  await openTab(ds, 'Fascicolo');
  const english = await downloadDocument(ds, DOSSIER, ENGLISH_PDF);
  expect(english).toContain(`/${new URL(ds.url()).pathname.split('/').at(-1)}/`);
  expect(english).not.toBe(science);
});

test('a dossier that fails says so and can be tried again', async () => {
  await expectFailureThenRetry(ds, DOSSIER, ENGLISH_PDF);
});

// ---------- technical sheet ----------

test('the technical sheet waits for who manages Scrinium (US-40)', async () => {
  await openSection(ds, YEAR_PAGE);
  await expectDocument(ds, TECHNICAL_SHEET, false);
  const headings = (await ds.getByRole('heading', { level: 2 }).allInnerTexts()).map((s) =>
    s.trim(),
  );
  expect(headings[headings.indexOf('Anni aperti') + 1]).toBe(TECHNICAL_SHEET.heading);
  await expectManagement(ds, null);
  await expectSheetState(ds, 'unset');
});

test('the school manages Scrinium', async () => {
  await managementOption(ds, 'school').check();
  await expectManagement(ds, 'school');
  await expectSheetState(ds, 'unsaved');
  await saveManagement(ds);
  await downloadDocument(ds, TECHNICAL_SHEET, sheetPdf());
});

test('the details of a partner are all required and checked', async () => {
  await managementOption(ds, 'partner').check();
  await expectManagement(ds, 'partner');
  await expectRequiredFields(ds, Object.values(PARTNER_FIELDS));
  await expectSheetState(ds, 'unsaved');

  const sent: string[] = [];
  const count = (r: Request) => {
    if (r.method() === 'PUT') sent.push(r.url());
  };
  ds.on('request', count);
  try {
    await saveButton(ds).click();
    await expect(ds.getByText(REQUIRED_FIELD, { exact: true })).toHaveCount(5);
    for (const name of Object.values(PARTNER_FIELDS)) {
      await expect(ds.getByLabel(name, { exact: true })).toHaveAttribute('aria-invalid', 'true');
    }
    await fillPartner(ds, PARTNER);
    for (const [name, wrong, message] of [
      ['taxCode', '1234567', WRONG_TAX_CODE],
      ['taxCode', 'IT-0000000000', WRONG_TAX_CODE],
      ['email', 'assistenza.example', WRONG_EMAIL],
    ] as const) {
      await expectPartnerError(ds, name, wrong, message);
      await partnerField(ds, name).fill(PARTNER[name]);
    }
    expect(sent, 'invalid details sent to the server').toEqual([]);
  } finally {
    ds.off('request', count);
  }
});

test('the partner is saved, and is still there after a reload', async () => {
  await fillPartner(ds, { ...PARTNER, name: ` ${PARTNER.name} `, taxCode: 'it 000 000 00 000' });
  await saveManagement(ds);
  await reloadYearPage();
  await expectManagement(ds, 'partner');
  await expectPartner(ds, PARTNER);
  await expectSheetState(ds, 'saved');
  await downloadDocument(ds, TECHNICAL_SHEET, sheetPdf());

  // The sheet would not have what is on screen until it is saved.
  await partnerField(ds, 'address').fill('Via Inventata 2, 00100 Roma');
  await expectSheetState(ds, 'unsaved');
  await partnerField(ds, 'address').fill(PARTNER.address);
  await expectSheetState(ds, 'saved');
});

test('back to the school, the details of the partner are gone', async () => {
  await managementOption(ds, 'school').check();
  await expectSheetState(ds, 'unsaved');
  await saveManagement(ds);
  await reloadYearPage();
  await expectManagement(ds, 'school');
  await expectSheetState(ds, 'saved');
  await managementOption(ds, 'partner').check();
  await expectPartner(ds, NO_PARTNER);
  await managementOption(ds, 'school').check();
  await expectSheetState(ds, 'saved');
});

test('who manages Scrinium that cannot be read can be tried again', async () => {
  await openSection(ds, 'Studenti e classi');
  await expectLoadFailureThenRetry(ds, () => openSection(ds, YEAR_PAGE));
  await expectManagement(ds, 'school');
  await expectSheetState(ds, 'saved');
});

test('a technical sheet that fails says so and can be tried again', async () => {
  await expectFailureThenRetry(ds, TECHNICAL_SHEET, sheetPdf());
});

// ---------- register ----------

test('the downloads are in the register, each with its type', async () => {
  const panel = await openRegister(ds, 'Operazioni');
  await selectOptionMatching(filterSelect(panel, 'Anno scolastico'), /^Tutti/);
  const table = tableWith(panel, 'Dettagli');
  const rows = bodyRows(table);
  const named = (operation: string) =>
    rows.filter({ has: ds.getByRole('cell', { name: operation, exact: true }) });
  const dossiers = named(DOSSIER.operation);
  const sheets = named(TECHNICAL_SHEET.operation);
  // The failed requests never reached the server.
  await expect(dossiers).toHaveCount(3);
  await expect(sheets).toHaveCount(3);
  // The school, the partner and the school again.
  const changes = named(MANAGEMENT_OPERATION);
  await expect(changes).toHaveCount(3);
  for (const row of [
    ...(await dossiers.all()),
    ...(await sheets.all()),
    ...(await changes.all()),
  ]) {
    await expect(await cellUnder(table, row, 'Utente')).toContainText(DS.fullName);
  }

  await selectOptionMatching(filterSelect(panel, 'Tipo'), new RegExp(`^${TECHNICAL_SHEET.type}$`));
  await expect(rows).toHaveCount(3);
  await expect(sheets).toHaveCount(3);

  // The dossiers are with the other operations on the initiatives.
  await selectOptionMatching(filterSelect(panel, 'Tipo'), new RegExp(`^${DOSSIER.type}$`));
  await expect(sheets).toHaveCount(0);
  await expect(dossiers).toHaveCount(3);
  expect(await rows.count()).toBeGreaterThan(3);
});

// ---------- teacher ----------

test('a teacher sees neither document', async () => {
  // Before the second year, whose keys the teacher would not have.
  await onboardTeacher(ds, teacher, TEACHER);
  await enableTeacher(ds, SCIENCE, TEACHER);
  await submitLoginAs(teacher, TEACHER);
  await expectShell(teacher);
  await openInitiative(teacher, SCIENCE);
  await expect(initiativeTabs(teacher)).toHaveCount(0);
  await expectNoDocument(teacher, DOSSIER);

  await teacher.goto(`${sciencePath}?scheda=fascicolo`);
  await unlock(teacher, TEACHER.password);
  await expect(
    teacher.getByRole('heading', { level: 2, name: 'Studenti e credenziali', exact: true }),
  ).toBeVisible();
  await expect(initiativeTabs(teacher)).toHaveCount(0);
  await expectNoDocument(teacher, DOSSIER);

  await teacher.goto('/anno');
  await unlock(teacher, TEACHER.password);
  await expect(teacher).toHaveURL(/\/dashboard/);
  await expectNoDocument(teacher, TECHNICAL_SHEET);
});

// ---------- years ----------

test('no technical sheet section while the recovery sheet is on screen', async () => {
  await openSection(ds, YEAR_PAGE);
  await expect(documentHeading(ds, TECHNICAL_SHEET)).toBeVisible();
  await showNewYearSheet(ds, CURRENT);
  await expectNoDocument(ds, TECHNICAL_SHEET);

  await verifyShownSheet(ds);
  await expect(openYearRow(ds, CURRENT)).toHaveCount(1);
  // One for the school, not one for each open year.
  await expectDocument(ds, TECHNICAL_SHEET);
});

test('the technical sheet is there also without open years', async () => {
  await closeYear(OLD, [SCIENCE, ENGLISH]);
  await closeYear(CURRENT);
  await openSection(ds, YEAR_PAGE);
  await expect(ds.getByText('Nessun anno aperto.', { exact: true })).toBeVisible();
  await expectDocument(ds, TECHNICAL_SHEET);
  await downloadDocument(ds, TECHNICAL_SHEET, sheetPdf());
});
