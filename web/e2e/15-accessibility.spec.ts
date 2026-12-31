import {
  expect,
  test,
  type Browser,
  type BrowserContext,
  type Locator,
  type Page,
} from '@playwright/test';
import * as fs from 'node:fs';
import * as path from 'node:path';
import { enableTeacher, openAccount } from './helpers/account';
import { PRINCIPAL, SCHOOL, expectShell, selectOptionMatching, unlock } from './helpers/app';
import {
  auditScreen,
  expectAccessible,
  expectFocusOn,
  expectNoViolations,
  type Audit,
} from './helpers/axe';
import { findStudent, openCard } from './helpers/cards';
import { showNewYearSheet, verifyShownSheet } from './helpers/compliance';
import { CONFIRM, confirmAction, expectConfirmation } from './helpers/confirmations';
import { stepUpIfAsked, todayRome } from './helpers/initiatives';
import { KEYS_PAGE, REGISTRY_KEY, answerTo, keyRow, openKeyChange } from './helpers/keys';
import { managementOption, saveButton } from './helpers/management';
import { FakeOts } from './helpers/ots';
import {
  ANCHORING_FAILED,
  DISABLE_ANCHORING,
  anchoringSwitch,
  consultationRows,
  filterSelect,
  openRegister,
} from './helpers/register';
import {
  SECOND_FACTOR,
  pasteWords,
  readSheetWords,
  readTotpSecret,
  wordGroup,
} from './helpers/recovery';
import type { SheetWords } from './helpers/recovery';
import { e2eDir, startServer, type ServerProcess } from './helpers/server';
import { expectLeaveQuestion } from './helpers/leave';
import { INITIATIVE_TABS, openTab } from './helpers/tabs';
import {
  LOOKUP_PAGE,
  NO_MATCH,
  StaffAccount,
  choosePassword,
  confirmRetrieval,
  credentialRow,
  fillPseudonymLookup,
  generateCredentials,
  openInitiative,
  openRetrieval,
  openSection,
  readPseudonym,
  reasonSelect,
  resultRegion,
  search,
  submitLoginAs,
  takeActivationCode,
} from './helpers/teachers';
import {
  YEAR_PAGE,
  action,
  addDays,
  createInitiativeUntil,
  fullName,
  importStudents,
  openYearRow,
  schoolYearLabel,
  yearEnd,
} from './helpers/years';

/**
 * WCAG 2.1 AA with axe on every screen, in the light and in the dark theme, and
 * the focus after a dialog — docs/specs/fetta-8.md §3.
 * Servers of its own: this file needs no other.
 *
 * `beforeAll` goes through the first run and an activation with realistic data,
 * and keeps what axe finds on the screens that exist only then. The tests after
 * it do not depend on each other: a failure starts the next one from a new
 * school. The last one closes the year. The first year is the previous one, as
 * in 11-year-closing: it is over, so the closing has all its steps.
 */
const PORT = 18790;
const RESTORE_PORT = 18792;
const OLD = schoolYearLabel(-1);
const CURRENT = schoolYearLabel();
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
  'Moretti',
  'Paola',
  'p.moretti',
  'Lampada verde sopra 3 tavoli tondi',
);
const INVITED = new StaffAccount('Conti', 'Andrea', 'a.conti', 'Biblioteca aperta sotto 5 portici');
/** Invited once, then revoked: its row is the only one with this name. */
const REVOKED = new StaffAccount('Galli', 'Sara', 's.galli', 'Finestra chiusa davanti a 4 cortili');
const ROSSI = { lastName: 'Rossi', firstName: 'Maria', code: 'R001' };
const BIANCHI = { lastName: 'Bianchi', firstName: 'Luca', code: 'R002' };
/** Without credentials. */
const VERDI = { lastName: 'Verdi', firstName: 'Anna', code: 'R003' };
const INITIATIVE = 'Tutor di scienze';
const SUSPENDED = 'Tutor di inglese';
const PREFIX = 'tut-';

let ots: FakeOts;
let server: ServerProcess | undefined;
let dsContext: BrowserContext;
let teacherContext: BrowserContext;
let ds: Page;
let teacher: Page;
let backups = '';
let sheet: SheetWords;
let pseudonym = '';
/** Screens seen while the school is prepared. */
const seen: Audit[] = [];

const see = async (page: Page, screen: string) => {
  seen.push(await auditScreen(page, screen));
};

// ---------- locators and small helpers ----------

const button = (scope: Page | Locator, name: string) =>
  scope.getByRole('button', { name, exact: true });
