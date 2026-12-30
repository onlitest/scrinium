import { inject, Injectable, OnDestroy, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { EpochKeyEntry, RestoreApi, RestoreCandidate } from '../../core/api';
import { toBase64Url, wordsToBytes } from '../../core/crypto';
import { emptyWords } from '../../shared/word-entry';

/** A year of the backup, with the words of its epoch key. */
export interface RestoreYear {
  id: string;
  label: string;
  words: string[];
}

/**
 * Restore of a backup on a new installation (US-33): upload, then the epoch key
 * of every year in it. Provided by the page, so the words live only as long as
 * the page.
 */
@Injectable()
export class RestoreFlowService implements OnDestroy {
  private readonly api = inject(RestoreApi);

  /** The uploaded backup, or null before the upload. */
  readonly candidate = signal<RestoreCandidate | null>(null);
  readonly years = signal<RestoreYear[]>([]);

  async upload(file: File): Promise<void> {
    const candidate = await firstValueFrom(this.api.upload(file));
    this.years.set(candidate.school_years.map((year) => ({ ...year, words: emptyWords() })));
    this.candidate.set(candidate);
  }

  setWords(yearId: string, words: string[]): void {
    this.years.update((years) => years.map((y) => (y.id === yearId ? { ...y, words } : y)));
  }

  /**
   * Restores the backup with the words typed for every year.
   *
   * @throws the HTTP error; after `422 epoch_key_mismatch` it can be repeated.
   */
  async restore(): Promise<void> {
    const candidate = this.candidate();
    if (!candidate) throw new Error('No backup uploaded');
    const epochKeys = this.years().map(({ id, words }): EpochKeyEntry => {
      const key = wordsToBytes(words);
      const entry = { school_year_id: id, epoch_key: toBase64Url(key) };
      key.fill(0);
      return entry;
    });
    await firstValueFrom(this.api.restore(candidate.restore_id, epochKeys));
    this.reset();
  }

  /** Drops the uploaded backup and the words. */
  reset(): void {
    this.years.set([]);
    this.candidate.set(null);
  }

  ngOnDestroy(): void {
    this.reset();
  }
}
