import { ChangeDetectionStrategy, Component } from '@angular/core';

/**
 * The school exists but its principal never completed the activation and the
 * activation code is no longer available in this browser.
 */
@Component({
  selector: 'app-interrupted-step',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <h1>Configurazione interrotta</h1>
    <p>
      La scuola è stata registrata, ma l'account del dirigente non è stato attivato e il codice di
      attivazione non è più disponibile in questa finestra.
    </p>
    <p class="notice">
      Rivolgiti a chi gestisce il server di Scrinium per ottenere un nuovo codice di attivazione.
    </p>
  `,
})
export class InterruptedStepComponent {}
