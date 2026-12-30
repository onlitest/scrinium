/**
 * Machine-readable reason of a {@link CryptoError}.
 *
 * - `malformed`: the input does not have the expected format (wrong version
 *   byte, wrong length, invalid base64url, invalid curve point…).
 * - `key_mismatch`: the envelope was sealed with another key (its `key_id`
 *   differs from the key supplied). With the unlock key this means
 *   "wrong password".
 * - `auth_failed`: AES-GCM authentication failed (tampered data, or a
 *   wrapped key addressed to another recipient).
 * - `invalid_word`: a recovery word is not in the Italian BIP-39 word list.
 * - `invalid_checksum`: the recovery words fail the BIP-39 checksum.
 */
export type CryptoErrorCode =
  'malformed' | 'key_mismatch' | 'auth_failed' | 'invalid_word' | 'invalid_checksum';

/**
 * The only error type thrown (or used to reject) by the crypto module.
 * Messages never contain key material or plaintext.
 */
export class CryptoError extends Error {
  /** Why the operation failed; stable, meant for program logic and UI mapping. */
  readonly code: CryptoErrorCode;

  constructor(code: CryptoErrorCode, message: string = code) {
    super(message);
    this.name = 'CryptoError';
    this.code = code;
  }
}
