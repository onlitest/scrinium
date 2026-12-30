import { ChangeDetectionStrategy, Component, inject, input, output, signal } from '@angular/core';
import { SchoolYear } from '../../core/api';
import { ModalDialogComponent } from '../../shared/modal-dialog.component';
import { backupError } from './backup-errors';
import { MissingKeysError, RecoverySheetRenewalService } from './recovery-sheet-renewal.service';

/** Confirmation of a new recovery sheet; then the page shows the sheet itself. */
@Component({
  selector: 'app-new-sheet-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ModalDialogComponent],
  template: `
    <app-modal-dialog
      [heading]="'Nuovo foglio per l\\'anno ' + year().label"
      (dismissed)="cancel()"
    >
      <p class="notice">
        Il foglio precedente non servirà più a recuperare l'accesso: distruggilo dopo aver stampato
        quello nuovo.
      </p>
      <p>Chi sta usando Scrinium in questo momento dovrà accedere di nuovo.</p>
      <div role="status">
        @if (busy()) {
          <p>Generazione delle chiavi…</p>
        }
      </div>
      @if (error()) {
        <p class="alert" role="alert">{{ error() }}</p>
      }
      <div class="actions">
        <span class="spacer"></span>
        <button class="btn btn-secondary" type="button" [disabled]="busy()" (click)="cancel()">
          Annulla
        </button>
        <button class="btn" type="button" [disabled]="busy()" (click)="confirm()">
          Crea il foglio
        </button>
      </div>
    </app-modal-dialog>
  `,
})
export class NewSheetDialogComponent {
  readonly year = input.required<SchoolYear>();
  readonly closed = output<void>();

  private readonly renewal = inject(RecoverySheetRenewalService);
  protected readonly busy = signal(false);
  protected readonly error = signal('');

  protected cancel(): void {
    if (!this.busy()) this.closed.emit();
  }

  protected async confirm(): Promise<void> {
    if (this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    try {
      await this.renewal.renew(this.year());
      this.closed.emit();
    } catch (error) {
      this.error.set(
        error instanceof MissingKeysError
          ? `Ti manca la chiave di: ${error.names.join(', ')}. Fattela dare da un altro DS.`
          : (backupError(error) ?? ''),
      );
    } finally {
      this.busy.set(false);
    }
  }
}
