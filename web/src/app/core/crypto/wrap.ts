/**
 * Key wrapping with ECIES on P-256 (spec fetta-1 §4 `WrappedKey`, §5).
 *
 * Layout (126 bytes): `0x01 ‖ ephemeral_pub(65) ‖ nonce(12) ‖ ciphertext(32) ‖ tag(16)`.
 *
 * ```
 * shared = x-coordinate of ECDH(ephemeral_priv, recipient_pub)
 * kek    = HKDF-SHA-256(shared, salt = ephemeral_pub ‖ recipient_pub, info "scrinium/wrap", 32)
 * body   = AES-256-GCM(kek, nonce, dataKey, AAD = 0x01 ‖ ephemeral_pub)
 * ```
 */
import { p256 } from '@noble/curves/nist.js';
import { Bytes, concatBytes, toBase64Url } from './encoding';
import { CryptoError } from './errors';
import { PUBLIC_KEY_LENGTH, publicKeyFromPrivate } from './keys';
import {
  aesGcmDecrypt,
  aesGcmEncrypt,
  hkdf,
  KEY_LENGTH,
  NONCE_LENGTH,
  randomBytes,
  TAG_LENGTH,
} from './primitives';

/** Version byte of the wrapped key format. */
export const WRAPPED_KEY_VERSION = 0x01;
/** Exact length in bytes of a wrapped key. */
export const WRAPPED_KEY_LENGTH = 1 + PUBLIC_KEY_LENGTH + NONCE_LENGTH + KEY_LENGTH + TAG_LENGTH;

const NONCE_OFFSET = 1 + PUBLIC_KEY_LENGTH;
const BODY_OFFSET = NONCE_OFFSET + NONCE_LENGTH;

/** ECDH x-coordinate; invalid points or scalars become CryptoError('malformed'). */
function ecdhX(privateKey: Bytes, publicKey: Bytes): Bytes {
  try {
    return p256.getSharedSecret(privateKey, publicKey, true).slice(1);
  } catch {
    throw new CryptoError('malformed', 'invalid P-256 key');
  }
}

async function deriveKek(
  privateKey: Bytes,
  peerPublicKey: Bytes,
  ephemeralPub: Bytes,
  recipientPub: Bytes,
): Promise<Bytes> {
  const shared = ecdhX(privateKey, peerPublicKey);
  try {
    return await hkdf(shared, 'scrinium/wrap', concatBytes(ephemeralPub, recipientPub));
  } finally {
    shared.fill(0);
  }
}

function aadFor(ephemeralPub: Bytes): Bytes {
  return concatBytes(new Uint8Array([WRAPPED_KEY_VERSION]), ephemeralPub);
}

/**
 * Wraps a 32-byte data key for a recipient's public key, with a fresh
 * ephemeral key pair and nonce on every call.
 *
 * @throws CryptoError('malformed') if the data key is not 32 bytes or the
 *   public key is not a valid P-256 point.
 */
export async function wrapKey(dataKey: Bytes, recipientPublicKey: Bytes): Promise<Bytes> {
  if (dataKey.length !== KEY_LENGTH)
    throw new CryptoError('malformed', 'data key must be 32 bytes');
  const ephemeralPriv = p256.utils.randomSecretKey();
  try {
    const ephemeralPub = publicKeyFromPrivate(ephemeralPriv);
    const kek = await deriveKek(
      ephemeralPriv,
      recipientPublicKey,
      ephemeralPub,
      recipientPublicKey,
    );
    const nonce = randomBytes(NONCE_LENGTH);
    try {
      const body = await aesGcmEncrypt(kek, nonce, dataKey, aadFor(ephemeralPub));
      return concatBytes(new Uint8Array([WRAPPED_KEY_VERSION]), ephemeralPub, nonce, body);
    } finally {
      kek.fill(0);
    }
  } finally {
    ephemeralPriv.fill(0);
  }
}

/** {@link wrapKey} in the text form of the API. */
export async function wrapKeyBase64(dataKey: Bytes, recipientPublicKey: Bytes): Promise<string> {
  return toBase64Url(await wrapKey(dataKey, recipientPublicKey));
}

/**
 * Unwraps a data key with the recipient's private key.
 *
 * @throws CryptoError('malformed') wrong length, version byte or ephemeral
 *   point; ('auth_failed') wrong private key or tampered data.
 */
export async function unwrapKey(wrapped: Bytes, recipientPrivateKey: Bytes): Promise<Bytes> {
  if (wrapped.length !== WRAPPED_KEY_LENGTH || wrapped[0] !== WRAPPED_KEY_VERSION) {
    throw new CryptoError('malformed', 'not a valid wrapped key');
  }
  const ephemeralPub = wrapped.subarray(1, NONCE_OFFSET);
  const nonce = wrapped.subarray(NONCE_OFFSET, BODY_OFFSET);
  const recipientPub = publicKeyFromPrivate(recipientPrivateKey);
  const kek = await deriveKek(recipientPrivateKey, ephemeralPub, ephemeralPub, recipientPub);
  try {
    return await aesGcmDecrypt(kek, nonce, wrapped.subarray(BODY_OFFSET), aadFor(ephemeralPub));
  } finally {
    kek.fill(0);
  }
}
