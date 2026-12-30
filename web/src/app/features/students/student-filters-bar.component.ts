import { ChangeDetectionStrategy, Component, computed, input, model } from '@angular/core';
import { SchoolClass } from '../../core/api';
import { filterOptions, StudentFilters } from './student-filters';

/**
 * Filters of a list of students: native selects, last-name search, reset
 * (US-14). Presentational: used by `/studenti` and by the initiative detail.
 */
@Component({
  selector: 'app-student-filters-bar',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <form class="card filters" role="search" aria-label="Filtri" (submit)="$event.preventDefault()">
      <div class="field">
        <label for="f-grade">Anno di corso</label>
        <select id="f-grade" (change)="set('grade', num($event))">
          <option value="" [selected]="filters().grade === undefined">Tutti</option>
          @for (g of options().grades; track g) {
            <option [value]="g" [selected]="filters().grade === g">{{ g }}</option>
          }
        </select>
      </div>
      <div class="field">
        <label for="f-section">Sezione</label>
        <select id="f-section" (change)="set('section', text($event))">
          <option value="" [selected]="!filters().section">Tutte</option>
          @for (s of options().sections; track s) {
            <option [value]="s" [selected]="filters().section === s">{{ s }}</option>
          }
        </select>
      </div>
      <div class="field">
        <label for="f-track">Indirizzo</label>
        <select id="f-track" (change)="set('track', text($event))">
          <option value="" [selected]="!filters().track">Tutti</option>
          @for (t of options().tracks; track t) {
            <option [value]="t" [selected]="filters().track === t">{{ t }}</option>
          }
        </select>
      </div>
      <div class="field">
        <label for="f-last">Cognome</label>
        <input
          id="f-last"
          type="search"
          autocomplete="off"
          [value]="filters().lastName ?? ''"
          (input)="set('lastName', text($event))"
        />
      </div>
      <button class="btn btn-secondary reset" type="button" (click)="filters.set({})">
        Azzera filtri
      </button>
    </form>
  `,
  styles: `
    .filters {
      display: flex;
      flex-wrap: wrap;
      align-items: flex-end;
      gap: 0 1rem;
      padding: 1rem 1rem 0;
    }
    .field {
      min-width: 9rem;
    }
    .reset {
      margin-bottom: 1rem;
    }
  `,
})
export class StudentFiltersBarComponent {
  /**
   * Two-way, so that a change made before the parent renders again starts from
   * the latest filters and not from the ones it replaced.
   */
  readonly filters = model.required<StudentFilters>();
  /** Classes of the year: they give the options of the selects. */
  readonly classes = input.required<SchoolClass[]>();

  protected readonly options = computed(() => filterOptions(this.classes()));

  protected set<K extends keyof StudentFilters>(key: K, value: StudentFilters[K] | ''): void {
    this.filters.update((f) => ({ ...f, [key]: value === '' ? undefined : value }));
  }

  protected text(event: Event): string {
    return (event.target as HTMLInputElement | HTMLSelectElement).value;
  }

  protected num(event: Event): number | '' {
    const value = this.text(event);
    return value === '' ? '' : Number(value);
  }
}
