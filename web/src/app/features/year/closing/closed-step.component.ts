import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { RouterLink } from '@angular/router';
import { DeletionReportsApi } from '../../../core/api';
import { PdfDownloadComponent } from '../../../shared/pdf-download.component';
import { SheetDestructionComponent } from '../sheet-destruction.component';
import { YearClosingStore } from './year-closing.store';

/** Step 4: the year is closed; report, recovery sheet to destroy, renewed initiatives. */
@Component({
  selector: 'app-closed-step',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterLink, PdfDownloadComponent, SheetDestructionComponent],
  template: `
    @if (store.result(); as r) {
      <section class="card">
        @if (r.school_year.status === 'closed') {
          <p class="notice" role="status">
            Le credenziali e le chiavi delle iniziative sono distrutte. La chiave dei backup non lo
            è ancora: Scrinium riprova da solo a ogni avvio e ogni ora.
          </p>
        } @else {
          <p class="success" role="status">Le credenziali e le chiavi dell'anno sono distrutte.</p>
        }
        <p>
          <app-pdf-download
            kind="primary"
            fallbackName="verbale-cancellazione.pdf"
            [url]="reports.pdfUrl(r.report_id)"
            >Scarica il verbale</app-pdf-download
          >
        </p>
        @if (!r.backup && store.closing()?.registry_recovery_left) {
          <p class="alert" role="alert">
            Il nuovo backup non è riuscito: fanne uno appena possibile.
            <a routerLink="/backup">Vai a «Backup e chiavi»</a>
          </p>
        }
        @if (r.school_year.sheet_destroyed_at) {
          <p role="status">Distruzione del foglio registrata.</p>
        } @else {
          <app-sheet-destruction [year]="r.school_year" (destroyed)="store.updateYear($event)" />
        }
        @if (r.renewed.length) {
          <h2>Iniziative prorogate</h2>
          <ul>
            @for (i of r.renewed; track i.id) {
              <li>
                <a [routerLink]="['/iniziative', i.id]">{{ i.name }}</a>
              </li>
            }
          </ul>
        }
        <p><a routerLink="/anno">Torna ad «Anno scolastico»</a></p>
      </section>
    }
  `,
})
export class ClosedStepComponent {
  protected readonly store = inject(YearClosingStore);
  protected readonly reports = inject(DeletionReportsApi);
}
