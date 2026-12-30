import { expect, type Locator, type Page } from '@playwright/test';
import { readState } from './app';

/** Recovery sheet and word entry (docs/specs/fetta-1.md §6, docs/specs/fetta-4.md §8). */

export interface SheetWords {
  recoveryWords: string[];
  epochWords: string[];
}

/** Words of the Italian list with a wrong checksum: 256 zero bits do not end with «abaco». */
export const WRONG_CHECKSUM_WORDS: string[] = Array.from({ length: 24 }, () => 'abaco');
/** Title of the step of the second factor: first run, activation and recovery. */
export const SECOND_FACTOR = 'Secondo fattore di sicurezza (MFA)';
export const UNKNOWN_WORD_ERROR = "Parola non presente nell'elenco";
export const CHECKSUM_ERROR =
  "Le parole non corrispondono: controlla di averle scritte tutte e nell'ordine giusto.";

/** Reads the two lists of 24 words of the sheet preview: recovery key first, epoch key second. */
export async function readSheetWords(page: Page): Promise<SheetWords> {
  const lists = await page.getByRole('list').evaluateAll((all) =>
    all
      .map((list) =>
        Array.from(list.querySelectorAll(':scope > li, :scope > [role="listitem"]'), (item) =>
          // The number of the word may be part of the text.
          (item.textContent ?? '').replace(/[^a-z]/gi, '').toLowerCase(),
        ),
      )
      .filter((words) => words.length === 24),
  );
  // The part to print may repeat the lists of the preview.
  const distinct = [...new Map(lists.map((words) => [words.join(' '), words])).values()];
  expect(distinct, 'one list for the recovery key and one for the epoch key').toHaveLength(2);
  for (const word of distinct.flat()) expect(word).toMatch(/^[a-z]+$/);
  return { recoveryWords: distinct[0]!, epochWords: distinct[1]! };
}

/** Words of the current sheet, saved by 01 and again by 07. */
export function requireSheetWords(): SheetWords {
  const { recoveryWords, epochWords } = readState();
  if (!recoveryWords || !epochWords) {
    throw new Error('No recovery sheet recorded: 01-first-run.spec.ts must run first');
  }
  return { recoveryWords, epochWords };
}

export const wordGroup = (page: Page, name: string): Locator =>
  page.getByRole('group', { name, exact: true });

export const wordField = (group: Locator, n: number): Locator =>
  group.getByLabel(`Parola ${n}`, { exact: true });

/** Pastes the words into «Parola 1» as a numbered list, one per line. */
export async function pasteWords(group: Locator, words: string[]): Promise<void> {
  const text = words.map((word, i) => `${i + 1}. ${word}`).join('\n');
  // A synthetic event: the system clipboard is left alone.
  await wordField(group, 1).evaluate((input, pasted) => {
    const clipboardData = new DataTransfer();
    clipboardData.setData('text/plain', pasted);
    (input as HTMLElement).focus();
    input.dispatchEvent(
      new ClipboardEvent('paste', { clipboardData, bubbles: true, cancelable: true }),
    );
  }, text);
  for (const n of [1, 2, 24]) await expect(wordField(group, n)).toHaveValue(words[n - 1]!);
}

/** 24 fields; a word outside the list and a wrong checksum are reported in the group. */
export async function expectWordChecks(page: Page, group: Locator): Promise<void> {
  await expect(group).toBeVisible();
  await expect(group.getByLabel(/^Parola \d+$/)).toHaveCount(24);
  const checksumAlert = page.getByRole('alert').filter({ hasText: CHECKSUM_ERROR });

  const first = wordField(group, 1);
  await first.fill('xyzzy');
  await first.blur();
  await expect(first).toHaveAttribute('aria-invalid', 'true');
  await expect(group.getByText(UNKNOWN_WORD_ERROR)).toBeVisible();
  await expect(checksumAlert).toHaveCount(0);

  await pasteWords(group, WRONG_CHECKSUM_WORDS);
  await wordField(group, 24).focus();
  await wordField(group, 24).blur();
  await expect(checksumAlert).toBeVisible();
  await expect(first).not.toHaveAttribute('aria-invalid', 'true');
  await expect(group.getByText(UNKNOWN_WORD_ERROR)).toHaveCount(0);
}

/** Reads «Chiave segreta TOTP» on the step of the second factor. */
export async function readTotpSecret(page: Page): Promise<string> {
  await expect(
    page.getByRole('heading', { level: 1, name: SECOND_FACTOR, exact: true }),
  ).toBeVisible();
  const shown = page.getByLabel('Chiave segreta TOTP', { exact: true });
  await expect(shown).toHaveText(/[A-Z2-7]{4}/i);
  const secret = (await shown.innerText()).replace(/[\s-]/g, '').toUpperCase();
  expect(secret).toMatch(/^[A-Z2-7]{16,}=*$/);
  return secret;
}
