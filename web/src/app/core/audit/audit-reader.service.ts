import { inject, Injectable } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { AuditEntry, Base64Url, RegisterApi, Uuid } from '../api';
import { type Bytes, fromBase64Url, fromUtf8, open } from '../crypto';
import { StepUpService } from '../session/step-up.service';

/**
 * Opens in the browser the sealed values of the registers (spec fetta-7
 * §3.3). The audit key of a year comes after a step-up and stays only in
 * memory, until {@link forget}.
 */
@Injectable({ providedIn: 'root' })
export class AuditReaderService {
  private readonly api = inject(RegisterApi);
  private readonly stepUp = inject(StepUpService);
  /** By school year; a request in progress is shared. */
  private readonly keys = new Map<Uuid, Promise<Bytes>>();

  /** @throws StepUpCancelled when the user presses «Annulla». */
  async openNote(schoolYearId: Uuid, noteEnc: Base64Url): Promise<string> {
    const key = await this.key(schoolYearId);
    return fromUtf8(await open(key, fromBase64Url(noteEnc)));
  }

  /**
   * The values of an audit row; null where there is none or its key is gone.
   *
   * @throws StepUpCancelled when the user presses «Annulla».
   */
  async openEntry(
    entry: Pick<AuditEntry, 'school_year_id' | 'content' | 'before_data' | 'after_data'>,
  ): Promise<{ before: unknown; after: unknown }> {
    if (entry.content === 'none' || entry.content === 'destroyed') {
      return { before: null, after: null };
    }
    const key =
      entry.content === 'sealed' && entry.school_year_id
        ? await this.key(entry.school_year_id)
        : null;
    const read = async (data: Base64Url | null): Promise<unknown> => {
      if (data === null) return null;
      const bytes = fromBase64Url(data);
      return JSON.parse(fromUtf8(key ? await open(key, bytes) : bytes));
    };
    return { before: await read(entry.before_data), after: await read(entry.after_data) };
  }

  /** Drops and overwrites the keys in memory. */
  forget(): void {
    for (const pending of this.keys.values()) {
      void pending.then(
        (key) => key.fill(0),
        () => undefined,
      );
    }
    this.keys.clear();
  }

  private key(schoolYearId: Uuid): Promise<Bytes> {
    let key = this.keys.get(schoolYearId);
    if (!key) {
      key = this.stepUp
        .run(() => firstValueFrom(this.api.auditKey(schoolYearId)))
        .then((text) => fromBase64Url(text));
      this.keys.set(schoolYearId, key);
      // A failure is not remembered.
      key.catch(() => {
        if (this.keys.get(schoolYearId) === key) this.keys.delete(schoolYearId);
      });
    }
    return key;
  }
}
