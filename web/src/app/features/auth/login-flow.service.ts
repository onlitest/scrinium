import { HttpErrorResponse } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { AuthApi, OidcLoginApi } from '../../core/api';
import { derivePasswordSecrets, toBase64Url } from '../../core/crypto';
import { safeReturnPath } from '../../core/session/browser-location';
import { KeyringService } from '../../core/session/keyring.service';
import { SessionService } from '../../core/session/session.service';

/** What the user types on the login page. */
export interface LoginCredentials {
  username: string;
  password: string;
  totpCode: string;
}

/**
 * Login with the embedded OpenID Provider (spec fetta-1 §3.4, steps 3–6), all
 * through `fetch` with no page navigation: challenge → Argon2id in the
 * browser → both factors → authorization code as JSON → `POST /auth/callback`
 * → bearer token stored → keys unlocked with the unlock key derived from the
 * same password.
 */
@Injectable({ providedIn: 'root' })
export class LoginFlowService {
  private readonly api = inject(OidcLoginApi);
  private readonly authApi = inject(AuthApi);
  private readonly keyring = inject(KeyringService);
  private readonly session = inject(SessionService);

  /**
   * Runs the login for the authorization request `authRequestId`.
   *
   * @returns the SPA path to go to: the requested page, or
   *   `/login-error?code=…` when the callback refuses the login.
   * @throws the HTTP error of the challenge, of the login (401, 404, 423) or
   *   of the authorization callback (404).
   */
  async login(authRequestId: string, credentials: LoginCredentials): Promise<string> {
    const username = credentials.username.trim().toLowerCase();
    const { argon2 } = await firstValueFrom(this.api.challenge(authRequestId, username));
    const { authSecret, unlockKey } = await derivePasswordSecrets(credentials.password, argon2);
    try {
      const { redirect_to } = await firstValueFrom(
        this.api.login(authRequestId, {
          username,
          auth_secret: toBase64Url(authSecret),
          totp_code: credentials.totpCode.trim(),
        }),
      );
      const { code, state } = await firstValueFrom(this.api.authorizeCallback(redirect_to));
      let result;
      try {
        result = await firstValueFrom(this.authApi.callback(code, state));
      } catch (error) {
        const errorCode = callbackErrorCode(error);
        if (errorCode) return `/login-error?code=${encodeURIComponent(errorCode)}`;
        throw error;
      }
      this.session.accept(result.session_token);
      await this.unlockAfterLogin(unlockKey);
      return safeReturnPath(result.return_to, '/dashboard');
    } finally {
      authSecret.fill(0);
      unlockKey.fill(0);
    }
  }

  /** Loads the new session and unlocks the keys; on failure `/sblocca` will ask again. */
  private async unlockAfterLogin(unlockKey: Uint8Array): Promise<void> {
    try {
      await this.session.refresh();
      await this.keyring.unlockWith({ unlockKey });
    } catch {
      // Not fatal: the guards send the user to /sblocca.
    }
  }
}

/** The `/login-error` code of a 400 from `POST /auth/callback`, if any. */
function callbackErrorCode(error: unknown): string | null {
  if (!(error instanceof HttpErrorResponse) || error.status !== 400) return null;
  const code: unknown = error.error?.error?.code;
  return typeof code === 'string' && /^[a-z_]+$/.test(code) ? code : 'login_failed';
}
