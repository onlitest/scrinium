import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { Base64Url, Uuid } from './api-types';

/** A school year (`SchoolYear` schema). */
export interface SchoolYear {
  id: Uuid;
  /** `AAAA/AAAA`, e.g. `2026/2027`. */
  label: string;
  status: 'open' | 'closed' | 'shredded';
  /** ISO date: 1 September of the first year. */
  starts_on: string;
  /** ISO date: 31 August of the second year. */
  ends_on: string;
  recovery_verified: boolean;
  /** Uncompressed P-256 point (65 bytes): wraps keys for the recovery sheet. */
  recovery_public_key: Base64Url;
  /** RFC 3339, like the two below: the credentials and the keys were deleted. */
  closed_at: string | null;
  /** The epoch key was destroyed too. */
  shredded_at: string | null;
  /** The principal declared that the recovery sheet was destroyed. */
  sheet_destroyed_at: string | null;
}

/** Body of `POST /api/v1/school-years` (`OpenSchoolYearRequest` schema). */
export interface OpenSchoolYearRequest {
  label: string;
  recovery_public_key: Base64Url;
  /** SHA-256 of the canonical check code. */
  recovery_check_hash: Base64Url;
  /** 32 bytes; kept by the server in its keystore only. */
  epoch_key: Base64Url;
  wrapped_year_key_for_user: Base64Url;
  wrapped_year_key_for_recovery: Base64Url;
  /** Required only when the school has no registry key yet; forbidden otherwise. */
  wrapped_registry_key_for_user?: Base64Url;
  wrapped_registry_key_for_recovery: Base64Url;
}

/** What a new recovery sheet needs (`RecoverySheetMaterial` schema). */
export interface RecoverySheetMaterial {
  /** 32 bytes: the epoch key does not change, it is printed again. */
  epoch_key: Base64Url;
  /** Every initiative of the year that is not closed. */
  initiatives: { id: Uuid; name: string }[];
}

/** Body of `PUT /api/v1/school-years/{id}/recovery` (`RecoverySheetRequest` schema). */
export interface RecoverySheetRequest {
  recovery_public_key: Base64Url;
  /** SHA-256 of the canonical check code. */
  recovery_check_hash: Base64Url;
  wrapped_year_key: Base64Url;
  wrapped_registry_key: Base64Url;
  initiatives: { id: Uuid; wrapped_key: Base64Url }[];
}

const BASE = '/api/v1/school-years';

/** Typed client for school years (US-09, US-10). */
@Injectable({ providedIn: 'root' })
export class SchoolYearsApi {
  private readonly http = inject(HttpClient);

  /** School years, newest first. */
  list(): Observable<SchoolYear[]> {
    return this.http.get<{ items: SchoolYear[] }>(BASE).pipe(map((r) => r.items));
  }

  /**
   * Opens a school year (principal only). Errors: `409 year_already_open`,
   * `409 year_exists`, `409 registry_key_exists`.
   */
  open(request: OpenSchoolYearRequest): Observable<SchoolYear> {
    return this.http.post<SchoolYear>(BASE, request);
  }

  /** Step-up. The epoch key to print on a new sheet; `409 year_not_open`. */
  prepareRecoverySheet(schoolYearId: Uuid): Observable<RecoverySheetMaterial> {
    return this.http.post<RecoverySheetMaterial>(
      `${BASE}/${encodeURIComponent(schoolYearId)}/recovery/prepare`,
      {},
    );
  }

  /**
   * Step-up. Replaces the recovery sheet: from here on the old one is useless
   * for the recovery, and the other sessions of the school are closed. Errors:
   * `409 year_not_open`, `409 stale_snapshot`.
   */
  replaceRecoverySheet(schoolYearId: Uuid, request: RecoverySheetRequest): Observable<void> {
    return this.http.put<void>(`${BASE}/${encodeURIComponent(schoolYearId)}/recovery`, request);
  }

  /** Checks the code printed on the recovery sheet; `422 check_code_mismatch` if wrong. */
  verifyRecovery(schoolYearId: Uuid, checkCode: string): Observable<void> {
    return this.http.post<void>(`${BASE}/${encodeURIComponent(schoolYearId)}/recovery/verify`, {
      check_code: checkCode,
    });
  }

  /** Records that the sheet of a closed year was destroyed; `409 year_open`. Idempotent. */
  confirmSheetDestroyed(schoolYearId: Uuid): Observable<SchoolYear> {
    return this.http.post<SchoolYear>(
      `${BASE}/${encodeURIComponent(schoolYearId)}/sheet-destroyed`,
      {},
    );
  }
}
