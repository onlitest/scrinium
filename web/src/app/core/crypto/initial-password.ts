/**
 * Initial passwords of the AI platform accounts (spec fetta-2 §5.2).
 *
 * 12 symbols from a 46-symbol alphabet without look-alike characters
 * (≈ 66 bits), with at least one uppercase letter, one lowercase letter and
 * one digit. Shown in groups of 4; the groups are presentation only.
 */
import { randomBytes } from './primitives';

const DIGITS = '23456789';
const UPPER = 'ABCDEFGHJKLMNPQRSTUVWXYZ';
const LOWER = 'abdefghjmnqrty';

/** The 46 symbols of an initial password. */
export const PASSWORD_ALPHABET = DIGITS + UPPER + LOWER;

/** Number of symbols of an initial password. */
export const INITIAL_PASSWORD_LENGTH = 12;

/** Largest multiple of the alphabet size below 256: bytes above it are rejected. */
const ACCEPT_BELOW = 256 - (256 % PASSWORD_ALPHABET.length);

/**
 * A new initial password: 12 symbols drawn uniformly from
 * {@link PASSWORD_ALPHABET} (rejection sampling on CSPRNG bytes), drawn again
 * until it has an uppercase letter, a lowercase letter and a digit.
 */
export function generateInitialPassword(): string {
  for (;;) {
    const password = drawSymbols(INITIAL_PASSWORD_LENGTH);
    if (/[A-Z]/.test(password) && /[a-z]/.test(password) && /[0-9]/.test(password)) {
      return password;
    }
  }
}

/** Splits a password into groups of 4 symbols (the last one may be shorter). */
export function passwordGroups(password: string): string[] {
  const groups: string[] = [];
  for (let i = 0; i < password.length; i += 4) groups.push(password.slice(i, i + 4));
  return groups;
}

function drawSymbols(count: number): string {
  let out = '';
  while (out.length < count) {
    for (const byte of randomBytes(count * 2)) {
      if (byte >= ACCEPT_BELOW) continue;
      out += PASSWORD_ALPHABET[byte % PASSWORD_ALPHABET.length];
      if (out.length === count) break;
    }
  }
  return out;
}
