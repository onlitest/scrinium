import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  output,
  signal,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import { CONTACT_MAILTO } from '../../core/links';
import { SessionService } from '../../core/session/session.service';
import { ExternalLinkDirective } from '../../shared/external-link.directive';
import { OnlitestCardStore } from './onlitest-card.store';

/** Who develops Scrinium, at the end of the dashboard until the user hides it (US-41). */
@Component({
  selector: 'app-onlitest-card',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterLink, ExternalLinkDirective],
  template: `
    @if (visible()) {
      <section class="card" aria-labelledby="dash-onlitest">
        <h2 id="dash-onlitest">Conosci Onlitest APS?</h2>
        <p>
          L'associazione che sviluppa Scrinium offre alle scuole anche una piattaforma per creare,
          somministrare e correggere verifiche online. Se usi Scrinium faccelo sapere: ci aiuta a
          decidere i prossimi sviluppi.
        </p>
        <div class="links">
          <a routerLink="/informazioni">Scopri di più</a>
          <a appExternalLink [href]="contact">Facci sapere che usi Scrinium</a>
          <button class="btn btn-secondary" type="button" (click)="hide()">Non mostrare più</button>
        </div>
      </section>
    }
  `,
  styles: `
    :host {
      display: block;
    }
    .card {
      margin-top: 1rem;
    }
    .links {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 0.5rem 1.5rem;
    }
    .btn {
      margin-left: auto;
    }
  `,
})
export class OnlitestCardComponent {
  private readonly session = inject(SessionService);
  private readonly store = inject(OnlitestCardStore);
  private readonly dismissed = signal(false);

  /** Emitted when the user hides the card, and with it the focused button. */
  readonly hidden = output<void>();

  protected readonly contact = CONTACT_MAILTO;
  protected readonly visible = computed(() => {
    const id = this.session.session()?.user.id;
    return !!id && !this.dismissed() && !this.store.isHidden(id);
  });

  protected hide(): void {
    const id = this.session.session()?.user.id;
    if (id) this.store.hide(id);
    this.dismissed.set(true);
    this.hidden.emit();
  }
}
