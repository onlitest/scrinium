/**
 * Password handling (spec fetta-1 §5, docs/03 "Password: autenticazione
 * e sblocco separati").
 */
import { argon2id } from 'hash-wasm';
import { Bytes, fromBase64Url, utf8 } from './encoding';
import { hkdf, KEY_LENGTH } from './primitives';

/**
 * Argon2id parameters, as returned by the API (snake_case JSON).
 * `salt` is the base64url text of 16 bytes.
 */
export interface Argon2Params {
  salt: string;
  memory_kib: number;
  iterations: number;
  parallelism: number;
}

/** Secrets derived from a password. */
export interface PasswordSecrets {
  /** First factor sent to the embedded OpenID Provider (32 bytes). */
  authSecret: Bytes;
  /** Never leaves the client: decrypts the user's private key (32 bytes). */
  unlockKey: Bytes;
}

/**
 * Derives `authSecret` and `unlockKey` from a password:
 *
 * ```
 * master     = Argon2id(NFC(password) as UTF-8, salt, m, t, p, 32 bytes)
 * authSecret = HKDF-SHA-256(master, salt = empty, info "scrinium/auth", 32)
 * unlockKey  = HKDF-SHA-256(master, salt = empty, info "scrinium/unlock", 32)
 * ```
 *
 * The intermediate master key is zeroed before returning.
 */
export async function derivePasswordSecrets(
  password: string,
  params: Argon2Params,
): Promise<PasswordSecrets> {
  const encoded = utf8(password.normalize('NFC'));
  const master = await argon2id({
    password: encoded,
    salt: fromBase64Url(params.salt),
    parallelism: params.parallelism,
    iterations: params.iterations,
    memorySize: params.memory_kib,
    hashLength: KEY_LENGTH,
    outputType: 'binary',
  });
  encoded.fill(0);
  try {
    const authSecret = await hkdf(master, 'scrinium/auth');
    const unlockKey = await hkdf(master, 'scrinium/unlock');
    return { authSecret, unlockKey };
  } finally {
    master.fill(0);
  }
}

/** Coarse strength level shown while the user types a new password. */
export type PasswordStrength = 'too_short' | 'incomplete' | 'fair' | 'strong';

/** A kind of character a new password must have. */
export type MissingCharacter = 'uppercase' | 'lowercase' | 'digit';

/** Minimum length of a password, in code points (spec fetta-1 §5). */
export const MIN_PASSWORD_LENGTH = 14;
const STRONG_CODE_POINTS = 20;
const STRONG_WORDS = 4;
const REQUIRED: readonly [MissingCharacter, RegExp][] = [
  ['uppercase', /\p{Lu}/u],
  ['lowercase', /\p{Ll}/u],
  ['digit', /\p{Nd}/u],
];

/** The kinds of characters a new password still needs, always in the same order. */
export function missingCharacters(password: string): MissingCharacter[] {
  const normalized = password.normalize('NFC');
  return REQUIRED.filter(([, pattern]) => !pattern.test(normalized)).map(([kind]) => kind);
}

/**
 * Rates a password (after NFC normalization, counting Unicode code points):
 * fewer than 14 code points → `too_short`; without an uppercase letter, a
 * lowercase one or a digit → `incomplete`; at least 20 code points and at
 * least 4 whitespace-separated words → `strong`; otherwise `fair`.
 */
export function passwordStrength(password: string): PasswordStrength {
  const normalized = password.normalize('NFC');
  const codePoints = [...normalized].length;
  if (codePoints < MIN_PASSWORD_LENGTH) return 'too_short';
  if (missingCharacters(normalized).length > 0) return 'incomplete';
  const words = normalized.split(/\s+/).filter((w) => w.length > 0).length;
  return codePoints >= STRONG_CODE_POINTS && words >= STRONG_WORDS ? 'strong' : 'fair';
}

/** True if a new password follows the rules; one already in use may not. */
export function isAcceptablePassword(password: string): boolean {
  const strength = passwordStrength(password);
  return strength === 'fair' || strength === 'strong';
}
