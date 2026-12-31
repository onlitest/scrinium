import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { Invitation } from '../../core/api';
import { isDesktopApp } from '../../core/desktop/desktop-bridge';
import { CodeTextComponent } from '../../shared/code-text.component';
import { CopyButtonComponent } from '../../shared/copy-button.component';
import { itDateTime } from '../../shared/date-time';
import { ModalDialogComponent } from '../../shared/modal-dialog.component';
import { activationCodeGroups, fullName } from './teacher-labels';

/**
 * «Codice di attivazione» (US-04): shown once; the parent drops it on close.
 * It also tells the principal how the code gets from the screen to the person.
 */
@Component({
  selector: 'app-activation-code-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ModalDialogComponent, CodeTextComponent, CopyButtonComponent],
  template: `
    <app-modal-dialog heading="Codice di attivazione" (dismissed)="closed.emit()">
      <p>
        Per <strong>{{ name() }}</strong>
      </p>
      <app-code-text [text]="code()" label="Codice di attivazione" />
      <app-copy-button
        [text]="code()"
        label="Copia il codice"
        copied="Codice copiato."
        failed="Non è stato possibile copiare il codice: scrivilo a mano."
      />
      <p>Valido fino al {{ expiry() }}</p>
      <p class="notice">
        Copialo ora: chiusa questa finestra non si potrà rivedere. Se si perde, crea un nuovo
        codice.
      </p>
      <h3>Che cosa fare adesso</h3>
      <ol>
        <li>
          Consegna il codice di persona a {{ name() }}, su un foglio. Non inviarlo per email o in
          chat.
        </li>
        <li>
          {{ name() }} apre Scrinium{{ onThisComputer }}, sceglie «Ho un codice di attivazione»
          nella pagina di accesso e segue i passi.
        </li>
        <li>
          Alla fine ti comunica l'impronta della sua chiave. Premi «Consegna le chiavi» in questa
          pagina e confrontala: fino ad allora non vede i dati.
        </li>
      </ol>
      <div class="actions">
        <span class="spacer"></span>
        <button class="btn" type="button" (click)="closed.emit()">Chiudi</button>
      </div>
    </app-modal-dialog>
  `,
  styles: `
    h3 {
      margin: 1.25rem 0 0.5rem;
      font-size: 1rem;
    }
    ol {
      margin: 0;
      padding-left: 1.5rem;
    }
    li + li {
      margin-top: 0.5rem;
    }
  `,
})
export class ActivationCodeDialogComponent {
  readonly invitation = input.required<Invitation>();
  readonly closed = output<void>();

  /** The desktop app holds its own data: the account is activated there too. */
  protected readonly onThisComputer = isDesktopApp(window) ? ' su questo computer' : '';
  protected readonly name = computed(() => fullName(this.invitation().user));
  protected readonly code = computed(() => activationCodeGroups(this.invitation().activation_code));
  protected readonly expiry = computed(() => itDateTime(this.invitation().expires_at));
}
