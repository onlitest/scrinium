import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { apiErrorCode } from '../../core/api';
import { CryptoError, MIN_PASSWORD_LENGTH, passwordStrength } from '../../core/crypto';
import { TOTP_HINT, TOTP_REUSED_ADVICE } from '../../core/session/messages';
import { PasswordChangeService } from '../../core/session/password-change.service';
import { SessionService } from '../../core/session/session.service';
import { missingText, PASSWORD_RULES } from '../setup/password-rules';
import { PasswordStrengthComponent } from '../setup/password-strength.component';
import { RequiredNoteComponent } from '../../shared/required-note.component';

const WRONG_CREDENTIALS = `Password attuale o codice non validi. ${TOTP_REUSED_ADVICE}`;

/** «Cambia la password» of `/account` (US-37, spec fetta-6 §5.1). */
@Component({
  selector: 'app-password-form',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RequiredNoteComponent, PasswordStrengthComponent, RouterLink],
  template: `
    <section aria-labelledby="password-title">
      <h2 id="password-title">Cambia la password</h2>
      <p>Le tue chiavi e i tuoi accessi non cambiano. Le altre sessioni aperte si chiudono.</p>
      <form (submit)="submit($event)" novalidate>
        <app-required-note />
        <div class="field">
          <label for="pp-current">Password attuale</label>
          <input
            id="pp-current"
            aria-required="true"
            type="password"
            autocomplete="current-password"
            [value]="current()"
            (input)="current.set(value($event))"
          />
        </div>
        <div class="field">
          <label for="pp-next">Nuova password</label>
          <input
            id="pp-next"
            aria-required="true"
            type="password"
            autocomplete="new-password"
            aria-describedby="pp-next-hint"
            [value]="next()"
            (input)="next.set(value($event))"
          />
          <span id="pp-next-hint" class="hint">{{ rules }}: meglio più parole.</span>
          <app-password-strength [password]="next()" />
        </div>
        <div class="field">
          <label for="pp-repeat">Ripeti la nuova password</label>
          <input
            id="pp-repeat"
            aria-required="true"
            type="password"
            autocomplete="new-password"
            [value]="repeat()"
            (input)="repeat.set(value($event))"
          />
        </div>
        <div class="field">
          <label for="pp-code">Codice a 6 cifre</label>
          <input
            id="pp-code"
            aria-required="true"
            type="text"
            inputmode="numeric"
            autocomplete="one-time-code"
            maxlength="6"
            aria-describedby="pp-code-hint"
            [value]="code()"
            (input)="code.set(value($event))"
          />
          <span id="pp-code-hint" class="hint">{{ totpHint }}</span>
        </div>
        @if (error()) {
          <p class="alert" role="alert">{{ error() }}</p>
        }
        <div class="actions">
          <button class="btn" type="submit" [disabled]="busy()">Cambia la password</button>
        </div>
      </form>
      <div role="status">
        @if (busy()) {
          <p>Cambio in corso…</p>
        } @else if (done()) {
          <p class="success">Password cambiata.</p>
        }
      </div>
      @if (done()) {
        @if (session.isPrincipal()) {
          <p>
            I backup fatti finora si aprono ancora con la password precedente. Se temi che qualcuno
            la conosca, fanne uno nuovo e cancella quelli vecchi.
            <a routerLink="/backup">Backup e chiavi</a>
          </p>
        } @else {
          <p>Se temi che qualcuno conoscesse la password precedente, avvisa il dirigente.</p>
        }
      }
    </section>
  `,
  styles: `
    form {
      max-width: 28rem;
    }
  `,
})
export class PasswordFormComponent {
  protected readonly rules = PASSWORD_RULES;
  protected readonly totpHint = TOTP_HINT;
  protected readonly session = inject(SessionService);
  private readonly changes = inject(PasswordChangeService);

  protected readonly current = signal('');
  protected readonly next = signal('');
  protected readonly repeat = signal('');
  protected readonly code = signal('');
  protected readonly busy = signal(false);
  protected readonly done = signal(false);
  protected readonly error = signal('');

  protected value(event: Event): string {
    return (event.target as HTMLInputElement).value;
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    if (this.busy()) return;
    this.done.set(false);
    this.error.set(this.invalid());
    if (this.error()) return;
    this.busy.set(true);
    try {
      await this.changes.change({
        current: this.current(),
        next: this.next(),
        totpCode: this.code(),
      });
      for (const field of [this.current, this.next, this.repeat, this.code]) field.set('');
      this.done.set(true);
    } catch (error) {
      if (apiErrorCode(error) === 'account_locked') await this.session.lockOut();
      else this.error.set(describe(error));
    } finally {
      this.busy.set(false);
    }
  }

  /** The first thing to correct, or empty. */
  private invalid(): string {
    if (passwordStrength(this.next()) === 'too_short') {
      return `La nuova password deve avere almeno ${MIN_PASSWORD_LENGTH} caratteri.`;
    }
    const missing = missingText(this.next());
    if (missing) return `Nella nuova password ${missing}.`;
    if (this.next() !== this.repeat()) return 'Le due password non coincidono.';
    if (this.next().normalize('NFC') === this.current().normalize('NFC')) {
      return 'La nuova password è uguale a quella attuale.';
    }
    if (!this.current() || !/^\d{6}$/.test(this.code().trim())) return WRONG_CREDENTIALS;
    return '';
  }
}

function describe(error: unknown): string {
  const wrong =
    apiErrorCode(error) === 'invalid_credentials' ||
    (error instanceof CryptoError && error.code === 'key_mismatch');
  return wrong
    ? WRONG_CREDENTIALS
    : 'Non è stato possibile cambiare la password: vale ancora quella precedente. Riprova tra poco.';
}
