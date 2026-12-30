import { ChangeDetectionStrategy, Component } from '@angular/core';
import { RouterLink } from '@angular/router';

/** Step 6 «Tutto pronto». */
@Component({
  selector: 'app-done-step',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterLink],
  template: `
    <h1>Tutto pronto</h1>
    <p>
      La scuola, il tuo account e l'anno scolastico sono pronti. Ricordati di custodire il foglio di
      recupero in cassaforte.
    </p>
    <div class="actions">
      <span class="spacer"></span>
      <a class="btn" routerLink="/dashboard">Vai alla dashboard</a>
    </div>
  `,
})
export class DoneStepComponent {}
