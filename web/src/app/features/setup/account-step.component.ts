import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  output,
  signal,
} from '@angular/core';
import { isAcceptablePassword } from '../../core/crypto';
import { apiErrorCode } from '../../core/api';
import { AccountActivationService, AccountForm } from './account-activation.service';
import { PASSWORD_RULES } from './password-rules';
import { PasswordStrengthComponent } from './password-strength.component';
import { isValidUsername } from './setup-steps';
import { RequiredNoteComponent } from '../../shared/required-note.component';

const ERRORS: Record<string, string> = {
  invalid_request: 'Alcuni dati non sono validi: controlla lo username.',
  invalid_activation_code: 'Il codice di attivazione non è più valido: ricarica la pagina.',
  not_found: 'L’attivazione non è più valida: ricarica la pagina.',
};

/**
 * «Il tuo account»: name, username and password (US-02, US-05, US-34). Step
 * 3 of the first run, of `/recupero` and step 2 of `/attiva`. A name or a
 * username that cannot change is only shown. «Avanti» prepares the second factor.
 */
@Component({
  selector: 'app-account-step',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RequiredNoteComponent, PasswordStrengthComponent],
  template: `
    <h1>Il tuo account</h1>
    <form (submit)="submit($event)" novalidate>
      <app-required-note />
      @if (flow.nameEditable) {
        <div class="field">
          <label for="acc-last">Cognome</label>
          <input
            id="acc-last"
            aria-required="true"
            type="text"
            autocomplete="family-name"
            [value]="flow.account().lastName"
            (input)="update('lastName', $event)"
          />
        </div>
        <div class="field">
          <label for="acc-first">Nome</label>
          <input
            id="acc-first"
            aria-required="true"
            type="text"
            autocomplete="given-name"
            [value]="flow.account().firstName"
            (input)="update('firstName', $event)"
          />
        </div>
      } @else {
        <p>
          Account di <strong>{{ flow.account().lastName }} {{ flow.account().firstName }}</strong>
        </p>
      }
      <div class="field">
        <label for="acc-user">Username</label>
        <input
          id="acc-user"
          [attr.aria-required]="flow.usernameEditable ? 'true' : null"
          type="text"
          autocomplete="username"
          autocapitalize="none"
          spellcheck="false"
          [attr.aria-describedby]="flow.usernameEditable ? 'acc-user-hint' : null"
          [readOnly]="!flow.usernameEditable"
          [attr.aria-invalid]="usernameError() ? 'true' : null"
          [value]="flow.account().username"
          (input)="update('username', $event)"
          (blur)="userTouched.set(true)"
        />
        @if (flow.usernameEditable) {
          <span id="acc-user-hint" class="hint"
            >Da 3 a 32 caratteri: lettere minuscole, cifre, punto, trattino.</span
          >
        }
        @if (usernameError()) {
          <span class="error">Lo username non è valido</span>
        }
      </div>
      <div class="field">
        <label for="acc-pass">Password</label>
        <input
          id="acc-pass"
          aria-required="true"
          type="password"
          autocomplete="new-password"
          aria-describedby="acc-pass-hint"
          [value]="password()"
          (input)="password.set(value($event))"
        />
        <span id="acc-pass-hint" class="hint"
          >{{ rules }}: è l'unica chiave dei dati, non si può reimpostare.</span
        >
        <app-password-strength [password]="password()" />
      </div>
      <div class="field">
        <label for="acc-repeat">Ripeti la password</label>
        <input
          id="acc-repeat"
          aria-required="true"
          type="password"
          autocomplete="new-password"
          [attr.aria-invalid]="mismatch() ? 'true' : null"
          [value]="repeat()"
          (input)="repeat.set(value($event))"
        />
        @if (mismatch()) {
          <span class="error">Le due password non coincidono</span>
        }
      </div>
      @if (error()) {
        <p class="alert" role="alert">{{ error() }}</p>
      }
      <div class="actions">
        <button class="btn btn-secondary" type="button" [disabled]="busy()" (click)="back.emit()">
          Indietro
        </button>
        <span class="spacer"></span>
        @if (busy()) {
          <span role="status">Preparazione dell'account…</span>
        }
        <button class="btn" type="submit" [disabled]="!valid() || busy()">Avanti</button>
      </div>
    </form>
  `,
})
export class AccountStepComponent {
  protected readonly rules = PASSWORD_RULES;
  protected readonly flow = inject(AccountActivationService);
  /** Emitted once the activation is started and the TOTP secret is ready. */
  readonly next = output<void>();
  /** The user goes back. */
  readonly back = output<void>();

  protected readonly password = signal('');
  protected readonly repeat = signal('');
  protected readonly userTouched = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal('');

  protected readonly mismatch = computed(
    () => this.repeat() !== '' && this.repeat() !== this.password(),
  );
  protected readonly usernameError = computed(
    () =>
      this.userTouched() &&
      this.flow.account().username !== '' &&
      !isValidUsername(this.flow.account().username),
  );
  protected readonly valid = computed(() => {
    const a = this.flow.account();
    return (
      a.lastName.trim() !== '' &&
      a.firstName.trim() !== '' &&
      isValidUsername(a.username) &&
      isAcceptablePassword(this.password()) &&
      this.password() === this.repeat()
    );
  });

  protected value(event: Event): string {
    return (event.target as HTMLInputElement).value;
  }

  protected update(key: keyof AccountForm, event: Event): void {
    const value = this.value(event);
    this.flow.account.update((a) => ({ ...a, [key]: value }));
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    if (!this.valid() || this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    try {
      await this.flow.register(this.password());
      this.password.set('');
      this.repeat.set('');
      this.next.emit();
    } catch (error) {
      this.error.set(
        { ...ERRORS, ...this.flow.accountErrors }[apiErrorCode(error) ?? ''] ??
          'Non è stato possibile creare l’account: riprova tra poco.',
      );
    } finally {
      this.busy.set(false);
    }
  }
}
