import { ChangeDetectionStrategy, Component, inject, input, signal } from '@angular/core';
import { DownloadService } from '../core/download/download.service';

/**
 * Button that downloads a PDF rendered by the server and saves it, with the
 * session's bearer token: a plain link would not carry it.
 */
@Component({
  selector: 'app-pdf-download',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <button
      class="btn"
      [class.btn-secondary]="kind() === 'secondary'"
      [class.btn-quiet]="kind() === 'quiet'"
      type="button"
      [disabled]="busy() || disabled()"
      [attr.aria-describedby]="describedBy() || null"
      (click)="download()"
    >
      <ng-content />
    </button>
    @if (error()) {
      <p class="alert" role="alert">{{ error() }}</p>
    }
  `,
})
export class PdfDownloadComponent {
  readonly url = input.required<string>();
  /** Name of the file if the server does not give one. */
  readonly fallbackName = input.required<string>();
  readonly kind = input<'primary' | 'secondary' | 'quiet'>('secondary');
  readonly disabled = input(false);
  /** Id of the text that tells this button from others with the same name. */
  readonly describedBy = input('');

  private readonly downloads = inject(DownloadService);
  protected readonly busy = signal(false);
  protected readonly error = signal('');

  protected async download(): Promise<void> {
    if (this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    try {
      await this.downloads.saveAttachment(this.url(), this.fallbackName());
    } catch {
      this.error.set('Non è stato possibile scaricare il PDF: riprova tra poco.');
    } finally {
      this.busy.set(false);
    }
  }
}
