import { computed, inject, Injectable, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { DeletionReport, DeletionReportsApi, SchoolYear, SchoolYearsApi } from '../../core/api';
import { nextSchoolYearLabel } from '../../core/years/school-year-label';
import { addDays, todayRome } from '../../shared/date-time';

/** A year can be opened when the open ones end within these days (US-09). */
const OPEN_WINDOW_DAYS = 60;

/** State of `/anno`. Provided by the page component. */
@Injectable()
export class YearStore {
  private readonly yearsApi = inject(SchoolYearsApi);
  private readonly reportsApi = inject(DeletionReportsApi);

  readonly state = signal<'loading' | 'ready' | 'error'>('loading');
  private readonly years = signal<SchoolYear[]>([]);
  readonly reports = signal<DeletionReport[]>([]);

  readonly openYears = computed(() => this.years().filter((y) => y.status === 'open'));
  /** Closed years whose recovery sheet has still to be destroyed. */
  readonly sheetsToDestroy = computed(() =>
    this.years().filter((y) => y.status !== 'open' && !y.sheet_destroyed_at),
  );
  /** The first day on which a year can be opened (ISO date), or null if it is already possible. */
  readonly opensFrom = computed(() => {
    // ISO dates compare correctly as text.
    const lastEnd = this.openYears().reduce((last, y) => (y.ends_on > last ? y.ends_on : last), '');
    if (!lastEnd) return null;
    const from = addDays(lastEnd, -OPEN_WINDOW_DAYS);
    return from > todayRome() ? from : null;
  });
  /** The year to propose for the opening. */
  readonly proposedLabel = computed(() => nextSchoolYearLabel(this.years().map((y) => y.label)));

  async load(): Promise<void> {
    this.state.set('loading');
    try {
      await this.fetch();
      this.state.set('ready');
    } catch {
      this.state.set('error');
    }
  }

  /** Reads everything again after an operation; its failure is not the operation's. */
  async reload(): Promise<void> {
    await this.fetch().catch(() => undefined);
  }

  /** Replaces a year with what the server answered. */
  update(year: SchoolYear): void {
    this.years.update((years) => years.map((y) => (y.id === year.id ? year : y)));
  }

  private async fetch(): Promise<void> {
    const [years, reports] = await Promise.all([
      firstValueFrom(this.yearsApi.list()),
      firstValueFrom(this.reportsApi.list()),
    ]);
    this.years.set(years);
    this.reports.set(reports);
  }
}
