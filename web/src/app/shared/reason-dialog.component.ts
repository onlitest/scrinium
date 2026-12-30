import { ChangeDetectionStrategy, Component, input, output, signal } from '@angular/core';
import { ModalDialogComponent } from './modal-dialog.component';
import { RequiredNoteComponent } from './required-note.component';

/**
 * Revocation dialog: explanation (projected), «Motivo della revoca»
 * (required), «Annulla» and «Revoca». Runs `action` with the trimmed reason
 * and stays open if it fails.
 */
@Component({
  selector: 'app-reason-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RequiredNoteComponent, ModalDialogComponent],
  template: `
    <app-modal-dialog [heading]="heading()" (dismissed)="cancel()">
      <form (submit)="submit($event)" novalidate>
        <app-required-note />
        <ng-content />
        <div class="field">
          <label for="rd-reason">Motivo della revoca</label>
          <input
            id="rd-reason"
            aria-required="true"
            type="text"
            maxlength="500"
            autocomplete="off"
            [attr.aria-invalid]="invalid() ? 'true' : null"
            [attr.aria-describedby]="invalid() ? 'rd-reason-error' : null"
            [value]="reason()"
            (input)="reason.set($any($event.target).value)"
          />
          @if (invalid()) {
            <span id="rd-reason-error" class="error">Scrivi il motivo della revoca.</span>
          }
        </div>
        @if (error()) {
          <p class="alert" role="alert">{{ error() }}</p>
        }
        <div class="actions">
          <span class="spacer"></span>
          <button class="btn btn-secondary" type="button" (click)="cancel()">Annulla</button>
          <button class="btn btn-danger" type="submit" [disabled]="busy()">Revoca</button>
        </div>
      </form>
    </app-modal-dialog>
  `,
})
export class ReasonDialogComponent {
  readonly heading = input.required<string>();
  /** The revocation itself. */
  readonly action = input.required<(reason: string) => Promise<void>>();
  /** Message for a failure of `action`, or null to show none. */
  readonly describeError = input.required<(error: unknown) => string | null>();
  /** True if the action was carried out. */
  readonly closed = output<boolean>();

  protected readonly reason = signal('');
  protected readonly invalid = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal('');

  protected cancel(): void {
    if (!this.busy()) this.closed.emit(false);
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    const reason = this.reason().trim();
    this.invalid.set(reason === '');
    if (!reason || this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    try {
      await this.action()(reason);
      this.closed.emit(true);
    } catch (error) {
      this.error.set(this.describeError()(error) ?? '');
    } finally {
      this.busy.set(false);
    }
  }
}
