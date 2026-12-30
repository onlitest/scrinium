import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { Observable } from 'rxjs';
import type { Argon2Params } from '../crypto';
import { Base64Url, Uuid } from './api-types';

/** Base path of the "me" area of the API. */
const ME_PATH = '/api/v1/me';

/** A year key wrapped for the current user (inner ECIES layer only). */
export interface MyYearKey {
  school_year_id: Uuid;
  /** `WrappedKey` (126 bytes). */
  wrapped_year_key: Base64Url;
}

/** An initiative key wrapped for the current user (inner ECIES layer only). */
export interface MyInitiativeKey {
  initiative_id: Uuid;
  /** `WrappedKey` (126 bytes). */
  wrapped_key: Base64Url;
}

/**
 * Key material of the current user (`MyKeys` schema). Everything is opaque to
 * the server; the client decrypts it in `KeyringService`.
 */
export interface MyKeys {
  /** Uncompressed P-256 point (65 bytes). */
  public_key: Base64Url;
  /** Private key sealed with the unlock key (`Envelope`). */
  encrypted_private_key: Base64Url;
  /** Parameters to derive the unlock key from the password. */
  argon2: Argon2Params;
  /** Registry key wrapped for the user, or null if the school has none yet. */
  registry_key: Base64Url | null;
  school_years: MyYearKey[];
  /** Initiative keys granted to the user (initiatives not closed). */
  initiatives?: MyInitiativeKey[];
}

/** Body of `POST /api/v1/me/password`. */
export interface ChangePasswordRequest {
  /** 32 bytes derived from the current password. */
  current_auth_secret: Base64Url;
  totp_code: string;
  /** 32 bytes derived from the new password. */
  auth_secret: Base64Url;
  /** The same private key, sealed with the new unlock key (`Envelope`). */
  encrypted_private_key: Base64Url;
}

/**
 * Typed client for the endpoints about the current user (`/api/v1/me/*`).
 * Same-origin requests only; the session cookie is sent by the browser.
 */
@Injectable({ providedIn: 'root' })
export class MeApi {
  private readonly http = inject(HttpClient);

  /** `GET /api/v1/me/keys`: the current user's key material. */
  keys(): Observable<MyKeys> {
    return this.http.get<MyKeys>(`${ME_PATH}/keys`);
  }

  /** Parameters to derive the secrets of a new password; valid for 30 minutes. */
  startPasswordChange(): Observable<{ argon2: Argon2Params }> {
    return this.http.post<{ argon2: Argon2Params }>(`${ME_PATH}/password/start`, null);
  }

  /**
   * Errors: `403 invalid_credentials`, `409 password_change_not_started`,
   * `423 account_locked` (every session is then closed).
   */
  changePassword(request: ChangePasswordRequest): Observable<void> {
    return this.http.post<void>(`${ME_PATH}/password`, request);
  }
}
