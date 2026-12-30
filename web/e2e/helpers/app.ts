import { expect, type Locator, type Page } from '@playwright/test';
import * as fs from 'node:fs';
import * as path from 'node:path';
import { freshTotp } from './totp';

/** Synthetic principal (DS) created by 01-first-run and reused by later specs. */
export const PRINCIPAL = {
  lastName: 'Ferraro',
  firstName: 'Elena',
  username: 'e.ferraro',
  password: 'Cavallo azzurro mangia 7 mele lente',
  displayName: 'Ferraro Elena · DS',
} as const;

export const SCHOOL = {
  code: 'toic81500x',
  name: 'Istituto Comprensivo Sintetico di Prova',
} as const;

/** Values shared between spec files (they run in separate worker processes after a failure). */
interface E2EState {
  totpSecret?: string;
  lastTotpStep?: number;
  /** Words of the current recovery sheet (01, then 07). */
  recoveryWords?: string[];
  epochWords?: string[];
  /** Recovery words of the first sheet, replaced in 07. */
  replacedRecoveryWords?: string[];
  /** Pseudonym of Rossi Maria read in 07 before the rotations, looked up again in 08. */
  pseudonymBeforeRotation?: string;
}

function stateFile(): string {
  const dir = process.env['SCRINIUM_E2E_DIR'];
  if (!dir) throw new Error('SCRINIUM_E2E_DIR is not set: run through e2e/playwright.config.ts');
  return path.join(dir, 'state.json');
}

export function readState(): E2EState {
  try {
    return JSON.parse(fs.readFileSync(stateFile(), 'utf8')) as E2EState;
  } catch {
    return {};
  }
}

export function writeState(patch: Partial<E2EState>): void {
  fs.writeFileSync(stateFile(), JSON.stringify({ ...readState(), ...patch }));
}

export function requireTotpSecret(): string {
  const secret = readState().totpSecret;
  if (!secret) throw new Error('No TOTP secret recorded: 01-first-run.spec.ts must run first');
  return secret;
}

/**
 * Returns a TOTP code from a window that has not been used yet and records the
 * window as used. Pass `markUsed: false` for attempts expected to fail.
 */
export async function nextTotp(secret: string, markUsed = true): Promise<string> {
  const { code, step } = await freshTotp(secret, readState().lastTotpStep);
  if (markUsed) writeState({ lastTotpStep: step });
  return code;
}

/**
 * Label of the current school year: from September the year that starts,
 * before September the one that started the previous autumn.
 */
export function currentSchoolYearLabel(now: Date = new Date()): string {
  const y = now.getFullYear();
  const first = now.getMonth() >= 8 ? y : y - 1;
  return `${first}/${first + 1}`;
}

/** Fills the login page (`/login?auth_request=…`) and submits it. */
export async function submitLogin(
  page: Page,
  opts: { password?: string; totpCode?: string } = {},
): Promise<void> {
  await expect(page).toHaveURL(/\/login\?auth_request=/);
  await expect(page.getByRole('heading', { level: 1, name: 'Accedi' })).toBeVisible();
  await page.getByLabel('Username', { exact: true }).fill(PRINCIPAL.username);
  await page.getByLabel('Password', { exact: true }).fill(opts.password ?? PRINCIPAL.password);
  const code = opts.totpCode ?? (await nextTotp(requireTotpSecret()));
  await page.getByLabel('Codice a 6 cifre', { exact: true }).fill(code);
  await page.getByRole('button', { name: 'Accedi', exact: true }).click();
}

/** The application shell is shown (session present and keys unlocked). */
export async function expectShell(page: Page): Promise<void> {
  const nav = page.getByRole('navigation', { name: 'Sezioni' });
  await expect(nav).toBeVisible();
  await expect(nav.getByRole('link', { name: 'Dashboard', exact: true })).toBeVisible();
  await expect(nav.getByRole('link', { name: 'Studenti e classi', exact: true })).toBeVisible();
}

/** Logs in from scratch (no session) and waits for the shell. */
export async function loginAsPrincipal(page: Page): Promise<void> {
  await page.goto('/');
  await submitLogin(page);
  await expectShell(page);
}

/** Unlocks the keys on `/sblocca`. */
export async function unlock(page: Page, password: string = PRINCIPAL.password): Promise<void> {
  await expect(page).toHaveURL(/\/sblocca/);
  await expect(page.getByRole('heading', { level: 1, name: 'Sblocca le chiavi' })).toBeVisible();
  await page.getByLabel('Password', { exact: true }).fill(password);
  await page.getByRole('button', { name: 'Sblocca', exact: true }).click();
}

/** Selects the first `<option>` of a `<select>` whose visible text matches `pattern`. */
export async function selectOptionMatching(select: Locator, pattern: RegExp): Promise<void> {
  const options = await select
    .locator('option')
    .evaluateAll((els) =>
      els.map((e) => ({ value: (e as HTMLOptionElement).value, text: e.textContent ?? '' })),
    );
  const match = options.find((o) => pattern.test(o.text.trim()));
  if (!match) {
    throw new Error(
      `no option matching ${pattern} among: ${options.map((o) => JSON.stringify(o.text.trim())).join(', ')}`,
    );
  }
  await select.selectOption(match.value);
}

/** Text of the currently selected option of a `<select>`. */
export async function selectedOptionText(select: Locator): Promise<string> {
  return select.evaluate((el) => {
    const s = el as HTMLSelectElement;
    return (s.selectedOptions[0]?.textContent ?? '').trim();
  });
}

/** Sets a form control whose kind (select or input) the spec leaves open. */
export async function setControl(control: Locator, value: string): Promise<void> {
  const tag = await control.evaluate((el) => el.tagName.toLowerCase());
  if (tag === 'select') {
    await selectOptionMatching(control, new RegExp(`^\\D*${value}\\D*$`));
  } else {
    await control.fill(value);
  }
}
