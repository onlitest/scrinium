import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { AuditVerification, IntegrityApi, IntegrityReport } from '../../core/api';
import { DownloadService } from '../../core/download/download.service';
import { itDateCommaTime } from '../../shared/date-time';
import { createPager } from '../../shared/pager';
import { PaginatorComponent } from '../../shared/paginator.component';
import { PdfDownloadComponent } from '../../shared/pdf-download.component';
import { AnchoringSectionComponent } from './anchoring-section.component';
import { TableWrapDirective } from '../../shared/table-wrap.directive';

/** «Integrità» of `/registro`: verification, reports and anchoring (US-30, US-31). */
@Component({
  selector: 'app-integrity-tab',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    TableWrapDirective,
    AnchoringSectionComponent,
    PaginatorComponent,
    PdfDownloadComponent,
  ],
  templateUrl: './integrity-tab.component.html',
  styleUrl: '../initiatives/initiatives.scss',
  styles: `
    .sections {
      display: grid;
      grid-template-columns: minmax(0, 1fr);
      gap: 1rem;
    }
    .alert {
      margin: 1rem 0;
    }
    ul {
      margin: 0.75rem 0;
      padding-left: 1.25rem;
    }
    .act {
      text-align: right;
    }
  `,
})
export class IntegrityTabComponent implements OnInit {
  protected readonly api = inject(IntegrityApi);
  private readonly downloads = inject(DownloadService);

  protected readonly when = itDateCommaTime;
  protected readonly busy = signal<'verify' | 'report' | null>(null);
  protected readonly result = signal<AuditVerification | null>(null);
  protected readonly error = signal('');
  protected readonly reports = signal<IntegrityReport[]>([]);
  protected readonly pager = createPager(this.reports);

  ngOnInit(): void {
    void this.loadReports();
  }

  protected async verify(): Promise<void> {
    await this.during(
      'verify',
      'Non è stato possibile verificare il registro: riprova.',
      async () => {
        this.result.set(null);
        this.result.set(await firstValueFrom(this.api.verify()));
      },
    );
  }

  protected async report(): Promise<void> {
    await this.during('report', 'Non è stato possibile scaricare il report: riprova.', async () => {
      const report = await firstValueFrom(this.api.createReport());
      await this.loadReports();
      await this.downloads.saveAttachment(this.api.reportUrl(report.id), 'report-integrita.pdf');
    });
  }

  private async during(
    what: 'verify' | 'report',
    failure: string,
    action: () => Promise<void>,
  ): Promise<void> {
    if (this.busy()) return;
    this.busy.set(what);
    this.error.set('');
    try {
      await action();
    } catch {
      this.error.set(failure);
    } finally {
      this.busy.set(null);
    }
  }

  private async loadReports(): Promise<void> {
    try {
      this.reports.set(await firstValueFrom(this.api.reports()));
    } catch {
      this.error.set('Non è stato possibile caricare i report di integrità.');
    }
  }
}
