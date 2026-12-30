/**
 * Proquint (arXiv:0901.4016): 16 bits as five letters, consonant-vowel-
 * consonant-vowel-consonant, that can be read aloud (spec fetta-2 §5.1).
 */
import { Bytes } from './encoding';

/** 4 bits each, in order of value. */
export const PROQUINT_CONSONANTS = 'bdfghjklmnprstvz';
/** 2 bits each, in order of value. */
export const PROQUINT_VOWELS = 'aiou';

/** Alphabet of each letter of a group, most significant bits first. */
const LETTERS = [
  PROQUINT_CONSONANTS,
  PROQUINT_VOWELS,
  PROQUINT_CONSONANTS,
  PROQUINT_VOWELS,
  PROQUINT_CONSONANTS,
];

/** One lowercase group of five letters per 16-bit big-endian word; `bytes` has even length. */
export function encodeProquint(bytes: Bytes): string[] {
  const groups: string[] = [];
  for (let i = 0; i < bytes.length; i += 2) {
    let word = (bytes[i] << 8) | bytes[i + 1];
    let group = '';
    for (const alphabet of [...LETTERS].reverse()) {
      group = alphabet[word % alphabet.length] + group;
      word = Math.floor(word / alphabet.length);
    }
    groups.push(group);
  }
  return groups;
}

/** The bytes of groups written without separators, in any case; null if malformed. */
export function decodeProquint(text: string): Bytes | null {
  if (text.length % LETTERS.length !== 0) return null;
  const letters = text.toLowerCase();
  const bytes = new Uint8Array((letters.length / LETTERS.length) * 2);
  for (let g = 0; g < bytes.length / 2; g++) {
    let word = 0;
    for (const [i, alphabet] of LETTERS.entries()) {
      const value = alphabet.indexOf(letters[g * LETTERS.length + i]);
      if (value < 0) return null;
      word = word * alphabet.length + value;
    }
    bytes[2 * g] = word >> 8;
    bytes[2 * g + 1] = word & 0xff;
  }
  return bytes;
}
