import { inject, Injectable, OnDestroy, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { SchoolYear, SchoolYearsApi } from '../../core/api';
import {
  Bytes,
  checkCodeHash,
  fromBase64Url,
  generateRecoveryKit,
  RecoveryKit,
  toBase64Url,
  wipeRecoveryKit,
  wrapKeyBase64,
} from '../../core/crypto';
import { KeyringService } from '../../core/session/keyring.service';
import { StepUpService } from '../../core/session/step-up.service';
import { CurrentYearService } from '../../core/years/current-year.service';
import { canonicalCheckCode } from '../recovery-sheet/check-code';

/** A key needed for the new sheet is not held by this principal. */
export class MissingKeysError extends Error {
  /** @param names - What the missing keys belong to, for the message. */
  constructor(readonly names: string[]) {
    super('Keys needed for the recovery sheet are missing');
    this.name = 'MissingKeysError';
  }
}

/** The new sheet of a year, to print and verify. */
export interface RenewedSheet {
  year: SchoolYear;
  kit: RecoveryKit;
}

/**
 * New recovery sheet of an open year (US-34, spec fetta-4 §5): a new recovery
 * key pair, the same epoch key. Provided by the page: the sheet lives only as
 * long as the page and its keys are wiped on destroy.
 */
@Injectable()
export class RecoverySheetRenewalService implements OnDestroy {
  private readonly api = inject(SchoolYearsApi);
  private readonly keyring = inject(KeyringService);
  private readonly stepUp = inject(StepUpService);
  private readonly currentYear = inject(CurrentYearService);

  private readonly current = signal<RenewedSheet | null>(null);
  /** The sheet to print and verify, if any. */
  readonly sheet = this.current.asReadonly();

  /**
   * Replaces the sheet of `year`, with step-up. When it resolves the previous
   * sheet no longer works for the recovery.
   *
   * @throws MissingKeysError, StepUpCancelled or the HTTP error.
   */
  async renew(year: SchoolYear): Promise<void> {
    if (!this.keyring.hasYearKey(year.id)) await this.keyring.refresh();
    if (!this.keyring.hasYearKey(year.id)) throw new MissingKeysError([`anno ${year.label}`]);
    const { epoch_key, initiatives } = await this.stepUp.run(() =>
      firstValueFrom(this.api.prepareRecoverySheet(year.id)),
    );
    const kit = await generateRecoveryKit(fromBase64Url(epoch_key));
    try {
      await this.requireInitiativeKeys(initiatives);
      const wrap = (key: Bytes): Promise<string> => wrapKeyBase64(key, kit.recoveryPublicKey);
      const request = {
        recovery_public_key: toBase64Url(kit.recoveryPublicKey),
        recovery_check_hash: toBase64Url(await checkCodeHash(kit.checkCode)),
        wrapped_year_key: await wrap(this.keyring.yearKey(year.id)),
        wrapped_registry_key: await wrap(this.keyring.registryKey()),
        initiatives: await Promise.all(
          initiatives.map(async ({ id }) => ({
            id,
            wrapped_key: await wrap(this.keyring.initiativeKey(id)),
          })),
        ),
      };
      await this.stepUp.run(() => firstValueFrom(this.api.replaceRecoverySheet(year.id, request)));
      const renewed = {
        ...year,
        recovery_public_key: request.recovery_public_key,
        recovery_verified: false,
      };
      // New initiatives wrap their key for the recovery key of the cached year.
      this.currentYear.put(renewed);
      this.current.set({ year: renewed, kit });
    } catch (error) {
      wipeRecoveryKit(kit);
      throw error;
    }
    // The other sessions were closed: this one goes on with up-to-date keys.
    await this.keyring.refresh().catch(() => undefined);
  }

  /** Checks the code read from the printed sheet. */
  async verify(checkCode: string): Promise<void> {
    const sheet = this.current();
    if (!sheet) throw new Error('No recovery sheet');
    await firstValueFrom(this.api.verifyRecovery(sheet.year.id, canonicalCheckCode(checkCode)));
    this.currentYear.put({ ...sheet.year, recovery_verified: true });
  }

  /** Forgets the sheet and wipes its keys. */
  close(): void {
    const sheet = this.current();
    if (sheet) wipeRecoveryKit(sheet.kit);
    this.current.set(null);
  }

  ngOnDestroy(): void {
    this.close();
  }

  private async requireInitiativeKeys(initiatives: { id: string; name: string }[]): Promise<void> {
    const missing = () => initiatives.filter(({ id }) => !this.keyring.hasInitiativeKey(id));
    if (missing().length > 0) await this.keyring.refresh(); // Granted after the unlock.
    if (missing().length > 0) throw new MissingKeysError(missing().map(({ name }) => name));
  }
}
