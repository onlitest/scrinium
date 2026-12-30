import { expect, type Locator, type Page, type Response } from '@playwright/test';
import { createHash } from 'node:crypto';
import { cardRow } from './cards';
import { CONFIRM, confirmAction } from './confirmations';
import { pseudonymRe, stepUpIfAsked, type StepUpIdentity } from './initiatives';
import { readTotpSecret } from './recovery';
import { freshTotp } from './totp';

/** Helpers for slice 3 (docs/specs/fetta-3.md): teachers, grants and lookup. */

/** A staff account other than the principal, with its own TOTP secret and used windows. */
export class StaffAccount implements StepUpIdentity {
  private totpSecret?: string;
  private lastStep?: number;

  constructor(
    readonly lastName: string,
    readonly firstName: string,
    readonly username: string,
    readonly password: string,
  ) {}

  /** «Cognome Nome», as shown in tables and dialogs. */
  get fullName(): string {
    return `${this.lastName} ${this.firstName}`;
  }

  setTotpSecret(secret: string): void {
    this.totpSecret = secret;
    this.lastStep = undefined;
  }

  /** A code from a window this account has not used yet (waits up to 30 s). */
  async nextCode(): Promise<string> {
    if (!this.totpSecret) throw new Error(`${this.username} has no TOTP secret yet`);
    const { code, step } = await freshTotp(this.totpSecret, this.lastStep);
    this.lastStep = step;
    return code;
  }
}

/** Fills and submits the login page for a staff account. */
export async function submitLoginAs(page: Page, who: StaffAccount): Promise<void> {
  await expect(page).toHaveURL(/\/login\?auth_request=/);
  await page.getByLabel('Username', { exact: true }).fill(who.username);
  await page.getByLabel('Password', { exact: true }).fill(who.password);
  await page.getByLabel('Codice a 6 cifre', { exact: true }).fill(await who.nextCode());
  await page.getByRole('button', { name: 'Accedi', exact: true }).click();
}

const CROCKFORD = '0123456789ABCDEFGHJKMNPQRSTVWXYZ';

/** Independent implementation of §5.1 publicKeyFingerprint. */
export function fingerprintOf(publicKeyB64url: string): string {
  const publicKey = Buffer.from(publicKeyB64url, 'base64url');
  expect(publicKey).toHaveLength(65);
  const digest = createHash('sha256')
    .update('scrinium/public-key', 'utf8')
    .update(publicKey)
    .digest();
  // First 100 bits = first 13 bytes without the last 4 bits.
  let bits = BigInt(`0x${digest.subarray(0, 13).toString('hex')}`) >> 4n;
  let text = '';
  for (let i = 0; i < 20; i++) {
    text = CROCKFORD[Number(bits & 31n)] + text;
    bits >>= 5n;
  }
  return text.match(/.{4}/g)!.join('-');
}

/** Reads a fingerprint and checks its form: 5 groups of 4 Crockford characters. */
export async function readFingerprint(el: Locator): Promise<string> {
  await expect(el).toBeVisible();
  await expect(el).toHaveText(/^\s*[0-9A-HJKMNP-TV-Z]{4}(-[0-9A-HJKMNP-TV-Z]{4}){4}\s*$/);
  return (await el.innerText()).trim();
}

/** Teacher created by 07-backup-keys, enabled for an initiative and still there in 09. */
export const LASTING_TEACHER = new StaffAccount(
  'Galli',
  'Marco',
  'm.galli',
  'Finestra gialla davanti a 2 mari calmi',
);

/** Fills «Password» and «Ripeti la password», then goes on to the next step. */
export async function choosePassword(page: Page, password: string): Promise<void> {
  await page.getByLabel('Password', { exact: true }).fill(password);
  await page.getByLabel('Ripeti la password', { exact: true }).fill(password);
  await page.getByRole('button', { name: 'Avanti', exact: true }).click();
}

/**
 * Invites a teacher, activates the account in `page` and delivers the keys from
 * `ds`. The steps are checked one by one in 05-teachers. `page` ends on the login.
 */
