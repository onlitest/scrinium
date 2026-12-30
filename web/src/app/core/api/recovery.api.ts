import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { Observable } from 'rxjs';
import type { Argon2Params } from '../crypto';
import { ActivationCompleteRequest, ActivationTotp } from './activation.api';
import { Base64Url, Uuid } from './api-types';

/** A random value wrapped for the recovery key of a year. */
export interface RecoveryChallenge {
  school_year_id: Uuid;
  /** `WrappedKey` of 32 random bytes. */
  challenge: Base64Url;
}

/** The decrypted challenge. */
export interface RecoveryAnswer {
  school_year_id: Uuid;
  /** 32 bytes. */
  answer: Base64Url;
}

/** A principal whose account can be recovered or replaced. */
export interface RecoveryPrincipal {
  id: Uuid;
  first_name: string;
  last_name: string;
  username: string;
}

/** The keys of a year, wrapped for its recovery key. */
export interface RecoveryYear {
  id: Uuid;
  label: string;
  wrapped_year_key: Base64Url;
  wrapped_registry_key: Base64Url;
  initiatives: { id: Uuid; name: string; wrapped_key: Base64Url }[];
}

/** What the recovery sheets open (`RecoveryMaterial` schema). */
export interface RecoveryMaterial {
  /** Parameters (with a fresh salt) for the new password. */
  argon2: Argon2Params;
  principals: RecoveryPrincipal[];
  school_years: RecoveryYear[];
  /** Labels of the open years whose sheet was not given. */
  missing_years: string[];
}

/**
 * `reset`: the principal recovers their own account. `takeover`: a new
 * principal replaces `user_id`, who is revoked at once.
 */
export type RecoveryMode = 'reset' | 'takeover';

/** Body of `POST /api/v1/recovery/{id}/complete`. */
export interface RecoveryCompleteRequest extends Omit<ActivationCompleteRequest, 'username'> {
  mode: RecoveryMode;
  user_id: Uuid;
  /** The new principal: `takeover` only. */
  first_name?: string;
  last_name?: string;
  username?: string;
  wrapped_registry_key: Base64Url;
  school_years: { id: Uuid; wrapped_year_key: Base64Url }[];
  initiatives: { id: Uuid; wrapped_key: Base64Url }[];
}

const BASE = '/api/v1/recovery';

/**
 * Typed client for the access recovery with the recovery sheet (US-34). No
 * session. The recovery private key never goes through here: only its public
 * key and the answers to the challenges.
 */
@Injectable({ providedIn: 'root' })
export class RecoveryApi {
  private readonly http = inject(HttpClient);

  /** Starts a recovery (30 minutes, single use); `404 unknown_recovery_key`. */
  start(
    recoveryPublicKeys: Base64Url[],
  ): Observable<{ recovery_id: string; challenges: RecoveryChallenge[] }> {
    return this.http.post<{ recovery_id: string; challenges: RecoveryChallenge[] }>(BASE, {
      recovery_public_keys: recoveryPublicKeys,
    });
  }

  /** A wrong answer cancels the recovery: `403 recovery_failed`. */
  prove(recoveryId: string, answers: RecoveryAnswer[]): Observable<RecoveryMaterial> {
    return this.http.post<RecoveryMaterial>(`${this.path(recoveryId)}/prove`, { answers });
  }

  /** New TOTP secret; calling it again replaces it. */
  createTotp(recoveryId: string, username: string): Observable<ActivationTotp> {
    return this.http.post<ActivationTotp>(`${this.path(recoveryId)}/totp`, { username });
  }

  /**
   * Errors: `400 invalid_request`, `400 invalid_totp`, `403 recovery_failed`,
   * `404 not_found`, `409 username_taken`, `409 stale_snapshot`.
   */
  complete(recoveryId: string, request: RecoveryCompleteRequest): Observable<void> {
    return this.http.post<void>(`${this.path(recoveryId)}/complete`, request);
  }

  private path(recoveryId: string): string {
    return `${BASE}/${encodeURIComponent(recoveryId)}`;
  }
}
