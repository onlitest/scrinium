import { expect, test, type BrowserContext, type Locator, type Page } from '@playwright/test';
import { PRINCIPAL, SCHOOL, expectShell } from './helpers/app';
import { verifyShownSheet } from './helpers/compliance';
import { KEYS_PAGE } from './helpers/keys';
import { sheetCode } from './helpers/leave';
import { watchOutside } from './helpers/outside';
import { SECOND_FACTOR, readTotpSecret } from './helpers/recovery';
import { startServer, type ServerProcess } from './helpers/server';
import {
  LOOKUP_PAGE,
  StaffAccount,
  choosePassword,
  createInitiative,
  openInitiative,
  openSection,
  submitLoginAs,
} from './helpers/teachers';
import { YEAR_PAGE, action } from './helpers/years';

/**
 * Links to the guides on the site, beside the title of the main pages —
 * docs/specs/informazioni.md §2.4 and §3. «Guide all'uso» is in 17-about.
 * A server of its own: this file needs no other. The links are never clicked,
 * and a request outside the origin is recorded and stopped.
 */
test.describe.configure({ mode: 'serial' });

const PORT = 18797;
const GUIDES = {
  'primo-anno': 'Primo anno',
  'docenti-e-abilitazioni': 'Docenti e abilitazioni',
  'studenti-e-classi': 'Studenti e classi',
  'iniziativa-ia': "Gestire un'iniziativa IA",
  'altra-piattaforma': 'Altra piattaforma di IA',
  'google-workspace': 'Google Workspace',
  'consultare-la-tabella': 'Consultare la tabella',
  'backup-e-recupero': 'Backup e recupero',
  'chiudere-l-anno': "Chiudere l'anno",
} as const;
type Guide = keyof typeof GUIDES;

const PLAIN = 'Tutor di scienze';
const GOOGLE = 'Laboratorio di scrittura';
const DS = new StaffAccount(
  PRINCIPAL.lastName,
  PRINCIPAL.firstName,
  PRINCIPAL.username,
  PRINCIPAL.password,
);

let server: ServerProcess | undefined;
let context: BrowserContext;
let page: Page;
const outside: string[] = [];

test.beforeAll(async ({ browser }) => {
  server = await startServer(PORT, 'guides-data');
  context = await browser.newContext({ baseURL: server.baseURL });
  await watchOutside(context, server.baseURL, outside);
  page = await context.newPage();
});

test.afterAll(async () => {
  await context?.close();
  await server?.stop();
});

// ---------- small helpers ----------

const button = (name: string) => page.getByRole('button', { name, exact: true });
const field = (name: string) => page.getByLabel(name, { exact: true });
const h1 = (name: string) => page.getByRole('heading', { level: 1, name, exact: true });
const guideLinks = (): Locator => page.getByRole('link', { name: /^Guida\b/ });

/** The page has exactly these guides: names, fixed addresses, never printed. */
async function expectGuides(...guides: Guide[]): Promise<void> {
  await expect(guideLinks()).toHaveCount(guides.length);
  for (const guide of guides) {
    const link = page.getByRole('link', { name: `Guida: ${GUIDES[guide]}`, exact: true });
    await expect(link).toBeVisible();
    await expect(link).toContainText('?');
    // Exact: no query, no fragment, nothing taken from the app.
    await expect(link).toHaveAttribute('href', `https://scrinium.onlitest.it/docs/guide/${guide}/`);
    await expect(link).toHaveAttribute('target', '_blank');
    await expect(link).toHaveAttribute('rel', 'noopener noreferrer');
  }
  await page.emulateMedia({ media: 'print' });
  try {
    // By element: a link that is not shown has no role.
    const all = page.locator('a[href*="scrinium.onlitest.it"]');
    await expect(all).toHaveCount(guides.length);
    for (const link of await all.all()) await expect(link).toBeHidden();
  } finally {
    await page.emulateMedia({ media: null });
  }
}

// ---------- first run ----------