export async function onboardTeacher(ds: Page, page: Page, who: StaffAccount): Promise<void> {
  const row = ds.getByRole('row').filter({ hasText: who.fullName });
  await openSection(ds, 'Utenti');
  await ds.getByRole('button', { name: 'Invita un utente', exact: true }).click();
  const invite = ds.getByRole('dialog', { name: 'Invita un utente', exact: true });
  await invite.getByLabel('Cognome', { exact: true }).fill(who.lastName);
  await invite.getByLabel('Nome', { exact: true }).fill(who.firstName);
  await invite
    .getByRole('combobox', { name: 'Ruolo', exact: true })
    .selectOption({ label: 'Docente' });
  await invite.getByRole('button', { name: 'Invita', exact: true }).click();
  const code = await takeActivationCode(ds);

  await page.goto('/attiva');
  await page.getByLabel('Codice di attivazione', { exact: true }).fill(code);
  await page.getByRole('button', { name: 'Avanti', exact: true }).click();
  await page.getByLabel('Username', { exact: true }).fill(who.username);
  await choosePassword(page, who.password);
  who.setTotpSecret(await readTotpSecret(page));
  await page.getByLabel('Codice a 6 cifre', { exact: true }).fill(await who.nextCode());
  await page.getByRole('button', { name: 'Attiva', exact: true }).click();
  await expect(
    page.getByRole('heading', { level: 1, name: 'Account attivato', exact: true }),
  ).toBeVisible();

  // Leave the list and come back: it is read again.
  await openSection(ds, 'Studenti e classi');
  await openSection(ds, 'Utenti');
  await row.getByRole('button', { name: 'Consegna le chiavi', exact: true }).click();
  const deliver = ds.getByRole('dialog', { name: /^Consegna le chiavi a / });
  await deliver.getByRole('checkbox').check();
  await deliver.getByRole('button', { name: 'Consegna', exact: true }).click();
  await expect(deliver).toBeHidden();
  await expect(row).toContainText('Consegnato');

  await page.getByRole('button', { name: 'Accedi', exact: true }).click();
  await expect(page).toHaveURL(/\/login\?auth_request=/);
}

/** Reads the «Codice di attivazione» dialog, closes it and returns the code without separators. */
export async function takeActivationCode(page: Page): Promise<string> {
  const dialog = page.getByRole('dialog', { name: 'Codice di attivazione', exact: true });
  await expect(dialog).toBeVisible();
  const shown = (
    await dialog.getByLabel('Codice di attivazione', { exact: true }).innerText()
  ).trim();
  const code = shown.replace(/[\s-]/g, '');
  expect(code, 'at least 128 bits').toMatch(/^[0-9A-Za-z]{22,}$/);
  await expect(dialog).toContainText(/Valido fino al \d{2}\/\d{2}\/\d{4} alle \d{2}:\d{2}/);
  await expect(dialog).toContainText(
    'Copialo ora: chiusa questa finestra non si potrà rivedere. Se si perde, crea un nuovo codice.',
  );
  await dialog.getByRole('button', { name: 'Chiudi', exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(page.locator('body')).not.toContainText(shown);
  return code;
}

/** Opens a page from the «Sezioni» navigation (no reload: the keys stay in memory). */
export async function openSection(page: Page, link: string, heading = link): Promise<void> {
  await page
    .getByRole('navigation', { name: 'Sezioni' })
    .getByRole('link', { name: link, exact: true })
    .click();
  await expect(page.getByRole('heading', { level: 1, name: heading, exact: true })).toBeVisible();
}

export async function openInitiative(page: Page, name: string): Promise<void> {
  await openSection(page, 'Iniziative IA');
  await page.getByRole('link', { name, exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name, exact: true })).toBeVisible();
}

/** Creates a base32 initiative that needs passwords and expires on 31/08; ends on its detail page. */
export async function createInitiative(page: Page, name: string, prefix: string): Promise<void> {
  await openSection(page, 'Iniziative IA');
  await page.getByRole('button', { name: 'Nuova iniziativa', exact: true }).click();
  await expect(
    page.getByRole('heading', { level: 1, name: 'Nuova iniziativa', exact: true }),
  ).toBeVisible();
  await page.getByLabel('Nome', { exact: true }).fill(name);
  await page.getByLabel('Sistema IA', { exact: true }).fill('Tutor sintetico');
  await page.getByLabel('Partner IA', { exact: true }).fill('Fornitore Sintetico Srl');
  await page.getByLabel('Finalità', { exact: true }).fill('Esercizi guidati di prova.');
  await page.getByLabel('Coorti', { exact: true }).fill('Classi coinvolte nella prova.');
  await page.getByRole('checkbox', { name: 'Serve una password iniziale', exact: true }).check();
  await page
    .getByRole('combobox', { name: 'Formato del nome utente IA', exact: true })
    .selectOption({ label: 'Base32, 26 caratteri' });
  await page.getByLabel('Prefisso (facoltativo)', { exact: true }).fill(prefix);
  await page.getByRole('button', { name: 'Crea iniziativa', exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name, exact: true })).toBeVisible();
}

// ---------- credentials table of the initiative detail ----------

export function credentialRow(page: Page, student: string): Locator {
  return page
    .getByRole('table')
    .filter({ has: page.getByRole('columnheader', { name: 'Credenziale', exact: true }) })
    .getByRole('row')
    .filter({ hasText: student });
}

