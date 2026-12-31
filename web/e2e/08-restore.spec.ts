import { expect, test, type Page } from '@playwright/test';
import * as fs from 'node:fs';
import {
  PRINCIPAL,
  SCHOOL,
  currentSchoolYearLabel,
  expectShell,
  readState,
  requireTotpSecret,
  submitLogin,
} from './helpers/app';
import { backupPath, latestBackup } from './helpers/backups';
import { findStudent } from './helpers/cards';
import type { StepUpIdentity } from './helpers/initiatives';
import { expectWordChecks, pasteWords, requireSheetWords, wordGroup } from './helpers/recovery';
import { startServer, type ServerProcess } from './helpers/server';
import {
  LOOKUP_PAGE,
  fillPseudonymLookup,
  openSection,
  readPseudonym,
  resultRegion,
  retrievePseudonym,
  search,
} from './helpers/teachers';
import { freshTotp } from './helpers/totp';

/**
 * Restore on a new installation (US-33) — docs/specs/fetta-4.md §4, §8.2.
 * A second server with an empty data directory receives the last backup of
 * 07-backup-keys. The shared server is not touched, so 09 finds it as it was.
 */
test.describe.configure({ mode: 'serial' });

const PORT = 18766;
const YEAR = currentSchoolYearLabel();
/** Rossi Maria has an active credential here; 07 changed its key. */
const INITIATIVE = 'Tutor di scienze';
const PREFIX = 'tut-';
const INVALID_FILE = 'Il file non è un backup valido o è danneggiato.';
const WRONG_KEY = 'La chiave dei backup non è quella di questo file.';

/**
 * The principal on the restored server, which remembers the TOTP windows used
 * up to the backup and then its own. They are counted here and not in the shared
 * state: they stay available for the shared server.
 */
let lastStep: number | undefined;
const restoredPrincipal: StepUpIdentity = {
  password: PRINCIPAL.password,
  async nextCode() {
    const { code, step } = await freshTotp(
      requireTotpSecret(),
      lastStep ?? readState().lastTotpStep,
    );
    lastStep = step;
    return code;
  },
};

let server: ServerProcess | undefined;
let page: Page;

test.beforeAll(async ({ browser }) => {
  server = await startServer(PORT, 'restore-data');
  page = await browser.newPage({ baseURL: server.baseURL });
});

test.afterAll(async () => {
  await page?.close();
  await server?.stop();
});

const h1 = (name: string) => page.getByRole('heading', { level: 1, name, exact: true });
const button = (name: string) => page.getByRole('button', { name, exact: true });
const epochGroup = () => wordGroup(page, `Chiave dei backup dell'anno ${YEAR}`);

/** «GG/MM/AAAA, HH:MM» in Europe/Rome. */
function itDateTime(iso: string): string {
  const parts = new Intl.DateTimeFormat('it-IT', {
    timeZone: 'Europe/Rome',
    day: '2-digit',
    month: '2-digit',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  }).formatToParts(new Date(iso));
  const get = (type: string) => parts.find((p) => p.type === type)!.value;
  return `${get('day')}/${get('month')}/${get('year')}, ${get('hour')}:${get('minute')}`;
}

test('a damaged file is refused, a good one is recognised', async () => {
  await page.goto('/');
  await expect(page).toHaveURL(/\/primo-avvio/);
  await page.getByRole('link', { name: 'Ho già un backup da ripristinare', exact: true }).click();
  await expect(page).toHaveURL(/\/ripristino/);
  await expect(h1('Ripristina un backup')).toBeVisible();

  const { name, header, dbOffset } = latestBackup();
  const damaged = fs.readFileSync(backupPath(name));
  damaged[dbOffset + Math.floor(header.db_size / 2)] ^= 0xff;
  const file = page.getByLabel('File di backup', { exact: true });
  await file.setInputFiles({ name, mimeType: 'application/octet-stream', buffer: damaged });
  await button('Avanti').click();
  await expect(page.getByText(INVALID_FILE)).toBeVisible();
  await expect(epochGroup()).toHaveCount(0);

  await file.setInputFiles(backupPath(name));
  await button('Avanti').click();
  await expect(
    page.getByText(`Backup del ${itDateTime(header.created_at)} · ${SCHOOL.name}`),
  ).toBeVisible();
  await expect(page.getByText(INVALID_FILE)).toHaveCount(0);
  await expect(epochGroup()).toBeVisible();
});

test('wrong words first, then the epoch words restore the backup', async () => {
  const { recoveryWords, epochWords } = requireSheetWords();
  const group = epochGroup();
  await expectWordChecks(page, group);

  // The other list of the sheet: valid words, wrong key. It can be tried again.
  await pasteWords(group, recoveryWords);
  await button('Ripristina').click();
  await expect(page.getByText(WRONG_KEY)).toBeVisible();
  await expect(h1('Backup ripristinato')).toHaveCount(0);

  await pasteWords(group, epochWords);
  await button('Ripristina').click();
  await expect(h1('Backup ripristinato')).toBeVisible({ timeout: 60_000 });
  await expect(
    page.getByText('Entra con lo username, la password e il codice di sempre.'),
  ).toBeVisible();
  await expect(page.getByText('Scegli di nuovo la cartella dei backup.')).toBeVisible();
});

test('the usual credentials open the restored data', async () => {
  await button('Accedi').click();
  await submitLogin(page, { totpCode: await restoredPrincipal.nextCode() });
  await expectShell(page);

  await openSection(page, 'Studenti e classi');
  await expect(
    page.getByRole('heading', { level: 2, name: 'Tutti gli studenti · 127', exact: true }),
  ).toBeVisible();
  await expect(page.getByRole('link', { name: 'Bianchi Luca', exact: true })).toBeVisible();
  await openSection(page, 'Iniziative IA');
  await expect(page.getByRole('link', { name: 'Tutor di scienze', exact: true })).toBeVisible();

  // The folder is not part of the backup.
  await page
    .getByRole('navigation', { name: 'Sezioni' })
    .getByRole('link', { name: 'Dashboard', exact: true })
    .click();
  await expect(page.getByText('Nessun backup negli ultimi 7 giorni')).toBeVisible();
  await openSection(page, 'Backup e chiavi');
  await expect(page.locator('body')).toContainText('Nessuna cartella scelta');
  await expect(page.locator('body')).toContainText(/Ultimo backup\s*:?\s*Mai/);
});

test('the pseudonyms open with the keys changed before the backup (US-11, US-33)', async () => {
  const { pseudonymBeforeRotation: pseudonym } = readState();
  expect(pseudonym, 'saved by 07-backup-keys').toBeTruthy();

  await findStudent(page, 'Rossi', 'Rossi Maria');
  await retrievePseudonym(page, INITIATIVE, 200, restoredPrincipal);
  expect(await readPseudonym(page, PREFIX)).toBe(pseudonym);

  await openSection(page, LOOKUP_PAGE);
  await fillPseudonymLookup(page, pseudonym!);
  await search(page, 200, restoredPrincipal);
  await expect(resultRegion(page)).toContainText('Rossi Maria');
  await expect(resultRegion(page)).toContainText(INITIATIVE);
});

test('a configured school cannot be restored over', async ({ page: fresh }) => {
  // The shared server, without a session: /dashboard leads to the login.
  await fresh.goto('/ripristino');
  await expect(fresh).toHaveURL(/\/login\?auth_request=/);
  await expect(fresh.getByRole('heading', { name: 'Ripristina un backup' })).toHaveCount(0);
});
