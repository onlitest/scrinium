import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import type { AiIdFormat } from '../crypto';
import { Base64Url, Uuid } from './api-types';

/** Lifecycle state of an initiative. */
export type InitiativeStatus = 'active' | 'suspended' | 'expired' | 'closed';

/** Credentials of an initiative per state; every key is always present. */
export interface CredentialCounts {
  active: number;
  suspended: number;
  revoked: number;
  expired: number;
  /** Active, not exported since they are new or got a new password. */
  to_export: number;
  /** Exported, then revoked or expired, in no withdrawal file yet. */
  to_withdraw: number;
  /** Exported, then revoked or expired. */
  withdrawable: number;
}

/** Parameters of a platform template; the template knows their names. */
export type TemplateParams = Readonly<Record<string, unknown>>;

/** An AI initiative (`Initiative` schema, spec fetta-2 §3, §4.3). */
export interface Initiative {
  id: Uuid;
  school_year_id: Uuid;
  name: string;
  ai_system: string;
  ai_partner: string;
  purpose: string;
  cohorts: string;
  /** Empty when absent. */
  description: string;
  /** Printed on the slips, one point per line; empty for the default text. */
  student_instructions: string;
  requires_initial_password: boolean;
  id_format: AiIdFormat;
  /** Possibly empty. */
  id_prefix: string;
  id_suffix: string;
  /** ISO date. */
  activated_on: string;
  /** ISO date. */
  expires_on: string;
  /** Reason for an expiry after the end of the school year, or null. */
  expiry_override_reason: string | null;
  status: InitiativeStatus;
  /** base64url of the 16-byte key id. */
  key_id: Base64Url;
  expiry_acknowledged: boolean;
  created_by: Uuid;
  created_at: number;
  updated_at: number;
  credential_counts: CredentialCounts;
  /** Platform template (US-42); empty when there is none. */
  template_id: string;
  template_params: TemplateParams;
}

/** Fields that can be changed after creation (`PUT`). */
export interface InitiativeUpdate {
  name: string;
  ai_system: string;
  ai_partner: string;
  purpose: string;
  cohorts: string;
  description: string;
  student_instructions: string;
  /** ISO date. */
  expires_on: string;
  expiry_override_reason?: string;
  /** Absent: unchanged. Only for an initiative with a template. */
  template_params?: TemplateParams;
}

/** Body of `POST /api/v1/initiatives`. */
export interface InitiativeCreate extends InitiativeUpdate {
  school_year_id: Uuid;
  requires_initial_password: boolean;
  id_format: AiIdFormat;
  id_prefix: string;
  id_suffix: string;
  /** base64url of `keyIdOf(initiativeKey)`. */
  key_id: Base64Url;
  /** `WrappedKey` for the creator's public key. */
  wrapped_key_for_user: Base64Url;
  /** `WrappedKey` for the year's recovery public key. */
  wrapped_key_for_recovery: Base64Url;
  template_id?: string;
}

/** Notices about expiry and grant reviews (`GET /api/v1/initiatives/notices`). */
export interface InitiativeNotices {
  expired: { id: Uuid; name: string; expires_on: string }[];
  expiring: { id: Uuid; name: string; expires_on: string; days_left: number }[];
  /** Teacher grants last reviewed (or started) 90 or more days ago (US-07). */
  reviews_due: { id: Uuid; name: string; due_since: string }[];
}

/** Optional data of the authorization report (`AuthorizationData` schema, US-17). */
export interface AuthorizationData {
  training_notes: string;
  dpo_opinion: string;
  /** ISO date. */
  review_on: string | null;
}

const BASE = '/api/v1/initiatives';

/**
 * Typed client for AI initiatives (US-16, US-18, US-19). Teachers may only
 * call `list` and `get`, and see the initiatives they have an active grant for.
 */
@Injectable({ providedIn: 'root' })
export class InitiativesApi {
  private readonly http = inject(HttpClient);

  /** Initiatives of a school year, by creation time. */
  list(schoolYearId: Uuid): Observable<Initiative[]> {
    return this.http
      .get<{ items: Initiative[] }>(BASE, { params: { school_year_id: schoolYearId } })
      .pipe(map((r) => r.items));
  }

  get(id: Uuid): Observable<Initiative> {
    return this.http.get<Initiative>(this.path(id));
  }

  /** Errors: `400 invalid_request` (with `fields`), `409 year_not_open`, `404 not_found`. */
  create(request: InitiativeCreate): Observable<Initiative> {
    return this.http.post<Initiative>(BASE, request);
  }

  /** Errors: `400 invalid_request`, `409 initiative_not_active`. */
  update(id: Uuid, request: InitiativeUpdate): Observable<Initiative> {
    return this.http.put<Initiative>(this.path(id), request);
  }

  /** `active` → `suspended`, with its active credentials. */
  suspend(id: Uuid): Observable<Initiative> {
    return this.http.post<Initiative>(`${this.path(id)}/suspend`, {});
  }

  /** `suspended` → `active`, with its suspended credentials. */
  resume(id: Uuid): Observable<Initiative> {
    return this.http.post<Initiative>(`${this.path(id)}/resume`, {});
  }

  notices(): Observable<InitiativeNotices> {
    return this.http.get<InitiativeNotices>(`${BASE}/notices`);
  }

  /** Marks every expired initiative as acknowledged. */
  acknowledgeNotices(): Observable<void> {
    return this.http.post<void>(`${BASE}/notices/ack`, {});
  }

  /** Data of the authorization report. Principal only, like the two below. */
  authorization(id: Uuid): Observable<AuthorizationData> {
    return this.http.get<AuthorizationData>(`${this.path(id)}/authorization`);
  }

  /** Allowed whatever the status of the initiative. */
  updateAuthorization(id: Uuid, data: AuthorizationData): Observable<AuthorizationData> {
    return this.http.put<AuthorizationData>(`${this.path(id)}/authorization`, data);
  }

  /** URL of the PDF, for `DownloadService.saveAttachment`. */
  authorizationReportUrl(id: Uuid): string {
    return `${this.path(id)}/authorization-report`;
  }

  private path(id: Uuid): string {
    return `${BASE}/${encodeURIComponent(id)}`;
  }
}
