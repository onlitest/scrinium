import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import { User } from '../../core/api';
import { ModalDialogComponent } from '../../shared/modal-dialog.component';
import { accessError } from './access-errors';
import { KeyCheckComponent } from './key-check.component';
import { fullName } from './teacher-labels';
import { TeachersStore } from './teachers.store';

/** «Consegna le chiavi a …» (US-06): fingerprint comparison, then delivery. */
@Component({
  selector: 'app-deliver-keys-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ModalDialogComponent, KeyCheckComponent],
  template: `
    <app-modal-dialog [heading]="heading()" (dismissed)="cancel()">
      <form (submit)="submit($event)" novalidate>
        <app-key-check [user]="user()" [showVerified]="true" [(accepted)]="accepted" />
        @if (error()) {
          <p class="alert" role="alert">{{ error() }}</p>
        }
        <div class="actions">
          <span class="spacer"></span>
          <button class="btn btn-secondary" type="button" (click)="cancel()">Annulla</button>
          <button class="btn" type="submit" [disabled]="!accepted() || busy()">Consegna</button>
        </div>
      </form>
    </app-modal-dialog>
  `,
})
export class DeliverKeysDialogComponent {
  readonly user = input.required<User>();
  /** The outcome to show, or null if nothing was delivered. */
  readonly closed = output<string | null>();

  private readonly store = inject(TeachersStore);
  protected readonly heading = computed(() => `Consegna le chiavi a ${fullName(this.user())}`);
  protected readonly accepted = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal('');

  protected cancel(): void {
    if (!this.busy()) this.closed.emit(null);
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    if (!this.accepted() || this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    try {
      this.closed.emit(outcome(await this.store.deliverKeys(this.user())));
    } catch (error) {
      this.error.set(accessError(error) ?? '');
    } finally {
      this.busy.set(false);
    }
  }
}

/** «Chiavi consegnate.», with the initiatives whose key this principal does not hold. */
function outcome(missing: number): string {
  if (missing === 0) return 'Chiavi consegnate.';
  const initiatives = missing === 1 ? '1 iniziativa' : `${missing} iniziative`;
  return (
    `Chiavi consegnate. Per ${initiatives} non hai la chiave: ` +
    "deve riconsegnarla un dirigente che ce l'ha."
  );
}