const field = (scope: Page | Locator, name: string) => scope.getByLabel(name, { exact: true });
const h1 = (page: Page, name: string) => page.getByRole('heading', { level: 1, name, exact: true });
const h2 = (page: Page, name: string) => page.getByRole('heading', { level: 2, name, exact: true });
const dialogNamed = (page: Page, name: string) => page.getByRole('dialog', { name, exact: true });
const staffRow = (who: StaffAccount) => ds.getByRole('row').filter({ hasText: who.fullName });

async function openDashboard(page: Page): Promise<void> {
  await page
    .getByRole('navigation', { name: 'Sezioni' })
    .getByRole('link', { name: 'Dashboard', exact: true })
    .click();
  await expect(page).toHaveURL(/\/dashboard/);
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
}

// ---------- preparation ----------

test.beforeAll(async ({ browser }) => {
  test.setTimeout(600_000);
  ots = await FakeOts.start();
  backups = fs.mkdtempSync(path.join(e2eDir(), 'copie-accessibilita-'));
  server = await startServer(PORT, 'accessibility-data', backups, { env: ots.env });
  dsContext = await browser.newContext({ baseURL: server.baseURL });
  teacherContext = await browser.newContext({ baseURL: server.baseURL });
  ds = await dsContext.newPage();
  teacher = await teacherContext.newPage();

  await firstRun();
  await importStudents(ds, OLD, [ROSSI, BIANCHI, VERDI]);
  const code = await inviteFromList(TEACHER);
  await activate(code);
  await createInitiativeUntil(ds, SUSPENDED, 'ing-', EXPIRY);
  await button(ds, 'Sospendi').click();
  await confirmAction(ds, CONFIRM.suspend);
  await expect(button(ds, 'Riattiva')).toBeVisible();
  await createInitiativeUntil(ds, INITIATIVE, PREFIX, EXPIRY);
  await generateCredentials(ds, [ROSSI, BIANCHI].map(fullName));
  await deliverKeys();
  await enableTeacher(ds, INITIATIVE, TEACHER);

  // A consultation with a note, for the register.
  await findStudent(ds, ROSSI.lastName, fullName(ROSSI));
  const dialog = await openRetrieval(ds, INITIATIVE);
  await reasonSelect(dialog).selectOption({ label: 'Supporto didattico' });
  await field(dialog, 'Nota (facoltativa)').fill('Tagliando smarrito, nota di prova');
  await confirmRetrieval(ds, dialog, 200, DS);
  pseudonym = await readPseudonym(ds, PREFIX);
  await see(ds, 'scheda dello studente, pseudonimo recuperato');

  await openSection(ds, KEYS_PAGE);
  await button(ds, 'Fai un backup ora').click();
  await expect(
    ds.getByRole('status').filter({ hasText: 'Backup salvato e verificato.' }),
  ).toBeVisible();
  await see(ds, 'backup e chiavi, dopo un backup');
});

test.afterAll(async () => {
  await dsContext?.close();
  await teacherContext?.close();
  await server?.stop();
  await ots?.stop();
});

/** From an empty server to the dashboard, with the year OLD. */
async function firstRun(): Promise<void> {
  await ds.goto('/');
  await expect(h1(ds, 'Prima di iniziare')).toBeVisible();
  await see(ds, 'primo avvio, prima di iniziare');
  await field(ds, 'Ho letto e compreso').check();
  await button(ds, 'Avanti').click();

  await expect(h1(ds, 'La scuola')).toBeVisible();
  await see(ds, 'primo avvio, la scuola');
  await field(ds, 'Codice meccanografico').fill(SCHOOL.code);
  await field(ds, 'Denominazione').fill(SCHOOL.name);
  await button(ds, 'Avanti').click();

  await expect(h1(ds, 'Il tuo account')).toBeVisible();
  await field(ds, 'Cognome').fill(DS.lastName);
  await field(ds, 'Nome').fill(DS.firstName);
  await field(ds, 'Username').fill(DS.username);
  await field(ds, 'Password').fill('corta');
  await expect(ds.getByText('Troppo corta')).toBeVisible();
  await see(ds, 'primo avvio, account con password corta');
  await field(ds, 'Password').fill(DS.password);
  await expect(ds.getByText('Robusta')).toBeVisible();
  await see(ds, 'primo avvio, account con password robusta');
  await choosePassword(ds, DS.password);

  DS.setTotpSecret(await readTotpSecret(ds));
  await see(ds, 'primo avvio, secondo fattore');
  await field(ds, 'Codice a 6 cifre').fill(await DS.nextCode());
  await button(ds, 'Attiva').click();
  await expect(ds.getByText('Accedi per continuare')).toBeVisible();
  await see(ds, 'primo avvio, accedi per continuare');
  await button(ds, 'Accedi').click();
  await submitLoginAs(ds, DS);

  await expect(field(ds, 'Anno scolastico')).toBeVisible();
  await see(ds, 'primo avvio, anno del foglio di recupero');
  await field(ds, 'Anno scolastico').fill(OLD);
  await button(ds, 'Genera il foglio').click();
  await expect(field(ds, 'Codice di controllo del foglio')).toBeVisible({ timeout: 60_000 });
  sheet = await readSheetWords(ds);
  await see(ds, 'primo avvio, foglio di recupero');
  await verifyShownSheet(ds);
  await expect(h1(ds, 'Tutto pronto')).toBeVisible();
  await see(ds, 'primo avvio, tutto pronto');
  await ds.getByRole('link', { name: 'Vai alla dashboard', exact: true }).click();
  await expectShell(ds);
}

