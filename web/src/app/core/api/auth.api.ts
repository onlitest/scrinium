import { HttpClient, HttpContext, HttpHeaders } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { Observable } from 'rxjs';
import type { Argon2Params } from '../crypto';
import { Base64Url, Role, Uuid } from './api-types';

/** The server session of the current user (`Session` schema). */
export interface Session {
  user: { id: Uuid; username: string; first_name: string; last_name: string; role: Role };
  school: { id: Uuid; code: string; name: string };
  /** RFC 3339. */
  auth_time: string;
  /** RFC 3339: the nearer of the idle and the absolute expiry. */
  expires_at: string;
}

/** Body of a successful `POST /auth/callback`. */
export interface LoginResult {
  session_token: string;
  /** RFC 3339. */
  expires_at: string;
  /** Same-origin path to go back to. */
  return_to: string;
}

/** Asks the provider endpoints for JSON instead of a 302 (spec §3.4). */
const ACCEPT_JSON = new HttpHeaders({ Accept: 'application/json' });

/** Typed client for the Relying Party endpoints (`/auth/*`). */
@Injectable({ providedIn: 'root' })
export class AuthApi {
  private readonly http = inject(HttpClient);

  /** `GET /auth/session`; fails with 401 when there is no valid session. */
  session(context?: HttpContext): Observable<Session> {
    return this.http.get<Session>('/auth/session', { context });
  }

  /** `POST /auth/logout`: ends the session on the server. */
  logout(): Observable<void> {
    return this.http.post<void>('/auth/logout', {});
  }

  /** Step 1: `POST /auth/login`; returns the authorization URL to fetch next. */
  login(returnTo: string, stepUp = false): Observable<{ authorize_url: string }> {
    const body: { return_to: string; step_up?: boolean } = { return_to: returnTo };
    if (stepUp) body.step_up = true;
    return this.http.post<{ authorize_url: string }>('/auth/login', body);
  }

  /** Step 6: `POST /auth/callback`; errors are 400 with a `/login-error` code. */
  callback(code: string, state: string): Observable<LoginResult> {
    return this.http.post<LoginResult>('/auth/callback', { code, state });
  }
}

/** Body of `POST /oidc/login/{auth_request_id}`. */
export interface OidcLoginRequest {
  username: string;
  auth_secret: Base64Url;
  totp_code: string;
}

/**
 * Typed client for the login endpoints of the embedded OpenID Provider
 * (`/oidc/authorize*`, `/oidc/login/*`), used by the login flow.
 */
@Injectable({ providedIn: 'root' })
export class OidcLoginApi {
  private readonly http = inject(HttpClient);

  /** Argon2id parameters for a username (a fake but stable salt for unknown users). */
  challenge(authRequestId: string, username: string): Observable<{ argon2: Argon2Params }> {
    return this.http.post<{ argon2: Argon2Params }>(
      `/oidc/login/${encodeURIComponent(authRequestId)}/challenge`,
      { username },
    );
  }

  /** Step 2: fetches the authorization URL; the provider answers with the auth request. */
  authorize(authorizeUrl: string): Observable<{ auth_request_id: string; login_url: string }> {
    return this.http.get<{ auth_request_id: string; login_url: string }>(authorizeUrl, {
      headers: ACCEPT_JSON,
    });
  }

  /** Step 5: fetches `redirect_to` of the login; the provider answers with code and state. */
  authorizeCallback(redirectTo: string): Observable<{ code: string; state: string }> {
    return this.http.get<{ code: string; state: string }>(redirectTo, { headers: ACCEPT_JSON });
  }

  /**
   * Checks both factors. Errors: `401 invalid_credentials`,
   * `423 account_locked`, `404 unknown_auth_request`.
   */
  login(authRequestId: string, request: OidcLoginRequest): Observable<{ redirect_to: string }> {
    return this.http.post<{ redirect_to: string }>(
      `/oidc/login/${encodeURIComponent(authRequestId)}`,
      request,
    );
  }
}
