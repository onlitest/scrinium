import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { catchError, EMPTY, map } from 'rxjs';
import { HealthService } from '../../core/health.service';
import {
  GUIDES_URL,
  ISSUE_EMAIL,
  ISSUE_MAILTO,
  ISSUE_URL,
  SCHOOLS_URL,
  SOURCE_URL,
  USAGE_URL,
} from '../../core/links';
import { SessionService } from '../../core/session/session.service';
import { ExternalLinkDirective } from '../../shared/external-link.directive';
import { UpdateSettingsComponent } from '../updates/update-settings.component';

/** `/informazioni`: the program, who develops it and how to write to them (US-41). */
@Component({
  selector: 'app-about-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ExternalLinkDirective, UpdateSettingsComponent],
  template: `
    <h1>Informazioni su Scrinium</h1>
    <section class="card" aria-labelledby="about-program">
      <h2 id="about-program">Il programma</h2>
      @if (version(); as v) {
        <p>Versione {{ v }}</p>
      }
      <p>Software libero, con licenza EUPL-1.2.</p>
      <p><a appExternalLink [href]="guides">Guide all'uso</a></p>
      <p><a appExternalLink [href]="source">Codice sorgente su GitHub</a></p>
    </section>
    @if (session.isPrincipal()) {
      <app-update-settings />
    }
    <section class="card" aria-labelledby="about-errors">
      <h2 id="about-errors">Segnala un errore</h2>
      <p>Se qualcosa non funziona, puoi dircelo in due modi.</p>
      <ul>
        <li>
          <a appExternalLink [href]="issueEmail">Segnala per email</a>
          <span>
            Scrivi a {{ issueAddress }} da qualsiasi casella di posta, non serve un account. Il link
            apre il tuo programma di posta con un messaggio da completare.
          </span>
        </li>
        <li>
          <a appExternalLink [href]="issue">Segnala su GitHub</a>
          <span>
            Serve un account gratuito e la segnalazione è pubblica: chiunque può leggerla e seguirne
            gli sviluppi.
          </span>
        </li>
      </ul>
      <p class="hint">
        Non scrivere nomi di studenti o docenti, pseudonimi né password, nemmeno nelle immagini.
      </p>
    </section>
    <section class="card" aria-labelledby="about-developer">
      <h2 id="about-developer">Chi lo sviluppa</h2>
      <p>
        Scrinium è un progetto di Onlitest APS, associazione di docenti e studenti senza scopo di
        lucro. Con la piattaforma Onlitest le scuole creano, somministrano e correggono verifiche
        online, anche come prove comuni per più classi.
      </p>
      <p><a appExternalLink [href]="schools">Onlitest per le scuole</a></p>
      <p>
        Il programma è sviluppato con l'aiuto dell'intelligenza artificiale. Il processo di
        ingegnerizzazione e il risultato finale sono comunque revisionati e rifiniti da persone
        reali.
      </p>
    </section>
    <section class="card" aria-labelledby="about-contact">
      <h2 id="about-contact">Facci sapere che usi Scrinium</h2>
      <p>
        Sapere chi usa il programma ci aiuta a decidere su che cosa lavorare nei prossimi sviluppi.
        Scrinium non ci dice chi lo usa: se vuoi, puoi segnalarcelo.
      </p>
      <p><a appExternalLink [href]="usage">Compila il modulo sul sito</a></p>
      <p class="hint">
        È breve e si apre nel browser. Non scrivere nomi di studenti né pseudonimi.
      </p>
    </section>
  `,
  styles: `
    .card {
      max-width: 47rem;
      margin-bottom: 1rem;
    }
    .card > :last-child {
      margin-bottom: 0;
    }
    li + li {
      margin-top: 0.75rem;
    }
    li span {
      display: block;
    }
    .hint {
      color: var(--ink-soft);
    }
  `,
})
export class AboutPageComponent {
  protected readonly session = inject(SessionService);
  protected readonly guides = GUIDES_URL;
  protected readonly source = SOURCE_URL;
  protected readonly issue = ISSUE_URL;
  protected readonly issueAddress = ISSUE_EMAIL;
  protected readonly issueEmail = ISSUE_MAILTO;
  protected readonly schools = SCHOOLS_URL;
  protected readonly usage = USAGE_URL;

  /** Undefined until known; the page works without it. */
  protected readonly version = toSignal(
    inject(HealthService)
      .get()
      .pipe(
        map((health) => health.version),
        catchError(() => EMPTY),
      ),
  );
}
