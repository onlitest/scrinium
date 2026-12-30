import { HttpClient, HttpParams } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { Base64Url, Role, Uuid } from './api-types';
import { InitiativeStatus } from './initiatives.api';

/** State of a grant today (Europe/Rome). */
export type GrantState = 'active' | 'scheduled' | 'ended';

/** Permission of a user to work on an initiative (`Grant` schema). */
export interface Grant {
  initiative_id: Uuid;
  user_id: Uuid;
  first_name: string;
  last_name: string;
  role: Role;
  /** ISO date. */
  starts_on: string;
  /** ISO date. */
  ends_on: string;
  authorized_by: Uuid;
  /** ISO date, or null if never reviewed. */
  last_reviewed_on: string | null;
  state: GrantState;
  /** No key since a reactivation (US-38): no access until a principal delivers it. */
  key_missing: boolean;
}

/** A grant seen from the user (`UserGrant` schema). */
export interface UserGrant extends Grant {
  initiative_name: string;
  initiative_status: InitiativeStatus;
}

/** Body of `PUT /api/v1/initiatives/{id}/grants/{user_id}`. */
export interface GrantRequest {
  /** The user's registered key, for which `wrapped_key` is wrapped. */
  public_key: Base64Url;
  /** Initiative key as `WrappedKey`. */
  wrapped_key: Base64Url;
  /** ISO date. */
  starts_on: string;
  /** ISO date. */
  ends_on: string;
}

/** Typed client for initiative grants (US-07, US-08). Principal only. */
@Injectable({ providedIn: 'root' })
export class GrantsApi {
  private readonly http = inject(HttpClient);

  /** Grants of an initiative, by last name, first name. */
  list(initiativeId: Uuid): Observable<Grant[]> {
    return this.http.get<{ items: Grant[] }>(this.base(initiativeId)).pipe(map((r) => r.items));
  }

  /** Grants of a user on the initiatives of a year, by initiative name. */
  listForUser(userId: Uuid, schoolYearId: Uuid): Observable<UserGrant[]> {
    const params = new HttpParams().set('school_year_id', schoolYearId);
    return this.http
      .get<{ items: UserGrant[] }>(`/api/v1/users/${encodeURIComponent(userId)}/grants`, { params })
      .pipe(map((r) => r.items));
  }

  /**
   * Creates or replaces a grant. Errors: `400 invalid_request` (with
   * `fields`), `409 initiative_not_active`, `409 user_not_active`,
   * `409 public_key_mismatch`.
   */
  put(initiativeId: Uuid, userId: Uuid, request: GrantRequest): Observable<Grant> {
    return this.http.put<Grant>(this.path(initiativeId, userId), request);
  }

  /** Step-up. Deletes the grant and its wrapped key. Error: `409 last_key_holder`. */
  revoke(initiativeId: Uuid, userId: Uuid, reason: string): Observable<void> {
    return this.http.post<void>(`${this.path(initiativeId, userId)}/revoke`, { reason });
  }

  /** Records today's review of the teachers' grants. */
  review(initiativeId: Uuid): Observable<void> {
    return this.http.post<void>(`${this.base(initiativeId)}/review`, {});
  }

  private base(initiativeId: Uuid): string {
    return `/api/v1/initiatives/${encodeURIComponent(initiativeId)}/grants`;
  }

  private path(initiativeId: Uuid, userId: Uuid): string {
    return `${this.base(initiativeId)}/${encodeURIComponent(userId)}`;
  }
}
