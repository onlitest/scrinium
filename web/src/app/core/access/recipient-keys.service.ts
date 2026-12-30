import { inject, Injectable } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { GrantsApi, User, UsersApi } from '../api';
import {
  attestPublicKey,
  type Bytes,
  fromBase64Url,
  publicKeyFingerprint,
  toBase64Url,
  verifyAttestation,
  wrapKey,
} from '../crypto';
import { KeyringService } from '../session/keyring.service';

/**
 * Whether a principal has already compared the fingerprint of a user's public
 * key: `verified`; `missing` (never compared); `mismatch` (the attestation is
 * not the one of this key, which may have been swapped).
 */
export type KeyCheck = 'verified' | 'missing' | 'mismatch';

/** What identifies the owner of a public key: a `User`, or a key holder of a snapshot. */
export type KeyOwner = Pick<User, 'id' | 'public_key' | 'key_attestation'>;

/** Largest number of initiative keys in a delivery. */
const MAX_INITIATIVE_KEYS = 100;

/**
 * Wraps keys for other users from the principal's browser (US-06, US-07,
 * spec fetta-3 §5.1). The public key comes from the server, so nothing may be
 * wrapped for it unless {@link check} says `verified` or the principal has
 * just compared the fingerprint. Every method works on the `User` it is
 * given: pass the same object to the check and to the wrapping.
 */
@Injectable({ providedIn: 'root' })
export class RecipientKeysService {
  private readonly api = inject(UsersApi);
  private readonly grantsApi = inject(GrantsApi);
  private readonly keyring = inject(KeyringService);

  /** Checks the stored attestation against the registry key. */
  async check(user: KeyOwner): Promise<KeyCheck> {
    if (!user.key_attestation) return 'missing';
    const valid = await verifyAttestation(
      this.keyring.registryKey(),
      user.id,
      publicKeyOf(user),
      fromBase64Url(user.key_attestation),
    );
    return valid ? 'verified' : 'mismatch';
  }

  /** Fingerprint to compare with the one the user reads on their screen. */
  async fingerprint(user: KeyOwner): Promise<string> {
    return publicKeyFingerprint(publicKeyOf(user));
  }

  /**
   * Delivers the registry key and the key of `schoolYearId`, with a new
   * attestation. Gives back too the keys of the initiatives that a
   * reactivation took away (spec fetta-6 §4.4). Only after the check
   * described above.
   *
   * @returns how many initiatives stay without a key, because this principal
   *   does not hold it.
   * @throws the HTTP error (`409 user_not_active`, `409 public_key_mismatch`,
   *   `409 year_not_open`, `409 stale_snapshot`), or an Error if a key is not available here.
   */
  async deliver(user: User, schoolYearId: string): Promise<number> {
    const registryKey = this.keyring.registryKey();
    const yearKey = this.keyring.yearKey(schoolYearId);
    const publicKey = publicKeyOf(user);
    const grants = await firstValueFrom(this.grantsApi.listForUser(user.id, schoolYearId));
    const missing = grants.filter((g) => g.key_missing).map((g) => g.initiative_id);
    const held = missing
      .filter((id) => this.keyring.hasInitiativeKey(id))
      .slice(0, MAX_INITIATIVE_KEYS);
    const [wrappedRegistryKey, wrappedYearKey, attestation, initiatives] = await Promise.all([
      wrapKey(registryKey, publicKey),
      wrapKey(yearKey, publicKey),
      attestPublicKey(registryKey, user.id, publicKey),
      Promise.all(
        held.map(async (id) => ({
          id,
          wrapped_key: toBase64Url(await wrapKey(this.keyring.initiativeKey(id), publicKey)),
        })),
      ),
    ]);
    await firstValueFrom(
      this.api.deliverKeys(user.id, {
        public_key: toBase64Url(publicKey),
        wrapped_registry_key: toBase64Url(wrappedRegistryKey),
        school_year_id: schoolYearId,
        wrapped_year_key: toBase64Url(wrappedYearKey),
        key_attestation: toBase64Url(attestation),
        ...(initiatives.length > 0 ? { initiatives } : {}),
      }),
    );
    return missing.length - held.length;
  }

  /** The key of an initiative wrapped for `user`. Only after the check described above. */
  async wrapInitiativeKey(
    user: User,
    initiativeId: string,
  ): Promise<{ public_key: string; wrapped_key: string }> {
    const publicKey = publicKeyOf(user);
    const wrapped = await wrapKey(this.keyring.initiativeKey(initiativeId), publicKey);
    return { public_key: toBase64Url(publicKey), wrapped_key: toBase64Url(wrapped) };
  }
}

function publicKeyOf(user: KeyOwner): Bytes {
  if (!user.public_key) throw new Error('The user has no public key');
  return fromBase64Url(user.public_key);
}
