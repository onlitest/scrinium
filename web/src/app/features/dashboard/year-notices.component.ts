import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { SchoolYear, SchoolYearsApi } from '../../core/api';
import { todayRome } from '../../shared/date-time';

/**
 * Dashboard notices about the years to close and the recovery sheets to
 * destroy (US-35), with a link to `/anno`. Render it for principals only.
 */
@Component({
  selector: 'app-year-notices',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterLink],
  template: `
    @if (notices().length) {
      <section class="notice notices" role="status" aria-labelledby="dash-years">
        <h2 id="dash-years" class="visually-hidden">Avvisi sull'anno scolastico</h2>
        <ul>
          @for (notice of notices(); track notice) {
            <li>
              <a routerLink="/anno">{{ notice }}</a>
            </li>
          }
        </ul>
      </section>
    }
  `,
  styles: `
    .notices {
      margin-bottom: 1rem;
    }
    ul {
      margin: 0;
      padding-left: 1.25rem;
    }
  `,
})
export class YearNoticesComponent implements OnInit {
  private readonly api = inject(SchoolYearsApi);
  protected readonly notices = signal<string[]>([]);

  async ngOnInit(): Promise<void> {
    try {
      this.notices.set(yearNotices(await firstValueFrom(this.api.list()), todayRome()));
    } catch {
      // Notices are a convenience: the dashboard works without them.
    }
  }
}

/** The notices for `today` (ISO date), in the order of the years. */
export function yearNotices(years: SchoolYear[], today: string): string[] {
  return years.flatMap((year) => {
    // ISO dates compare correctly as text.
    if (year.status !== 'open') {
      return year.sheet_destroyed_at
        ? []
        : [`Distruggi il foglio di recupero dell'anno ${year.label}`];
    }
    if (today > year.ends_on) {
      return [
        `L'anno ${year.label} è finito: chiudilo per cancellare i dati, come chiede il DM 215/2026.`,
      ];
    }
    const august = `${year.ends_on.slice(0, 4)}-08-01`;
    return today >= august
      ? [`L'anno ${year.label} finisce il 31 agosto: preparane la chiusura.`]
      : [];
  });
}
