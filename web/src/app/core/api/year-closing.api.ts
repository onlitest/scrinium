import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { Observable } from 'rxjs';
import { Base64Url, Uuid } from './api-types';
import { BackupFile } from './backups.api';
import { InitiativeStatus } from './initiatives.api';
import { KeyHolder } from './keys.api';
import { SchoolYear } from './school-years.api';

/** An initiative of the year to close. */
export interface ClosingInitiative {
  id: Uuid;
  name: string;
  status: InitiativeStatus;
  /** ISO date. */
  expires_on: string;
  credentials: number;
  /** In progress and expiring after the end of the year: it needs a decision. */
  beyond_end: boolean;
  /** Platform template; empty when there is none. */
  template_id: string;
  /** Accounts revoked or expired, exported and in no withdrawal file yet. */
  to_withdraw: number;
  /** Accounts exported and still active or suspended. */
  exported_live: number;
}

/** An open year that can receive the renewed initiatives. */
export interface TargetYear {
  id: Uuid;
  label: string;
  /** ISO date. */
  ends_on: string;
  recovery_public_key: Base64Url;
  /** The caller has the key of the year. */
  key_held: boolean;
}

/** What closing a year would destroy (`YearClosing` schema). */
export interface YearClosing {
  school_year: SchoolYear;
  /** Today is not after the end of the year. */
  early: boolean;
  /** Credentials of the year, whatever their status. */
  credentials: number;
  initiatives: ClosingInitiative[];
  target_years: TargetYear[];
  /** Another year is open: its sheet can still recover the registry key. */
  registry_recovery_left: boolean;
}

/** Ciphertexts of an initiative to renew. */
export interface ClosingSnapshotInitiative {
  id: Uuid;
  key_id: Base64Url;
  credentials: {
    id: Uuid;
    student_id: Uuid;
    ai_id_enc: Base64Url;
    initial_password_enc: Base64Url | null;
  }[];
  /** Who receives the new key. */
  holders: KeyHolder[];
  /** Who loses the grant because they do not have the key of the target year. */
  skipped_holders: { user_id: Uuid; first_name: string; last_name: string }[];
}

/** Everything the renewals need (`ClosingSnapshot` schema). */
export interface ClosingSnapshot {
  /** Fingerprint of the content, checked again by the closing. */
  revision: string;
  initiatives: ClosingSnapshotInitiative[];
}

/** What happens to an initiative that expires after the end of the year. */
export type ClosingAction = 'close' | 'extend' | 'replace';

/** The renewed initiative: new key, and credentials sealed with it. */
export interface InitiativeRenewal {
  key_id: Base64Url;
  wrapped_key_recovery: Base64Url;
  holders: { user_id: Uuid; wrapped_key: Base64Url }[];
  credentials: {
    source_id: Uuid;
    ai_id_enc: Base64Url;
    ai_id_index: Base64Url;
    initial_password_enc: Base64Url | null;
  }[];
}

/** Body of `POST /api/v1/school-years/{id}/close`. */
export interface CloseYearRequest {
  /** Label of the year, typed as a confirmation. */
  label: string;
  /** With `revision`, only if something is renewed. */
  target_year_id?: Uuid;
  revision?: string;
  decisions: {
    initiative_id: Uuid;
    action: ClosingAction;
    reason: string;
    /** Only for `extend` and `replace`. */
    renewal?: InitiativeRenewal;
  }[];
}

/** Outcome of a closing; `backup` is null if it was not possible or failed. */
export interface YearClosed {
  school_year: SchoolYear;
  report_id: Uuid;
  renewed: { from_id: Uuid; id: Uuid; name: string }[];
  backup: BackupFile | null;
}

/** Typed client for the closing of a school year (US-35). Principal only. */
@Injectable({ providedIn: 'root' })
export class YearClosingApi {
  private readonly http = inject(HttpClient);

  /** `409 year_not_open`. */
  preview(schoolYearId: Uuid): Observable<YearClosing> {
    return this.http.get<YearClosing>(`${this.year(schoolYearId)}/closing`);
  }

  /** Step-up. Errors: `409 year_not_open`, `409 key_not_held`. */
  snapshot(
    schoolYearId: Uuid,
    targetYearId: Uuid,
    initiativeIds: Uuid[],
  ): Observable<ClosingSnapshot> {
    return this.http.post<ClosingSnapshot>(`${this.year(schoolYearId)}/closing/snapshot`, {
      target_year_id: targetYearId,
      initiative_ids: initiativeIds,
    });
  }

  /**
   * Step-up. Cannot be undone; closes the other sessions of the school. Errors:
   * `400 invalid_request` (with `fields`), `409 year_not_open`,
   * `409 stale_snapshot`, `409 key_not_held`, `409 ai_id_collision`.
   */
  close(schoolYearId: Uuid, request: CloseYearRequest): Observable<YearClosed> {
    return this.http.post<YearClosed>(`${this.year(schoolYearId)}/close`, request);
  }

  private year(id: Uuid): string {
    return `/api/v1/school-years/${encodeURIComponent(id)}`;
  }
}
