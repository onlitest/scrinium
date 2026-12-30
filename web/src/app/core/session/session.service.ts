import { HttpContext, HttpErrorResponse } from '@angular/common/http';
import { computed, inject, Injectable, signal } from '@angular/core';
import { Router } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { AuthApi, OidcLoginApi, Session } from '../api';
import { CALLER_HANDLES_401 } from './http-context';
import { KeyringService } from './keyring.service';
import { SessionTokenStore } from './session-token.store';

/**
 * The server session of the current user (`GET /auth/session`), plus the
 * login and logout entry points. The session is a bearer token kept by
 * {@link SessionTokenStore}; this service mirrors what the server reports.
 * The whole login runs through `fetch` and the router, without page
 * navigations (spec fetta-1 §3.4), so it works in the desktop webview too.
 */
@Injectable({ providedIn: 'root' })
export class SessionService {
  private readonly authApi = inject(AuthApi);
  private readonly oidcApi = inject(OidcLoginApi);
  private readonly keyring = inject(KeyringService);
  private readonly tokens = inject(SessionTokenStore);
  private readonly router = inject(Router);

  private readonly current = signal<Session | null>(null);
  private starting: Promise<void> | null = null;
  private lockedOut = false;

  /** The last known session, or null if none (or not loaded yet). */
  readonly session = this.current.asReadonly();

  /** True for a principal (DS); false for a teacher or without a session. */
  readonly isPrincipal = computed(() => this.current()?.user.role === 'principal');

  /** «Cognome Nome», empty without a session. */
  readonly userName = computed(() => {
    const user = this.current()?.user;
    return user ? `${user.last_name} ${user.first_name}` : '';
  });

  /** «DS» or «Docente», empty without a session. */
  readonly roleLabel = computed(() => {
    if (!this.current()) return '';
    return this.isPrincipal() ? 'DS' : 'Docente';
  });

  /**
   * Asks the server for the current session. Without a token there is no
   * session and no request is made.
   *
   * @returns the session, or null when the server answers 401 (the stale
   *   token is then forgotten and the keys locked).
   * @throws on any other failure (network, 5xx).
   */
  async refresh(): Promise<Session | null> {
    if (!this.tokens.get()) {
      this.current.set(null);
      return null;
    }
    try {
      const context = new HttpContext().set(CALLER_HANDLES_401, true);
      const session = await firstValueFrom(this.authApi.session(context));
      this.current.set(session);
      return session;
    } catch (error) {
      if (error instanceof HttpErrorResponse && error.status === 401) {
        this.tokens.clear();
        this.keyring.lock();
        this.current.set(null);
        return null;
      }
      throw error;
    }
  }

  /** The cached session if present, else {@link refresh}. */
  async ensure(): Promise<Session | null> {
    return this.current() ?? this.refresh();
  }

  /** Forgets the cached session (e.g. after a 401 from the API). */
  forget(): void {
    this.current.set(null);
  }

  /** Stores the token of a new session (`POST /auth/callback`). */
  accept(token: string): void {
    this.tokens.set(token);
    this.current.set(null);
  }

  /**
   * Starts the OIDC login (steps 1–2 of spec §3.4): `POST /auth/login`, then
   * the authorization URL fetched as JSON, then the router to
   * `/login?auth_request=…`. After the login the user lands on `returnTo`.
   * Concurrent calls share the same login. If the server cannot be reached
   * the user lands on `/login-error`.
   */
  startLogin(returnTo: string, stepUp = false): Promise<void> {
    this.starting ??= this.runStartLogin(returnTo, stepUp).finally(() => {
      this.starting = null;
    });
    return this.starting;
  }

  /**
   * The server locked the account and closed its sessions (`423` of a lookup,
   * US-28, or of a change of password, US-37): forgets the token, wipes the keys and goes to the login page,
   * which explains the lock (see {@link takeLockedOut}).
   */
  async lockOut(): Promise<void> {
    this.tokens.clear();
    this.keyring.lock();
    this.current.set(null);
    this.lockedOut = true;
    await this.startLogin('/dashboard');
  }

  /** True once after {@link lockOut}: the login page shows the lock message. */
  takeLockedOut(): boolean {
    const lockedOut = this.lockedOut;
    this.lockedOut = false;
    return lockedOut;
  }

  private async runStartLogin(returnTo: string, stepUp: boolean): Promise<void> {
    let loginUrl: string;
    try {
      const { authorize_url } = await firstValueFrom(this.authApi.login(returnTo, stepUp));
      ({ login_url: loginUrl } = await firstValueFrom(this.oidcApi.authorize(authorize_url)));
    } catch {
      await this.router.navigateByUrl('/login-error?code=login_unavailable');
      return;
    }
    await this.router.navigateByUrl(loginUrl);
  }

  /**
   * Ends the session on the server, then forgets the token and wipes the
   * keys from memory, even if the server cannot be reached.
   */
  async logout(): Promise<void> {
    try {
      await firstValueFrom(this.authApi.logout());
    } finally {
      this.tokens.clear();
      this.keyring.lock();
      this.current.set(null);
    }
  }
}
