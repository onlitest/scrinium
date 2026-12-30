import { ChangeDetectionStrategy, Component, inject, output, signal } from '@angular/core';
import { CryptoError } from '../core/crypto';
import { KeyringService } from '../core/session/keyring.service';
import { SessionService } from '../core/session/session.service';

/**
 * Password field that unlocks the keys, with «Sblocca» and «Esci»: the content
 * of `/sblocca` and of the dialog shown after inactivity.
 */
@Component({
  selector: 'app-unlock-form',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <form (submit)="submit($event)" novalidate>
      <div class="field">
        <label for="unlock-password">Password</label>
        <input
          id="unlock-password"
          type="password"
          autocomplete="current-password"
          required
          [value]="password()"
          (input)="password.set($any($event.target).value)"
        />
      </div>
      @if (error()) {
        <p class="alert" role="alert">{{ error() }}</p>
      }
      <div class="actions">
        <button class="btn" type="submit" [disabled]="busy()">Sblocca</button>
        @if (busy()) {
          <span role="status">Sblocco in corso…</span>
        }
        <span class="spacer"></span>
        <button class="btn btn-quiet" type="button" (click)="logout()">Esci</button>
      </div>
    </form>
  `,
})
export class UnlockFormComponent {
  /** The keys are available again. */
  readonly unlocked = output<void>();

  private readonly keyring = inject(KeyringService);
  private readonly session = inject(SessionService);

  protected readonly password = signal('');
  protected readonly busy = signal(false);
  protected readonly error = signal('');

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    if (this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    try {
      await this.keyring.unlock(this.password());
      this.password.set('');
      this.unlocked.emit();
    } catch (error) {
      this.error.set(
        error instanceof CryptoError ? 'Password errata' : 'Sblocco non riuscito: riprova tra poco',
      );
    } finally {
      this.busy.set(false);
    }
  }

  protected async logout(): Promise<void> {
    await this.session.logout().catch(() => undefined);
    void this.session.startLogin('/dashboard');
  }
}