async function inviteFromList(who: StaffAccount): Promise<string> {
  await openSection(ds, 'Utenti');
  await button(ds, 'Invita un utente').click();
  const dialog = dialogNamed(ds, 'Invita un utente');
  await field(dialog, 'Cognome').fill(who.lastName);
  await field(dialog, 'Nome').fill(who.firstName);
  await dialog
    .getByRole('combobox', { name: 'Ruolo', exact: true })
    .selectOption({ label: 'Docente' });
  await button(dialog, 'Invita').click();
  return takeActivationCode(ds);
}

/** The teacher's page from the login to «Account attivato» and back. */
async function activate(code: string): Promise<void> {
  await teacher.goto('/');
  await expect(h1(teacher, 'Accedi')).toBeVisible();
  await see(teacher, 'accesso');
  await field(teacher, 'Username').fill('nessuno');
  await field(teacher, 'Password').fill('password sbagliata di prova');
  await field(teacher, 'Codice a 6 cifre').fill('000000');
  await button(teacher, 'Accedi').click();
  await expect(teacher.getByRole('alert')).toContainText('Credenziali non valide.');
  await see(teacher, 'accesso, credenziali non valide');
  await teacher.goto('/login-error?code=server_error');
  await expect(teacher.getByRole('heading', { level: 1 })).toBeVisible();
  await see(teacher, "errore durante l'accesso");

  await teacher.goto('/attiva');
  await expect(h1(teacher, 'Attiva il tuo account')).toBeVisible();
  await see(teacher, 'attivazione, codice');
  await field(teacher, 'Codice di attivazione').fill(code);
  await button(teacher, 'Avanti').click();
  await expect(h1(teacher, 'Il tuo account')).toBeVisible();
  await see(teacher, 'attivazione, account');
  await field(teacher, 'Username').fill(TEACHER.username);
  await choosePassword(teacher, TEACHER.password);
  TEACHER.setTotpSecret(await readTotpSecret(teacher));
  await see(teacher, 'attivazione, secondo fattore');
  await field(teacher, 'Codice a 6 cifre').fill(await TEACHER.nextCode());
  await button(teacher, 'Attiva').click();
  await expect(h1(teacher, 'Account attivato')).toBeVisible();
  await see(teacher, 'attivazione, account attivato');
}

/** The teacher logs in without the keys and gets them. */
async function deliverKeys(): Promise<void> {
  await teacher.goto('/');
  await submitLoginAs(teacher, TEACHER);
  await expect(h1(teacher, 'In attesa delle chiavi')).toBeVisible();
  await see(teacher, 'in attesa delle chiavi');

  await openSection(ds, 'Utenti');
  await see(ds, 'utenti, chiavi da consegnare');
  await button(staffRow(TEACHER), 'Consegna le chiavi').click();
  const dialog = dialogNamed(ds, `Consegna le chiavi a ${TEACHER.fullName}`);
  await dialog.getByRole('checkbox').check();
  await see(ds, 'dialogo «Consegna le chiavi»');
  await button(dialog, 'Consegna').click();
  await expect(dialog).toBeHidden();
  await expect(staffRow(TEACHER)).toContainText('Consegnato');
  await button(teacher, 'Controlla di nuovo').click();
  await expectShell(teacher);
}

// ---------- screens ----------

test('first run, login, activation and waiting for the keys', () => {
  for (const audit of seen) expectNoViolations(audit);
});

