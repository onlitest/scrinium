import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { InitiativeNotices, InitiativesApi } from '../../core/api';
import { SessionService } from '../../core/session/session.service';
import { itDate } from '../initiatives/initiative-labels';

/**
 * Dashboard notices about expired and expiring initiatives (US-19) and about
 * grants to review (US-07). Shown to the principal only, and only when
 * something is to report.
 */
@Component({
  selector: 'app-initiative-notices',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterLink],
  template: `
    @if (notices(); as n) {
      @if (n.expired.length || n.expiring.length || n.reviews_due?.length) {
        <section class="notice notices" role="status" aria-labelledby="dash-notices">
          <h2 id="dash-notices" class="visually-hidden">Avvisi sulle iniziative IA</h2>
          @if (n.expired.length) {
            <h3>Iniziative scadute</h3>
            <ul>
              @for (i of n.expired; track i.id) {
                <li>
                  <a [routerLink]="['/iniziative', i.id]">{{ i.name }}</a> (scaduta il
                  {{ date(i.expires_on) }})
                </li>
              }
            </ul>
            <button class="btn btn-secondary" type="button" [disabled]="busy()" (click)="ack()">
              Ho preso nota
            </button>
          }
          @if (n.expiring.length) {
            <h3>In scadenza entro 30 giorni</h3>
            <ul>
              @for (i of n.expiring; track i.id) {
                <li>
                  <a [routerLink]="['/iniziative', i.id]">{{ i.name }}</a>: scade il
                  {{ date(i.expires_on) }}
                </li>
              }
            </ul>
          }
          @if (n.reviews_due?.length) {
            <h3>Abilitazioni da riesaminare</h3>
            <ul>
              @for (i of n.reviews_due; track i.id) {
                <li>
                  <a [routerLink]="['/iniziative', i.id]" [queryParams]="{ scheda: 'docenti' }">{{
                    i.name
                  }}</a>
                  (dal {{ date(i.due_since) }})
                </li>
              }
            </ul>
          }
        </section>
      }
    }
  `,
  styles: `
    .notices {
      margin-bottom: 1rem;
    }
    h3 {
      font-size: 1rem;
      margin: 0.25rem 0 0.5rem;
    }
    ul {
      margin: 0 0 0.75rem;
      padding-left: 1.25rem;
    }
    h3 + ul + .btn {
      margin-bottom: 0.75rem;
    }
  `,
})
export class InitiativeNoticesComponent implements OnInit {
  private readonly api = inject(InitiativesApi);
  private readonly session = inject(SessionService);

  protected readonly notices = signal<InitiativeNotices | null>(null);
  protected readonly busy = signal(false);
  protected readonly date = itDate;

  ngOnInit(): void {
    void this.load();
  }

  private async load(): Promise<void> {
    const session = this.session.session() ?? (await this.session.ensure().catch(() => null));
    if (session?.user.role !== 'principal') return;
    try {
      this.notices.set(await firstValueFrom(this.api.notices()));
    } catch {
      // Notices are a convenience: the dashboard works without them.
    }
  }

  protected async ack(): Promise<void> {
    this.busy.set(true);
    try {
      await firstValueFrom(this.api.acknowledgeNotices());
      this.notices.update((n) => (n ? { ...n, expired: [] } : n));
    } catch {
      // Left visible: the user can try again.
    } finally {
      this.busy.set(false);
    }
  }
}
