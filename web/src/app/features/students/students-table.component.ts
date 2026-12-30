import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { RouterLink } from '@angular/router';
import { displayName } from '../../core/students/profile';
import { StudentColumns, StudentRow, StudentSort } from './student-filters';
import { classLabel } from './students.store';
import { TableWrapDirective } from '../../shared/table-wrap.directive';

/** Table of students; the name opens the student's page. Presentational. */
@Component({
  selector: 'app-students-table',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [TableWrapDirective, RouterLink],
  template: `
    <div class="table-wrap">
      <table>
        <thead>
          <tr>
            <th scope="col" [attr.aria-sort]="ariaSort('name')">
              <button class="sort" type="button" (click)="sortBy.emit('name')">
                Cognome e nome
              </button>
            </th>
            @if (columns().classes) {
              <th scope="col" [attr.aria-sort]="ariaSort('class')">
                <button class="sort" type="button" (click)="sortBy.emit('class')">Classe</button>
              </th>
            }
            @if (columns().email) {
              <th scope="col">Mail</th>
            }
            @if (columns().external_id) {
              <th scope="col">Codice registro</th>
            }
          </tr>
        </thead>
        <tbody>
          @for (row of rows(); track row.id) {
            <tr>
              <th scope="row">
                <a [routerLink]="['/studenti', row.id]">{{ name(row) }}</a>
              </th>
              @if (columns().classes) {
                <td>{{ classNames(row) }}</td>
              }
              @if (columns().email) {
                <td>{{ row.profile.email ?? '' }}</td>
              }
              @if (columns().external_id) {
                <td>{{ row.profile.external_id ?? '' }}</td>
              }
            </tr>
          } @empty {
            <tr>
              <td colspan="4" class="empty">{{ emptyText() }}</td>
            </tr>
          }
        </tbody>
      </table>
    </div>
  `,
  styles: `
    .table-wrap {
      background: var(--surface);
      border: 1px solid var(--line);
      border-radius: var(--radius);
    }
    table {
      width: 100%;
      border-collapse: collapse;
    }
    th,
    td {
      padding: 0.5rem 0.75rem;
      text-align: left;
      border-bottom: 1px solid var(--line);
      vertical-align: middle;
    }
    thead th {
      font-size: 0.8125rem;
      letter-spacing: 0.02em;
      color: var(--ink-soft);
      background: var(--sand);
    }
    .sort {
      display: inline-flex;
      align-items: center;
      gap: 0.375rem;
      min-height: 2.75rem;
      margin: -0.5rem 0;
      padding: 0;
      border: 0;
      background: none;
      font: inherit;
      letter-spacing: inherit;
      color: inherit;
      cursor: pointer;
    }
    .sort:hover {
      color: var(--ink);
      text-decoration: underline;
    }
    /* Two chevrons while the column is not in use, one for the direction when it is. */
    .sort::after {
      content: '';
      width: 0.5rem;
      height: 0.75rem;
      background: currentColor;
      opacity: 0.6;
      clip-path: polygon(50% 0, 100% 40%, 0 40%, 0 60%, 100% 60%, 50% 100%, 0 60%, 0 40%);
    }
    [aria-sort] .sort {
      color: var(--ink);
    }
    [aria-sort] .sort::after {
      opacity: 1;
      clip-path: polygon(50% 25%, 100% 75%, 0 75%);
    }
    [aria-sort='descending'] .sort::after {
      clip-path: polygon(0 25%, 100% 25%, 50% 75%);
    }
    tbody th {
      font-weight: 600;
    }
    tbody tr:last-child > * {
      border-bottom: none;
    }
    .empty {
      padding: 1.5rem;
      text-align: center;
      color: var(--ink-soft);
    }
  `,
})
export class StudentsTableComponent {
  /** Rows to show, already filtered and sorted. */
  readonly rows = input.required<StudentRow[]>();
  /** Columns to show beside the name. */
  readonly columns = input.required<StudentColumns>();
  /** Order of the rows, shown in the headings. */
  readonly sort = input.required<StudentSort>();
  /** The heading of a column was pressed. */
  readonly sortBy = output<StudentSort['key']>();
  /** Text of the empty table. */
  readonly emptyText = input('Nessuno studente');

  protected ariaSort(key: StudentSort['key']): 'ascending' | 'descending' | null {
    const { key: current, direction } = this.sort();
    if (current !== key) return null;
    return direction === 'asc' ? 'ascending' : 'descending';
  }

  protected name(row: StudentRow): string {
    return displayName(row.profile) || '—';
  }

  protected classNames(row: StudentRow): string {
    return row.classes.map(classLabel).join(', ');
  }
}
