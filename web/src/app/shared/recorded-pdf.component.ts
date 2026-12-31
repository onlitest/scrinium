import { HttpResponse } from '@angular/common/http';
import { ChangeDetectionStrategy, Component, inject, input, signal } from '@angular/core';
import { firstValueFrom, Observable } from 'rxjs';
import { DownloadService } from '../core/download/download.service';

/** A button that creates a PDF whose download is recorded in the audit log. */
@Component({
  selector: 'app-recorded-pdf',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <button
      class="btn btn-secondary"
      type="button"
      [disabled]="busy() || disabled()"
      [attr.aria-describedby]="describedBy() || null"
      (click)="download()"
    >
      <ng-content />
    </button>
    <p>Il download viene registrato.</p>
    @if (error()) {
      <p class="alert" role="alert">{{ error() }}</p>
    }
  `,
})
export class RecordedPdfComponent {
  /** Asks the server for the PDF. */
  readonly create = input.required<() => Observable<HttpResponse<ArrayBuffer>>>();
  /** Used when the answer does not name the file. */
  readonly fallbackName = input.required<string>();
  readonly disabled = input(false);
  /** Id of the text that says why the button is disabled. */
  readonly describedBy = input('');

  private readonly downloads = inject(DownloadService);
  protected readonly busy = signal(false);
  protected readonly error = signal('');

  protected async download(): Promise<void> {
    if (this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    try {
      const response = await firstValueFrom(this.create()());
      await this.downloads.saveResponse(response, this.fallbackName());
    } catch {
      this.error.set('Non è stato possibile scaricare il PDF: riprova tra poco.');
    } finally {
      this.busy.set(false);
    }
  }
}
