import {
  ChangeDetectionStrategy,
  Component,
  inject,
  input,
  OnInit,
  output,
  signal,
} from '@angular/core';
import { FingerprintComparisons } from '../../core/access/fingerprint-comparisons';
import { ModalDialogComponent } from '../../shared/modal-dialog.component';
import {
  COMPARE_FIRST,
  FingerprintComparisonsComponent,
} from '../access/fingerprint-comparisons.component';
import { backupError } from './backup-errors';
import { BackupStore } from './backup.store';
import { KeyRotationService, RotationTarget } from './key-rotation.service';

/** Outcome of a rotation, for the page. */
export interface RotationMessage {
  text: string;
  /** The key was changed but something is left to do. */
  failed: boolean;
}

const DONE = 'Chiave cambiata. Backup aggiornato.';
const DONE_WITHOUT_BACKUP =
  'Chiave cambiata, ma il nuovo backup non è riuscito: fanne uno appena possibile.';

/**
 * «Cambia la chiave» (US-11): explanation and, if needed, comparison of the
 * fingerprints; then the rotation; then the proposal to delete the backups
 * that still open with the old key.
 */
@Component({
  selector: 'app-rotate-key-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ModalDialogComponent, FingerprintComparisonsComponent],
  template: `
    <app-modal-dialog heading="Cambia la chiave" (dismissed)="dismiss()">
      @switch (phase()) {
        @case ('confirm') {
          <form (submit)="rotate($event)" novalidate>
            <p>
              Chiave: <strong>{{ target().name }}</strong>
            </p>
            <p>
              Scrinium crea una chiave nuova, ricifra i dati e la consegna solo a chi è ancora
              autorizzato. Prima e dopo salva un backup.
            </p>
            @if (target().kind === 'initiative') {
              <p>Pseudonimi e password non cambiano: le schede già consegnate restano valide.</p>
            }
            <p>Chi sta usando Scrinium in questo momento dovrà accedere di nuovo.</p>
            <app-fingerprint-comparisons [comparisons]="comparisons" />
            <div role="status">
              @if (busy()) {
                <p>Ricifratura in corso: non chiudere l'app.</p>
              }
            </div>
            @if (error()) {
              <p class="alert" role="alert">{{ error() }}</p>
            }
            <div class="actions">
              <span class="spacer"></span>
              <button
                class="btn btn-secondary"
                type="button"
                [disabled]="busy()"
                (click)="dismiss()"
              >
                Annulla
              </button>
              <button
                class="btn"
                type="submit"
                [disabled]="busy() || loading() || !comparisons.complete()"
              >
                Cambia chiave
              </button>
            </div>
          </form>
        }
        @case ('done') {
          <p class="success" role="status">{{ doneText }}</p>
          <p>
            I backup precedenti si aprono ancora con la vecchia chiave. Vuoi cancellarli dalla
            cartella? Le copie salvate altrove vanno cancellate a mano.
          </p>
          @if (error()) {
            <p class="alert" role="alert">{{ error() }}</p>
          }
          <div class="actions">
            <span class="spacer"></span>
            <button class="btn btn-secondary" type="button" [disabled]="busy()" (click)="dismiss()">
              Conserva i backup
            </button>
            <button class="btn" type="button" [disabled]="busy()" (click)="deletePrevious()">
              Cancella i backup precedenti
            </button>
          </div>
        }
        @case ('done-without-backup') {
          <p class="alert" role="alert">{{ doneWithoutBackupText }}</p>
          <div class="actions">
            <span class="spacer"></span>
            <button class="btn" type="button" (click)="dismiss()">Chiudi</button>
          </div>
        }
      }
    </app-modal-dialog>
  `,
})
export class RotateKeyDialogComponent implements OnInit {
  readonly target = input.required<RotationTarget>();
  /** The dialog is closed: null if the key was not changed. */
  readonly closed = output<RotationMessage | null>();

  private readonly rotation = inject(KeyRotationService);
  private readonly store = inject(BackupStore);
  protected readonly doneText = DONE;
  protected readonly doneWithoutBackupText = DONE_WITHOUT_BACKUP;

  protected readonly phase = signal<'confirm' | 'done' | 'done-without-backup'>('confirm');
  protected readonly loading = signal(true);
  protected readonly busy = signal(false);
  protected readonly error = signal('');
  protected readonly comparisons = new FingerprintComparisons();

  async ngOnInit(): Promise<void> {
    try {
      this.comparisons.set(await this.rotation.holdersToCompare(this.target()));
    } catch {
      // Only a preview: the rotation checks the holders again.
    } finally {
      this.loading.set(false);
    }
  }

  protected async rotate(event: Event): Promise<void> {
    event.preventDefault();
    if (this.loading() || !this.comparisons.complete()) return;
    await this.run(async () => {
      const outcome = await this.rotation.rotate(this.target(), this.comparisons.compared());
      if (outcome.status === 'compare') {
        this.comparisons.add(outcome.holders);
        this.error.set(COMPARE_FIRST);
        return;
      }
      this.phase.set(outcome.result.backup ? 'done' : 'done-without-backup');
      await this.store.reload();
    });
  }

  protected deletePrevious(): Promise<void> {
    return this.run(async () => {
      await this.store.deletePreviousBackups();
      this.closed.emit({ text: `${DONE} Backup precedenti cancellati.`, failed: false });
    });
  }

  protected dismiss(): void {
    if (this.busy()) return;
    const outcomes: Record<ReturnType<typeof this.phase>, RotationMessage | null> = {
      confirm: null,
      done: { text: DONE, failed: false },
      'done-without-backup': { text: DONE_WITHOUT_BACKUP, failed: true },
    };
    this.closed.emit(outcomes[this.phase()]);
  }

  private async run(operation: () => Promise<void>): Promise<void> {
    if (this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    try {
      await operation();
    } catch (error) {
      this.error.set(backupError(error) ?? '');
    } finally {
      this.busy.set(false);
    }
  }
}
