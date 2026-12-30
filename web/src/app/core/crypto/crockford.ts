/**
 * Crockford base32 of unsigned integers, most significant digit first.
 * Internal to `core/crypto`: not re-exported from the index.
 */

/** The 32 digits: no I, L, O, U. */
export const CROCKFORD_ALPHABET = '0123456789ABCDEFGHJKMNPQRSTVWXYZ';

/** `value` in exactly `length` digits (left-padded; higher bits are dropped). */
export function encodeCrockford(value: bigint, length: number): string {
  let out = '';
  for (let i = length - 1; i >= 0; i--) {
    out += CROCKFORD_ALPHABET[Number((value >> BigInt(i * 5)) & 31n)];
  }
  return out;
}

/**
 * Reads digits as typed by a person: case-insensitive, `O` → 0, `I` and
 * `L` → 1. Returns null if a character is not a digit.
 */
export function decodeCrockford(digits: string): bigint | null {
  if (!/^[0-9A-Za-z]*$/.test(digits)) return null;
  const canonical = digits.toUpperCase().replace(/O/g, '0').replace(/[IL]/g, '1');
  let value = 0n;
  for (const digit of canonical) {
    const n = CROCKFORD_ALPHABET.indexOf(digit);
    if (n < 0) return null;
    value = (value << 5n) | BigInt(n);
  }
  return value;
}
