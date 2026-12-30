import { expect, type Locator, type Page } from '@playwright/test';
import { PRINCIPAL, currentSchoolYearLabel, nextTotp, requireTotpSecret } from './app';

/**
 * Helpers for slice 2 (docs/specs/fetta-2.md): pseudonym and password
 * patterns (§5.1, §5.2), dates, and the step-up dialog (§5.4).
 */

/** §5.2: digits 23456789, uppercase without I/O, lowercase without c i k l o p s u v w x z. */
export const PASSWORD_ALPHABET = '23456789ABCDEFGHJKLMNPQRSTUVWXYZabdefghjmnqrty';
export const PASSWORD_RE = new RegExp(`^[${PASSWORD_ALPHABET}]{12}$`);

const escapeRe = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

/** §5.1: pattern of a formatted pseudonym for (format, prefix, suffix). */
export function pseudonymRe(
  format: 'hex' | 'base32' | 'syllables',
  prefix: string,
  suffix = '',
): RegExp {
  const p = escapeRe(prefix);
  const s = escapeRe(suffix);
  if (format === 'hex')
    return new RegExp(`^${p}[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}${s}$`);
  if (format === 'syllables') {
    const group = '[bdfghjklmnprstvz][aiou][bdfghjklmnprstvz][aiou][bdfghjklmnprstvz]';
    return new RegExp(`^${p}${group}(?:-${group}){7}${s}$`);
  }
  const c = '[0-9ABCDEFGHJKMNPQRSTVWXYZ]';
  return new RegExp(`^${p}${c}{5}-${c}{5}-${c}{5}-${c}{5}-${c}{6}${s}$`);
}

/** A valid initial password: 12 symbols of the alphabet with an uppercase, a lowercase and a digit. */
export function expectInitialPassword(pw: string): void {
  expect(pw).toMatch(PASSWORD_RE);
  expect(pw).toMatch(/[A-Z]/);
  expect(pw).toMatch(/[a-z]/);
  expect(pw).toMatch(/[0-9]/);
}

/** Last calendar year of the current school year (its `ends_on` is 31/08 of that year). */
export function schoolYearEndYear(): number {
  return Number(currentSchoolYearLabel().split('/')[1]);
}

/** Today in Europe/Rome as YYYY-MM-DD. */
export function todayRome(): string {
  return new Intl.DateTimeFormat('en-CA', { timeZone: 'Europe/Rome' }).format(new Date());
}

/** YYYY-MM-DD → GG/MM/AAAA. */
export function itDate(iso: string): string {
  const [y, m, d] = iso.split('-');
  return `${d}/${m}/${y}`;
}

/** Fills a date control: ISO for `<input type="date">`, GG/MM/AAAA otherwise. */
export async function fillDate(input: Locator, iso: string): Promise<void> {
  const type = (await input.getAttribute('type')) ?? '';
  await input.fill(type === 'date' ? iso : itDate(iso));
}

/** Asserts the value of a date control (either representation). */
export async function expectDateValue(input: Locator, iso: string): Promise<void> {
  const type = (await input.getAttribute('type')) ?? '';
  await expect(input).toHaveValue(type === 'date' ? iso : itDate(iso));
}

/** Who answers the step-up dialog. */
export interface StepUpIdentity {
  password: string;
  nextCode(): Promise<string>;
}

const PRINCIPAL_IDENTITY: StepUpIdentity = {
  password: PRINCIPAL.password,
  nextCode: () => nextTotp(requireTotpSecret()),
};

/**
 * Awaits `done`, completing the «Conferma la tua identità» dialog first if the
 * app asks for it (§5.4). A fresh login is younger than 15 minutes, so usually
 * the dialog does not appear; this keeps the tests independent of timing.
 */
export async function stepUpIfAsked<T>(
  page: Page,
  done: Promise<T>,
  who: StepUpIdentity = PRINCIPAL_IDENTITY,
): Promise<T> {
  const dialog = page.getByRole('dialog', { name: 'Conferma la tua identità' });
  const asked = dialog
    .waitFor({ state: 'visible', timeout: 120_000 })
    .then(() => 'asked' as const)
    .catch(() => 'never' as const);
  const first = await Promise.race([done.then(() => 'done' as const), asked]);
  if (first === 'asked') {
    await dialog.getByLabel('Password', { exact: true }).fill(who.password);
    await dialog.getByLabel('Codice a 6 cifre', { exact: true }).fill(await who.nextCode());
    await dialog.getByRole('button', { name: 'Conferma', exact: true }).click();
    await expect(dialog).toBeHidden();
  }
  return done;
}

/** Splits a CSV produced by buildExportCsv (§5.6): CRLF line ends, trailing CRLF, no quoting. */
export function parseExportCsv(csv: string): { header: string; rows: string[][] } {
  expect(csv.endsWith('\r\n'), 'trailing CRLF').toBe(true);
  expect(csv.replace(/\r\n/g, ''), 'only CRLF line ends').not.toMatch(/[\r\n]/);
  const lines = csv.slice(0, -2).split('\r\n');
  return { header: lines[0], rows: lines.slice(1).map((l) => l.split(',')) };
}

/**
 * Text runs of an element with their computed font weight, to check that
 * digits are bold and letters are not (§5.7 markDigits).
 */
export async function textRuns(el: Locator): Promise<{ text: string; weight: number }[]> {
  return el.evaluate((root) => {
    const out: { text: string; weight: number }[] = [];
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      const text = n.textContent ?? '';
      if (!text.trim() || !n.parentElement) continue;
      const w = getComputedStyle(n.parentElement).fontWeight;
      out.push({
        text,
        weight: w === 'bold' ? 700 : w === 'normal' ? 400 : Number.parseInt(w, 10),
      });
    }
    return out;
  });
}

/** Digits bold (≥ 600), letters not bold, never mixed in one run; monospaced font. */
export async function expectDigitsBold(el: Locator): Promise<void> {
  const runs = await textRuns(el);
  expect(runs.length).toBeGreaterThan(0);
  for (const r of runs) {
    const hasDigit = /[0-9]/.test(r.text);
    const hasLetter = /[A-Za-z]/.test(r.text);
    expect(hasDigit && hasLetter, `run mixes digits and letters: ${JSON.stringify(r.text)}`).toBe(
      false,
    );
    if (hasDigit)
      expect(r.weight, `digits ${JSON.stringify(r.text)} in bold`).toBeGreaterThanOrEqual(600);
    if (hasLetter)
      expect(r.weight, `letters ${JSON.stringify(r.text)} not in bold`).toBeLessThan(600);
  }
  const family = await el.evaluate((e) => getComputedStyle(e).fontFamily);
  expect(family).toMatch(/mono|courier|consolas|menlo/i);
}
