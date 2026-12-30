/**
 * Thin, typed wrappers around Web Crypto used by the other crypto files.
 * Internal to `core/crypto`: not re-exported from the index.
 */
import { Bytes, utf8 } from './encoding';
import { CryptoError } from './errors';

/** Length in bytes of every symmetric key (AES-256, HKDF outputs). */
export const KEY_LENGTH = 32;
/** AES-GCM nonce length in bytes. */
export const NONCE_LENGTH = 12;
/** AES-GCM tag length in bytes. */
export const TAG_LENGTH = 16;

/**
 * Returns a view of `bytes` typed as backed by an `ArrayBuffer`, as Web Crypto
 * requires. Copies only when the buffer is a `SharedArrayBuffer`.
 */
export function buf(bytes: Bytes): Uint8Array<ArrayBuffer> {
  return bytes.buffer instanceof ArrayBuffer
    ? (bytes as Uint8Array<ArrayBuffer>)
    : new Uint8Array(bytes);
}

/** `length` bytes from the platform CSPRNG. */
export function randomBytes(length: number): Bytes {
  return crypto.getRandomValues(new Uint8Array(length));
}

/** SHA-256 digest (32 bytes). */
export async function sha256(data: Bytes): Promise<Bytes> {
  return new Uint8Array(await crypto.subtle.digest('SHA-256', buf(data)));
}

/**
 * HKDF-SHA-256 (RFC 5869).
 *
 * @param ikm input key material
 * @param info context string, encoded as UTF-8 (e.g. `"scrinium/auth"`)
 * @param salt optional salt; empty by default
 * @param length output length in bytes, 32 by default
 */
export async function hkdf(
  ikm: Bytes,
  info: string,
  salt: Bytes = new Uint8Array(0),
  length = KEY_LENGTH,
): Promise<Bytes> {
  const key = await crypto.subtle.importKey('raw', buf(ikm), 'HKDF', false, ['deriveBits']);
  const bits = await crypto.subtle.deriveBits(
    { name: 'HKDF', hash: 'SHA-256', salt: buf(salt), info: buf(utf8(info)) },
    key,
    length * 8,
  );
  return new Uint8Array(bits);
}

/** HMAC-SHA-256 of `data` with a raw key (32 bytes of output). */
export async function hmacSha256(key: Bytes, data: Bytes): Promise<Bytes> {
  const k = await crypto.subtle.importKey(
    'raw',
    buf(key),
    { name: 'HMAC', hash: 'SHA-256' },
    false,
    ['sign'],
  );
  return new Uint8Array(await crypto.subtle.sign('HMAC', k, buf(data)));
}

async function aesKey(key: Bytes, usage: KeyUsage): Promise<CryptoKey> {
  if (key.length !== KEY_LENGTH) throw new CryptoError('malformed', 'AES key must be 32 bytes');
  return crypto.subtle.importKey('raw', buf(key), 'AES-GCM', false, [usage]);
}

/** AES-256-GCM encryption; returns `ciphertext ‖ tag(16)`. */
export async function aesGcmEncrypt(
  key: Bytes,
  nonce: Bytes,
  plaintext: Bytes,
  aad: Bytes,
): Promise<Bytes> {
  const k = await aesKey(key, 'encrypt');
  const out = await crypto.subtle.encrypt(
    { name: 'AES-GCM', iv: buf(nonce), additionalData: buf(aad) },
    k,
    buf(plaintext),
  );
  return new Uint8Array(out);
}

/**
 * AES-256-GCM decryption of `ciphertext ‖ tag(16)`.
 *
 * @throws CryptoError('auth_failed') if the tag does not verify.
 */
export async function aesGcmDecrypt(
  key: Bytes,
  nonce: Bytes,
  sealed: Bytes,
  aad: Bytes,
): Promise<Bytes> {
  const k = await aesKey(key, 'decrypt');
  try {
    const out = await crypto.subtle.decrypt(
      { name: 'AES-GCM', iv: buf(nonce), additionalData: buf(aad) },
      k,
      buf(sealed),
    );
    return new Uint8Array(out);
  } catch {
    throw new CryptoError('auth_failed', 'AES-GCM authentication failed');
  }
}
