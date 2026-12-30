import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  OnDestroy,
  output,
  signal,
} from '@angular/core';
import { apiErrorCode, ImportResult, MAX_IMPORT_ROWS } from '../../core/api';
import { DownloadService } from '../../core/download/download.service';
import { ModalDialogComponent } from '../../shared/modal-dialog.component';
import { classKey, IMPORT_SHEETS, ImportPreview, parseImport } from './import/parse-import';
import { readWorkbook, WorkbookError } from './import/read-workbook';
import { StudentsStore } from './students.store';

/** Path of the empty Excel template served with the SPA (spec §8). */
export const IMPORT_TEMPLATE_URL = '/assets/modello-import-studenti.xlsx';

/** File name proposed when the template is saved. */
export const IMPORT_TEMPLATE_FILENAME = 'modello-import-studenti.xlsx';

/** Error shown when the template cannot be saved. */
export const DOWNLOAD_ERROR = 'Impossibile salvare il file.';

/**
 * Click handler of the template links: in the desktop app `<a download>` does
 * nothing, so the native save dialog is used instead. Resolves to an error
 * message, or '' when the file was saved, the dialog cancelled, or the browser
 * handles the link itself.
 */
export async function downloadTemplate(
  downloads: DownloadService,
  event: MouseEvent,
): Promise<string> {
  if (!downloads.native) return '';
  event.preventDefault();
  try {
    await downloads.save(IMPORT_TEMPLATE_URL, IMPORT_TEMPLATE_FILENAME);
    return '';
  } catch {
    return DOWNLOAD_ERROR;
  }
}

/** Success notice after an import (spec §8). */
export function importResultMessage(r: ImportResult): string {
  return `Importati: ${r.created} creati, ${r.updated} aggiornati, ${r.classes_created} classi create`;
}

const IMPORT_ERRORS: Record<string, string> = {
  invalid_request: 'Il server ha rifiutato alcune righe: nessuno studente è stato importato',
};

/**
 * Dialog «Importa studenti da Excel» (US-12, spec §8): the file is read and
 * validated in this browser, the preview lists what will be imported and the
 * invalid rows, and only the encrypted valid rows are sent. The workbook and
 * the plaintext preview live only in this component and are dropped when it
 * is destroyed.
 */
@Component({
  selector: 'app-import-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ModalDialogComponent],
  template: `
    <app-modal-dialog heading="Importa studenti da Excel" (dismissed)="close()">
      <p class="hint">
        Il file viene letto solo in questo browser e non viene mai inviato al server: al server
        arrivano soltanto i dati cifrati.
        <a [href]="templateUrl" download (click)="onTemplateClick($event)">Scarica il modello</a>
      </p>
      @if (downloadError()) {
        <p class="alert" role="alert">{{ downloadError() }}</p>
      }
      <div class="field">
        <label for="imp-file">File Excel</label>
        <input
          id="imp-file"
          type="file"
          accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
          [disabled]="busy()"
          [attr.aria-invalid]="fileErrors().length > 0 ? 'true' : null"
          (change)="onFile($event)"
        />
      </div>

      @if (reading()) {
        <p role="status">Lettura del file…</p>
      }
      @if (fileErrors().length > 0) {
        <div class="alert" role="alert">
          @for (e of fileErrors(); track $index) {
            <p>{{ e }}</p>
          }
        </div>
      }

      @if (preview(); as p) {
        @if (p.fileErrors.length === 0) {
          <ul class="summary" aria-live="polite">
            <li>Classi da creare: {{ classesToCreate() }}</li>
            <li>Studenti validi: {{ p.students.length }}</li>
            <li>Righe non valide: {{ p.rowErrors.length }}</li>
          </ul>
          @if (p.rowErrors.length > 0) {
            <div class="table-wrap">
              <table>
                <caption class="visually-hidden">
                  Righe non valide, escluse dall'importazione
                </caption>
                <thead>
                  <tr>
                    <th scope="col">Foglio</th>
                    <th scope="col">Riga</th>
                    <th scope="col">Motivo</th>
                  </tr>
                </thead>
                <tbody>
                  @for (e of p.rowErrors; track e.sheet + e.row) {
                    <tr>
                      <td>{{ e.sheet }}</td>
                      <td>{{ e.row }}</td>
                      <td>{{ e.messages.join('; ') }}</td>
                    </tr>
                  }
                </tbody>
              </table>
            </div>
          }
          @if (tooMany()) {
            <p class="alert" role="alert">
              Si possono importare al massimo {{ maxRows }} studenti alla volta: dividi il file.
            </p>
          }
        }
      }

      @if (importError()) {
        <p class="alert" role="alert">{{ importError() }}</p>
      }
      @if (busy()) {
        <p role="status">Cifratura e invio degli studenti…</p>
      }
      <div class="actions">
        <span class="spacer"></span>
        <button class="btn btn-secondary" type="button" [disabled]="busy()" (click)="close()">
          Annulla
        </button>
        <button class="btn" type="button" [disabled]="!canImport()" (click)="submit()">
          Importa {{ studentCount() }} studenti
        </button>
      </div>
    </app-modal-dialog>
  `,
  styles: `
    .summary {
      margin: 0 0 1rem;
      padding-left: 1.25rem;
    }
    .table-wrap {
      max-height: 16rem;
      overflow: auto;
      margin-bottom: 1rem;
    }
    table {
      width: 100%;
      border-collapse: collapse;
      font-size: 0.875rem;
    }
    th,
    td {
      padding: 0.25rem 0.5rem;
      border-bottom: 1px solid var(--line);
      text-align: left;
      vertical-align: top;
    }
    thead th {
      background: var(--sand);
    }
  `,
})
export class ImportDialogComponent implements OnDestroy {
  /** The dialog is done: the import result, or null if cancelled. */
  readonly closed = output<ImportResult | null>();

