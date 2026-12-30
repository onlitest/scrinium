import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import { apiErrorCode } from '../../core/api';
import { TOTP_REUSED_ADVICE } from '../../core/session/messages';
import { QrCodeComponent } from '../../shared/qr-code.component';
import { AccountActivationService } from './account-activation.service';

const ERRORS: Record<string, string> = {
  invalid_totp: `Codice non valido. ${TOTP_REUSED_ADVICE} Controlla anche che l'ora del telefono sia corretta.`,
  username_taken: 'Questo username è già in uso',
  invalid_activation_code: 'Il codice di attivazione non è più valido: ricarica la pagina',
  not_found: 'L’attivazione non è più valida: ricarica la pagina',
};

/** Splits a base32 secret in groups of four characters, for reading aloud. */
export function groupSecret(secret: string): string {
  return secret.replace(/(.{4})(?=.)/g, '$1 ');
}

/**
 * «Secondo fattore di sicurezza (MFA)»: TOTP enrolment and account activation (US-05), in the
 * first run, in `/attiva` and in `/recupero`. An irreversible operation passes
 * a `confirmation`, a box to tick before the button is enabled; its
 * explanation is projected above the box.
 */
@Component({
  selector: 'app-totp-step',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [QrCodeComponent],
  template: `
    <h1>Secondo fattore di sicurezza (MFA)</h1>
    <ol class="steps">
      <li>
        Apri sul telefono un'app di autenticazione. Se non ne hai una, scaricala dallo store del
        telefono: per esempio Google Authenticator, Microsoft Authenticator o FreeOTP.
      </li>
      <li>
        Dall'app, aggiungi un account e inquadra il codice QR. Se non riesci, scrivi a mano la
        chiave segreta.
      </li>
      <li>Scrivi qui sotto il codice a 6 cifre che l'app mostra.</li>
    </ol>
    <p>
      Inquadra il codice dall'app, non dalla fotocamera del telefono: potresti non ritrovare più i
      codici. L'app ti servirà a ogni accesso.
    </p>
    @if (flow.totp(); as totp) {
      <div class="enrol">
        <app-qr-code
          [text]="totp.otpauth_uri"
          ecc="M"
          label="Codice QR per l'app di autenticazione"
        />
        <div>
          <p class="label">Chiave segreta</p>
          <code class="secret" role="group" aria-label="Chiave segreta TOTP">{{ secret() }}</code>
        </div>
      </div>
    }
    <form (submit)="submit($event)" novalidate>
      <div class="field">
        <label for="totp-code">Codice a 6 cifre</label>
        <input
          id="totp-code"
          type="text"
          inputmode="numeric"
          autocomplete="one-time-code"
          maxlength="6"
          [attr.aria-invalid]="error() ? 'true' : null"
          aria-describedby="totp-hint"
          [value]="code()"
          (input)="code.set($any($event.target).value)"
        />
        <span id="totp-hint" class="hint">Il codice che l'app mostra in questo momento.</span>
      </div>
      <ng-content />
      @if (confirmation()) {
        <label class="check">
          <input
            type="checkbox"
            [checked]="confirmed()"
            (change)="confirmed.set($any($event.target).checked)"
          />
          {{ confirmation() }}
        </label>
      }
      @if (error()) {
        <p class="alert" role="alert">{{ error() }}</p>
      }
      <div class="actions">
        @if (canGoBack()) {
          <button class="btn btn-secondary" type="button" [disabled]="busy()" (click)="back.emit()">
            Indietro
          </button>
        }
        <span class="spacer"></span>
        @if (busy()) {
          <span role="status">{{ busyLabel() }}</span>
        }
        <button
          class="btn"
          type="submit"
          [class.btn-danger]="!!confirmation()"
          [disabled]="busy() || (!!confirmation() && !confirmed())"
        >
          {{ submitLabel() }}
        </button>
      </div>
    </form>
  `,
  styles: `
    .enrol {
      display: flex;
      flex-wrap: wrap;
      gap: 1.5rem;
      align-items: center;
      margin: 1rem 0 1.5rem;
    }
    .label {
      margin: 0 0 0.25rem;
      font-weight: 600;
    }
    .secret {
      display: inline-block;
      padding: 0.5rem 0.75rem;
      font-family: var(--mono);
      font-size: 1.05rem;
      letter-spacing: 0.05em;
      background: var(--sand);
      border: 1px solid var(--line);
      border-radius: 6px;
      word-break: break-all;
    }
  `,
})
export class TotpStepComponent {
  protected readonly flow = inject(AccountActivationService);
  /** Offers «Indietro», to choose another username when it is taken. */
  readonly canGoBack = input(false);
  readonly submitLabel = input('Attiva');
  readonly busyLabel = input('Attivazione in corso…');
  /** Label of the mandatory confirmation box; empty for none. */
  readonly confirmation = input('');
  /** The user goes back. */
  readonly back = output<void>();
  /** Emitted once the account is active. */
  readonly next = output<void>();

  protected readonly code = signal('');
  protected readonly confirmed = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal('');
  protected readonly secret = computed(() => groupSecret(this.flow.totp()?.secret ?? ''));

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    if (this.busy() || (this.confirmation() && !this.confirmed())) return;
    if (!/^\d{6}$/.test(this.code().trim())) {
      this.error.set('Scrivi le 6 cifre mostrate dall’app');
      return;
    }
    this.busy.set(true);
    this.error.set('');
    try {
      await this.flow.activate(this.code());
      this.next.emit();
    } catch (error) {
      this.error.set(
        { ...ERRORS, ...this.flow.activationErrors }[apiErrorCode(error) ?? ''] ??
          'Attivazione non riuscita: riprova tra poco',
      );
    } finally {
      this.busy.set(false);
    }
  }
}
