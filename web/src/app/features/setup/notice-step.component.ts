import { ChangeDetectionStrategy, Component, inject, output } from '@angular/core';
import { RouterLink } from '@angular/router';
import { SetupFlowService } from './setup-flow.service';

/** Step 1 «Prima di iniziare»: the initial notice (US-03). */
@Component({
  selector: 'app-notice-step',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterLink],
  template: `
    <h1>Prima di iniziare</h1>
    <p>
      Scrinium custodisce la tabella che collega gli studenti ai loro pseudonimi. I dati personali
      sono cifrati nel browser: il server conserva solo dati che non può leggere.
    </p>
    <ul>
      <li>Ogni utente entra con una password e un codice a 6 cifre generato dal telefono.</li>
      <li>Senza password e senza foglio di recupero i dati non si possono più leggere.</li>
      <li>Per ogni anno scolastico stamperai un foglio di recupero da custodire in cassaforte.</li>
      <li>Ogni operazione resta nel registro di audit, compresa questa conferma.</li>
    </ul>
    <label class="check">
      <input
        type="checkbox"
        [checked]="flow.noticeAcknowledged()"
        (change)="flow.noticeAcknowledged.set($any($event.target).checked)"
      />
      Ho letto e compreso
    </label>
    <div class="actions">
      <a class="btn btn-quiet" routerLink="/ripristino">Ho già un backup da ripristinare</a>
      <span class="spacer"></span>
      <button
        class="btn"
        type="button"
        [disabled]="!flow.noticeAcknowledged()"
        (click)="next.emit()"
      >
        Avanti
      </button>
    </div>
  `,
})
export class NoticeStepComponent {
  protected readonly flow = inject(SetupFlowService);
  /** The user goes on to the next step. */
  readonly next = output<void>();
}
