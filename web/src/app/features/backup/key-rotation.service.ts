import { inject, Injectable } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { InitiativeRotation, InitiativeSnapshot, KeysApi, RotationResult } from '../../core/api';
import { HolderToCompare, KeyHoldersService } from '../../core/access/key-holders.service';
import { NewKeysService } from '../../core/access/new-keys.service';
import { RegistryRotationService } from '../../core/access/registry-rotation.service';
import { mapInBatches } from '../../core/batches';
import {
  Bytes,
  fromBase64Url,
  generateDataKey,
  keyIdOf,
  rotateCredential,
  toBase64Url,
  wrapKeyBase64,
} from '../../core/crypto';
import { KeyringService } from '../../core/session/keyring.service';
import { StepUpService } from '../../core/session/step-up.service';

/** The key to rotate. */
export type RotationTarget =
  { kind: 'registry'; name: string } | { kind: 'initiative'; id: string; name: string };

/** `compare`: nothing was sent, these fingerprints have to be compared first. */
export type RotationOutcome =
  { status: 'done'; result: RotationResult } | { status: 'compare'; holders: HolderToCompare[] };

/**
 * Rotation of the registry key and of the initiative keys (US-11, spec
 * fetta-4 §6–§7): downloads a snapshot, re-encrypts it in the browser with a
 * new key, wraps that key for the remaining holders and for the recovery
 * sheets, and sends everything back at once.
 */
@Injectable()
export class KeyRotationService {
  private readonly api = inject(KeysApi);
  private readonly holders = inject(KeyHoldersService);
  private readonly registry = inject(RegistryRotationService);
  private readonly newKeys = inject(NewKeysService);
  private readonly keyring = inject(KeyringService);
  private readonly stepUp = inject(StepUpService);

  /**
   * The holders to compare, as far as the lists of users and grants tell: lets
   * the dialog show them at once. {@link rotate} checks again on the snapshot.
   */
  holdersToCompare(target: RotationTarget): Promise<HolderToCompare[]> {
    return target.kind === 'registry'
      ? this.holders.registryPreview()
      : this.holders.initiativePreview(target.id);
  }

  /**
   * Rotates the key, with step-up. `compared` holds the `comparedKey` of the
   * fingerprints the principal has confirmed: if another one is needed nothing
   * is sent.
   *
   * @throws StepUpCancelled, the HTTP error, or a CryptoError if a record does
   *   not open: in every case but a lost answer the old key is still valid.
   */
  async rotate(target: RotationTarget, compared: ReadonlySet<string>): Promise<RotationOutcome> {
    if (target.kind === 'initiative' && !this.keyring.hasInitiativeKey(target.id)) {
      await this.keyring.refresh(); // Granted after the unlock.
    }
    // A copy: the keyring zeroes its own if it locks for inactivity halfway through.
    const oldKey = (
      target.kind === 'registry'
        ? this.keyring.registryKey()
        : this.keyring.initiativeKey(target.id)
    ).slice();
    const newKey = generateDataKey();
    try {
      return target.kind === 'registry'
        ? await this.rotateRegistry(oldKey, newKey, compared)
        : await this.rotateInitiative(target.id, oldKey, newKey, compared);
    } finally {
      oldKey.fill(0);
      newKey.fill(0);
    }
  }

  private async rotateRegistry(
    oldKey: Bytes,
    newKey: Bytes,
    compared: ReadonlySet<string>,
  ): Promise<RotationOutcome> {
    const snapshot = await this.stepUp.run(() => firstValueFrom(this.api.registrySnapshot()));
    const holders = await this.holders.missingComparisons(snapshot.holders, compared);
    if (holders.length > 0) return { status: 'compare', holders };
    const rotation = await this.registry.build(snapshot, oldKey, newKey);
    const result = await this.newKeys.send(
      () => this.api.rotateRegistry(rotation),
      () => ({ registryKey: newKey }),
    );
    return { status: 'done', result };
  }

  private async rotateInitiative(
    id: string,
    oldKey: Bytes,
    newKey: Bytes,
    compared: ReadonlySet<string>,
  ): Promise<RotationOutcome> {
    const snapshot = await this.stepUp.run(() => firstValueFrom(this.api.initiativeSnapshot(id)));
    const holders = await this.holders.missingComparisons(snapshot.holders, compared);
    if (holders.length > 0) return { status: 'compare', holders };
    const rotation = await this.initiativeRotation(snapshot, oldKey, newKey);
    const result = await this.newKeys.send(
      () => this.api.rotateInitiative(id, rotation),
      () => ({ initiativeKeys: { [id]: newKey } }),
    );
    return { status: 'done', result };
  }

  private async initiativeRotation(
    snapshot: InitiativeSnapshot,
    oldKey: Bytes,
    newKey: Bytes,
  ): Promise<InitiativeRotation> {
    const credentials = await mapInBatches(snapshot.credentials, async (c) => {
      const record = {
        id: c.id,
        aiIdEnc: fromBase64Url(c.ai_id_enc),
        initialPasswordEnc: c.initial_password_enc ? fromBase64Url(c.initial_password_enc) : null,
      };
      const rotated = await rotateCredential(record, oldKey, newKey);
      return {
        id: rotated.id,
        ai_id_enc: toBase64Url(rotated.aiIdEnc),
        ai_id_index: toBase64Url(rotated.aiIdIndex),
        initial_password_enc: rotated.initialPasswordEnc && toBase64Url(rotated.initialPasswordEnc),
      };
    });
    return {
      revision: snapshot.revision,
      key_id: toBase64Url(await keyIdOf(newKey)),
      credentials,
      holders: await this.holders.wrapFor(snapshot.holders, newKey),
      wrapped_key_recovery: await wrapKeyBase64(
        newKey,
        fromBase64Url(snapshot.recovery_public_key),
      ),
    };
  }
}
