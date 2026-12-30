import { ChangeDetectionStrategy, Component, inject, input, output, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { apiErrorCode, ConsultationFilter, RegisterApi } from '../../core/api';
import { DownloadService } from '../../core/download/download.service';
import { StepUpCancelled, StepUpService } from '../../core/session/step-up.service';
import { ModalDialogComponent } from '../../shared/modal-dialog.component';

/** «Scarica il registro in PDF»: the rows of the current filters (US-29). */
@Component({
  selector: 'app-export-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ModalDialogComponent],
  template: `
    <app-modal-dialog heading="Scarica il registro in PDF" (dismissed)="cancel()">
      <p>Righe: {{ rows() }}</p>
      @if (notesReadable()) {
        <label class="check">
          <input
            type="checkbox"
            aria-describedby="rx-notes-hint"
            [checked]="includeNotes()"
            (change)="includeNotes.set($any($event.target).checked)"
          />
          Includi le note scritte dagli utenti
        </label>
        <p id="rx-notes-hint" class="hint">
          Sono i testi del campo «Nota», compilato da chi ha fatto la consultazione.
        </p>
        @if (includeNotes()) {
          <p class="notice">
            Le note possono contenere nomi o altri dati personali: conserva il PDF con la stessa
            cura.
          </p>
        }
      }
      <p>L'operazione viene registrata.</p>
      @if (error()) {
        <p class="alert" role="alert">{{ error() }}</p>
      }
      <div class="actions">
        <span class="spacer"></span>
        <button class="btn btn-secondary" type="button" [disabled]="busy()" (click)="cancel()">
          Annulla
        </button>
        <button class="btn" type="button" [disabled]="busy()" (click)="download()">Scarica</button>
      </div>
    </app-modal-dialog>
  `,
})
export class ExportDialogComponent {
  readonly filter = input.required<ConsultationFilter>();
  /** How many consultations the filters select. */
  readonly rows = input.required<number>();
  /** The year is open: its notes can still be read. */
  readonly notesReadable = input.required<boolean>();
  /** True if the PDF was saved. */
  readonly closed = output<boolean>();

  private readonly api = inject(RegisterApi);
  private readonly stepUp = inject(StepUpService);
  private readonly downloads = inject(DownloadService);

  protected readonly includeNotes = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal('');

  protected cancel(): void {
    if (!this.busy()) this.closed.emit(false);
  }

  protected async download(): Promise<void> {
    if (this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    try {
      const response = await this.stepUp.run(() =>
        firstValueFrom(this.api.exportConsultations(this.filter(), this.includeNotes())),
      );
      const outcome = await this.downloads.saveResponse(response, 'registro-consultazioni.pdf');
      this.closed.emit(outcome === 'saved');
    } catch (error) {
      if (!(error instanceof StepUpCancelled)) this.error.set(this.describe(error));
    } finally {
      this.busy.set(false);
    }
  }

  private describe(error: unknown): string {
    return apiErrorCode(error) === 'too_many_rows'
      ? 'Il PDF può contenere al massimo 5000 righe: restringi i filtri.'
      : 'Non è stato possibile scaricare il PDF: riprova tra poco.';
  }
}
