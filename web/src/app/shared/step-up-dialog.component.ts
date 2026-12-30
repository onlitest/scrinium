import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { StepUpPrompt, StepUpService } from '../core/session/step-up.service';
import { ModalDialogComponent } from './modal-dialog.component';

/**
 * «Conferma la tua identità» (spec fetta-2 §5.4): shown while
 * `StepUpService` asks for password and TOTP code. Placed once in the shell.
 */
@Component({
  selector: 'app-step-up-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ModalDialogComponent],
  template: `
    @if (stepUp.prompt(); as prompt) {
      <app-modal-dialog heading="Conferma la tua identità" (dismissed)="cancel(prompt)">
        <form (submit)="confirm(prompt, $event)" novalidate>
          <p>
            Per questa operazione serve un accesso recente: inserisci di nuovo le tue credenziali.
          </p>
          @if (prompt.error) {
            <p class="alert" role="alert">{{ prompt.error }}</p>
          }
          <div class="field">
            <label for="su-password">Password</label>
            <input
              id="su-password"
              type="password"
              autocomplete="current-password"
              [attr.aria-invalid]="missing() && !password() ? 'true' : null"
              [value]="password()"
              (input)="password.set($any($event.target).value)"
            />
          </div>
          <div class="field">
            <label for="su-totp">Codice a 6 cifre</label>
            <input
              id="su-totp"
              type="text"
              inputmode="numeric"
              autocomplete="one-time-code"
              maxlength="6"
              [attr.aria-invalid]="missing() && !totpCode() ? 'true' : null"
              [value]="totpCode()"
              (input)="totpCode.set($any($event.target).value)"
            />
          </div>
          <div class="actions">
            <span class="spacer"></span>
            <button class="btn btn-secondary" type="button" (click)="cancel(prompt)">
              Annulla
            </button>
            <button class="btn" type="submit">Conferma</button>
          </div>
        </form>
      </app-modal-dialog>
    }
  `,
})
export class StepUpDialogComponent {
  protected readonly stepUp = inject(StepUpService);
  protected readonly password = signal('');
  protected readonly totpCode = signal('');
  protected readonly missing = signal(false);

  protected confirm(prompt: StepUpPrompt, event: Event): void {
    event.preventDefault();
    const password = this.password();
    const totpCode = this.totpCode().trim();
    if (!password || !totpCode) {
      this.missing.set(true);
      return;
    }
    this.reset();
    prompt.answer({ password, totpCode });
  }

  protected cancel(prompt: StepUpPrompt): void {
    this.reset();
    prompt.answer(null);
  }

  private reset(): void {
    this.password.set('');
    this.totpCode.set('');
    this.missing.set(false);
  }
}
