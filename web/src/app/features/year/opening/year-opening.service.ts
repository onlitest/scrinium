import { inject, Injectable, OnDestroy, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { MeApi, OpenSchoolYearRequest, SchoolYear, SchoolYearsApi } from '../../../core/api';
import {
  checkCodeHash,
  fromBase64Url,
  generateDataKey,
  generateRecoveryKit,
  RecoveryKit,
  toBase64Url,
  wipeRecoveryKit,
  wrapKeyBase64,
} from '../../../core/crypto';
import { KeyringService } from '../../../core/session/keyring.service';
import { CurrentYearService } from '../../../core/years/current-year.service';
import { canonicalCheckCode } from '../../recovery-sheet/check-code';

/** A school year just opened, with the material of its recovery sheet. */
export interface OpenedYear {
  year: SchoolYear;
  kit: RecoveryKit;
}

/**
 * Opens a school year with keys generated in the browser (US-09, US-10): in
 * the first run and on `/anno`. Provided by the component that shows the
 * sheet, whose keys live only as long and are wiped on destroy.
 */
@Injectable()
export class YearOpeningService implements OnDestroy {
  private readonly yearsApi = inject(SchoolYearsApi);
  private readonly meApi = inject(MeApi);
  private readonly keyring = inject(KeyringService);
  private readonly currentYear = inject(CurrentYearService);

  private readonly current = signal<OpenedYear | null>(null);
  /** The year just opened and its sheet, to print and verify. */
  readonly opened = this.current.asReadonly();

  /**
   * Generates the recovery kit, the year key and, if the school has none, the
   * registry key; wraps them for the user and for recovery; opens the year. The
   * new keys are added to the (unlocked) keyring.
   */
  async open(label: string): Promise<void> {
    const material = await firstValueFrom(this.meApi.keys());
    const userPublicKey = fromBase64Url(material.public_key);
    const kit = await generateRecoveryKit();
    const yearKey = generateDataKey();
    const newRegistryKey = material.registry_key === null ? generateDataKey() : null;

    let year: SchoolYear;
    try {
      const registryKey = newRegistryKey ?? this.keyring.registryKey();
      const request: OpenSchoolYearRequest = {
        label: label.trim(),
        recovery_public_key: toBase64Url(kit.recoveryPublicKey),
        recovery_check_hash: toBase64Url(await checkCodeHash(kit.checkCode)),
        epoch_key: toBase64Url(kit.epochKey),
        wrapped_year_key_for_user: await wrapKeyBase64(yearKey, userPublicKey),
        wrapped_year_key_for_recovery: await wrapKeyBase64(yearKey, kit.recoveryPublicKey),
        wrapped_registry_key_for_recovery: await wrapKeyBase64(registryKey, kit.recoveryPublicKey),
      };
      if (newRegistryKey) {
        request.wrapped_registry_key_for_user = await wrapKeyBase64(newRegistryKey, userPublicKey);
      }
      year = await firstValueFrom(this.yearsApi.open(request));
    } catch (error) {
      yearKey.fill(0);
      newRegistryKey?.fill(0);
      wipeRecoveryKit(kit);
      throw error;
    }
    this.keyring.addKeys({
      ...(newRegistryKey ? { registryKey: newRegistryKey } : {}),
      yearKeys: { [year.id]: yearKey },
    });
    this.currentYear.put(year);
    this.current.set({ year, kit });
  }

  /** Checks the code read from the printed sheet. */
  async verify(checkCode: string): Promise<void> {
    const opened = this.current();
    if (!opened) throw new Error('No school year opened');
    await firstValueFrom(
      this.yearsApi.verifyRecovery(opened.year.id, canonicalCheckCode(checkCode)),
    );
    this.currentYear.put({ ...opened.year, recovery_verified: true });
  }

  /** Forgets the sheet and wipes its keys. */
  close(): void {
    const opened = this.current();
    if (opened) wipeRecoveryKit(opened.kit);
    this.current.set(null);
  }

  ngOnDestroy(): void {
    this.close();
  }
}
