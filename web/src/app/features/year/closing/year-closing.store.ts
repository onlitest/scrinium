import { computed, inject, Injectable, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import {
  apiErrorCode,
  ClosingAction,
  httpStatus,
  SchoolYear,
  TargetYear,
  YearClosed,
  YearClosing,
  YearClosingApi,
} from '../../../core/api';
import { FingerprintComparisons } from '../../../core/access/fingerprint-comparisons';
import { KeyringService } from '../../../core/session/keyring.service';
import { CurrentYearService } from '../../../core/years/current-year.service';
import { todayRome } from '../../../shared/date-time';
import { closingError, isStale } from './closing-errors';
import { RenewalRecipients, SkippedHolder, YearClosingService } from './year-closing.service';

export type ClosingStep = 'consequences' | 'decisions' | 'confirm' | 'closed';

/** What the user has chosen so far for an initiative. */
export interface ClosingChoice {
  action: ClosingAction | null;
  reason: string;
}

const NO_CHOICE: ClosingChoice = { action: null, reason: '' };

const REVIEW_FIRST =
  "L'anno non è stato chiuso: sono cambiate le persone che ricevono le nuove chiavi. " +
  'Controlla qui sopra e conferma di nuovo.';

/** State of the closing procedure (spec fetta-5 §8.1). Provided by its page. */
@Injectable()
export class YearClosingStore {
  private readonly api = inject(YearClosingApi);
  private readonly service = inject(YearClosingService);
  private readonly keyring = inject(KeyringService);
  private readonly currentYear = inject(CurrentYearService);

  readonly state = signal<'loading' | 'ready' | 'not-open' | 'error'>('loading');
  readonly step = signal<ClosingStep>('consequences');
  readonly closing = signal<YearClosing | null>(null);
  readonly result = signal<YearClosed | null>(null);
  readonly busy = signal(false);
  readonly error = signal('');

  private readonly choices = signal<ReadonlyMap<string, ClosingChoice>>(new Map());
  private readonly recipients = signal<ReadonlyMap<string, RenewalRecipients>>(new Map());
  /** Found by the server at the last moment, not in {@link recipients}. */
  private readonly lateSkipped = signal<SkippedHolder[]>([]);
  readonly comparisons = new FingerprintComparisons();

  /** The initiatives that need a decision. */
  readonly beyondEnd = computed(
    () => this.closing()?.initiatives.filter((i) => i.beyond_end) ?? [],
  );
  /** The year that receives the renewed initiatives: the first after this one not yet ended. */
  readonly target = computed<TargetYear | null>(() => {
    const years = [...(this.closing()?.target_years ?? [])].sort((a, b) =>
      a.ends_on.localeCompare(b.ends_on),
    );
    const today = todayRome();
    return years.find((year) => year.ends_on >= today) ?? years.at(-1) ?? null;
  });
  readonly decisions = computed(() =>
    this.beyondEnd().map((initiative) => ({ initiative, ...this.choice(initiative.id) })),
  );
  private readonly renewedIds = computed(() =>
    this.decisions()
      .filter((d) => d.action === 'extend' || d.action === 'replace')
      .map((d) => d.initiative.id),
  );
  /** Who loses the grant with the chosen renewals, each one once. */
  readonly skipped = computed<SkippedHolder[]>(() => {
    const ids = this.renewedIds();
    if (ids.length === 0) return [];
    const all = [
      ...ids.flatMap((id) => this.recipients().get(id)?.skipped ?? []),
      ...this.lateSkipped(),
    ];
    return [...new Map(all.map((holder) => [holder.id, holder])).values()];
  });

  async load(yearId: string): Promise<void> {
    this.state.set('loading');
    try {
      await this.fetch(yearId);
      this.state.set('ready');
    } catch (error) {
      const gone = apiErrorCode(error) === 'year_not_open' || httpStatus(error) === 404;
      this.state.set(gone ? 'not-open' : 'error');
    }
  }

  choice(initiativeId: string): ClosingChoice {
    return this.choices().get(initiativeId) ?? NO_CHOICE;
  }

  choose(initiativeId: string, change: Partial<ClosingChoice>): void {
    this.choices.update((choices) =>
      new Map(choices).set(initiativeId, { ...this.choice(initiativeId), ...change }),
    );
  }

  /** Why the initiative cannot be renewed, or an empty text. */
  renewalObstacle(initiativeId: string): string {
    const target = this.target();
    if (!target) return 'Per prorogare apri prima il nuovo anno.';
    if (!target.key_held) {
      return `Per prorogare ti serve la chiave dell'anno ${target.label}: chiedi a un altro dirigente di consegnartela.`;
    }
    // With the keys locked nothing is known: the closing itself reports it.
    return !this.keyring.unlocked() || this.keyring.hasInitiativeKey(initiativeId)
      ? ''
      : "Per prorogare ti serve la chiave dell'iniziativa: chiedi a un altro dirigente di consegnartela.";
  }

  next(): void {
    this.go(
      this.step() === 'consequences' && this.beyondEnd().length > 0 ? 'decisions' : 'confirm',
    );
  }

  back(): void {
    this.go(
      this.step() === 'confirm' && this.beyondEnd().length > 0 ? 'decisions' : 'consequences',
    );
  }

  /** Closes the year; the outcome is in {@link step}, {@link result} and {@link error}. */
  async close(): Promise<void> {
    const closing = this.closing();
    if (!closing || this.busy() || !this.comparisons.complete()) return;
    this.busy.set(true);
    this.error.set('');
    try {
      const outcome = await this.service.close(
        closing.school_year,
        this.decisions().map((d) => ({
          initiativeId: d.initiative.id,
          action: d.action!,
          reason: d.reason,
        })),
        this.target(),
        {
          compared: this.comparisons.compared(),
          skipped: new Set(this.skipped().map((holder) => holder.id)),
        },
      );
      if (outcome.status === 'review') {
        this.comparisons.add(outcome.toCompare);
        this.lateSkipped.update((late) => [...late, ...outcome.skipped]);
        this.error.set(REVIEW_FIRST);
        return;
      }
      // The whole app moves to another open year, if there is one.
      await this.currentYear.load().catch(() => undefined);
      this.result.set(outcome.result);
      this.step.set('closed');
    } catch (error) {
      if (isStale(error)) await this.refetch(closing.school_year.id);
      this.error.set(closingError(error) ?? '');
    } finally {
      this.busy.set(false);
    }
  }

  /** The recovery sheet was destroyed. */
  updateYear(year: SchoolYear): void {
    this.result.update((result) => result && { ...result, school_year: year });
  }

  private go(step: ClosingStep): void {
    this.error.set('');
    if (step === 'confirm') {
      const ids = this.renewedIds();
      const holders = ids.flatMap((id) => this.recipients().get(id)?.toCompare ?? []);
      this.comparisons.set([...new Map(holders.map((h) => [h.id, h])).values()]);
    }
    this.step.set(step);
  }

  /** After `stale_snapshot`: the choices stay, new initiatives need theirs. */
  private async refetch(yearId: string): Promise<void> {
    await this.fetch(yearId).catch(() => undefined);
    if (this.decisions().some((d) => !d.action)) this.go('decisions');
  }

  private async fetch(yearId: string): Promise<void> {
    const closing = await firstValueFrom(this.api.preview(yearId));
    this.closing.set(closing);
    this.lateSkipped.set([]);
    const ids = this.beyondEnd().map((i) => i.id);
    const target = this.target();
    if (ids.length === 0 || !target?.key_held) return;
    // Only previews: the closing checks keys and holders again.
    await this.service.refreshKeys(ids).catch(() => undefined);
    this.recipients.set(
      await this.service.recipients(ids, target.id).catch(() => new Map<string, never>()),
    );
  }
}
