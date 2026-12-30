import { ChangeDetectionStrategy, Component, inject, output } from '@angular/core';
import { CurrentYearService } from '../core/years/current-year.service';

let nextId = 0;

/**
 * Select «Anno scolastico» with the open years (US-09, spec fetta-5 §7). The
 * choice goes to `CurrentYearService`, so every page follows it.
 */
@Component({
  selector: 'app-year-select',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <label [for]="id">Anno scolastico</label>
    <select [id]="id" (change)="pick($any($event.target).value)">
      @for (y of years.openYears(); track y.id) {
        <option [value]="y.id" [selected]="y.id === years.year()?.id">{{ y.label }}</option>
      }
    </select>
  `,
  styles: `
    label {
      display: block;
      margin-bottom: 0.25rem;
    }
    select {
      width: 100%;
    }
  `,
})
export class YearSelectComponent {
  /** The user has chosen a year, already set as the current one. */
  readonly picked = output<void>();

  protected readonly years = inject(CurrentYearService);
  protected readonly id = `year-select-${++nextId}`;

  protected pick(id: string): void {
    this.years.select(id);
    this.picked.emit();
  }
}
