import {
  ChangeDetectionStrategy,
  Component,
  effect,
  inject,
  input,
  model,
  signal,
  untracked,
} from '@angular/core';
import { KeyCheck, KeyOwner, RecipientKeysService } from '../../core/access/recipient-keys.service';
import { CodeTextComponent } from '../../shared/code-text.component';

/**
 * Comparison of a user's key fingerprint before wrapping keys for them (US-06,
 * spec fetta-3 §5.1). With a valid attestation there is no checkbox and
 * `accepted` is true at once.
 */
@Component({
  selector: 'app-key-check',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [CodeTextComponent],
  template: `
    @if (error()) {
      <p class="alert" role="alert">{{ error() }}</p>
    } @else if (result(); as r) {
      @if (r !== 'verified' || showVerified()) {
        @if (r === 'verified') {
          <p>L'impronta di questa chiave è già stata verificata.</p>
        } @else {
          @if (r === 'mismatch') {
            <p class="notice">
              Attenzione: la chiave non corrisponde a quella verificata in passato. Ripeti il
              confronto con cura.
            </p>
          }
          <p>Chiedi al docente di leggerti l'impronta della sua chiave e confrontala con questa.</p>
        }
        <app-code-text [text]="fingerprint()" label="Impronta della chiave" />
      }
      @if (r !== 'verified') {
        <label class="check">
          <input
            type="checkbox"
            [checked]="accepted()"
            [attr.aria-invalid]="showError() ? 'true' : null"
            [attr.aria-describedby]="showError() ? 'kc-error' : null"
            (change)="accepted.set($any($event.target).checked)"
          />
          L'impronta è uguale a quella mostrata al docente
        </label>
        @if (showError()) {
          <div class="field">
            <span id="kc-error" class="error">Confronta l'impronta prima di continuare.</span>
          </div>
        }
      }
    }
  `,
})
export class KeyCheckComponent {
  /** The user who will receive the keys. */
  readonly user = input.required<KeyOwner>();
  /** Shows the fingerprint even when it is already verified. */
  readonly showVerified = input(false);
  /** The form was submitted: shows the error if the box is not ticked. */
  readonly submitted = input(false);
  /** True when keys may be wrapped for the user. */
  readonly accepted = model(false);

  private readonly keys = inject(RecipientKeysService);
  protected readonly result = signal<KeyCheck | null>(null);
  protected readonly fingerprint = signal('');
  protected readonly error = signal('');

  constructor() {
    effect(() => {
      const user = this.user();
      untracked(() => void this.verify(user));
    });
  }

  protected showError(): boolean {
    return this.submitted() && !this.accepted();
  }

  private async verify(user: KeyOwner): Promise<void> {
    this.accepted.set(false);
    this.result.set(null);
    this.error.set('');
    try {
      const fingerprint = await this.keys.fingerprint(user);
      const result = await this.keys.check(user);
      if (this.user() !== user) return;
      this.fingerprint.set(fingerprint);
      this.result.set(result);
      this.accepted.set(result === 'verified');
    } catch {
      if (this.user() === user) {
        this.error.set('Non è stato possibile verificare la chiave: ricarica la pagina.');
      }
    }
  }
}
