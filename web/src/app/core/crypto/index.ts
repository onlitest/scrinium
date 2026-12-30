/**
 * Client-side cryptography of Scrinium (spec docs/specs/fetta-1.md §4–§5).
 *
 * Pure functions on top of Web Crypto, hash-wasm (Argon2id), @noble/curves
 * (P-256) and @scure/bip39. No Angular dependency. Every function that fails
 * on bad input throws or rejects with a {@link CryptoError}.
 */
export { type Bytes, fromBase64Url, fromUtf8, toBase64Url, utf8 } from './encoding';
export { CryptoError, type CryptoErrorCode } from './errors';
export { generateDataKey, keyIdOf, open, openJson, seal, sealJson } from './envelope';
export {
  type Argon2Params,
  derivePasswordSecrets,
  type PasswordSecrets,
  type PasswordStrength,
  isAcceptablePassword,
  MIN_PASSWORD_LENGTH,
  missingCharacters,
  type MissingCharacter,
  passwordStrength,
} from './password';
export {
  decryptPrivateKey,
  encryptPrivateKey,
  generateKeyPair,
  type KeyPair,
  publicKeyFromPrivate,
} from './keys';
export { unwrapKey, wrapKey, wrapKeyBase64 } from './wrap';
export { attestPublicKey, publicKeyFingerprint, verifyAttestation } from './fingerprint';
export { lookupHmac } from './hmac';
export {
  bytesToWords,
  checkCodeHash,
  computeCheckCode,
  generateRecoveryKit,
  isRecoveryWord,
  normalizeCheckCode,
  RECOVERY_WORD_COUNT,
  RECOVERY_WORDS,
  type RecoveryKit,
  wipeRecoveryKit,
  wordsToBytes,
} from './recovery';
export {
  AI_ID_LENGTH,
  type AiIdFormat,
  aiIdIndex,
  aiIdPattern,
  formatAiId,
  generateAiId,
  parseAiId,
} from './ai-id';
export {
  generateInitialPassword,
  INITIAL_PASSWORD_LENGTH,
  PASSWORD_ALPHABET,
  passwordGroups,
} from './initial-password';
export {
  type CredentialRecord,
  type RegistryRecord,
  rotateCredential,
  type RotatedCredential,
  type RotatedRegistryRecord,
  rotateRegistryRecord,
} from './rotation';
export { newCredential, type SealedCredential } from './credential';
export { extendCredential, type RenewedCredential, replaceCredential } from './renewal';
