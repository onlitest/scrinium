import { inject, Injectable } from '@angular/core';
import { RegistryRotation, RegistrySnapshot } from '../api';
import {
  attestPublicKey,
  Bytes,
  fromBase64Url,
  rotateRegistryRecord,
  toBase64Url,
  wrapKeyBase64,
} from '../crypto';
import { mapInBatches } from '../batches';
import { KeyHoldersService } from './key-holders.service';

/**
 * Re-encrypts everything that depends on the registry key (spec fetta-4
 * §6–§7), for the rotation and for the cleanup of the students. Only after the
 * comparison of the holders' fingerprints.
 */
@Injectable({ providedIn: 'root' })
export class RegistryRotationService {
  private readonly holders = inject(KeyHoldersService);

  /** @throws CryptoError if a student does not open with `oldKey`: nothing may be sent. */
  async build(snapshot: RegistrySnapshot, oldKey: Bytes, newKey: Bytes): Promise<RegistryRotation> {
    const students = await mapInBatches(snapshot.students, async (s) => {
      const record = { id: s.id, encryptedProfile: fromBase64Url(s.encrypted_profile) };
      const rotated = await rotateRegistryRecord(record, oldKey, newKey);
      return {
        id: rotated.id,
        encrypted_profile: toBase64Url(rotated.encryptedProfile),
        lookup_hmac: rotated.lookupHmac && toBase64Url(rotated.lookupHmac),
      };
    });
    const holders = await mapInBatches(snapshot.holders, async (holder) => {
      const publicKey = this.holders.publicKeyFor(holder);
      return {
        user_id: holder.user_id,
        wrapped_key: await wrapKeyBase64(newKey, publicKey),
        key_attestation: toBase64Url(await attestPublicKey(newKey, holder.user_id, publicKey)),
      };
    });
    const years = await mapInBatches(snapshot.school_years, async (year) => ({
      id: year.id,
      wrapped_registry_key: await wrapKeyBase64(newKey, fromBase64Url(year.recovery_public_key)),
    }));
    return { revision: snapshot.revision, students, holders, school_years: years };
  }
}
