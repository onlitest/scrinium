import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { Initiative, InitiativesApi, SchoolYear } from '../../core/api';
import { SessionService } from '../../core/session/session.service';
import { CurrentYearService } from '../../core/years/current-year.service';
import { reloadOnYearChange } from '../../core/years/reload-on-year-change';
import { PaginatorComponent } from '../../shared/paginator.component';
import { createPager } from '../../shared/pager';
import { SplitButtonComponent } from '../../shared/split-button.component';
import { INITIATIVE_STATUS_LABELS, itDate } from './initiative-labels';
import { TEMPLATES } from './templates/registry';
import { GuideLinkComponent } from '../../shared/guide-link.component';
import { TableWrapDirective } from '../../shared/table-wrap.directive';

/**
 * `/iniziative`: AI initiatives of the current school year (US-16). A teacher
 * sees only those with an active grant, and cannot create one.
 */
@Component({
  selector: 'app-initiatives-list',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    TableWrapDirective,
    GuideLinkComponent,
    PaginatorComponent,
    RouterLink,
    SplitButtonComponent,
  ],
  template: `
    <header class="page-head">
      <h1>Iniziative IA</h1>
      @if (year(); as y) {
        <p class="sub">Anno scolastico {{ y.label }}</p>
      }
      <app-guide-link guide="iniziativa-ia" />
      @if (session.isPrincipal()) {
        <div class="toolbar">
          <app-split-button
            label="Scegli la piattaforma"
            [primary]="true"
            [alignEnd]="true"
            [disabled]="state() !== 'ready'"
          >
            <button
              main
              class="btn"
              type="button"
              [disabled]="state() !== 'ready'"
              (click)="create()"
            >
              Nuova iniziativa
            </button>
            @for (t of templates; track t.id) {
              <a
                class="btn btn-quiet platform"
                routerLink="/iniziative/nuova"
                [queryParams]="{ modello: t.id }"
                >{{ t.label }} <span class="hint">{{ t.hint }}</span></a
              >
            }
            <a class="btn btn-quiet platform" routerLink="/iniziative/nuova">Altra piattaforma</a>
          </app-split-button>
        </div>
      }
    </header>

    @switch (state()) {
      @case ('loading') {
        <p role="status">Caricamento delle iniziative…</p>
      }
      @case ('no-year') {
        <p class="notice">Non c'è un anno scolastico aperto.</p>
      }
      @case ('error') {
        <p class="alert" role="alert">Non è stato possibile caricare le iniziative.</p>
        <button class="btn btn-secondary" type="button" (click)="load()">Riprova</button>
      }
      @case ('ready') {
        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th scope="col">Nome</th>
                <th scope="col">Sistema IA</th>
                <th scope="col">Scadenza</th>
                <th scope="col">Stato</th>
                <th scope="col" class="num">Credenziali attive</th>
              </tr>
            </thead>
            <tbody>
              @for (i of pager.rows(); track i.id) {
                <tr>
                  <th scope="row">
                    <a [routerLink]="['/iniziative', i.id]">{{ i.name }}</a>
                  </th>
                  <td>{{ i.ai_system }}</td>
                  <td>{{ date(i.expires_on) }}</td>
                  <td>{{ statusLabels[i.status] }}</td>
                  <td class="num">{{ i.credential_counts.active }}</td>
                </tr>
              } @empty {
                <tr>
                  <td colspan="5" class="empty">
                    {{
                      session.isPrincipal()
                        ? 'Nessuna iniziativa per questo anno'
                        : 'Non sei abilitato a nessuna iniziativa.'
                    }}
                  </td>
                </tr>
              }
            </tbody>
          </table>
        </div>
        <app-paginator [pager]="pager" label="Pagine delle iniziative" />
      }
    }
  `,
  styleUrl: './initiatives.scss',
  styles: `
    .platform {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: 0;
      padding-block: 0.6rem;
      line-height: 1.4;
    }
    .platform .hint {
      font-size: 0.875rem;
      font-weight: 400;
      color: var(--ink-soft);
    }
  `,
})
export class InitiativesListComponent implements OnInit {
  private readonly api = inject(InitiativesApi);
  private readonly currentYear = inject(CurrentYearService);
  private readonly router = inject(Router);
  protected readonly session = inject(SessionService);

  protected readonly state = signal<'loading' | 'ready' | 'no-year' | 'error'>('loading');
  protected readonly year = signal<SchoolYear | null>(null);
  private readonly items = signal<Initiative[]>([]);
  protected readonly pager = createPager(this.items);
  protected readonly statusLabels = INITIATIVE_STATUS_LABELS;
  protected readonly date = itDate;
  protected readonly templates = TEMPLATES;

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
      const year = await this.currentYear.ensure();
      if (run !== this.loads) return;
      this.year.set(year);
      if (!year) {
        this.state.set('no-year');
        return;
      }
      const items = await firstValueFrom(this.api.list(year.id));
      if (run !== this.loads) return;
      this.items.set(items);
      this.state.set('ready');
    } catch {
      if (run === this.loads) this.state.set('error');
    }
  }

  protected create(): void {
    void this.router.navigateByUrl('/iniziative/nuova');
  }
}
