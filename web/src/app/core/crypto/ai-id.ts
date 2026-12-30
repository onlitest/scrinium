/**
 * Pseudonyms («id_ia») of the AI platform accounts (spec fetta-2 §5.1,
 * docs/adr/0004-formato-pseudonimo.md).
 *
 * A pseudonym is 16 random bytes. It is shown either as 32 lowercase hex
 * digits grouped 8-4-4-4-12, as 26 Crockford base32 digits grouped 5-5-5-5-6 or
 * as 8 pronounceable groups of 5 letters, with an optional prefix and suffix per initiative (e.g. an email
 * domain). It is not a UUID.
 */
import { CROCKFORD_ALPHABET, decodeCrockford, encodeCrockford } from './crockford';
import { Bytes } from './encoding';
import { CryptoError } from './errors';
import { hkdf, hmacSha256, randomBytes } from './primitives';
import { decodeProquint, encodeProquint, PROQUINT_CONSONANTS, PROQUINT_VOWELS } from './proquint';

/** How a pseudonym is written. */
export type AiIdFormat = 'hex' | 'base32' | 'syllables';

/** Length in bytes of a raw pseudonym. */
export const AI_ID_LENGTH = 16;

const CROCKFORD_CLASS = `[${CROCKFORD_ALPHABET}]`;
/** Base32 digits of a pseudonym: 26 × 5 = 130 bits, so the top two are zero. */
const BASE32_LENGTH = 26;
const HEX_GROUPS = [8, 4, 4, 4, 12];
const BASE32_GROUPS = [5, 5, 5, 5, 6];
/** Letters of a pseudonym in syllables: 8 groups of 5. */
const SYLLABLES_LENGTH = 40;

/** A new random pseudonym: 16 bytes from the CSPRNG. */
export function generateAiId(): Bytes {
  return randomBytes(AI_ID_LENGTH);
}

/**
 * Text form of a pseudonym: `prefix`, the grouped digits or syllables (see the module
 * comment), `suffix`.
 *
 * @throws CryptoError('malformed') if `raw` is not 16 bytes.
 */
export function formatAiId(raw: Bytes, format: AiIdFormat, prefix: string, suffix = ''): string {
  if (raw.length !== AI_ID_LENGTH) throw new CryptoError('malformed', 'pseudonym must be 16 bytes');
  return prefix + groupsOf(raw, format).join('-') + suffix;
}

function groupsOf(raw: Bytes, format: AiIdFormat): string[] {
  switch (format) {
    case 'hex':
      return group(toHex(raw), HEX_GROUPS);
    case 'base32':
      return group(toCrockford(raw), BASE32_GROUPS);
    case 'syllables':
      return encodeProquint(raw);
  }
}

function escapeRegExp(text: string): string {
  return text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

/**
 * Pattern matching exactly the pseudonyms of `(format, prefix, suffix)`;
 * prefix and suffix are literal.
 */
export function aiIdPattern(format: AiIdFormat, prefix: string, suffix = ''): RegExp {
  const body = groupPatterns(format).join('-');
  return new RegExp(`^${escapeRegExp(prefix)}${body}${escapeRegExp(suffix)}$`);
}

function groupPatterns(format: AiIdFormat): string[] {
  switch (format) {
    case 'hex':
      return HEX_GROUPS.map((n) => `[0-9a-f]{${n}}`);
    case 'base32': {
      const [first, ...rest] = BASE32_GROUPS;
      // 128 bits in 26 digits: the first digit is at most 7.
      return [
        `[0-7]${CROCKFORD_CLASS}{${first - 1}}`,
        ...rest.map((n) => `${CROCKFORD_CLASS}{${n}}`),
      ];
    }
    case 'syllables': {
      const c = `[${PROQUINT_CONSONANTS}]`;
      const v = `[${PROQUINT_VOWELS}]`;
      return Array<string>(8).fill(c + v + c + v + c);
    }
  }
}

/**
 * Reads a pseudonym typed by a person: the inverse of {@link formatAiId}
 * (spec fetta-3 §5.2). Whitespace and hyphens between prefix and suffix are
 * ignored, letters are case-insensitive and base32 maps `O` to 0, `I` and `L`
 * to 1. Prefix and suffix are optional; if the text is valid both with and
 * without them, the reading with them removed wins.
 *
 * @returns the 16 raw bytes, or null if the text is not a pseudonym of
 *   `(format, prefix, suffix)`.
 */
export function parseAiId(
  text: string,
  format: AiIdFormat,
  prefix: string,
  suffix = '',
): Bytes | null {
  const trimmed = text.trim();
  const folded = trimmed.toLowerCase();
  // Where the digits may start and end: without the affix first, then with it.
  const starts = prefix && folded.startsWith(prefix.toLowerCase()) ? [prefix.length, 0] : [0];
  const ends =
    suffix && folded.endsWith(suffix.toLowerCase())
      ? [trimmed.length - suffix.length, trimmed.length]
      : [trimmed.length];
  for (const start of starts) {
    for (const end of ends) {
      const raw = parseDigits(trimmed.slice(start, end).replace(/[\s-]/g, ''), format);
      if (raw) return raw;
    }
  }
  return null;
}

/**
 * Blind index of a pseudonym, unique per initiative:
 * `HMAC-SHA-256(HKDF-SHA-256(initiativeKey, salt empty, info "scrinium/ai-id", 32), raw)`.
 */
export async function aiIdIndex(initiativeKey: Bytes, raw: Bytes): Promise<Bytes> {
  const hmacKey = await hkdf(initiativeKey, 'scrinium/ai-id');
  try {
    return await hmacSha256(hmacKey, raw);
  } finally {
    hmacKey.fill(0);
  }
}

function toHex(raw: Bytes): string {
  return Array.from(raw, (b) => b.toString(16).padStart(2, '0')).join('');
}

/** The 128 bits as an unsigned big-endian integer, in 26 Crockford digits. */
function toCrockford(raw: Bytes): string {
  let n = 0n;
  for (const b of raw) n = (n << 8n) | BigInt(b);
  return encodeCrockford(n, BASE32_LENGTH);
}

/** The digits of a pseudonym (no prefix, suffix or separators) as raw bytes, or null. */
function parseDigits(digits: string, format: AiIdFormat): Bytes | null {
  if (format === 'syllables') {
    return digits.length === SYLLABLES_LENGTH ? decodeProquint(digits) : null;
  }
  let n: bigint;
  if (format === 'hex') {
    if (!/^[0-9a-f]{32}$/i.test(digits)) return null;
    n = BigInt(`0x${digits}`);
  } else {
    const value = digits.length === BASE32_LENGTH ? decodeCrockford(digits) : null;
    if (value === null || value >> 128n) return null;
    n = value;
  }
  const raw = new Uint8Array(AI_ID_LENGTH);
  for (let i = AI_ID_LENGTH - 1; i >= 0; i--) {
    raw[i] = Number(n & 0xffn);
    n >>= 8n;
  }
  return raw;
}

function group(digits: string, sizes: number[]): string[] {
  const parts: string[] = [];
  let offset = 0;
  for (const size of sizes) {
    parts.push(digits.slice(offset, offset + size));
    offset += size;
  }
  return parts;
}
