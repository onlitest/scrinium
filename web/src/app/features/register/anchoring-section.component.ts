import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Anchor, Anchoring, IntegrityApi } from '../../core/api';
import { DownloadService } from '../../core/download/download.service';
import { ConfirmDialogComponent, ConfirmRequest } from '../../shared/confirm-dialog.component';
import { itDate, itDateCommaTime } from '../../shared/date-time';
import { PAGE_SIZE } from '../../shared/pager';
import { PaginatorComponent } from '../../shared/paginator.component';
import { createRemotePager } from '../../shared/remote-pager';
import { TableWrapDirective } from '../../shared/table-wrap.directive';

/** «Ancoraggio»: the daily OpenTimestamps proof of the audit log (US-31). */
@Component({
  selector: 'app-anchoring-section',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [TableWrapDirective, ConfirmDialogComponent, PaginatorComponent],
  template: `
    <section class="card" aria-labelledby="ra-title">
      <h2 id="ra-title">Ancoraggio</h2>
      <p>
        Ogni giorno Scrinium invia ai server pubblici di OpenTimestamps solo l'impronta del
        registro: nessun nome e nessun dato della scuola. Così si può dimostrare a che data
        esisteva.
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
            Ancora il registro ogni giorno
          </label>
          @if (s.last_error_at) {
            <p class="notice">
              Ultimo invio non riuscito il {{ when(s.last_error_at) }}: le impronte restano in coda
              e partono appena torna Internet.
            </p>
          }
        } @else {
          <p>L'ancoraggio non è disponibile in questa installazione.</p>
        }
      }
      @if (error()) {
        <p class="alert" role="alert">{{ error() }}</p>
      }
      @if (pager.rows().length) {
        <div class="table-wrap">
          <table aria-label="Ancore del registro">
            <thead>
              <tr>
                <th scope="col">Giorno</th>
                <th scope="col" class="num">Fino alla riga</th>
                <th scope="col">Stato</th>
                <th scope="col">Prova</th>
              </tr>
            </thead>
            <tbody>
              @for (a of pager.rows(); track a.id) {
                <tr>
                  <td [id]="'ra-' + a.id">{{ day(a.day) }}</td>
                  <td class="num">{{ a.seq }}</td>
                  <td>{{ status(a) }}</td>
                  <td>
                    @if (a.status === 'queued') {
                      —
                    } @else {
                      <button
                        class="btn btn-quiet"
                        type="button"
                        [attr.aria-describedby]="'ra-' + a.id"
                        (click)="download(a)"
                      >
                        Scarica la prova
                      </button>
                    }
                  </td>
                </tr>
              }
            </tbody>
          </table>
        </div>
        <app-paginator [pager]="pager" label="Pagine delle ancore" />
      }
      <p class="keep">Conserva le prove e i report anche fuori da questo computer.</p>
    </section>
    @if (confirm(); as request) {
      <app-confirm-dialog
        [request]="request"
        [describeError]="describeError"
        (closed)="confirm.set(null)"
      />
    }
  `,
  styleUrl: '../initiatives/initiatives.scss',
  styles: `
    .keep {
      margin: 1rem 0 0;
    }
  `,
})
export class AnchoringSectionComponent implements OnInit {
  private readonly api = inject(IntegrityApi);
  private readonly downloads = inject(DownloadService);

  protected readonly when = itDateCommaTime;
  protected readonly day = itDate;
  protected readonly state = signal<Anchoring | null>(null);
  protected readonly busy = signal(false);
  protected readonly error = signal('');
  protected readonly confirm = signal<ConfirmRequest | null>(null);
  protected readonly pager = createRemotePager<Anchor>((page) =>
    firstValueFrom(this.api.anchors(page, PAGE_SIZE)),
  );

  protected readonly describeError = () =>
    "Non è stato possibile modificare l'ancoraggio: riprova.";

  ngOnInit(): void {
    void this.load();
  }

  protected status(anchor: Anchor): string {
    switch (anchor.status) {
      case 'queued':
        return 'In coda';
      case 'submitted':
        return 'In attesa di conferma';
      case 'confirmed':
        return `Confermata, blocco n. ${anchor.block_height}`;
    }
  }

  /** The switch moves only when the server has answered. */
  protected toggle(event: Event): void {
    event.preventDefault();
    if (!this.state()?.enabled) {
      void this.enable();
      return;
    }
    this.confirm.set({
      heading: "Disattiva l'ancoraggio",
      text:
        'Senza ancoraggio non potrai dimostrare con una prova esterna che il registro non è ' +
        'stato riscritto.',
      confirmLabel: 'Disattiva',
      action: () => this.set(false),
    });
  }

  protected async download(anchor: Anchor): Promise<void> {
    this.error.set('');
    try {
      await this.downloads.saveAttachment(
        this.api.proofUrl(anchor.id),
        `ancora-registro-${anchor.seq}.zip`,
      );
    } catch {
      this.error.set('Non è stato possibile scaricare la prova: riprova tra poco.');
    }
  }

  private async enable(): Promise<void> {
    this.busy.set(true);
    this.error.set('');
    try {
      await this.set(true);
    } catch {
      this.error.set(this.describeError());
    } finally {
      this.busy.set(false);
    }
  }

  private async set(enabled: boolean): Promise<void> {
    this.state.set(await firstValueFrom(this.api.setAnchoring(enabled)));
  }

  private async load(): Promise<void> {
    try {
      const [state] = await Promise.all([firstValueFrom(this.api.anchoring()), this.pager.load()]);
      this.state.set(state);
    } catch {
      this.error.set("Non è stato possibile caricare lo stato dell'ancoraggio.");
    }
  }
}