test('restore of a backup and recovery of the access', async ({ browser }) => {
  await restore(browser);

  const context = await browser.newContext({ baseURL: server!.baseURL });
  try {
    const page = await context.newPage();
    await page.goto('/');
    await page.getByRole('link', { name: 'Non riesci a entrare?', exact: true }).click();
    await expect(h1(page, 'Usa il foglio di recupero')).toBeVisible();
    const words = wordGroup(page, 'Chiave di recupero');
    await field(words, 'Parola 1').fill('xyzzy');
    await field(words, 'Parola 1').blur();
    await expect(field(words, 'Parola 1')).toHaveAttribute('aria-invalid', 'true');
    await expectAccessible(page, 'recupero, foglio con una parola sbagliata');
    await pasteWords(words, sheet.recoveryWords);
    await button(page, 'Avanti').click();
    await expect(h1(page, 'Che cosa devi fare?')).toBeVisible();
    await expectAccessible(page, 'recupero, scelta');
    await page.getByRole('radio', { name: /^\s*Subentrare come nuovo dirigente/ }).check();
    await expect(page.getByText(`Che cosa succede all'account di ${DS.fullName}`)).toBeVisible();
    await expectAccessible(page, 'recupero, subentro');
    await button(page, 'Avanti').click();
    await expect(h1(page, 'Il tuo account')).toBeVisible();
    await expectAccessible(page, 'recupero, account');
    await field(page, 'Cognome').fill(INVITED.lastName);
    await field(page, 'Nome').fill(INVITED.firstName);
    await field(page, 'Username').fill(INVITED.username);
    await choosePassword(page, INVITED.password);
    // Nothing changes until the last button, which is never pressed.
    await expect(h1(page, SECOND_FACTOR)).toBeVisible();
    await expectAccessible(page, 'recupero, secondo fattore del subentro');
  } finally {
    await context.close();
  }
});

/** The backup of the preparation on another, empty server. */
async function restore(browser: Browser): Promise<void> {
  const empty = await startServer(RESTORE_PORT, 'accessibility-restore');
  const context = await browser.newContext({ baseURL: empty.baseURL });
  try {
    const page = await context.newPage();
    await page.goto('/');
    await page.getByRole('link', { name: 'Ho già un backup da ripristinare', exact: true }).click();
    await expect(h1(page, 'Ripristina un backup')).toBeVisible();
    await expectAccessible(page, 'ripristino, file');
    const file = fs.readdirSync(backups).sort().at(-1)!;
    await field(page, 'File di backup').setInputFiles(path.join(backups, file));
    await button(page, 'Avanti').click();
    const words = wordGroup(page, `Chiave dei backup dell'anno ${OLD}`);
    await expect(words).toBeVisible();
    await expectAccessible(page, 'ripristino, chiave dei backup');
    await pasteWords(words, sheet.epochWords);
    await button(page, 'Ripristina').click();
    await expect(h1(page, 'Backup ripristinato')).toBeVisible({ timeout: 60_000 });
    await expectAccessible(page, 'ripristino, fatto');
  } finally {
    await context.close();
    await empty.stop();
  }
}

test('the pages of the principal: unlock, dashboard, students, lookup, staff, account', async () => {
  await ds.reload();
  await expect(h1(ds, 'Sblocca le chiavi')).toBeVisible();
  await field(ds, 'Password').fill('password sbagliata di prova');
  await button(ds, 'Sblocca').click();
  await expect(ds.getByRole('alert')).toContainText('Password errata');
  await expectAccessible(ds, 'sblocco, password errata');
  await unlock(ds, DS.password);
  await expectShell(ds);

  await openDashboard(ds);
  await expectAccessible(ds, 'dashboard');

  await openSection(ds, 'Studenti e classi');
  // The filter of the preparation may still be there.
  await field(ds, 'Cognome').fill('');
  await expect(ds.getByRole('link', { name: fullName(VERDI), exact: true })).toBeVisible();
  await expectAccessible(ds, 'studenti');
  await button(ds, "Altre opzioni per l'importazione").click();
  await expect(ds.getByRole('link', { name: 'Scarica il modello Excel' })).toBeVisible();
  await expectAccessible(ds, 'studenti, opzioni di importazione');
  await ds.keyboard.press('Escape');
  await findStudent(ds, ROSSI.lastName, fullName(ROSSI));
  await expectAccessible(ds, 'scheda dello studente');

  await openSection(ds, LOOKUP_PAGE);
  await expectAccessible(ds, 'ricerca');
  await ds.getByRole('textbox', { name: 'Nome utente IA', exact: true }).fill(pseudonym);
  await button(ds, 'Cerca').click();
  await expect(ds.getByText('Scegli una causale')).toBeVisible();
  await expectAccessible(ds, 'ricerca, senza causale');
  await fillPseudonymLookup(ds, pseudonym);
  await search(ds, 200, DS);
  await expect(resultRegion(ds)).toContainText(fullName(ROSSI));
  await expectAccessible(ds, 'ricerca, risultato');
  await fillPseudonymLookup(ds, `${PREFIX}01234-56789-ABCDE-FGHJK-MNPQRS`);
  await search(ds, 404, DS);
  await expect(ds.getByText(NO_MATCH)).toBeVisible();
  await expectAccessible(ds, 'ricerca, nessuna corrispondenza');

  await inviteFromList(INVITED);
  await expect(staffRow(INVITED)).toContainText('Invitato');
  await expectAccessible(ds, 'utenti');
  await openCard(ds, TEACHER.fullName);
  await expect(ds.getByRole('link', { name: INITIATIVE, exact: true })).toBeVisible();
  await expectAccessible(ds, "scheda dell'utente");

  await openAccount(ds, DS);
  await expectAccessible(ds, 'il tuo account');
  await field(ds, 'Password attuale').fill(DS.password);
  await field(ds, 'Nuova password').fill('corta');
  await field(ds, 'Ripeti la nuova password').fill('corta');
  await field(ds, 'Codice a 6 cifre').fill('000000');
  await button(ds, 'Cambia la password').click();
  await expect(ds.getByRole('alert').first()).toBeVisible();
  await expectAccessible(ds, 'il tuo account, con un errore');
});

