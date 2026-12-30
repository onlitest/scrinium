/**
 * Re-encryption of the records of a rotated key (US-11, spec fetta-4 §7).
 *
 * Every function rejects with a `CryptoError` if the record does not open with
 * the old key: the caller must then stop and send nothing. Plaintext buffers
 * are zeroed before returning.
 */
import { lookupValue, StudentProfile } from '../students/profile';
import { aiIdIndex } from './ai-id';
import { Bytes, fromUtf8 } from './encoding';
import { open, seal } from './envelope';
import { CryptoError } from './errors';
import { lookupHmac } from './hmac';

/** A student as stored under the registry key. */
export interface RegistryRecord {
  id: string;
  encryptedProfile: Bytes;
}

/** A student re-encrypted with the new registry key. */
export interface RotatedRegistryRecord {
  id: string;
  encryptedProfile: Bytes;
  /** Null if the student has neither a register code nor an email. */
  lookupHmac: Bytes | null;
}

/** A credential as stored under the initiative key. */
export interface CredentialRecord {
  id: string;
  aiIdEnc: Bytes;
  initialPasswordEnc: Bytes | null;
}

/** A credential re-encrypted with the new initiative key. */
export interface RotatedCredential extends CredentialRecord {
  aiIdIndex: Bytes;
}

/**
 * Re-encrypts a student profile. The JSON text is unchanged, byte by byte; the
 * blind index is computed again because it depends on the key.
 */
export async function rotateRegistryRecord(
  r: RegistryRecord,
  oldKey: Bytes,
  newKey: Bytes,
): Promise<RotatedRegistryRecord> {
  const plaintext = await open(oldKey, r.encryptedProfile);
  try {
    const value = lookupValue(parseProfile(plaintext));
    return {
      id: r.id,
      encryptedProfile: await seal(newKey, plaintext),
      lookupHmac: value === null ? null : await lookupHmac(newKey, value),
    };
  } finally {
    plaintext.fill(0);
  }
}

/** Re-encrypts a credential: same pseudonym and password, new index. */
export async function rotateCredential(
  c: CredentialRecord,
  oldKey: Bytes,
  newKey: Bytes,
): Promise<RotatedCredential> {
  const aiId = await open(oldKey, c.aiIdEnc);
  try {
    return {
      id: c.id,
      aiIdEnc: await seal(newKey, aiId),
      aiIdIndex: await aiIdIndex(newKey, aiId),
      initialPasswordEnc:
        c.initialPasswordEnc && (await reseal(c.initialPasswordEnc, oldKey, newKey)),
    };
  } finally {
    aiId.fill(0);
  }
}

async function reseal(envelope: Bytes, oldKey: Bytes, newKey: Bytes): Promise<Bytes> {
  const plaintext = await open(oldKey, envelope);
  try {
    return await seal(newKey, plaintext);
  } finally {
    plaintext.fill(0);
  }
}

function parseProfile(plaintext: Bytes): StudentProfile {
  try {
    const profile: unknown = JSON.parse(fromUtf8(plaintext));
    if (typeof profile === 'object' && profile !== null) return profile;
  } catch {
    // Reported below, without the plaintext in the message.
  }
  throw new CryptoError('malformed', 'the envelope does not contain a student profile');
}
