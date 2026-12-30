import { computed, Signal, signal } from '@angular/core';
import { PAGE_SIZE, Pager } from './pager';

/** One page at a time of a list held by the server. */
export interface RemotePager<T> extends Pager<T> {
  readonly state: Signal<'loading' | 'ready' | 'error'>;
  /** Fetches a page, by default the current one. */
  load(page?: number): Promise<void>;
}

/** `fetch` gets a page (from 1) of {@link PAGE_SIZE} rows. */
export function createRemotePager<T>(
  fetch: (page: number) => Promise<{ items: T[]; total: number }>,
): RemotePager<T> {
  const state = signal<'loading' | 'ready' | 'error'>('loading');
  const page = signal(1);
  const data = signal<{ items: T[]; total: number }>({ items: [], total: 0 });
  const total = computed(() => data().total);
  const pageCount = computed(() => Math.max(1, Math.ceil(total() / PAGE_SIZE)));
  const start = computed(() => (page() - 1) * PAGE_SIZE);
  let latest = 0;

  const load = async (wanted = page()): Promise<void> => {
    const request = ++latest;
    state.set('loading');
    try {
      const result = await fetch(wanted);
      if (request !== latest) return; // a newer request replaced this one
      page.set(wanted);
      data.set(result);
      state.set('ready');
    } catch {
      if (request === latest) state.set('error');
    }
  };

  return {
    state: state.asReadonly(),
    load,
    rows: computed(() => data().items),
    total,
    page: page.asReadonly(),
    pageCount,
    from: computed(() => (total() === 0 ? 0 : start() + 1)),
    to: computed(() => Math.min(start() + PAGE_SIZE, total())),
    goTo: (value) => void load(Math.min(Math.max(1, value), pageCount())),
  };
}
