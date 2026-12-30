import { ChangeDetectionStrategy, Component, inject, input, output, signal } from '@angular/core';
import { DeletionReportsApi, StudentCleanupResult } from '../../../core/api';
import { PdfDownloadComponent } from '../../../shared/pdf-download.component';
import { backupError } from '../../backup/backup-errors';
import { studentsDeleted } from './cleanup-texts';
import { StudentCleanupService } from './student-cleanup.service';

/**
 * After a cleanup: the report, and the previous backups to delete because they
 * still contain the deleted students. They can go only once there is a backup
 * made after the cleanup.
 */
@Component({
  selector: 'app-cleanup-done',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [PdfDownloadComponent],
  template: `
    <p class="success" role="status">{{ text(result().deleted) }}</p>
    <p>
      <app-pdf-download
        fallbackName="verbale-pulizia-studenti.pdf"
        [url]="reports.pdfUrl(result().report_id)"
        >Scarica il verbale</app-pdf-download
      >
    </p>
    <p class="alert" role="alert">
      Cancella i backup precedenti per completare la pulizia. Contengono ancora i dati degli
      studenti cancellati: finché esistono, la cancellazione richiesta dal DM 215/2026 e dal GDPR
      non è completa. Le copie su chiavette o altri dischi vanno cancellate a mano.
    </p>
    @if (!backedUp()) {
      <p class="alert" role="alert">
        Il nuovo backup non è riuscito: fanne uno prima di cancellare i precedenti.
      </p>
    }
    <div role="status">
      @if (message()) {
        <p>{{ message() }}</p>
      }
    </div>
    @if (error()) {
      <p class="alert" role="alert">{{ error() }}</p>
    }
    <div class="actions">
      <span class="spacer"></span>
      <button class="btn btn-secondary" type="button" [disabled]="busy()" (click)="later()">
        Lo farò più tardi
      </button>
      @if (backedUp()) {
        <button class="btn" type="button" [disabled]="busy()" (click)="deletePrevious()">
          Cancella i backup precedenti
        </button>
      } @else {
        <button class="btn" type="button" [disabled]="busy()" (click)="backUp()">
          Fai un backup ora
        </button>
      }
    </div>
  `,
})
export class CleanupDoneComponent {
  readonly result = input.required<StudentCleanupResult>();
  /** The dialog can be closed; true if the previous backups were deleted. */
  readonly finished = output<boolean>();

  private readonly service = inject(StudentCleanupService);
  protected readonly reports = inject(DeletionReportsApi);
  protected readonly text = studentsDeleted;
  private readonly backupMade = signal(false);
  protected readonly busy = signal(false);
  protected readonly message = signal('');
  protected readonly error = signal('');

  protected backedUp(): boolean {
    return this.result().backup !== null || this.backupMade();
  }

  /** Also for Escape, handled by the dialog. */
  later(): void {
    if (!this.busy()) this.finished.emit(false);
  }

  protected backUp(): Promise<void> {
    return this.run('Backup in corso…', async () => {
      await this.service.backUp();
      this.backupMade.set(true);
      this.message.set('Backup salvato e verificato.');
    });
  }

  protected deletePrevious(): Promise<void> {
    return this.run('', async () => {
      await this.service.deletePreviousBackups();
      this.finished.emit(true);
    });
  }

  private async run(progress: string, operation: () => Promise<void>): Promise<void> {
    if (this.busy()) return;
    this.busy.set(true);
    this.message.set(progress);
    this.error.set('');
    try {
      await operation();
    } catch (error) {
      this.message.set('');
      this.error.set(backupError(error) ?? '');
    } finally {
      this.busy.set(false);
    }
  }
}