export async function generateCredentials(page: Page, students: string[]): Promise<void> {
  for (const s of students) await credentialRow(page, s).getByRole('checkbox').check();
  await page
    .getByRole('button', { name: `Genera credenziali (${students.length})`, exact: true })
    .click();
  const confirmation = await confirmAction(page, CONFIRM.generate(students.length));
  await expect(
    page.getByText(`Credenziali generate: ${students.length}`, { exact: true }),
  ).toBeVisible();
  await expect(confirmation).toBeHidden();
  for (const s of students) await expect(credentialRow(page, s)).toContainText('Attiva');
}

// ---------- lookup: /ricerca (pseudonym → student) and the student's page (the other way) ----------

export const LOOKUP_PAGE = 'Ricerca pseudonimo';
export const NO_MATCH = 'Nessuna corrispondenza nelle iniziative a cui sei abilitato.';

export const resultRegion = (page: Page) =>
  page.getByRole('region', { name: 'Risultato', exact: true });
export const pseudonymField = (page: Page) =>
  page.getByRole('textbox', { name: 'Nome utente IA', exact: true });
export const reasonSelect = (scope: Page | Locator) =>
  scope.getByRole('combobox', { name: 'Causale', exact: true });
export const searchButton = (page: Page) =>
  page.getByRole('button', { name: 'Cerca', exact: true });

/** The reasons, in order, with no default value. */
export async function expectReasonOptions(scope: Page | Locator): Promise<void> {
  await expect(reasonSelect(scope).locator('option')).toHaveText([
    'Scegli…',
    'Supporto didattico',
    'Sicurezza',
    'Verifica (audit)',
  ]);
  await expect(reasonSelect(scope).locator('option:checked')).toHaveText('Scegli…');
}

const isLookup = (r: Response) =>
  r.request().method() === 'POST' && new URL(r.url()).pathname === '/api/v1/consultations';

/** Presses `submit` and waits for the server's answer, whose status must be `status`. */
async function lookup(
  page: Page,
  submit: Locator,
  status: 200 | 404,
  who?: StepUpIdentity,
): Promise<Response> {
  const answered = page.waitForResponse(isLookup, { timeout: 120_000 });
  await submit.click();
  const response = await stepUpIfAsked(page, answered, who);
  expect(response.status()).toBe(status);
  return response;
}

/** Presses «Cerca» on /ricerca. */
export async function search(
  page: Page,
  status: 200 | 404,
  who?: StepUpIdentity,
): Promise<Response> {
  return lookup(page, searchButton(page), status, who);
}

/** Fills the pseudonym → student form (the reason too) without submitting it. */
export async function fillPseudonymLookup(page: Page, text: string): Promise<void> {
  await pseudonymField(page).fill(text);
  await reasonSelect(page).selectOption({ label: 'Supporto didattico' });
}

export const retrieveButton = (scope: Page | Locator) =>
  scope.getByRole('button', { name: 'Recupera pseudonimo', exact: true });

/** On a student's page, opens «Recupera pseudonimo» for an initiative. */
export async function openRetrieval(page: Page, initiative: string): Promise<Locator> {
  await retrieveButton(cardRow(page, initiative)).click();
  const dialog = page.getByRole('dialog', { name: 'Recupera pseudonimo', exact: true });
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText(initiative);
  return dialog;
}

/** Presses «Mostra» in the dialog, which closes. */
export async function confirmRetrieval(
  page: Page,
  dialog: Locator,
  status: 200 | 404,
  who?: StepUpIdentity,
): Promise<void> {
  await lookup(page, dialog.getByRole('button', { name: 'Mostra', exact: true }), status, who);
  await expect(dialog).toBeHidden();
}

/** The whole retrieval on a student's page, for «Supporto didattico». */
export async function retrievePseudonym(
  page: Page,
  initiative: string,
  status: 200 | 404,
  who?: StepUpIdentity,
): Promise<void> {
  const dialog = await openRetrieval(page, initiative);
  await reasonSelect(dialog).selectOption({ label: 'Supporto didattico' });
  await confirmRetrieval(page, dialog, status, who);
}

/** The single base32 pseudonym shown in the result region. */
export async function readPseudonym(page: Page, prefix: string): Promise<string> {
  const region = resultRegion(page);
  await expect(region).toBeVisible();
  const anywhere = new RegExp(pseudonymRe('base32', prefix).source.slice(1, -1), 'g');
  await expect(region).toContainText(new RegExp(anywhere.source));
  const found = (await region.innerText()).match(anywhere) ?? [];
  expect(found, 'one pseudonym at a time').toHaveLength(1);
  return found[0] ?? '';
}
