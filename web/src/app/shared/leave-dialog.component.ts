import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { LeaveGuardService } from '../core/leave/leave-guard.service';
import { ModalDialogComponent } from './modal-dialog.component';

/** Question of {@link LeaveGuardService}, on top of whatever page is open. */
@Component({
  selector: 'app-leave-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ModalDialogComponent],
  template: `
    @if (guard.asking()) {
      <app-modal-dialog
        heading="Il foglio non è ancora verificato"
        (dismissed)="guard.answer(false)"
      >
        <p>
          Scrinium non lo salva e non potrà mostrarlo di nuovo. Se esci senza averlo stampato e
          verificato, dovrai crearne un altro da «Backup e chiavi».
        </p>
        <div class="actions">
          <span class="spacer"></span>
          <button class="btn btn-secondary" type="button" (click)="guard.answer(true)">
            Esci comunque
          </button>
          <button class="btn" type="button" (click)="guard.answer(false)">Resta qui</button>
        </div>
      </app-modal-dialog>
    }
  `,
})
export class LeaveDialogComponent {
  protected readonly guard = inject(LeaveGuardService);
}