test('the pages of the principal: initiatives', async () => {
  await openSection(ds, 'Iniziative IA');
  await expect(ds.getByRole('link', { name: INITIATIVE, exact: true })).toBeVisible();
  await expectAccessible(ds, 'iniziative');

  await button(ds, 'Nuova iniziativa').click();
  await expect(h1(ds, 'Nuova iniziativa')).toBeVisible();
  await expectAccessible(ds, 'nuova iniziativa');
  await button(ds, 'Crea iniziativa').click();
  await expect(field(ds, 'Nome')).toHaveAttribute('aria-invalid', 'true');
  await expectAccessible(ds, 'nuova iniziativa, campi mancanti');

  await openInitiative(ds, SUSPENDED);
  await expectAccessible(ds, 'iniziativa sospesa');
  await openInitiative(ds, INITIATIVE);
  for (const tab of INITIATIVE_TABS) {
    await openTab(ds, tab);
    await expectAccessible(ds, `iniziativa, scheda «${tab}»`);
  }
  await action(ds, 'Modifica').click();
  await expect(h1(ds, 'Modifica iniziativa')).toBeVisible();
  await expectAccessible(ds, 'modifica iniziativa');

  await openInitiative(ds, INITIATIVE);
  await credentialRow(ds, fullName(ROSSI)).getByRole('checkbox').check();
  await button(ds, 'Stampa tagliandi (1)').click();
  await confirmAction(ds, CONFIRM.print(1));
  await stepUpIfAsked(ds, h2(ds, 'Tagliandi da consegnare').waitFor({ timeout: 120_000 }), DS);
  await expectAccessible(ds, 'tagliandi da consegnare');
  await button(ds, 'Chiudi').click();
});

test('the pages of the principal: register, year, backups', async () => {
  let panel = await openRegister(ds, 'Consultazioni');
  await expect(consultationRows(panel).first()).toBeVisible();
  await button(panel, 'Leggi la nota').first().click();
  await stepUpIfAsked(ds, panel.getByText('nota di prova').waitFor({ timeout: 120_000 }), DS);
  await expectAccessible(ds, 'registro, consultazioni');

  panel = await openRegister(ds, 'Operazioni');
  await selectOptionMatching(filterSelect(panel, 'Anno scolastico'), /^Tutti/);
  await button(panel, 'Mostra').first().click();
  await stepUpIfAsked(
    ds,
    panel
      .getByText(/^(Prima|Dopo)\b/)
      .first()
      .waitFor({ timeout: 120_000 }),
    DS,
  );
  await expectAccessible(ds, 'registro, operazioni');

  // Off and on again: the job runs at once, and an anchor waits in the queue.
  panel = await openRegister(ds, 'Integrità');
  ots.calendarUp = false;
  await anchoringSwitch(panel).click();
  await confirmAction(ds, DISABLE_ANCHORING);
  await expect(anchoringSwitch(panel)).not.toBeChecked();
  await anchoringSwitch(panel).click();
  await expect(anchoringSwitch(panel)).toBeChecked();
  await expect(async () => {
    panel = await openRegister(ds, 'Integrità');
    await expect(panel.getByText(ANCHORING_FAILED)).toBeVisible({ timeout: 2_000 });
  }).toPass({ timeout: 60_000 });
  await button(panel, 'Verifica adesso').click();
  await expect(
    panel.getByRole('status').filter({ hasText: 'Nessuna alterazione rilevata.' }),
  ).toBeVisible();
  const report = ds.waitForEvent('download', { timeout: 120_000 });
  await button(panel, 'Scarica il report PDF').click();
  await stepUpIfAsked(ds, report, DS);
  await expect(h2(ds, 'Report di integrità')).toBeVisible();
  await expectAccessible(ds, 'registro, integrità');

  await openSection(ds, YEAR_PAGE);
  await expect(openYearRow(ds, OLD)).toHaveCount(1);
  await expectAccessible(ds, 'anno scolastico');
  await managementOption(ds, 'partner').check();
  await saveButton(ds).click();
  await expect(ds.getByText('Campo obbligatorio.', { exact: true })).toHaveCount(5);
  await expectAccessible(ds, 'anno scolastico, partner tecnologico con errori');
  await openSection(ds, KEYS_PAGE);
  await expect(keyRow(ds, REGISTRY_KEY)).toBeVisible();
  await expectAccessible(ds, 'backup e chiavi');
});

