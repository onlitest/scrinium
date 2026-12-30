import { computed, Signal, signal, WritableSignal } from '@angular/core';
import { isIsoDate } from '../../shared/date-time';

/** The fields «Dal» and «Al» of a list. */
export interface PeriodFilter {
  readonly from: WritableSignal<string>;
  readonly to: WritableSignal<string>;
  /** Message for a period that cannot be used, or empty. */
  readonly error: Signal<string>;
  /** Request parameters; a date being typed is left out. */
  readonly params: Signal<{ from?: string; to?: string }>;
  clear(): void;
}

export function createPeriod(): PeriodFilter {
  const from = signal('');
  const to = signal('');
  return {
    from,
    to,
    // ISO dates compare correctly as text.
    error: computed(() =>
      isIsoDate(from()) && isIsoDate(to()) && from() > to()
        ? 'La data «Dal» non può essere successiva alla data «Al».'
        : '',
    ),
    params: computed(() => ({
      ...(isIsoDate(from()) && { from: from() }),
      ...(isIsoDate(to()) && { to: to() }),
    })),
    clear: () => {
      from.set('');
      to.set('');
    },
  };
}
