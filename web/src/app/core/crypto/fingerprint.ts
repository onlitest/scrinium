/**
 * Fingerprint and attestation of a user's public key (spec fetta-3 §5.1).
 *
 * The principal compares the fingerprint with the one shown to the user once;
 * the attestation, a MAC under a key the server does not have, remembers that
 * check, so the server cannot swap the public key later.
 */
import { encodeCrockford } from './crockford';
import { Bytes, concatBytes, utf8 } from './encoding';
import { CryptoError } from './errors';
import { PUBLIC_KEY_LENGTH } from './keys';
import { hkdf, hmacSha256, sha256 } from './primitives';

/** Characters of a fingerprint: 20 × 5 = 100 bits. */
const FINGERPRINT_LENGTH = 20;
/** Bytes that hold the first 100 bits, and the bits to drop at their end. */
const FINGERPRINT_BYTES = 13;
const FINGERPRINT_EXTRA_BITS = 4n;

/**
 * Fingerprint of a public key: the first 100 bits of
 * `SHA-256("scrinium/public-key" ‖ publicKey)` in Crockford base32, as 5
 * groups of 4 characters joined by `-`.
 *
 * @throws CryptoError('malformed') if `publicKey` is not an uncompressed
 *   P-256 point (65 bytes starting with 0x04).
 */
export async function publicKeyFingerprint(publicKey: Bytes): Promise<string> {
  if (publicKey.length !== PUBLIC_KEY_LENGTH || publicKey[0] !== 0x04) {
    throw new CryptoError('malformed', 'not an uncompressed P-256 public key');
  }
  const digest = await sha256(concatBytes(utf8('scrinium/public-key'), publicKey));
  let bits = 0n;
  for (const byte of digest.subarray(0, FINGERPRINT_BYTES)) bits = (bits << 8n) | BigInt(byte);
  const digits = encodeCrockford(bits >> FINGERPRINT_EXTRA_BITS, FINGERPRINT_LENGTH);
  return digits.match(/.{4}/g)!.join('-');
}

/**
 * Attestation that `publicKey` belongs to `userId`:
 * `HMAC-SHA-256(HKDF-SHA-256(registryKey, salt empty, info "scrinium/key-attestation", 32),
 * userId as UTF-8 ‖ publicKey)`; 32 bytes.
 */
export async function attestPublicKey(
  registryKey: Bytes,
  userId: string,
  publicKey: Bytes,
): Promise<Bytes> {
  const macKey = await hkdf(registryKey, 'scrinium/key-attestation');
  try {
    return await hmacSha256(macKey, concatBytes(utf8(userId), publicKey));
  } finally {
    macKey.fill(0);
  }
}

/**
 * True if `attestation` is the one of {@link attestPublicKey} for the same
 * arguments. Constant-time comparison; false for a wrong length.
 */
export async function verifyAttestation(
  registryKey: Bytes,
  userId: string,
  publicKey: Bytes,
  attestation: Bytes,
): Promise<boolean> {
  const expected = await attestPublicKey(registryKey, userId, publicKey);
  if (attestation.length !== expected.length) return false;
  let diff = 0;
  for (let i = 0; i < expected.length; i++) diff |= expected[i] ^ attestation[i];
  return diff === 0;
}
