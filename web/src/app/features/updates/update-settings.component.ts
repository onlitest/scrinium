import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  inject,
  Injector,
  OnInit,
  signal,
} from '@angular/core';
import { ActivatedRoute } from '@angular/router';
import { firstValueFrom, Observable } from 'rxjs';
import { Updates, UpdatesApi } from '../../core/api';
import { DOWNLOAD_URL } from '../../core/links';
import { ConfirmDialogComponent, ConfirmRequest } from '../../shared/confirm-dialog.component';
import { itDateCommaTime } from '../../shared/date-time';
import { ExternalLinkDirective } from '../../shared/external-link.directive';
import { focusHeading } from '../../shared/focus-heading';

/**
 * «Aggiornamenti» in `/informazioni`: the daily check of new versions, on or
 * off (US-43). Render it for principals only.
 */
@Component({
  selector: 'app-update-settings',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ConfirmDialogComponent, ExternalLinkDirective],
  template: `
    <section class="card" aria-labelledby="aggiornamenti">
      <h2 id="aggiornamenti">Aggiornamenti</h2>
      <p>
        Una volta al giorno Scrinium scarica dal suo sito l'elenco delle versioni e controlla se ce
        n'è una nuova. Non invia la versione in uso né dati della scuola: il sito vede solo
        l'indirizzo di rete. Non scarica e non installa nulla da solo.
      </p>
      @if (state(); as s) {
        @if (s.available) {
          <label class="check">
            <input
              type="checkbox"
              role="switch"
              [checked]="s.enabled"
              [disabled]="busy()"
              (click)="toggle($event)"
            />
            Avvisami delle nuove versioni
          </label>
          @if (s.enabled) {
            <div role="status">
              @if (s.checked_at) {
                @if (s.outdated) {
                  <p>
                    È disponibile la versione {{ s.versions[0].version }}.
                    <a appExternalLink [href]="download">Scarica la nuova versione</a>
                  </p>
                } @else {
                  <p>Scrinium è aggiornato.</p>
                }
                <p class="hint">Ultimo controllo: {{ when(s.checked_at) }}.</p>
                @if (s.last_error_at) {
                  <p class="hint">L'ultimo tentativo non è riuscito.</p>
                }
              } @else {
                <p class="hint">Nessun controllo ancora riuscito.</p>
              }
            </div>
            <button
              class="btn btn-secondary"
              type="button"
              [disabled]="busy()"
              (click)="run(api.check(), checkFailed)"
            >
              Controlla adesso
            </button>
          }
        } @else {
          <p>Il controllo delle versioni non è disponibile in questa installazione.</p>
        }
      }
      @if (error()) {
        <p class="alert" role="alert">{{ error() }}</p>
      }
    </section>
    @if (confirm(); as request) {
      <app-confirm-dialog
        [request]="request"
        [describeError]="describeError"
        (closed)="confirm.set(null)"
      />
    }
  `,
  styles: `
    .card {
      max-width: 47rem;
      margin-bottom: 1rem;
    }
    .card > :last-child {
      margin-bottom: 0;
    }
    .hint {
      color: var(--ink-soft);
    }
    .alert {
      margin-top: 1rem;
    }
  `,
})
export class UpdateSettingsComponent implements OnInit {
  protected readonly api = inject(UpdatesApi);
  private readonly route = inject(ActivatedRoute);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);

  protected readonly download = DOWNLOAD_URL;
  protected readonly when = itDateCommaTime;
  protected readonly checkFailed =
    'Non è stato possibile controllare. Verifica il collegamento a Internet o riprova più tardi.';
  protected readonly state = signal<Updates | null>(null);
  protected readonly busy = signal(false);
  protected readonly error = signal('');
  protected readonly confirm = signal<ConfirmRequest | null>(null);

  protected readonly describeError = () => "Non è stato possibile modificare l'avviso: riprova.";

  ngOnInit(): void {
    void this.run(this.api.get(), 'Non è stato possibile caricare lo stato degli aggiornamenti.');
    // Reached from the link of the notice.
    if (this.route.snapshot.fragment === 'aggiornamenti') {
      focusHeading(this.host.nativeElement, this.injector, 'h2');
    }
  }

  /** The switch moves only when the server has answered. */
  protected toggle(event: Event): void {
    event.preventDefault();
    if (!this.state()?.enabled) {
      void this.run(this.api.setEnabled(true), this.describeError());
      return;
    }
    this.confirm.set({
      heading: 'Disattiva gli avvisi',
      text: 'Non saprai da Scrinium se una nuova versione corregge un problema di sicurezza.',
      confirmLabel: 'Disattiva',
      action: async () => this.state.set(await firstValueFrom(this.api.setEnabled(false))),
    });
  }

  protected async run(request: Observable<Updates>, failure: string): Promise<void> {
    if (this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    try {
      this.state.set(await firstValueFrom(request));
    } catch {
      this.error.set(failure);
    } finally {
      this.busy.set(false);
    }
  }
}