test('the pages of a teacher', async () => {
  // The grant arrives with a reload.
  await teacher.reload();
  await unlock(teacher, TEACHER.password);
  await expectShell(teacher);
  await openDashboard(teacher);
  await expectAccessible(teacher, 'docente: dashboard');
  await openSection(teacher, 'Studenti e classi');
  await expect(teacher.getByRole('link', { name: fullName(ROSSI), exact: true })).toBeVisible();
  await expectAccessible(teacher, 'docente: studenti');
  await openInitiative(teacher, INITIATIVE);
  await expect(credentialRow(teacher, fullName(ROSSI))).toBeVisible();
  await expectAccessible(teacher, 'docente: iniziativa');
  await openAccount(teacher, TEACHER);
  await expectAccessible(teacher, 'docente: il tuo account');
});

// ---------- dialogs ----------

/** Opens a dialog, checks it with axe and closes it with Esc. */
async function checkDialog(opener: Locator, dialog: Locator, name: string): Promise<void> {
  await opener.click();
  await expect(dialog).toBeVisible();
  await expectAccessible(ds, `dialogo «${name}»`);
  await ds.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
}

/** «Leggi la nota», for which the first answer asks for the step-up. */
async function askForStepUp(): Promise<{ opener: Locator; dialog: Locator }> {
  const isAuditKey = (url: URL) => /^\/api\/v1\/school-years\/[^/]+\/audit-key$/.test(url.pathname);
  const panel = await openRegister(ds, 'Consultazioni');
  await ds.route(
    isAuditKey,
    (route) =>
      route.fulfill({
        status: 401,
        json: { error: { code: 'step_up_required', message: 'step-up required' } },
      }),
    { times: 1 },
  );
  const opener = button(panel, 'Leggi la nota').first();
  await opener.click();
  const dialog = dialogNamed(ds, 'Conferma la tua identità');
  await expect(dialog).toBeVisible();
  return { opener, dialog };
}

test('dialogs: confirmations, with fields, step-up', async () => {
  await openSection(ds, 'Studenti e classi');
  await button(ds, 'Aggiungi studente').click();
  const student = dialogNamed(ds, 'Nuovo studente');
  await button(student, 'Nuova classe').click();
  await button(student, 'Salva').click();
  await expect(student.getByText(/Inserisci almeno uno tra cognome/)).toBeVisible();
  await expectAccessible(ds, 'dialogo «Nuovo studente», con un errore');
  await button(student, 'Annulla').click();
  await expect(student).toBeHidden();
  for (const [opener, title] of [
    ['Importa da Excel', 'Importa studenti da Excel'],
    ['Pulisci gli studenti', 'Pulisci gli studenti'],
  ] as const) {
    await checkDialog(button(ds, opener), dialogNamed(ds, title), title);
  }

  await findStudent(ds, ROSSI.lastName, fullName(ROSSI));
  const retrieval = dialogNamed(ds, 'Recupera pseudonimo');
  await checkDialog(button(ds, 'Recupera pseudonimo'), retrieval, 'Recupera pseudonimo');

  await openInitiative(ds, INITIATIVE);
  await button(ds, 'Sospendi').click();
  await expectConfirmation(ds, CONFIRM.suspend);
  await expectAccessible(ds, 'dialogo di conferma «Sospendi»');
  await ds.keyboard.press('Escape');
  const row = credentialRow(ds, fullName(ROSSI));
  await checkDialog(
    button(row, 'Revoca'),
    dialogNamed(ds, 'Revoca la credenziale'),
    'Revoca la credenziale',
  );
  await checkDialog(
    button(ds, 'Esporta CSV per la piattaforma'),
    dialogNamed(ds, 'Esporta le utenze'),
    'Esporta le utenze',
  );
  await openTab(ds, 'Docenti');
  for (const name of ['Abilita un docente', 'Modifica periodo']) {
    await checkDialog(button(ds, name), dialogNamed(ds, name), name);
  }

  const panel = await openRegister(ds, 'Consultazioni');
  await button(panel, 'Scarica il PDF').click();
  const download = dialogNamed(ds, 'Scarica il registro in PDF');
  await download.getByRole('checkbox').check();
  await expectAccessible(ds, 'dialogo «Scarica il registro in PDF»');
  await button(download, 'Annulla').click();
  await expect(download).toBeHidden();

  const { dialog: identity } = await askForStepUp();
  await expectAccessible(ds, 'dialogo «Conferma la tua identità»');
  await ds.keyboard.press('Escape');
  await expect(identity).toBeHidden();

  await openSection(ds, 'Utenti');
  await button(ds, 'Invita un utente').click();
  const invite = dialogNamed(ds, 'Invita un utente');
  await expectAccessible(ds, 'dialogo «Invita un utente»');
  await field(invite, 'Cognome').fill(INVITED.lastName);
  await field(invite, 'Nome').fill(INVITED.firstName);
  await button(invite, 'Invita').click();
  const code = dialogNamed(ds, 'Codice di attivazione');
  await expect(code).toBeVisible();
  await expectAccessible(ds, 'dialogo «Codice di attivazione»');
  await button(code, 'Chiudi').click();

  await openSection(ds, KEYS_PAGE);
  const { dialog: key } = await openKeyChange(ds, REGISTRY_KEY, DS);
  await expectAccessible(ds, 'dialogo «Cambia la chiave»');
  await button(key, 'Annulla').click();
  await expect(key).toBeHidden();
});

