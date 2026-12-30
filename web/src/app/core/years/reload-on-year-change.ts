import { effect, inject, untracked } from '@angular/core';
import { CurrentYearService } from './current-year.service';

/**
 * Runs `reload` when the user picks another school year, not when the first one
 * becomes known: that load belongs to the page. Call it in an injection context.
 */
export function reloadOnYearChange(reload: () => void): void {
  const currentYear = inject(CurrentYearService);
  let previous: string | null = null;
  effect(() => {
    const id = currentYear.year()?.id ?? null;
    if (id === null || id === previous) return;
    const changed = previous !== null;
    previous = id;
    if (changed) untracked(reload);
  });
}
