import { inject, Injectable } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { SetupApi, SetupStatus } from '../api';

/**
 * True when the first run is over: school, active principal and a year opened
 * at least once. It stays true with no open year, after a closing.
 */
export function isSetupComplete(status: SetupStatus): boolean {
  return status.configured && status.principal_active && status.school_year_exists;
}

/**
 * Reads `GET /api/v1/setup/status`. Once the setup is complete it cannot go
 * back, so a complete status is cached for the lifetime of the page.
 */
@Injectable({ providedIn: 'root' })
export class SetupStatusService {
  private readonly api = inject(SetupApi);
  private complete = false;

  /** The current status from the server. */
  async load(): Promise<SetupStatus> {
    const status = await firstValueFrom(this.api.status());
    this.complete = isSetupComplete(status);
    return status;
  }

  /** Whether the first run is over (served from cache once true). */
  async isComplete(): Promise<boolean> {
    if (this.complete) return true;
    return isSetupComplete(await this.load());
  }
}
