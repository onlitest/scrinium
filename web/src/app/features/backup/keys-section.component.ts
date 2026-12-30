import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { RevokedHolder } from '../../core/api';
import { fullName } from '../teachers/teacher-labels';
import { BackupStore } from './backup.store';
import { RotationTarget } from './key-rotation.service';
import { RotateKeyDialogComponent, RotationMessage } from './rotate-key-dialog.component';
import { TableWrapDirective } from '../../shared/table-wrap.directive';

/** «Rotazione delle chiavi» on `/backup` (US-08, US-11). */
@Component({
  selector: 'app-keys-section',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [TableWrapDirective, RotateKeyDialogComponent],
  template: `
    <section class="card" aria-labelledby="kr-title">
      <h2 id="kr-title">Rotazione delle chiavi</h2>
      <p>
        Cambia una chiave quando chi l'aveva non deve più leggere i dati. Gli altri continuano a
        entrare come sempre.
      </p>
      <div role="status">
        @if (outcome(); as o) {
          @if (!o.failed) {
            <p class="success">{{ o.text }}</p>
          }
        }
      </div>
      @if (outcome(); as o) {
        @if (o.failed) {
          <p class="alert" role="alert">{{ o.text }}</p>
        }
      }
      <div class="table-wrap">
        <table aria-labelledby="kr-title">
          <thead>
            <tr>
              <th scope="col">Chiave</th>
              <th scope="col">Motivo</th>
              <th scope="col" class="act">Azioni</th>
            </tr>
          </thead>
          <tbody>
            @for (row of rows(); track row.id) {
              <tr>
                <th scope="row">{{ row.target.name }}</th>
                <td>{{ row.reason }}</td>
                <td class="act">
                  @if (!row.held) {
                    <span class="hint" [id]="'kr-missing-' + row.id">Non hai questa chiave</span>
                  }
                  <button
                    class="btn btn-quiet"
                    type="button"
                    [disabled]="!row.held"
                    [attr.aria-describedby]="row.held ? null : 'kr-missing-' + row.id"
                    (click)="open(row.target)"
                  >
                    Cambia chiave
                  </button>
                </td>
              </tr>
            }
          </tbody>
        </table>
      </div>
    </section>
    @if (target(); as t) {
      <app-rotate-key-dialog [target]="t" (closed)="onClosed($event)" />
    }
  `,
  styleUrl: '../initiatives/initiatives.scss',
  styles: `
    .act {
      text-align: right;
    }
    .hint {
      font-size: 0.875rem;
      color: var(--ink-soft);
    }
  `,
})
export class KeysSectionComponent {
  private readonly store = inject(BackupStore);

  protected readonly target = signal<RotationTarget | null>(null);
  /** Outcome of the last rotation, shown once its dialog is closed. */
  protected readonly outcome = signal<RotationMessage | null>(null);

  protected readonly rows = computed(() => {
    const keys = this.store.keys();
    if (!keys) return [];
    return [
      {
        id: 'registry',
        target: { kind: 'registry', name: 'Anagrafica degli studenti' } as RotationTarget,
        reason: reason(keys.registry.suggested_by),
        held: true, // Without it the principal does not get past `/attesa-chiavi`.
      },
      ...keys.initiatives.map((i) => ({
        id: i.id,
        target: { kind: 'initiative', id: i.id, name: i.name } as RotationTarget,
        reason: reason(i.suggested_by),
        held: i.held,
      })),
    ];
  });

  protected open(target: RotationTarget): void {
    this.outcome.set(null);
    this.target.set(target);
  }

  protected onClosed(outcome: RotationMessage | null): void {
    this.target.set(null);
    this.outcome.set(outcome);
  }
}

function reason(suggestedBy: RevokedHolder[]): string {
  if (suggestedBy.length === 0) return '—';
  return `Consigliata: revocato ${suggestedBy.map(fullName).join(', ')}`;
}
