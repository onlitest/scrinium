import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { SessionService } from '../../core/session/session.service';

/**
 * Pause between activation (step 4) and the recovery sheet (step 5): the
 * principal logs in with the new account and comes back to the wizard.
 */
@Component({
  selector: 'app-login-step',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <h1>Accedi per continuare</h1>
    <p class="success">L'account è attivo.</p>
    <p>
      Ora entra con username, password e codice a 6 cifre: poi preparerai il foglio di recupero
      dell'anno scolastico.
    </p>
    <div class="actions">
      <span class="spacer"></span>
      <button class="btn" type="button" (click)="login()">Accedi</button>
    </div>
  `,
})
export class LoginStepComponent {
  private readonly session = inject(SessionService);

  protected login(): void {
    void this.session.startLogin('/primo-avvio');
  }
}
