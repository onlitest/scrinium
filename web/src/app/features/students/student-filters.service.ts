import { effect, inject, Injectable, signal } from '@angular/core';
import { KeyringService } from '../../core/session/keyring.service';
import { DEFAULT_SORT, StudentFilters, StudentSort } from './student-filters';

/**
 * Filters, order and page of the students list. They outlive the page, so that coming back
 * from a student finds the same list; only in memory, and cleared when the
 * keys are locked because they may contain a last name.
 */
@Injectable({ providedIn: 'root' })
export class StudentFiltersService {
  readonly filters = signal<StudentFilters>({});
  readonly sort = signal<StudentSort>(DEFAULT_SORT);
  readonly page = signal(1);

  constructor() {
    const keyring = inject(KeyringService);
    effect(() => {
      if (keyring.unlocked()) return;
      this.filters.set({});
      this.sort.set(DEFAULT_SORT);
      this.page.set(1);
    });
  }
}
