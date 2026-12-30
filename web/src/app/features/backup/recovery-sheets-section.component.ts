import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { SchoolYear } from '../../core/api';
import { BackupStore } from './backup.store';
import { NewSheetDialogComponent } from './new-sheet-dialog.component';

/** «Foglio di recupero» on `/backup` (US-34): a new sheet for every open year. */
@Component({
  selector: 'app-recovery-sheets-section',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [NewSheetDialogComponent],
  template: `
    <section class="card" aria-labelledby="rs-title">
      <h2 id="rs-title">Foglio di recupero</h2>
      <p>
        Crea un nuovo foglio se quello in cassaforte è stato usato o potrebbe essere stato visto da
        altri. Vale anche per ripristinare i backup già fatti.
      </p>
      @for (y of store.openYears(); track y.id) {
        <p>
          <button class="btn btn-secondary" type="button" (click)="year.set(y)">
            Crea un nuovo foglio per l'anno {{ y.label }}
          </button>
        </p>
      } @empty {
        <p>Nessun anno scolastico aperto.</p>
      }
    </section>
    @if (year(); as y) {
      <app-new-sheet-dialog [year]="y" (closed)="year.set(null)" />
    }
  `,
})
export class RecoverySheetsSectionComponent {
  protected readonly store = inject(BackupStore);
  protected readonly year = signal<SchoolYear | null>(null);
}
