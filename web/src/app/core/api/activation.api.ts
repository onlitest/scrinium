import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { Observable } from 'rxjs';
import type { Argon2Params } from '../crypto';
import { Base64Url, Role } from './api-types';

/** Response of `POST /api/v1/activation/start`. */
export interface ActivationStart {
  activation_id: string;
  /** `username` is null unless the account is being reactivated. */
  user: { first_name: string; last_name: string; role: Role; username: string | null };
  /** Parameters (with a fresh per-user salt) to derive the password secrets. */
  argon2: Argon2Params;
}

/** Response of `POST /api/v1/activation/{id}/totp`. */
export interface ActivationTotp {
  /** Base32 (RFC 4648), no padding. */
  secret: string;
  otpauth_uri: string;
}

/** Body of `POST /api/v1/activation/{id}/complete`. */
export interface ActivationCompleteRequest {
  username: string;
  /** 32 bytes derived from the password. */
  auth_secret: Base64Url;
  totp_code: string;
  /** Uncompressed P-256 point (65 bytes). */
  public_key: Base64Url;
  /** Private key sealed with the unlock key (`Envelope`). */
  encrypted_private_key: Base64Url;
}

const BASE = '/api/v1/activation';

/** Typed client for account activation (US-05). No session required. */
@Injectable({ providedIn: 'root' })
export class ActivationApi {
  private readonly http = inject(HttpClient);

  /** Starts (or restarts) the activation of an invited account. */
  start(activationCode: string): Observable<ActivationStart> {
    return this.http.post<ActivationStart>(`${BASE}/start`, { activation_code: activationCode });
  }

  /**
   * Generates (or replaces) the TOTP secret of the activation. `username` is
   * the account name shown by the authenticator app (otpauth label).
   */
  createTotp(activationId: string, username: string): Observable<ActivationTotp> {
    return this.http.post<ActivationTotp>(`${BASE}/${encodeURIComponent(activationId)}/totp`, {
      username,
    });
  }

  /**
   * Completes the activation. Errors: `400 invalid_totp`,
   * `400 invalid_request`, `409 username_taken`.
   */
  complete(activationId: string, request: ActivationCompleteRequest): Observable<void> {
    return this.http.post<void>(`${BASE}/${encodeURIComponent(activationId)}/complete`, request);
  }
}