// ---------- focus ----------

test('after Esc the focus goes back to the control that opened the dialog', async () => {
  const esc = async (opener: Locator, dialog: Locator, name: string) => {
    await opener.click();
    await expect(dialog).toBeVisible();
    await ds.keyboard.press('Escape');
    await expect(dialog).toBeHidden();
    await expectFocusOn(opener, `after Esc in «${name}»`);
  };
  await openSection(ds, 'Studenti e classi');
  await esc(button(ds, 'Aggiungi studente'), dialogNamed(ds, 'Nuovo studente'), 'Nuovo studente');
  await openSection(ds, 'Utenti');
  await esc(
    button(ds, 'Invita un utente'),
    dialogNamed(ds, 'Invita un utente'),
    'Invita un utente',
  );
  await openInitiative(ds, INITIATIVE);
  await esc(button(ds, 'Sospendi'), dialogNamed(ds, CONFIRM.suspend.title), CONFIRM.suspend.title);
  const { opener, dialog } = await askForStepUp();
  await ds.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await expectFocusOn(opener, 'after Esc in «Conferma la tua identità»');
});

test('after a button of the dialog the focus goes back to the control that opened it', async () => {
  const cancel = async (opener: Locator, dialog: Locator, name: string) => {
    await opener.click();
    await expect(dialog).toBeVisible();
    await button(dialog, 'Annulla').click();
    await expect(dialog).toBeHidden();
    await expectFocusOn(opener, `after «Annulla» in «${name}»`);
  };
  await openSection(ds, 'Studenti e classi');
  await cancel(
    button(ds, 'Pulisci gli studenti'),
    dialogNamed(ds, 'Pulisci gli studenti'),
    'Pulisci gli studenti',
  );
  await findStudent(ds, ROSSI.lastName, fullName(ROSSI));
  await cancel(
    button(ds, 'Recupera pseudonimo'),
    dialogNamed(ds, 'Recupera pseudonimo'),
    'Recupera pseudonimo',
  );
  await openInitiative(ds, INITIATIVE);
  await cancel(
    button(credentialRow(ds, fullName(BIANCHI)), 'Revoca'),
    dialogNamed(ds, 'Revoca la credenziale'),
    'Revoca la credenziale',
  );
  const panel = await openRegister(ds, 'Consultazioni');
  await cancel(
    button(panel, 'Scarica il PDF'),
    dialogNamed(ds, 'Scarica il registro in PDF'),
    'Scarica il registro in PDF',
  );

  // Not only «Annulla»: here the dialog saves and the control is still there.
  await findStudent(ds, BIANCHI.lastName, fullName(BIANCHI));
  await button(ds, 'Modifica').click();
  const edit = dialogNamed(ds, 'Modifica studente');
  await field(edit, 'Mail').fill('luca.bianchi@example.org');
  await button(edit, 'Salva').click();
  await expect(edit).toBeHidden();
  await expectFocusOn(button(ds, 'Modifica'), 'after «Salva» in «Modifica studente»');
});

