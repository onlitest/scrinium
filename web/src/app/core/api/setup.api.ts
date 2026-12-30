import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { Observable } from 'rxjs';

/** Which first-run steps are done (`SetupStatus` schema). */
export interface SetupStatus {
  /** A school exists. */
  configured: boolean;
  /** At least one principal completed activation. */
  principal_active: boolean;
  school_year_open: boolean;
  /** A year was opened at least once, whatever its status now. */
  school_year_exists: boolean;
}

/** First-run request (`SetupRequest` schema). */
export interface SetupRequest {
  notice_acknowledged: true;
  school: { code: string; name: string };
  principal: { first_name: string; last_name: string };
}

/** Response of `POST /api/v1/setup`. */
export interface SetupResponse {
  /** Opaque, single use, valid 72 hours. */
  activation_code: string;
}

/** Typed client for the first-run endpoints (`/api/v1/setup*`). */
@Injectable({ providedIn: 'root' })
export class SetupApi {
  private readonly http = inject(HttpClient);

  /** `GET /api/v1/setup/status`. No session required. */
  status(): Observable<SetupStatus> {
    return this.http.get<SetupStatus>('/api/v1/setup/status');
  }

  /**
   * `POST /api/v1/setup`: creates the school and the first principal.
   * Fails with `409 already_configured` when a school exists.
   */
  setup(request: SetupRequest): Observable<SetupResponse> {
    return this.http.post<SetupResponse>('/api/v1/setup', request);
  }
}
