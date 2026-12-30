import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { SchoolYear, SchoolYearsApi } from '../../core/api';
import { ConfirmDialogComponent, ConfirmRequest } from '../../shared/confirm-dialog.component';
import { accessError } from '../teachers/access-errors';

/**
 * Asks to destroy the recovery sheet of a closed year and records that it was
 * done (US-35): on `/anno` and at the end of the closing.
 */
@Component({
  selector: 'app-sheet-destruction',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ConfirmDialogComponent],
  template: `
    <div class="notice">
      <p role="status" [id]="'sd-' + year().id">
        Distruggi il foglio di recupero dell'anno {{ year().label }}: con quel foglio i vecchi
        backup si aprono ancora.
      </p>
      <button
        class="btn btn-secondary"
        type="button"
        [attr.aria-describedby]="'sd-' + year().id"
        (click)="confirming.set(true)"
      >
        Ho distrutto il foglio
      </button>
    </div>
    @if (confirming()) {
      <app-confirm-dialog
        [request]="request()"
        [describeError]="describeError"
        (closed)="confirming.set(false)"
      />
    }
  `,
  styles: `
    .notice {
      margin-bottom: 1rem;
    }
    p:first-child {
      margin-top: 0;
    }
  `,
})
export class SheetDestructionComponent {
  readonly year = input.required<SchoolYear>();
  /** The declaration was recorded: the updated year. */
  readonly destroyed = output<SchoolYear>();

  private readonly api = inject(SchoolYearsApi);
  protected readonly confirming = signal(false);
  protected readonly describeError = accessError;

  protected readonly request = computed<ConfirmRequest>(() => {
    const { id, label } = this.year();
    let updated: SchoolYear;
    return {
      heading: 'Distruzione del foglio di recupero',
      text: `Confermi che il foglio dell'anno ${label} e ogni sua copia sono stati distrutti? La dichiarazione non si può annullare.`,
      confirmLabel: 'Conferma la distruzione',
      action: async () => {
        updated = await firstValueFrom(this.api.confirmSheetDestroyed(id));
      },
      done: () => this.destroyed.emit(updated),
    };
  });
}
