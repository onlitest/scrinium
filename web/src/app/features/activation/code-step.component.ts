import { ChangeDetectionStrategy, Component, inject, output, signal } from '@angular/core';
import { httpStatus } from '../../core/api';
import { ActivationFlowService } from './activation-flow.service';
import { RequiredNoteComponent } from '../../shared/required-note.component';

const INVALID_CODE = 'Codice non valido o scaduto: chiedine uno nuovo al dirigente.';

/** Step 1 «Attiva il tuo account»: the code received from the principal. */
@Component({
  selector: 'app-code-step',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RequiredNoteComponent],
  template: `
    <h1>Attiva il tuo account</h1>
    <form (submit)="submit($event)" novalidate>
      <app-required-note />
      <div class="field">
        <label for="ac-code">Codice di attivazione</label>
        <input
          id="ac-code"
          aria-required="true"
          type="text"
          autocomplete="off"
          autocapitalize="characters"
          spellcheck="false"
          aria-describedby="ac-code-hint"
          [attr.aria-invalid]="error() ? 'true' : null"
          [value]="code()"
          (input)="code.set($any($event.target).value)"
        />
        <span id="ac-code-hint" class="hint">Te lo ha consegnato il dirigente. Vale 72 ore.</span>
      </div>
      @if (error()) {
        <p class="alert" role="alert">{{ error() }}</p>
      }
      <div class="actions">
        <span class="spacer"></span>
        <button class="btn" type="submit" [disabled]="busy()">Avanti</button>
      </div>
    </form>
  `,
})
export class CodeStepComponent {
  /** Emitted once the code has been accepted. */
  readonly next = output<void>();

  private readonly flow = inject(ActivationFlowService);
  protected readonly code = signal('');
  protected readonly busy = signal(false);
  protected readonly error = signal('');

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    if (this.busy()) return;
    this.error.set('');
    if (!this.code().trim()) {
      this.error.set('Scrivi il codice di attivazione.');
      return;
    }
    this.busy.set(true);
    try {
      await this.flow.begin(this.code());
      this.code.set('');
      this.next.emit();
    } catch (error) {
      const status = httpStatus(error);
      this.error.set(
        status === 404 || status === 400
          ? INVALID_CODE
          : 'Non è stato possibile verificare il codice: riprova tra poco.',
      );
    } finally {
      this.busy.set(false);
    }
  }
}
