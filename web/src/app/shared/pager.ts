import { computed, Signal, signal, WritableSignal } from '@angular/core';

/** Rows per page of every list (spec fetta-1 §6 «Elenchi a pagine»). */
export const PAGE_SIZE = 50;

/** One page at a time of a list held in memory. */
export interface Pager<T> {
  /** Rows of the current page. */
  readonly rows: Signal<T[]>;
  /** Rows of the whole list. */
  readonly total: Signal<number>;
  /** Current page, from 1 to `pageCount`. */
  readonly page: Signal<number>;
  /** At least 1. */
  readonly pageCount: Signal<number>;
  /** Position of the first row of the page, from 1; 0 if the list is empty. */
  readonly from: Signal<number>;
  /** Position of the last row of the page; 0 if the list is empty. */
  readonly to: Signal<number>;
  /** Changes page; a value out of range goes to the nearest page. */
  goTo(page: number): void;
}

/**
 * Splits `source` into pages. When the list shrinks the page moves back to the
 * last one that exists.
 *
 * @param requested where the position is kept, for a list that must find it
 *   again after its page component is gone.
 */
export function createPager<T>(
  source: Signal<T[]>,
  requested: WritableSignal<number> = signal(1),
): Pager<T> {
  const total = computed(() => source().length);
  const pageCount = computed(() => Math.max(1, Math.ceil(total() / PAGE_SIZE)));
  const clamp = (page: number) => Math.min(Math.max(1, page), pageCount());
  const page = computed(() => clamp(requested()));
  const start = computed(() => (page() - 1) * PAGE_SIZE);
  return {
    rows: computed(() => source().slice(start(), start() + PAGE_SIZE)),
    total,
    page,
    pageCount,
    from: computed(() => (total() === 0 ? 0 : start() + 1)),
    to: computed(() => Math.min(start() + PAGE_SIZE, total())),
    goTo: (value) => requested.set(clamp(value)),
  };
}
