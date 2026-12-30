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
import {
  Consultation,
  ConsultationFilter,
  ConsultationOperation,
  ConsultationOutcome,
  Initiative,
  InitiativesApi,
  RegisterApi,
} from '../../core/api';
import { AuditReaderService } from '../../core/audit/audit-reader.service';
import { StepUpCancelled } from '../../core/session/step-up.service';
import { itDateCommaTime } from '../../shared/date-time';
import { PAGE_SIZE } from '../../shared/pager';
import { PaginatorComponent } from '../../shared/paginator.component';
import { createRemotePager } from '../../shared/remote-pager';
import { ExportDialogComponent } from './export-dialog.component';
import { createPeriod } from './period';
import { causeLabel, OPERATION_LABELS, OUTCOME_LABELS, reasonLabel } from './register-labels';
import { RegisterListsService } from './register-lists.service';
import { TableWrapDirective } from '../../shared/table-wrap.directive';

/** «Consultazioni» of `/registro` (US-29). */
@Component({
  selector: 'app-consultations-tab',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [RegisterListsService],
  imports: [TableWrapDirective, PaginatorComponent, ExportDialogComponent],
  templateUrl: './consultations-tab.component.html',
  styleUrls: ['../initiatives/initiatives.scss', './register.scss'],
})
export class ConsultationsTabComponent implements OnInit {
  protected readonly lists = inject(RegisterListsService);
  private readonly api = inject(RegisterApi);
  private readonly initiativesApi = inject(InitiativesApi);
  private readonly reader = inject(AuditReaderService);

  protected readonly operations = Object.entries(OPERATION_LABELS);
  protected readonly outcomes = Object.entries(OUTCOME_LABELS);
  protected readonly operationLabel = OPERATION_LABELS;
  protected readonly outcomeLabel = OUTCOME_LABELS;
  protected readonly reasonLabel = reasonLabel;
  protected readonly causeLabel = causeLabel;
  protected readonly when = itDateCommaTime;

  protected readonly failed = signal(false);
  protected readonly yearId = signal('');
  protected readonly userId = signal('');
  protected readonly initiativeId = signal('');
  protected readonly operation = signal<ConsultationOperation | ''>('');
  protected readonly outcome = signal<ConsultationOutcome | ''>('');
  protected readonly period = createPeriod();
  protected readonly initiatives = signal<Initiative[]>([]);

  protected readonly year = computed(
    () => this.lists.years().find((y) => y.id === this.yearId()) ?? null,
  );
  protected readonly filter = computed<ConsultationFilter | null>(() => {
    if (!this.yearId() || this.period.error()) return null;
    const user = this.userId();
    const initiative = this.initiativeId();
    const operation = this.operation();
    const outcome = this.outcome();
    return {
      school_year_id: this.yearId(),
      ...(user && { user_id: user }),
      ...(initiative && { initiative_id: initiative }),
      ...(operation && { operation }),
      ...(outcome && { outcome }),
      ...this.period.params(),
    };
  });
  protected readonly pager = createRemotePager<Consultation>((page) =>
    firstValueFrom(this.api.consultations(this.filter()!, page, PAGE_SIZE)),
  );

  /** Notes opened by the user, by consultation. */
  protected readonly notes = signal<Record<string, string>>({});
  protected readonly noteError = signal('');
  protected readonly exporting = signal(false);
  protected readonly message = signal('');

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
      await this.pickYear(this.lists.startYear()?.id ?? '');
    } catch {
      this.failed.set(true);
    }
  }

  protected async pickYear(id: string): Promise<void> {
    this.initiativeId.set('');
    this.initiatives.set([]);
    this.yearId.set(id);
    if (!id) return;
    const items = await firstValueFrom(this.initiativesApi.list(id)).catch(() => []);
    if (this.yearId() === id) this.initiatives.set(items);
  }

  protected reset(): void {
    this.userId.set('');
    this.initiativeId.set('');
    this.operation.set('');
    this.outcome.set('');
    this.period.clear();
    const start = this.lists.startYear()?.id ?? '';
    if (start !== this.yearId()) void this.pickYear(start);
  }

  protected async readNote(row: Consultation): Promise<void> {
    if (!row.note_enc) return;
    this.noteError.set('');
    try {
      const text = await this.reader.openNote(this.yearId(), row.note_enc);
      this.notes.update((notes) => ({ ...notes, [row.id]: text }));
    } catch (error) {
      if (!(error instanceof StepUpCancelled)) {
        this.noteError.set('Non è stato possibile aprire la nota: riprova tra poco.');
      }
    }
  }

  protected onExported(done: boolean): void {
    this.exporting.set(false);
    this.message.set(done ? 'Registro scaricato in PDF.' : '');
  }
}
