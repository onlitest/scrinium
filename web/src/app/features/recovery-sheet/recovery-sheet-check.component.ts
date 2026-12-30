import {
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import { apiErrorCode } from '../../core/api';
import { RecoveryKit } from '../../core/crypto';
import { LeaveGuardService } from '../../core/leave/leave-guard.service';
import { PrintService } from '../../core/print/print.service';
import { RecoverySheetComponent, recoveryQrText } from './recovery-sheet.component';

/**
 * A recovery sheet just created: preview, «Stampa il foglio» and check of the
 * code read from the printed copy (US-10). Used by the first run and, for a new
 * sheet, by `/backup`. Until the check it asks before the user leaves: the sheet
 * is not stored anywhere.
 */
@Component({
  selector: 'app-recovery-sheet-check',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RecoverySheetComponent],
  templateUrl: './recovery-sheet-check.component.html',
})
export class RecoverySheetCheckComponent {
  /** School name and code printed in the header. */
  readonly school = input<{ name: string; code: string } | null>(null);
  /** Year label, e.g. 2026/2027. */
  readonly label = input.required<string>();
  readonly kit = input.required<RecoveryKit>();
  /** Checks the typed code on the server; rejects with the HTTP error. */
  readonly verify = input.required<(checkCode: string) => Promise<void>>();
  /** Emitted once the check code is verified. */
  readonly verified = output<void>();

  private readonly printer = inject(PrintService);
  private readonly release = inject(LeaveGuardService).hold();
  protected readonly checkInput = signal('');
  protected readonly verifying = signal(false);
  protected readonly verifyError = signal('');
  protected readonly qrText = computed(() =>
    recoveryQrText(this.label(), this.kit().recoveryPrivateKey, this.kit().epochKey),
  );

  constructor() {
    inject(DestroyRef).onDestroy(this.release);
  }

  protected print(): Promise<void> {
    return this.printer.print();
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    if (this.verifying()) return;
    this.verifying.set(true);
    this.verifyError.set('');
    try {
      await this.verify()(this.checkInput());
      this.release();
      this.verified.emit();
    } catch (error) {
      this.verifyError.set(
        apiErrorCode(error) === 'check_code_mismatch' || apiErrorCode(error) === 'invalid_request'
          ? 'Il codice non corrisponde al foglio'
          : 'Verifica non riuscita: riprova tra poco',
      );
    } finally {
      this.verifying.set(false);
    }
  }
}
