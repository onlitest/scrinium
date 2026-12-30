import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  OnInit,
  signal,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { GrantsApi, User, UserGrant, UsersApi } from '../../core/api';
import { CurrentYearService } from '../../core/years/current-year.service';
import { reloadOnYearChange } from '../../core/years/reload-on-year-change';
import { PaginatorComponent } from '../../shared/paginator.component';
import { createPager } from '../../shared/pager';
import { grantStateLabel } from '../initiatives/grants/grant-period';
import { INITIATIVE_STATUS_LABELS, itDate } from '../initiatives/initiative-labels';
import { fullName, userStatusLabel } from './teacher-labels';
import { TableWrapDirective } from '../../shared/table-wrap.directive';

/**
 * `/utenti/:id`: the grants of a user in the current year (US-07). Read only:
 * they are managed on the initiative's page. Principal only.
 */
@Component({
  selector: 'app-teacher-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [TableWrapDirective, PaginatorComponent, RouterLink],
  template: `
    <p><a routerLink="/utenti">Torna agli utenti</a></p>

    @switch (state()) {
      @case ('loading') {
        <p role="status">Caricamento delle abilitazioni…</p>
      }
      @case ('not-found') {
        <p class="alert" role="alert">Utente non trovato.</p>
      }
      @case ('error') {
        <p class="alert" role="alert">Non è stato possibile caricare le abilitazioni.</p>
        <button class="btn btn-secondary" type="button" (click)="load()">Riprova</button>
      }
      @case ('ready') {
        @if (user(); as u) {
          <header class="page-head">
            <h1>{{ name(u) }}</h1>
            <p class="sub">
              {{ u.role === 'principal' ? 'Dirigente' : 'Docente' }} · {{ userStatus(u) }}
            </p>
          </header>
        }
        <h2>Abilitazioni</h2>
        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col">Iniziativa</th>
                <th scope="col">Stato iniziativa</th>
                <th scope="col">Dal</th>
                <th scope="col">Al</th>
                <th scope="col">Stato</th>
              </tr>
            </thead>
            <tbody>
              @for (row of pager.rows(); track row.id) {
                <tr>
                  <th scope="row">
                    <a [routerLink]="['/iniziative', row.id]">{{ row.name }}</a>
                  </th>
                  <td>{{ row.initiativeStatus }}</td>
                  <td>{{ row.from }}</td>
                  <td>{{ row.to }}</td>
                  <td>{{ row.state }}</td>
                </tr>
              } @empty {
                <tr>
                  <td colspan="5" class="empty">Nessuna abilitazione per questo anno.</td>
                </tr>
              }
            </tbody>
          </table>
        </div>
        <app-paginator [pager]="pager" label="Pagine delle abilitazioni" />
      }
    }
  `,
  styleUrl: '../initiatives/initiatives.scss',
})
export class TeacherPageComponent implements OnInit {
  /** User id, from the route. */
  readonly id = input.required<string>();

  private readonly usersApi = inject(UsersApi);
  private readonly grantsApi = inject(GrantsApi);
  private readonly currentYear = inject(CurrentYearService);

  protected readonly state = signal<'loading' | 'ready' | 'not-found' | 'error'>('loading');
  protected readonly user = signal<User | null>(null);
  private readonly grants = signal<UserGrant[]>([]);

  protected readonly name = fullName;
  protected readonly userStatus = userStatusLabel;

  private readonly rows = computed(() =>
    this.grants().map((g) => {
      // The dates of a principal's grant do not count (spec fetta-3 §4.4).
      const dated = g.role !== 'principal';
      return {
        id: g.initiative_id,
        name: g.initiative_name,
        initiativeStatus: INITIATIVE_STATUS_LABELS[g.initiative_status],
        from: dated ? itDate(g.starts_on) : '—',
        to: dated ? itDate(g.ends_on) : '—',
        state: grantStateLabel(g),
      };
    }),
  );

  protected readonly pager = createPager(this.rows);

  /** Incremented by load(): the data of a previous year that arrive late are dropped. */
  private loads = 0;

  constructor() {
    reloadOnYearChange(() => void this.load());
  }

  ngOnInit(): void {
    void this.load();
  }

  protected async load(): Promise<void> {
    const run = ++this.loads;
    this.state.set('loading');
    try {
      const [year, users] = await Promise.all([
        this.currentYear.ensure(),
        firstValueFrom(this.usersApi.list()),
      ]);
      const user = users.find((u) => u.id === this.id());
      const grants =
        user && year ? await firstValueFrom(this.grantsApi.listForUser(user.id, year.id)) : [];
      if (run !== this.loads) return;
      if (!user) {
        this.state.set('not-found');
        return;
      }
      this.user.set(user);
      this.grants.set(grants);
      this.state.set('ready');
    } catch {
      if (run === this.loads) this.state.set('error');
    }
  }
}
