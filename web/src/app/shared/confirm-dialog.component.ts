import { ChangeDetectionStrategy, Component, input, output, signal } from '@angular/core';
import { ModalDialogComponent } from './modal-dialog.component';

/** An operation to confirm before it is carried out and recorded. */
export interface ConfirmRequest {
  heading: string;
  /** What is about to happen. */
  text: string;
  /** Label of the button that carries out the operation. */
  confirmLabel: string;
  /** The operation; the dialog stays open if it fails. */
  action: () => Promise<void>;
  /** Runs once the dialog has closed after a successful `action`. */
  done?: () => void;
}

/**
 * Confirmation of an operation that ends up in the audit log and needs no
 * written reason (for revocations see `ReasonDialogComponent`).
 */
@Component({
  selector: 'app-confirm-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ModalDialogComponent],
  template: `
    <app-modal-dialog [heading]="request().heading" (dismissed)="cancel()">
      <p>{{ request().text }}</p>
      <p>L'operazione viene registrata.</p>
      @if (error()) {
        <p class="alert" role="alert">{{ error() }}</p>
      }
      <div class="actions">
        <span class="spacer"></span>
        <button class="btn btn-secondary" type="button" [disabled]="busy()" (click)="cancel()">
          Annulla
        </button>
        <button class="btn" type="button" [disabled]="busy()" (click)="confirm()">
          {{ request().confirmLabel }}
        </button>
      </div>
    </app-modal-dialog>
  `,
})
export class ConfirmDialogComponent {
  readonly request = input.required<ConfirmRequest>();
  /** Message for a failure of the action, or null to show none. */
  readonly describeError = input.required<(error: unknown) => string | null>();
  /** Close the dialog: cancelled or carried out. Emitted before `done` runs. */
  readonly closed = output<void>();

  protected readonly busy = signal(false);
  protected readonly error = signal('');

  protected cancel(): void {
    if (!this.busy()) this.closed.emit();
  }

  protected async confirm(): Promise<void> {
    if (this.busy()) return;
    const { action, done } = this.request();
    this.busy.set(true);
    this.error.set('');
    try {
      await action();
    } catch (error) {
      this.error.set(this.describeError()(error) ?? '');
      return;
    } finally {
      this.busy.set(false);
    }
    this.closed.emit();
    done?.();
  }
}
