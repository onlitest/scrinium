import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { SessionService } from '../../core/session/session.service';
import { BrandComponent } from '../../shared/brand.component';

/** Explanations of the error codes the callback can report. */
const MESSAGES: Record<string, string> = {
  access_denied: "L'accesso è stato negato.",
  mfa_required: 'Serve un secondo fattore di autenticazione.',
  unknown_user:
    'Le credenziali sono giuste, ma nessun account di Scrinium è collegato a questo accesso. ' +
    'Rivolgiti al dirigente.',
  invalid_state: 'La richiesta di accesso è scaduta o non è valida.',
  token_invalid: 'La risposta del servizio di accesso non è valida.',
  login_unavailable: 'Il servizio di accesso non risponde: riprova tra poco.',
};

/** `/login-error?code=…`: the OIDC callback refused the login. */
@Component({
  selector: 'app-login-error-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [BrandComponent],
  template: `
    <main class="page-center">
      <app-brand />
      <section class="card">
        <h1>Accesso non riuscito</h1>
        <p>{{ message() }}</p>
        @if (code()) {
          <p class="hint">
            Codice: <code>{{ code() }}</code>
          </p>
        }
        <div class="actions">
          <button class="btn" type="button" (click)="retry()">Riprova</button>
        </div>
      </section>
    </main>
  `,
})
export class LoginErrorPageComponent {
  /** Error code from the query string. */
  readonly code = input<string | undefined>();

  private readonly session = inject(SessionService);

  protected readonly message = computed(
    () =>
      MESSAGES[this.code() ?? ''] ??
      "Non è stato possibile completare l'accesso. Riprova; se il problema continua rivolgiti al dirigente.",
  );

  protected retry(): void {
    void this.session.startLogin('/dashboard');
  }
}
