/**
 * Recovery sheet of a school year (spec fetta-1 §3.5, §5; docs/03 "Recupero
 * dell'accesso"): the recovery key pair and the epoch key, each printed as 24
 * Italian BIP-39 words, plus an 8-character check code.
 */
import { entropyToMnemonic, mnemonicToEntropy } from '@scure/bip39';
import { wordlist as italian } from '@scure/bip39/wordlists/italian.js';
import { Bytes, concatBytes, utf8 } from './encoding';
import { generateDataKey } from './envelope';
import { CryptoError } from './errors';
import { generateKeyPair } from './keys';
import { KEY_LENGTH, sha256 } from './primitives';

/** Everything printed on the recovery sheet. Never stored by the app. */
export interface RecoveryKit {
  /** 32-byte P-256 scalar of the year's recovery key pair. */
  recoveryPrivateKey: Bytes;
  /** 65-byte uncompressed public point of the recovery key pair. */
  recoveryPublicKey: Bytes;
  /** `recoveryPrivateKey` as 24 Italian BIP-39 words. */
  recoveryWords: string[];
  /** 32-byte epoch key of the year. */
  epochKey: Bytes;
  /** `epochKey` as 24 Italian BIP-39 words. */
  epochWords: string[];
  /** 8-character Crockford base32 check code, see {@link computeCheckCode}. */
  checkCode: string;
}

/** Words that encode a key on the recovery sheet. */
export const RECOVERY_WORD_COUNT = 24;
const CHECK_CODE_LENGTH = 8;
const CROCKFORD_ALPHABET = '0123456789ABCDEFGHJKMNPQRSTVWXYZ';
/** The Italian BIP-39 list, in order. */
export const RECOVERY_WORDS: readonly string[] = italian;
const ITALIAN_WORDS = new Set(italian);

/**
 * Generates a new recovery key pair, its words and the check code. The epoch
 * key is new too, unless the one of an open year is given to print it on a new
 * sheet (spec fetta-4 §5); the kit then owns that buffer.
 */
export async function generateRecoveryKit(
  epochKey: Bytes = generateDataKey(),
): Promise<RecoveryKit> {
  const { privateKey, publicKey } = await generateKeyPair();
  return {
    recoveryPrivateKey: privateKey,
    recoveryPublicKey: publicKey,
    recoveryWords: bytesToWords(privateKey),
    epochKey,
    epochWords: bytesToWords(epochKey),
    checkCode: await computeCheckCode(privateKey, epochKey),
  };
}

/** Zeroes the keys of a kit. Its words are strings: drop every reference to the kit too. */
export function wipeRecoveryKit(kit: RecoveryKit): void {
  kit.recoveryPrivateKey.fill(0);
  kit.epochKey.fill(0);
}

/** True if `word` (already trimmed and lowercase) is in the Italian BIP-39 list. */
export function isRecoveryWord(word: string): boolean {
  return ITALIAN_WORDS.has(word);
}

/**
 * Encodes 32 bytes as 24 words of the Italian BIP-39 list.
 *
 * @throws CryptoError('malformed') if the input is not 32 bytes.
 */
export function bytesToWords(bytes: Bytes): string[] {
  if (bytes.length !== KEY_LENGTH) throw new CryptoError('malformed', 'expected 32 bytes');
  return entropyToMnemonic(bytes, italian).split(' ');
}

/**
 * Decodes 24 Italian BIP-39 words back to 32 bytes. Words are trimmed and
 * lowercased first.
 *
 * @throws CryptoError('malformed') not 24 words; ('invalid_word') a word is
 *   not in the list; ('invalid_checksum') the BIP-39 checksum fails.
 */
export function wordsToBytes(words: string[]): Bytes {
  const normalized = words.map((w) => w.normalize('NFKD').trim().toLowerCase());
  if (normalized.some((w) => !ITALIAN_WORDS.has(w))) {
    throw new CryptoError('invalid_word', 'word not in the Italian BIP-39 list');
  }
  if (normalized.length !== RECOVERY_WORD_COUNT)
    throw new CryptoError('malformed', 'expected 24 words');
  try {
    return mnemonicToEntropy(normalized.join(' '), italian);
  } catch {
    throw new CryptoError('invalid_checksum', 'BIP-39 checksum failed');
  }
}

/** Crockford base32 of the first 40 bits of `bytes` (8 characters, big-endian). */
function crockford40(bytes: Bytes): string {
  let value = 0;
  for (let i = 0; i < 5; i++) value = value * 256 + bytes[i];
  let out = '';
  for (let i = CHECK_CODE_LENGTH - 1; i >= 0; i--) {
    out += CROCKFORD_ALPHABET[Math.floor(value / 2 ** (i * 5)) % 32];
  }
  return out;
}

/**
 * Computes the check code printed on the recovery sheet: Crockford base32 of
 * the first 40 bits of `SHA-256("scrinium/check" ‖ recoveryPrivateKey ‖ epochKey)`.
 */
export async function computeCheckCode(
  recoveryPrivateKey: Bytes,
  epochKey: Bytes,
): Promise<string> {
  const input = concatBytes(utf8('scrinium/check'), recoveryPrivateKey, epochKey);
  try {
    return crockford40(await sha256(input));
  } finally {
    input.fill(0);
  }
}

/**
 * Canonical form of a typed check code (spec §3.5): uppercase, spaces and
 * hyphens removed, `O→0`, `I→1`, `L→1`.
 *
 * @throws CryptoError('malformed') if the result is not 8 characters long.
 */
export function normalizeCheckCode(input: string): string {
  const canonical = input
    .toUpperCase()
    .replace(/[\s-]/g, '')
    .replace(/O/g, '0')
    .replace(/[IL]/g, '1');
  if (canonical.length !== CHECK_CODE_LENGTH)
    throw new CryptoError('malformed', 'check code must be 8 characters');
  return canonical;
}

/**
 * SHA-256 of the canonical check code as UTF-8 (the `recovery_check_hash`
 * sent when opening a year). The input is normalized first.
 *
 * @throws CryptoError('malformed') as {@link normalizeCheckCode}.
 */
export function checkCodeHash(code: string): Promise<Bytes> {
  return sha256(utf8(normalizeCheckCode(code)));
}
