import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { map, Observable } from 'rxjs';
import { Base64Url, Role, Uuid } from './api-types';

/** State of a staff account; a lock that has expired is reported as `active`. */
export type UserStatus = 'invited' | 'active' | 'locked' | 'revoked';

/** A staff account (`User` schema): never secrets or private keys. */
export interface User {
  id: Uuid;
  first_name: string;
  last_name: string;
  role: Role;
  status: UserStatus;
  /** Also set while `invited` if the account is being reactivated. */
  username: string | null;
  /** Uncompressed P-256 point (65 bytes), once activated. */
  public_key: Base64Url | null;
  /** 32 bytes; null until a principal has compared the fingerprint. */
  key_attestation: Base64Url | null;
  /** RFC 3339, like every instant below. */
  created_at: string;
  activated_at: string | null;
  locked_until: string | null;
  /** Only while `invited`. */
  invitation_expires_at: string | null;
  has_registry_key: boolean;
  /** Years whose key the user holds. */
  school_year_ids: Uuid[];
}

/** Body of `POST /api/v1/users`. */
export interface InviteUserRequest {
  first_name: string;
  last_name: string;
  role: Role;
}

/** A new activation code: it appears only in this response. */
export interface Invitation {
  user: User;
  activation_code: string;
  /** RFC 3339. */
  expires_at: string;
}

/** Body of `PUT /api/v1/users/{id}/keys` (`AccessKeysRequest` schema). */
export interface AccessKeysRequest {
  /** The user's registered key, for which the keys below are wrapped. */
  public_key: Base64Url;
  wrapped_registry_key: Base64Url;
  school_year_id: Uuid;
  wrapped_year_key: Base64Url;
  key_attestation: Base64Url;
  /** Keys of the initiatives whose grant has `key_missing` (at most 100). */
  initiatives?: { id: Uuid; wrapped_key: Base64Url }[];
}

/** Why an account was locked. */
export type LockCause = 'login_failures' | 'denied_attempts';

/** An account lock not yet acknowledged by a principal. */
export interface LockNotice {
  id: Uuid;
  user_id: Uuid;
  first_name: string;
  last_name: string;
  cause: LockCause;
  /** RFC 3339. */
  locked_at: string;
  /** RFC 3339. */
  locked_until: string;
}

const BASE = '/api/v1/users';

/** Typed client for staff accounts (US-04, US-06, US-08, US-28). Principal only. */
@Injectable({ providedIn: 'root' })
export class UsersApi {
  private readonly http = inject(HttpClient);

  /** Accounts of the school, by creation time. */
  list(): Observable<User[]> {
    return this.http.get<{ items: User[] }>(BASE).pipe(map((r) => r.items));
  }

  invite(request: InviteUserRequest): Observable<Invitation> {
    return this.http.post<Invitation>(BASE, request);
  }

  /** New activation code; `409 user_not_invited`. */
  renewInvitation(userId: Uuid): Observable<Invitation> {
    return this.http.post<Invitation>(`${this.path(userId)}/invitation`, {});
  }

  /**
   * Step-up. New activation code for a teacher who forgot the password; the
   * old credentials and keys are gone at once. Errors: `409 not_a_teacher`,
   * `409 user_not_active`, `409 last_key_holder`.
   */
  reactivate(userId: Uuid): Observable<Invitation> {
    return this.http.post<Invitation>(`${this.path(userId)}/reactivation`, null);
  }

  /**
   * Errors: `409 user_not_active`, `409 public_key_mismatch`,
   * `409 year_not_open`, `409 stale_snapshot`.
   */
  deliverKeys(userId: Uuid, request: AccessKeysRequest): Observable<void> {
    return this.http.put<void>(`${this.path(userId)}/keys`, request);
  }

  /**
   * Step-up. Final. Errors: `409 cannot_revoke_self`, `409 already_revoked`,
   * `409 last_key_holder`.
   */
  revoke(userId: Uuid, reason: string): Observable<void> {
    return this.http.post<void>(`${this.path(userId)}/revoke`, { reason });
  }

  /** Locks not yet acknowledged, most recent first. */
  lockNotices(): Observable<LockNotice[]> {
    return this.http.get<{ items: LockNotice[] }>(`${BASE}/lock-notices`).pipe(map((r) => r.items));
  }

  acknowledgeLockNotices(): Observable<void> {
    return this.http.post<void>(`${BASE}/lock-notices/ack`, {});
  }

  private path(userId: Uuid): string {
    return `${BASE}/${encodeURIComponent(userId)}`;
  }
}
