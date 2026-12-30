import { inject, Injectable } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import {
  BackupsApi,
  KeysApi,
  StudentCleanup,
  StudentCleanupResult,
  StudentsApi,
} from '../../../core/api';
import { HolderToCompare, KeyHoldersService } from '../../../core/access/key-holders.service';
import { NewKeysService } from '../../../core/access/new-keys.service';
import { RegistryRotationService } from '../../../core/access/registry-rotation.service';
import { generateDataKey } from '../../../core/crypto';
import { KeyringService } from '../../../core/session/keyring.service';
import { StepUpService } from '../../../core/session/step-up.service';

/** `compare`: nothing was deleted, these fingerprints have to be compared first. */
export type CleanupOutcome =
  | { status: 'done'; result: StudentCleanupResult }
  | { status: 'compare'; holders: HolderToCompare[] };

/**
 * Cleanup of the students who take part in no initiative in progress (US-15,
 * spec fetta-5 §5): a rotation of the registry key that re-encrypts only the
 * students who remain, so that the old key opens nothing that is still in use.
 */
@Injectable()
export class StudentCleanupService {
  private readonly api = inject(StudentsApi);
  private readonly keysApi = inject(KeysApi);
  private readonly backupsApi = inject(BackupsApi);
  private readonly holders = inject(KeyHoldersService);
  private readonly rotation = inject(RegistryRotationService);
  private readonly newKeys = inject(NewKeysService);
  private readonly keyring = inject(KeyringService);
  private readonly stepUp = inject(StepUpService);

  preview(): Promise<StudentCleanup> {
    return firstValueFrom(this.api.cleanupPreview());
  }

  /** A preview: {@link cleanUp} checks again on the snapshot. */
  holdersToCompare(): Promise<HolderToCompare[]> {
    return this.holders.registryPreview();
  }

  /**
   * Deletes exactly `studentIds`, those the principal has seen, with step-up.
   *
   * @throws StepUpCancelled, the HTTP error (`409 stale_snapshot` if the list
   *   is no longer the same), or a CryptoError if a student who remains does
   *   not open: in every case but a lost answer nothing was deleted.
   */
  async cleanUp(studentIds: string[], compared: ReadonlySet<string>): Promise<CleanupOutcome> {
    // A copy: the keyring zeroes its own if it locks for inactivity halfway through.
    const oldKey = this.keyring.registryKey().slice();
    const newKey = generateDataKey();
    try {
      const snapshot = await this.stepUp.run(() => firstValueFrom(this.keysApi.registrySnapshot()));
      const holders = await this.holders.missingComparisons(snapshot.holders, compared);
      if (holders.length > 0) return { status: 'compare', holders };
      const deleted = new Set(studentIds);
      const kept = snapshot.students.filter((student) => !deleted.has(student.id));
      const rotation = await this.rotation.build({ ...snapshot, students: kept }, oldKey, newKey);
      const result = await this.newKeys.send(
        () => this.api.cleanUp({ ...rotation, delete_student_ids: studentIds }),
        () => ({ registryKey: newKey }),
      );
      return { status: 'done', result };
    } finally {
      oldKey.fill(0);
      newKey.fill(0);
    }
  }

  /** Writes and verifies a backup, if the one after the cleanup failed. */
  async backUp(): Promise<void> {
    await firstValueFrom(this.backupsApi.create());
  }

  /** Deletes the backups that still contain the deleted students, with step-up. */
  async deletePreviousBackups(): Promise<void> {
    await this.stepUp.run(() => firstValueFrom(this.backupsApi.cleanUp()));
  }
}
