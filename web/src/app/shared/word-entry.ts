/** Pure helpers of the 24-word entry (spec fetta-4 §8). */
import { CryptoError, isRecoveryWord, RECOVERY_WORD_COUNT, wordsToBytes } from '../core/crypto';

/** What is wrong with the words typed so far. */
export interface WordsCheck {
  /** Indexes of the non-empty words that are not in the Italian BIP-39 list. */
  invalid: number[];
  /** All 24 words are filled in. */
  complete: boolean;
  /** Complete, all in the list and with a valid checksum. */
  checksumOk: boolean;
}

/** 24 empty words. */
export function emptyWords(): string[] {
  return Array.from({ length: RECOVERY_WORD_COUNT }, () => '');
}

/**
 * Words of a pasted text: split on whitespace and commas, lowercase, without
 * the line numbers of the sheet («1.» or «1)», also attached to the word).
 */
export function splitPastedWords(text: string): string[] {
  return text
    .toLowerCase()
    .split(/[\s,]+/)
    .map((token) => token.replace(/^\d+[.)]?/, ''))
    .filter((token) => token !== '');
}

/** The 24 words after pasting `pasted` from `index` on; extra words are ignored. */
export function fillWords(
  current: readonly string[],
  index: number,
  pasted: readonly string[],
): string[] {
  return emptyWords().map((_, i) =>
    i >= index && i - index < pasted.length ? pasted[i - index] : (current[i] ?? ''),
  );
}

/** Checks the words typed so far, ignoring case and outer spaces. */
export function checkWords(words: readonly string[]): WordsCheck {
  const normalized = words.map((word) => word.trim().toLowerCase());
  const invalid = normalized.flatMap((word, i) => (word && !isRecoveryWord(word) ? [i] : []));
  const complete = normalized.length === RECOVERY_WORD_COUNT && normalized.every((w) => w !== '');
  return {
    invalid,
    complete,
    checksumOk: complete && invalid.length === 0 && hasValidChecksum(normalized),
  };
}

function hasValidChecksum(words: string[]): boolean {
  try {
    wordsToBytes(words).fill(0);
    return true;
  } catch (error) {
    if (error instanceof CryptoError) return false;
    throw error;
  }
}
