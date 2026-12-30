import { inject, Injectable, signal } from '@angular/core';
import { Router } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { apiErrorCode, AuthApi, OidcLoginApi } from '../api';
import { type Argon2Params, derivePasswordSecrets, toBase64Url } from '../crypto';
import { INVALID_CREDENTIALS_MESSAGE } from './messages';
import { SessionService } from './session.service';
import { SessionTokenStore } from './session-token.store';
import { STEP_UP_REQUIRED } from './unauthenticated.interceptor';

/** What the «Conferma la tua identità» dialog collects. */
export interface StepUpCredentials {
  password: string;
  totpCode: string;
}

/** An open «Conferma la tua identità» dialog, rendered by `StepUpDialogComponent`. */
export interface StepUpPrompt {
  /** Error to show (e.g. «Credenziali non valide»), or empty. */
  error: string;
  /** Called once by the dialog: the typed values, or null for «Annulla». */
  answer(credentials: StepUpCredentials | null): void;
}

/** Rejection of {@link StepUpService.run} when the user presses «Annulla». */
export class StepUpCancelled extends Error {
  constructor() {
    super('Step-up cancelled by the user');
    this.name = 'StepUpCancelled';
  }
}

/**
 * Age of the last authentication after which {@link StepUpService.ensureFresh}
 * asks again: one minute less than the server's 15.
 */
const FRESH_FOR_MS = 14 * 60 * 1000;

/**
 * Re-authentication for sensitive operations (spec fetta-2 §4.2, §5.4).
 *
 * Routes such as export, print, new password, revoke and replace answer
 * `401 step_up_required` when the session's last authentication is older than
 * 15 minutes. {@link run} then asks password and TOTP code again, repeats
 * the login of fetta-1 §3.4 (steps 1–6) with `step_up: true` for the current
 * user, stores the new token (the server closes the old session, whose bearer
 * accompanies `POST /auth/callback`) and retries the request once.
 */
@Injectable({ providedIn: 'root' })
export class StepUpService {
  private readonly authApi = inject(AuthApi);
  private readonly oidcApi = inject(OidcLoginApi);
  private readonly session = inject(SessionService);
  private readonly tokens = inject(SessionTokenStore);
  private readonly router = inject(Router, { optional: true });

  private readonly promptState = signal<StepUpPrompt | null>(null);
  /** The open dialog, if any. */
  readonly prompt = this.promptState.asReadonly();

  /**
   * Runs `request()`; on `401 step_up_required` asks to re-authenticate, then
   * retries once. Any other failure (and a second `step_up_required`) is
   * rethrown unchanged.
   *
   * @throws StepUpCancelled when the user presses «Annulla».
   */
  async run<T>(request: () => Promise<T>): Promise<T> {
    try {
      return await request();
    } catch (error) {
      if (apiErrorCode(error) !== STEP_UP_REQUIRED) throw error;
    }
    await this.reauthenticate();
    return request();
  }

  /**
   * Re-authenticates, with the same dialog as {@link run}, if the session's
   * last authentication is older than 14 minutes; otherwise does nothing.
   * For routes that record an expired step-up as a denied attempt (US-28).
   *
   * @throws StepUpCancelled when the user presses «Annulla».
   */
  async ensureFresh(): Promise<void> {
    const session = this.session.session() ?? (await this.session.ensure());
    if (!session) return; // The request itself will answer 401.
    if (Date.now() - Date.parse(session.auth_time) > FRESH_FOR_MS) await this.reauthenticate();
  }

  /**
   * Opens the «Conferma la tua identità» dialog, with `error` shown if given.
   *
   * @returns the typed values, or null when the user presses «Annulla».
   */
  askCredentials(error?: string): Promise<StepUpCredentials | null> {
    this.promptState()?.answer(null);
    return new Promise((resolve) => {
      const prompt: StepUpPrompt = {
        error: error ?? '',
        answer: (credentials) => {
          if (this.promptState() === prompt) this.promptState.set(null);
          resolve(credentials);
        },
      };
      this.promptState.set(prompt);
    });
  }

  /** Steps 1–6 of fetta-1 §3.4 with `step_up: true`, asking again after wrong credentials. */
  private async reauthenticate(): Promise<void> {
    let credentials = await this.askCredentials();
    if (!credentials) throw new StepUpCancelled();
    const username = await this.currentUsername();
    const returnTo = this.router?.url || '/dashboard';
    const { authorize_url } = await firstValueFrom(this.authApi.login(returnTo, true));
    const { auth_request_id } = await firstValueFrom(this.oidcApi.authorize(authorize_url));
    let argon2: Argon2Params | null = null;
    for (;;) {
      argon2 ??= (await firstValueFrom(this.oidcApi.challenge(auth_request_id, username))).argon2;
      const { authSecret, unlockKey } = await derivePasswordSecrets(credentials.password, argon2);
      unlockKey.fill(0);
      let redirectTo: string | null = null;
      try {
        ({ redirect_to: redirectTo } = await firstValueFrom(
          this.oidcApi.login(auth_request_id, {
            username,
            auth_secret: toBase64Url(authSecret),
            totp_code: credentials.totpCode.trim(),
          }),
        ));
      } catch (error) {
        if (apiErrorCode(error) !== 'invalid_credentials') throw error;
      } finally {
        authSecret.fill(0);
      }
      if (redirectTo !== null) {
        const { code, state } = await firstValueFrom(this.oidcApi.authorizeCallback(redirectTo));
        const result = await firstValueFrom(this.authApi.callback(code, state));
        this.tokens.set(result.session_token);
        try {
          await this.session.refresh();
        } catch {
          // Not fatal: the cached session is only shown in the header.
        }
        return;
      }
      credentials = await this.askCredentials(INVALID_CREDENTIALS_MESSAGE);
      if (!credentials) throw new StepUpCancelled();
    }
  }

  private async currentUsername(): Promise<string> {
    const session = this.session.session() ?? (await this.session.ensure());
    if (!session) throw new Error('No session');
    return session.user.username;
  }
}
