/**
 * User and recovery key pairs (spec fetta-1 §4, §5).
 *
 * Private key: 32-byte P-256 scalar. Public key: 65-byte uncompressed point
 * (`0x04 ‖ x(32) ‖ y(32)`).
 */
import { p256 } from '@noble/curves/nist.js';
import { Bytes } from './encoding';
import { CryptoError } from './errors';
import { open, seal } from './envelope';

/** A P-256 key pair. */
export interface KeyPair {
  /** 32-byte scalar. */
  privateKey: Bytes;
  /** 65-byte uncompressed point. */
  publicKey: Bytes;
}

/** Length in bytes of an uncompressed P-256 public key. */
export const PUBLIC_KEY_LENGTH = 65;

/** Generates a new random P-256 key pair. */
export async function generateKeyPair(): Promise<KeyPair> {
  const privateKey = p256.utils.randomSecretKey();
  return { privateKey, publicKey: publicKeyFromPrivate(privateKey) };
}

/**
 * Computes the uncompressed public point of a private scalar.
 *
 * @throws CryptoError('malformed') if the scalar is not a valid P-256 key.
 */
export function publicKeyFromPrivate(privateKey: Bytes): Bytes {
  try {
    return p256.getPublicKey(privateKey, false);
  } catch {
    throw new CryptoError('malformed', 'invalid P-256 private key');
  }
}

/** Encrypts the private key with the unlock key: a regular envelope (= {@link seal}). */
export function encryptPrivateKey(privateKey: Bytes, unlockKey: Bytes): Promise<Bytes> {
  return seal(unlockKey, privateKey);
}

/**
 * Decrypts the private key.
 *
 * @throws CryptoError('key_mismatch') when the unlock key is wrong (wrong
 *   password), plus the other errors of {@link open}.
 */
export function decryptPrivateKey(envelope: Bytes, unlockKey: Bytes): Promise<Bytes> {
  return open(unlockKey, envelope);
}
