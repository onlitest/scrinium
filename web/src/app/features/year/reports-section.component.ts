import { ChangeDetectionStrategy, Component, inject, input } from '@angular/core';
import { DeletionReport, DeletionReportsApi } from '../../core/api';
import { itDateTime } from '../../shared/date-time';
import { createPager } from '../../shared/pager';
import { PaginatorComponent } from '../../shared/paginator.component';
import { PdfDownloadComponent } from '../../shared/pdf-download.component';
import { TableWrapDirective } from '../../shared/table-wrap.directive';

/** «Verbali di cancellazione» on `/anno` (US-36, US-15). */
@Component({
  selector: 'app-reports-section',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [TableWrapDirective, PaginatorComponent, PdfDownloadComponent],
  template: `
    <section class="card" aria-labelledby="dr-title">
      <h2 id="dr-title">Verbali di cancellazione</h2>
      @if (reports().length) {
        <div class="table-wrap">
          <table aria-labelledby="dr-title">
            <thead>
              <tr>
                <th scope="col">Data</th>
                <th scope="col">Tipo</th>
                <th scope="col">Eseguita da</th>
                <th scope="col" class="act">Azioni</th>
              </tr>
            </thead>
            <tbody>
              @for (r of pager.rows(); track r.id) {
                <tr [id]="'dr-' + r.id">
                  <td>{{ when(r.occurred_at) }}</td>
                  <th scope="row">{{ kind(r) }}</th>
                  <td>{{ r.actor_name }}</td>
                  <td class="act">
                    <app-pdf-download
                      kind="quiet"
                      fallbackName="verbale-cancellazione.pdf"
                      [url]="api.pdfUrl(r.id)"
                      [describedBy]="'dr-' + r.id"
                      >Scarica il PDF</app-pdf-download
                    >
                  </td>
                </tr>
              }
            </tbody>
          </table>
        </div>
        <app-paginator [pager]="pager" label="Pagine dei verbali" />
      } @else {
        <p>Nessun verbale.</p>
      }
    </section>
  `,
  styleUrl: '../initiatives/initiatives.scss',
  styles: `
    .act {
      text-align: right;
    }
  `,
})
export class ReportsSectionComponent {
  readonly reports = input.required<DeletionReport[]>();
  protected readonly api = inject(DeletionReportsApi);
  protected readonly when = itDateTime;
  protected readonly pager = createPager(this.reports);

  protected kind(report: DeletionReport): string {
    return report.kind === 'year_closing'
      ? `Chiusura dell'anno ${report.school_year_label}`
      : 'Pulizia degli studenti';
  }
}
