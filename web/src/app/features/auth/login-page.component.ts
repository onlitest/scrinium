import { ChangeDetectionStrategy, Component, inject, input, OnInit, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { httpStatus } from '../../core/api';
import {
  ACCOUNT_LOCKED_MESSAGE,
  INVALID_CREDENTIALS_MESSAGE,
  TOTP_HINT,
} from '../../core/session/messages';
import { SessionService } from '../../core/session/session.service';
import { LoginFlowService } from './login-flow.service';
import { BrandComponent } from '../../shared/brand.component';

/** Error messages of the login page, by HTTP status. */
const LOGIN_ERRORS: Record<number, string> = {
  401: INVALID_CREDENTIALS_MESSAGE,
  423: ACCOUNT_LOCKED_MESSAGE,
};

/**
 * Login page of the embedded OpenID Provider (`/login?auth_request=…`).
 * Without `auth_request`, or when it is unknown or expired (404), it starts
 * a new login.
 */
@Component({
  selector: 'app-login-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [BrandComponent, RouterLink],
  template: `
    <main class="page-center">
      <app-brand kind="endorsed" />
      <form class="card" (submit)="submit($event)" novalidate>
        <h1>Accedi</h1>
        <div class="field">
          <label for="login-username">Username</label>
          <input
            id="login-username"
            type="text"
            autocomplete="username"
            autocapitalize="none"
            spellcheck="false"
            required
            [value]="username()"
            (input)="username.set(value($event))"
          />
        </div>
        <div class="field">
          <label for="login-password">Password</label>
          <input
            id="login-password"
            type="password"
            autocomplete="current-password"
            required
            [value]="password()"
            (input)="password.set(value($event))"
          />
        </div>
        <div class="field">
          <label for="login-totp">Codice a 6 cifre</label>
          <input
            id="login-totp"
            type="text"
            inputmode="numeric"
            autocomplete="one-time-code"
            maxlength="6"
            required
            [value]="totp()"
            (input)="totp.set(value($event))"
          />
          <span class="hint">{{ totpHint }}</span>
        </div>
        @if (error()) {
          <p class="alert" role="alert">{{ error() }}</p>
        }
        <div class="actions">
          <button class="btn" type="submit" [disabled]="busy()">Accedi</button>
          @if (busy()) {
            <span role="status">Verifica in corso…</span>
          }
        </div>
        <p class="activate"><a routerLink="/attiva">Ho un codice di attivazione</a></p>
        <p class="recover"><a routerLink="/recupero">Non riesci a entrare?</a></p>
      </form>
    </main>
  `,
  styles: `
    .activate {
      margin: 1.5rem 0 0;
    }
    .recover {
      margin: 0.5rem 0 0;
    }
  `,
})
export class LoginPageComponent implements OnInit {
  /** Id of the OIDC authorization request (query parameter). */
  readonly auth_request = input<string | undefined>();

  private readonly flow = inject(LoginFlowService);
  private readonly session = inject(SessionService);
  private readonly router = inject(Router);

  protected readonly totpHint = TOTP_HINT;
  protected readonly username = signal('');
  protected readonly password = signal('');
  protected readonly totp = signal('');
  protected readonly busy = signal(false);
  protected readonly error = signal('');

  ngOnInit(): void {
    if (!this.auth_request()) {
      void this.session.startLogin('/dashboard');
      return;
    }
    if (this.session.takeLockedOut()) this.error.set(ACCOUNT_LOCKED_MESSAGE);
  }

  protected value(event: Event): string {
    return (event.target as HTMLInputElement).value;
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    const authRequest = this.auth_request();
    if (this.busy() || !authRequest) return;
    if (!this.username().trim() || !this.password() || !/^\d{6}$/.test(this.totp().trim())) {
      this.error.set('Compila username, password e codice a 6 cifre');
      return;
    }
    this.busy.set(true);
    this.error.set('');
    try {
      const path = await this.flow.login(authRequest, {
        username: this.username(),
        password: this.password(),
        totpCode: this.totp(),
      });
      this.password.set('');
      await this.router.navigateByUrl(path);
    } catch (error) {
      if (httpStatus(error) === 404) {
        // The authorization request expired: start over (spec §6 «Login»).
        this.password.set('');
        this.totp.set('');
        await this.session.startLogin('/dashboard');
        return;
      }
      this.error.set(
        LOGIN_ERRORS[httpStatus(error) ?? 0] ?? 'Accesso non riuscito: riprova tra poco',
      );
      this.totp.set('');
    } finally {
      this.busy.set(false);
    }
  }
}
