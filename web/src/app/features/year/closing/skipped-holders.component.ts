import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { fullName } from '../../teachers/teacher-labels';
import { SkippedHolder } from './year-closing.service';

/** Who would lose the grant with the chosen renewals; empty if nobody. */
@Component({
  selector: 'app-skipped-holders',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div role="status">
      @if (holders().length) {
        <p class="notice">
          Non riceveranno la nuova chiave: {{ names() }}. Consegna loro prima le chiavi del nuovo
          anno dalla pagina «Utenti».
        </p>
      }
    </div>
  `,
})
export class SkippedHoldersComponent {
  readonly holders = input.required<SkippedHolder[]>();
  protected readonly names = computed(() => this.holders().map(fullName).join(', '));
}
