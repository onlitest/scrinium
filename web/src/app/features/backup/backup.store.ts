import { computed, inject, Injectable, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import {
  BackupsApi,
  BackupStatus,
  KeyList,
  KeysApi,
  SchoolYear,
  SchoolYearsApi,
} from '../../core/api';
import { FolderPickerService } from '../../core/desktop/folder-picker.service';
import { StepUpService } from '../../core/session/step-up.service';

/**
 * State and backup operations of `/backup` (US-32); the rotation and the new
 * recovery sheet have their own services. Provided by the page component, so
 * the data are read again each time it opens.
 */
@Injectable()
export class BackupStore {
  private readonly backupsApi = inject(BackupsApi);
  private readonly keysApi = inject(KeysApi);
  private readonly yearsApi = inject(SchoolYearsApi);
  private readonly folderPicker = inject(FolderPickerService);
  private readonly stepUp = inject(StepUpService);

  readonly state = signal<'loading' | 'ready' | 'error'>('loading');
  readonly status = signal<BackupStatus | null>(null);
  readonly keys = signal<KeyList | null>(null);
  readonly openYears = signal<SchoolYear[]>([]);

  /** Only the desktop app can choose a folder, and only if it is not managed. */
  readonly canChooseFolder = computed(
    () => this.folderPicker.available && this.status()?.folder_managed === false,
  );

  async load(): Promise<void> {
    this.state.set('loading');
    try {
      await this.fetch();
      this.state.set('ready');
    } catch {
      this.state.set('error');
    }
  }

  /** Reads everything again after an operation; its failure is not the operation's. */
  async reload(): Promise<void> {
    await this.fetch().catch(() => undefined);
  }

  /** Writes and verifies a backup now. */
  async backUp(): Promise<void> {
    try {
      await firstValueFrom(this.backupsApi.create());
    } finally {
      await this.reload(); // After a failure too: `last_error` has changed.
    }
  }

  /** Opens the native dialog; false if the user cancelled it. */
  async chooseFolder(): Promise<boolean> {
    const folder = await this.folderPicker.choose();
    if (folder === null) return false;
    this.status.set(await firstValueFrom(this.backupsApi.setFolder(folder)));
    return true;
  }

  /** Deletes the backups older than the last one (with step-up). */
  async deletePreviousBackups(): Promise<void> {
    await this.stepUp.run(() => firstValueFrom(this.backupsApi.cleanUp()));
    await this.reload();
  }

  private async fetch(): Promise<void> {
    const [status, keys, years] = await Promise.all([
      firstValueFrom(this.backupsApi.status()),
      firstValueFrom(this.keysApi.list()),
      firstValueFrom(this.yearsApi.list()),
    ]);
    this.status.set(status);
    this.keys.set(keys);
    this.openYears.set(years.filter((year) => year.status === 'open'));
  }
}
