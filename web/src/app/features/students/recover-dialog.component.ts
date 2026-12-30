import { ChangeDetectionStrategy, Component, input, output, signal } from '@angular/core';
import { LookupReason } from '../../core/api';
import { ModalDialogComponent } from '../../shared/modal-dialog.component';
import { RequiredNoteComponent } from '../../shared/required-note.component';
import { LookupReasonFieldsComponent } from '../lookup/lookup-reason-fields.component';

/** Reason and note of a recovery. */
export interface RecoverRequest {
  reason: LookupReason;
  note: string;
}

/** «Recupera pseudonimo»: asks for the reason; the page runs the lookup (US-27). */
@Component({
  selector: 'app-recover-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ModalDialogComponent, RequiredNoteComponent, LookupReasonFieldsComponent],
  template: `
    <app-modal-dialog heading="Recupera pseudonimo" (dismissed)="closed.emit(null)">
      <form (submit)="submit($event)" novalidate>
        <p>
          Iniziativa: <strong>{{ initiative() }}</strong>
        </p>
        <app-required-note />
        <app-lookup-reason-fields [(reason)]="reason" [(note)]="note" [submitted]="submitted()" />
        <div class="actions">
          <span class="spacer"></span>
          <button class="btn btn-secondary" type="button" (click)="closed.emit(null)">
            Annulla
          </button>
          <button class="btn" type="submit">Mostra</button>
        </div>
      </form>
    </app-modal-dialog>
  `,
})
export class RecoverDialogComponent {
  /** Name of the initiative. */
  readonly initiative = input.required<string>();
  /** The request, or null if cancelled. */
  readonly closed = output<RecoverRequest | null>();

  protected readonly reason = signal<LookupReason | ''>('');
  protected readonly note = signal('');
  protected readonly submitted = signal(false);

  protected submit(event: Event): void {
    event.preventDefault();
    this.submitted.set(true);
    const reason = this.reason();
    if (reason) this.closed.emit({ reason, note: this.note().trim() });
  }
}
