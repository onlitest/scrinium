/**
 * Data keys and envelopes (spec fetta-1 §4).
 *
 * Envelope layout: `0x01 ‖ key_id(16) ‖ nonce(12) ‖ ciphertext ‖ tag(16)`,
 * AES-256-GCM with AAD = `0x01 ‖ key_id`, where `key_id` is the first 16
 * bytes of SHA-256(key). Minimum length: 45 bytes (empty plaintext).
 */
import { Bytes, bytesEqual, concatBytes, fromUtf8, utf8 } from './encoding';
import { CryptoError } from './errors';
import {
  aesGcmDecrypt,
  aesGcmEncrypt,
  KEY_LENGTH,
  NONCE_LENGTH,
  randomBytes,
  sha256,
  TAG_LENGTH,
} from './primitives';

/** Version byte of the envelope format. */
export const ENVELOPE_VERSION = 0x01;
/** Length in bytes of a `key_id`. */
export const KEY_ID_LENGTH = 16;
const HEADER_LENGTH = 1 + KEY_ID_LENGTH;
const MIN_ENVELOPE_LENGTH = HEADER_LENGTH + NONCE_LENGTH + TAG_LENGTH;

/** Generates a new random AES-256 data key (32 bytes). */
export function generateDataKey(): Bytes {
  return randomBytes(KEY_LENGTH);
}

/** Identifier of a data key: the first 16 bytes of SHA-256(key). */
export async function keyIdOf(key: Bytes): Promise<Bytes> {
  return (await sha256(key)).slice(0, KEY_ID_LENGTH);
}

/** Encrypts `plaintext` with `key` into an envelope (fresh random nonce each call). */
export async function seal(key: Bytes, plaintext: Bytes): Promise<Bytes> {
  const header = concatBytes(new Uint8Array([ENVELOPE_VERSION]), await keyIdOf(key));
  const nonce = randomBytes(NONCE_LENGTH);
  const sealed = await aesGcmEncrypt(key, nonce, plaintext, header);
  return concatBytes(header, nonce, sealed);
}

/**
 * Decrypts an envelope.
 *
 * @throws CryptoError('malformed') wrong version byte or shorter than 45 bytes;
 *   ('key_mismatch') the envelope's `key_id` is not the one of `key`;
 *   ('auth_failed') the GCM tag does not verify.
 */
export async function open(key: Bytes, envelope: Bytes): Promise<Bytes> {
  if (envelope.length < MIN_ENVELOPE_LENGTH || envelope[0] !== ENVELOPE_VERSION) {
    throw new CryptoError('malformed', 'not a valid envelope');
  }
  const header = envelope.subarray(0, HEADER_LENGTH);
  if (!bytesEqual(header.subarray(1), await keyIdOf(key))) {
    throw new CryptoError('key_mismatch', 'envelope sealed with another key');
  }
  const nonce = envelope.subarray(HEADER_LENGTH, HEADER_LENGTH + NONCE_LENGTH);
  return aesGcmDecrypt(key, nonce, envelope.subarray(HEADER_LENGTH + NONCE_LENGTH), header);
}

/** Seals the UTF-8 JSON text of `value` in a regular envelope. */
export async function sealJson(key: Bytes, value: unknown): Promise<Bytes> {
  return seal(key, utf8(JSON.stringify(value)));
}

/**
 * Opens an envelope produced by {@link sealJson} and parses its JSON.
 * The result is not validated against `T`: callers check the shape.
 *
 * @throws the errors of {@link open}, or CryptoError('malformed') if the
 *   plaintext is not valid JSON.
 */
export async function openJson<T>(key: Bytes, envelope: Bytes): Promise<T> {
  const text = fromUtf8(await open(key, envelope));
  try {
    return JSON.parse(text) as T;
  } catch {
    throw new CryptoError('malformed', 'envelope does not contain JSON');
  }
}