  private readonly store = inject(StudentsStore);
  private readonly downloads = inject(DownloadService);
  protected readonly templateUrl = IMPORT_TEMPLATE_URL;
  protected readonly maxRows = MAX_IMPORT_ROWS;

  /** Validated content of the chosen file (plaintext: never leaves this component). */
  protected readonly preview = signal<ImportPreview | null>(null);
  protected readonly readError = signal('');
  protected readonly reading = signal(false);
  protected readonly busy = signal(false);
  protected readonly importError = signal('');
  protected readonly downloadError = signal('');

  protected readonly fileErrors = computed(() => {
    const read = this.readError();
    return read ? [read] : (this.preview()?.fileErrors ?? []);
  });
  protected readonly studentCount = computed(() => this.preview()?.students.length ?? 0);
  protected readonly tooMany = computed(() => this.studentCount() > MAX_IMPORT_ROWS);
  /** Classes of the file that do not exist yet in the year. */
  protected readonly classesToCreate = computed(() => {
    const existing = new Set(
      this.store.classes().map((c) => classKey({ ...c, track: c.track ?? '' })),
    );
    return (this.preview()?.classes ?? []).filter((c) => !existing.has(classKey(c))).length;
  });
  protected readonly canImport = computed(
    () =>
      !this.busy() &&
      !this.reading() &&
      this.fileErrors().length === 0 &&
      this.studentCount() > 0 &&
      !this.tooMany(),
  );

  /** Saves the template natively in the desktop app; the browser follows the link. */
  protected async onTemplateClick(event: MouseEvent): Promise<void> {
    this.downloadError.set('');
    this.downloadError.set(await downloadTemplate(this.downloads, event));
  }

  /** Reads and validates the chosen file; a new choice replaces the previous preview. */
  protected async onFile(event: Event): Promise<void> {
    const file = (event.target as HTMLInputElement).files?.[0] ?? null;
    this.preview.set(null);
    this.readError.set('');
    this.importError.set('');
    if (!file) return;
    const yearStart = this.store.yearStart();
    if (yearStart === null) {
      this.readError.set('Non c\u2019è un anno scolastico aperto');
      return;
    }
    this.reading.set(true);
    try {
      const workbook = await readWorkbook(file, { sheets: IMPORT_SHEETS });
      this.preview.set(parseImport(workbook.sheets, yearStart));
    } catch (error) {
      this.readError.set(
        error instanceof WorkbookError
          ? error.message
          : 'Non è stato possibile leggere il file: usa un file Excel (.xlsx)',
      );
    } finally {
      this.reading.set(false);
    }
  }

  /** Encrypts and sends the valid rows; closes the dialog with the result on success. */
  protected async submit(): Promise<void> {
    const preview = this.preview();
    if (!preview || !this.canImport()) return;
    this.busy.set(true);
    this.importError.set('');
    try {
      const result = await this.store.importStudents(preview);
      this.closed.emit(result);
    } catch (error) {
      this.importError.set(
        IMPORT_ERRORS[apiErrorCode(error) ?? ''] ??
          'Importazione non riuscita: nessuno studente è stato importato, riprova tra poco',
      );
    } finally {
      this.busy.set(false);
    }
  }

  protected close(): void {
    if (this.busy()) return;
    this.closed.emit(null);
  }

  ngOnDestroy(): void {
    this.preview.set(null);
  }
}
