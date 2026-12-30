import { inject, Injectable } from '@angular/core';
import { firstValueFrom, Observable } from 'rxjs';
import { apiErrorCode } from '../api';
import { Bytes } from '../crypto';
import { KeyringService } from '../session/keyring.service';
import { StepUpService } from '../session/step-up.service';

/** Keys made valid by an operation. The caller keeps the buffers and wipes them. */
export interface NewKeys {
  registryKey?: Bytes;
  initiativeKeys?: Record<string, Bytes>;
}

/**
 * Requests that replace keys on the server. From the answer on the session
 * must use the new ones: the old would write data that nobody can read.
 */
@Injectable({ providedIn: 'root' })
export class NewKeysService {
  private readonly keyring = inject(KeyringService);
  private readonly stepUp = inject(StepUpService);

  /**
   * Sends the request, with step-up, then updates the keyring; `newKeys` says
   * which keys the answer has made valid, in case they cannot be downloaded.
   *
   * @throws StepUpCancelled or the HTTP error.
   */
  async send<T>(request: () => Observable<T>, newKeys: (result: T) => NewKeys): Promise<T> {
    let result: T;
    try {
      result = await this.stepUp.run(() => firstValueFrom(request()));
    } catch (error) {
      // Without an answer of the API the keys may have changed all the same.
      if (apiErrorCode(error) === null) await this.keyring.refresh().catch(() => undefined);
      throw error;
    }
    try {
      await this.keyring.refresh();
    } catch {
      // If it is locked, the next unlock gets the new keys.
      if (this.keyring.unlocked()) this.keyring.addKeys(copyKeys(newKeys(result)));
    }
    return result;
  }
}

/** The keyring takes ownership of its buffers. */
function copyKeys({ registryKey, initiativeKeys = {} }: NewKeys): NewKeys {
  return {
    ...(registryKey ? { registryKey: registryKey.slice() } : {}),
    initiativeKeys: Object.fromEntries(
      Object.entries(initiativeKeys).map(([id, key]) => [id, key.slice()]),
    ),
  };
}
