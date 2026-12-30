import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import { SchoolYear } from '../../core/api';
import { itDate } from '../../shared/date-time';
import { TableWrapDirective } from '../../shared/table-wrap.directive';

/** «Anni aperti» on `/anno`, with the way to the closing of each (US-35). */
@Component({
  selector: 'app-open-years-section',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [TableWrapDirective, RouterLink],
  template: `
    <section class="card" aria-labelledby="oy-title">
      <h2 id="oy-title">Anni aperti</h2>
      @if (years().length) {
        <div class="table-wrap">
          <table aria-labelledby="oy-title">
            <thead>
              <tr>
                <th scope="col">Anno</th>
                <th scope="col">Inizio</th>
                <th scope="col">Fine</th>
                <th scope="col" class="act">Azioni</th>
              </tr>
            </thead>
            <tbody>
              @for (y of years(); track y.id) {
                <tr>
                  <th scope="row">{{ y.label }}</th>
                  <td>{{ date(y.starts_on) }}</td>
                  <td>{{ date(y.ends_on) }}</td>
                  <td class="act">
                    <a
                      class="btn btn-danger-outline"
                      [routerLink]="['/anno', y.id, 'chiudi']"
                      [attr.aria-label]="'Chiudi l\\'anno ' + y.label"
                      >Chiudi l'anno</a
                    >
                  </td>
                </tr>
              }
            </tbody>
          </table>
        </div>
      } @else {
        <p>Nessun anno aperto.</p>
      }
    </section>
  `,
  styleUrl: '../initiatives/initiatives.scss',
  styles: `
    .act {
      text-align: right;
    }
  `,
})
export class OpenYearsSectionComponent {
  readonly years = input.required<SchoolYear[]>();
  protected readonly date = itDate;
}
