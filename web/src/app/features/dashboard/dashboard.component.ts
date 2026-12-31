import { ChangeDetectionStrategy, Component, ElementRef, inject, Injector } from '@angular/core';
import { RouterLink } from '@angular/router';
import { SessionService } from '../../core/session/session.service';
import { CurrentYearService } from '../../core/years/current-year.service';
import { focusHeading } from '../../shared/focus-heading';
import { BackupNoticesComponent } from './backup-notices.component';
import { InitiativeNoticesComponent } from './initiative-notices.component';
import { LockNoticesComponent } from './lock-notices.component';
import { OnlitestCardComponent } from './onlitest-card.component';
import { YearNoticesComponent } from './year-notices.component';
import { UpdateNoticeComponent } from '../updates/update-notice.component';

/** Dashboard: notices (principal only), school and year, shortcuts, who develops Scrinium. */
@Component({
  selector: 'app-dashboard',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    RouterLink,
    BackupNoticesComponent,
    InitiativeNoticesComponent,
    LockNoticesComponent,
    OnlitestCardComponent,
    UpdateNoticeComponent,
    YearNoticesComponent,
  ],
  template: `
    <div>
      <h1>Dashboard</h1>
      @if (session.isPrincipal()) {
        <app-update-notice />
        <app-lock-notices />
        <app-year-notices />
        <app-backup-notices />
        <app-initiative-notices />
      }
      <div class="grid">
        <section class="card" aria-labelledby="dash-school">
          <h2 id="dash-school">Scuola e anno scolastico</h2>
          @if (session.session(); as s) {
            <p>
              {{ s.school.name }}<br /><span class="hint">{{ s.school.code }}</span>
            </p>
          }
          @if (year.year(); as y) {
            <p>Anno scolastico {{ y.label }}</p>
            @if (session.isPrincipal() && !y.recovery_verified) {
              <p class="notice">
                Il foglio di recupero di quest'anno non è ancora stato verificato.
              </p>
            }
          } @else {
            <p>Nessun anno scolastico aperto.</p>
          }
        </section>
        <section class="card" aria-labelledby="dash-people">
          <h2 id="dash-people">Persone</h2>
          <p><a routerLink="/studenti">Vai all'elenco di studenti e classi</a></p>
          @if (session.isPrincipal()) {
            <p><a routerLink="/utenti">Vai alla gestione degli utenti</a></p>
          }
        </section>
        <section class="card" aria-labelledby="dash-initiatives">
          <h2 id="dash-initiatives">Iniziative IA</h2>
          <p><a routerLink="/iniziative">Vai alle iniziative IA e alle credenziali</a></p>
        </section>
        <section class="card" aria-labelledby="dash-lookup">
          <h2 id="dash-lookup">Ricerca pseudonimo</h2>
          <p><a routerLink="/ricerca">Risali allo studente da un nome utente IA</a></p>
        </section>
      </div>
    </div>
    <app-onlitest-card (hidden)="focusTitle()" />
  `,
  styles: `
    /* As tall as the page area, so that the Onlitest card can sit at its bottom. */
    :host {
      display: flex;
      flex-direction: column;
      min-height: var(--page-height);
    }
    app-onlitest-card {
      margin-top: auto;
    }
    /* Two columns, or one where 16rem do not fit twice. */
    .grid {
      display: grid;
      gap: 1rem;
      grid-template-columns: repeat(auto-fit, minmax(max(16rem, 40%), 1fr));
    }
    .hint {
      color: var(--ink-soft);
    }
  `,
})
export class DashboardComponent {
  protected readonly session = inject(SessionService);
  protected readonly year = inject(CurrentYearService);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);

  /** The button that hid the card is gone: the focus must not be lost. */
  protected focusTitle(): void {
    focusHeading(this.host.nativeElement, this.injector);
  }
}