test('every step of the first run has the guide of the first year', async () => {
  await page.goto('/');
  await expect(h1('Prima di iniziare')).toBeVisible();
  await expectGuides('primo-anno');
  await field('Ho letto e compreso').check();
  await button('Avanti').click();

  await expect(h1('La scuola')).toBeVisible();
  await expectGuides('primo-anno');
  await field('Codice meccanografico').fill(SCHOOL.code);
  await field('Denominazione').fill(SCHOOL.name);
  await button('Avanti').click();

  await expect(h1('Il tuo account')).toBeVisible();
  await expectGuides('primo-anno');
  await field('Cognome').fill(DS.lastName);
  await field('Nome').fill(DS.firstName);
  await field('Username').fill(DS.username);
  await choosePassword(page, DS.password);

  await expect(h1(SECOND_FACTOR)).toBeVisible();
  await expectGuides('primo-anno');
  DS.setTotpSecret(await readTotpSecret(page));
  await field('Codice a 6 cifre').fill(await DS.nextCode());
  await button('Attiva').click();
  await button('Accedi').click();
  await submitLoginAs(page, DS);

  await expect(field('Anno scolastico')).toBeVisible();
  await expectGuides('primo-anno');
  await button('Genera il foglio').click();
  await expect(sheetCode(page)).toBeVisible({ timeout: 60_000 });
  await expectGuides('primo-anno');
  await verifyShownSheet(page);

  await expect(h1('Tutto pronto')).toBeVisible();
  await expectGuides('primo-anno');
  await page.getByRole('link', { name: 'Vai alla dashboard', exact: true }).click();
  await expectShell(page);
});

// ---------- pages ----------

test('the main pages have their guide', async () => {
  for (const [section, guide] of [
    ['Utenti', 'docenti-e-abilitazioni'],
    ['Studenti e classi', 'studenti-e-classi'],
    ['Iniziative IA', 'iniziativa-ia'],
    [LOOKUP_PAGE, 'consultare-la-tabella'],
    [KEYS_PAGE, 'backup-e-recupero'],
    [YEAR_PAGE, 'chiudere-l-anno'],
  ] as const) {
    await openSection(page, section);
    await test.step(section, () => expectGuides(guide));
  }
});

test('an initiative without a template: form, detail and edit', async () => {
  await openSection(page, 'Iniziative IA');
  await button('Nuova iniziativa').click();
  await expect(h1('Nuova iniziativa')).toBeVisible();
  await expectGuides('altra-piattaforma');

  await createInitiative(page, PLAIN, 'tut-');
  await expectGuides('iniziativa-ia');
  await action(page, 'Modifica').click();
  await expect(h1('Modifica iniziativa')).toBeVisible();
  await expectGuides('altra-piattaforma');
});

test('an initiative from the Google template: its guide, and both in the detail', async () => {
  await openSection(page, 'Iniziative IA');
  await button('Scegli la piattaforma').click();
  await page.getByRole('link', { name: /^Google Workspace/ }).click();
  await expect(h1('Nuova iniziativa con Google Workspace')).toBeVisible();
  await expectGuides('google-workspace');

  await field('Nome').fill(GOOGLE);
  await field('Finalità').fill('Esercizi guidati di prova.');
  await field('Coorti').fill('Classi coinvolte nella prova.');
  await field('Dominio degli account').fill('ia.scuola.example');
  await field('Unità organizzativa').fill('/IA/Studenti');
  await button('Crea iniziativa').click();
  await expect(h1(GOOGLE)).toBeVisible();
  await expectGuides('iniziativa-ia', 'google-workspace');

  await action(page, 'Modifica').click();
  await expect(field('Unità organizzativa')).toHaveValue('/IA/Studenti');
  await expectGuides('google-workspace');

  // The links of one initiative do not stay on the next one.
  await openInitiative(page, PLAIN);
  await expectGuides('iniziativa-ia');
});

// ---------- network ----------

test('no page has asked anything outside the origin', () => {
  expect(outside).toEqual([]);
});