test('when that control is gone or disabled the focus goes to the title of the page', async () => {
  // A revoked account has no actions left.
  await inviteFromList(REVOKED);
  await button(staffRow(REVOKED), 'Revoca').click();
  const account = dialogNamed(ds, "Revoca l'account");
  await field(account, 'Motivo della revoca').fill('Invito di prova.');
  await button(account, 'Revoca').click();
  await stepUpIfAsked(ds, account.waitFor({ state: 'hidden', timeout: 120_000 }), DS);
  await expect(button(staffRow(REVOKED), 'Revoca')).toHaveCount(0);
  await expectFocusOn(h1(ds, 'Utenti'), 'after «Revoca» of an account');

  // Nobody selected can receive a credential any more: the button is disabled.
  await openInitiative(ds, INITIATIVE);
  const generate = ds.getByRole('button', { name: /^Genera credenziali \(\d+\)$/ });
  await generateCredentials(ds, [fullName(VERDI)]);
  await expect(generate).toBeDisabled();
  await expectFocusOn(h1(ds, INITIATIVE), 'after «Genera credenziali»');

  // The row has no active credential, so no «Revoca».
  const row = credentialRow(ds, fullName(BIANCHI));
  await button(row, 'Revoca').click();
  const credential = dialogNamed(ds, 'Revoca la credenziale');
  await field(credential, 'Motivo della revoca').fill('Prova di revoca.');
  await button(credential, 'Revoca').click();
  await stepUpIfAsked(ds, credential.waitFor({ state: 'hidden', timeout: 120_000 }), DS);
  await expect(button(row, 'Revoca')).toHaveCount(0);
  await expectFocusOn(h1(ds, INITIATIVE), 'after «Revoca» of a credential');
});

// ---------- closing of the year: last, it destroys the data ----------

test('opening a year and closing the previous one', async () => {
  await openSection(ds, YEAR_PAGE);
  await showNewYearSheet(ds, CURRENT);
  await expectAccessible(ds, 'anno scolastico, foglio di recupero');
  const away = ds
    .getByRole('navigation', { name: 'Sezioni' })
    .getByRole('link', { name: 'Dashboard', exact: true });
  await away.click();
  const question = await expectLeaveQuestion(ds);
  await expectAccessible(ds, 'dialogo «Il foglio non è ancora verificato»');
  await ds.keyboard.press('Escape');
  await expect(question).toBeHidden();
  await expectFocusOn(away, 'after Esc in «Il foglio non è ancora verificato»');
  await verifyShownSheet(ds);
  await expect(openYearRow(ds, CURRENT)).toHaveCount(1);

  await action(openYearRow(ds, OLD), `Chiudi l'anno ${OLD}`).click();
  await expect(h2(ds, 'Che cosa viene distrutto')).toBeVisible();
  await expectAccessible(ds, "chiusura dell'anno, che cosa viene distrutto");
  await button(ds, 'Avanti').click();
  await expect(h2(ds, "Iniziative oltre la fine dell'anno")).toBeVisible();
  for (const name of [INITIATIVE, SUSPENDED]) {
    const group = ds.getByRole('group', { name, exact: true });
    await group.getByRole('radio', { name: /^\s*Chiudi in anticipo/ }).check();
    await field(group, 'Motivazione').fill('Il progetto è concluso.');
  }
  await expectAccessible(ds, "chiusura dell'anno, iniziative");
  await button(ds, 'Avanti').click();
  await stepUpIfAsked(ds, h2(ds, 'Conferma').waitFor({ timeout: 120_000 }), DS);
  await expectAccessible(ds, "chiusura dell'anno, conferma");
  await field(ds, `Scrivi ${OLD} per confermare`).fill(OLD);
  const closed = answerTo(ds, 'POST', /^\/api\/v1\/school-years\/[^/]+\/close$/);
  await button(ds, "Chiudi l'anno e distruggi le chiavi").click();
  expect((await stepUpIfAsked(ds, closed, DS)).status()).toBe(200);
  await expect(h1(ds, `Anno ${OLD} chiuso`)).toBeVisible();
  await expectAccessible(ds, "chiusura dell'anno, fatta");

  await openSection(ds, YEAR_PAGE);
  await expect(button(ds, 'Ho distrutto il foglio')).toBeVisible();
  await expectAccessible(ds, 'anno scolastico, con un anno chiuso');
  await button(ds, 'Ho distrutto il foglio').click();
  const destroyed = await confirmAction(ds, CONFIRM.sheetDestroyed(OLD));
  await expect(destroyed).toBeHidden();
  await expect(button(ds, 'Ho distrutto il foglio')).toHaveCount(0);
  await expectFocusOn(h1(ds, YEAR_PAGE), 'after «Ho distrutto il foglio»');
});
