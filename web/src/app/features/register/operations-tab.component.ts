import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  OnInit,
  signal,
  untracked,
} from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { AuditEntry, AuditFilter, RegisterApi } from '../../core/api';
import { AuditReaderService } from '../../core/audit/audit-reader.service';
import { StepUpCancelled } from '../../core/session/step-up.service';
import { itDateCommaTime } from '../../shared/date-time';
import { PAGE_SIZE } from '../../shared/pager';
import { PaginatorComponent } from '../../shared/paginator.component';
import { createRemotePager } from '../../shared/remote-pager';
import { createPeriod } from './period';
import { actionLabel, ENTITY_LABELS } from './register-labels';
import { RegisterListsService } from './register-lists.service';
import { TableWrapDirective } from '../../shared/table-wrap.directive';

/** Values of a row, formatted; null where the row has none. */
interface Details {
  before: string | null;
  after: string | null;
}

/** «Operazioni» of `/registro`: the audit log, opened in the browser (US-29). */
@Component({
  selector: 'app-operations-tab',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [RegisterListsService],
  imports: [TableWrapDirective, PaginatorComponent],
  templateUrl: './operations-tab.component.html',
  styleUrls: ['../initiatives/initiatives.scss', './register.scss'],
  styles: `
    dl {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(16rem, 1fr));
      gap: 1rem;
      margin: 0;
    }
    dt {
      font-weight: 600;
    }
    dd {
      margin: 0;
    }
    pre {
      margin: 0.25rem 0 0;
      font-family: var(--mono);
      font-size: 0.8125rem;
      white-space: pre-wrap;
      overflow-wrap: anywhere;
    }
  `,
})
export class OperationsTabComponent implements OnInit {
  protected readonly lists = inject(RegisterListsService);
  private readonly api = inject(RegisterApi);
  private readonly reader = inject(AuditReaderService);

  protected readonly entities = Object.entries(ENTITY_LABELS);
  protected readonly action = actionLabel;
  protected readonly when = itDateCommaTime;

  protected readonly failed = signal(false);
  protected readonly yearId = signal('');
  protected readonly userId = signal('');
  protected readonly entity = signal('');
  protected readonly period = createPeriod();

  private readonly filter = computed<AuditFilter | null>(() => {
    if (this.period.error()) return null;
    const year = this.yearId();
    const user = this.userId();
    const entity = this.entity();
    return {
      ...(year && { school_year_id: year }),
      ...(user && { user_id: user }),
      ...(entity && { entity }),
      ...this.period.params(),
    };
  });
  protected readonly pager = createRemotePager<AuditEntry>((page) =>
    firstValueFrom(this.api.audit(this.filter()!, page, PAGE_SIZE)),
  );

  /** Rows whose values are shown, by `seq`. */
  protected readonly details = signal<Record<number, Details>>({});
  protected readonly detailsError = signal('');

  constructor() {
    effect(() => {
      if (this.filter()) untracked(() => void this.pager.load(1));
    });
  }

  ngOnInit(): void {
    void this.start();
  }

  protected async start(): Promise<void> {
    this.failed.set(false);
    try {
      await this.lists.load();
    } catch {
      this.failed.set(true);
    }
  }

  protected async toggle(entry: AuditEntry): Promise<void> {
    this.detailsError.set('');
    if (this.details()[entry.seq]) {
      this.details.update(({ [entry.seq]: _, ...others }) => others);
      return;
    }
    try {
      const { before, after } = await this.reader.openEntry(entry);
      const format = (v: unknown) => (v === null ? null : JSON.stringify(v, null, 2));
      this.details.update((all) => ({
        ...all,
        [entry.seq]: { before: format(before), after: format(after) },
      }));
    } catch (error) {
      if (!(error instanceof StepUpCancelled)) {
        this.detailsError.set('Non è stato possibile aprire i dettagli: riprova tra poco.');
      }
    }
  }
}
