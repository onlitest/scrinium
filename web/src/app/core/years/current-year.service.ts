import { computed, inject, Injectable, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { todayRome } from '../../shared/date-time';
import { SchoolYear, SchoolYearsApi } from '../api';

/**
 * The open year to start from: the one that includes `today` (ISO date),
 * otherwise the most recent; null if none is open.
 */
export function defaultYear(open: SchoolYear[], today: string): SchoolYear | null {
  // ISO dates compare correctly as text.
  return (
    open.find((y) => y.starts_on <= today && today <= y.ends_on) ??
    open.reduce<SchoolYear | null>(
      (latest, y) => (!latest || y.starts_on > latest.starts_on ? y : latest),
      null,
    )
  );
}

/**
 * The open school years and the one the user works on (US-09, spec fetta-5
 * §7). The choice holds for every page until the app is loaded again; a page
 * that shows data of the year reloads them with `reloadOnYearChange`.
 */
@Injectable({ providedIn: 'root' })
export class CurrentYearService {
  private readonly api = inject(SchoolYearsApi);
  /** Open years, newest first; null until they are known. */
  private readonly open = signal<SchoolYear[] | null>(null);
  private readonly currentId = signal<string | null>(null);

  readonly openYears = computed(() => this.open() ?? []);
  /** The years are known and none is open. */
  readonly noneOpen = computed(() => this.open()?.length === 0);
  /** The current school year, or null if none is open or known yet. */
  readonly year = computed(() => this.openYears().find((y) => y.id === this.currentId()) ?? null);
  /** «2026/2027», or empty. */
  readonly label = computed(() => this.year()?.label ?? '');

  /** Fetches the school years; the user's choice is kept while that year is open. */
  async load(): Promise<SchoolYear | null> {
    const years = await firstValueFrom(this.api.list());
    this.publish(years.filter((y) => y.status === 'open'));
    return this.year();
  }

  /** The cached year if present, else {@link load}. */
  async ensure(): Promise<SchoolYear | null> {
    return this.year() ?? this.load();
  }

  /** The user picks one of the open years. */
  select(id: string): void {
    if (this.openYears().some((y) => y.id === id)) this.currentId.set(id);
  }

  /** Records an open year just created or changed. The choice of the user stays. */
  put(year: SchoolYear): void {
    const others = this.openYears().filter((y) => y.id !== year.id);
    this.publish([...others, year].sort((a, b) => b.starts_on.localeCompare(a.starts_on)));
  }

  private publish(open: SchoolYear[]): void {
    this.open.set(open);
    if (!this.year()) this.currentId.set(defaultYear(open, todayRome())?.id ?? null);
  }
}
