import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { KeyringService } from '../core/session/keyring.service';
import { ModalDialogComponent } from './modal-dialog.component';
import { UnlockFormComponent } from './unlock-form.component';

/**
 * «Sblocca le chiavi» on top of the open page, as soon as inactivity locks the
 * keys (spec fetta-1 §6 «Sblocco dopo l'inattività»). One place for every
 * flow: the page keeps its state and cannot be used without the keys. An HTTP
 * interceptor would not do, because the browser needs the keys to build the
 * request. Placed once in the root component.
 */
@Component({
  selector: 'app-unlock-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ModalDialogComponent, UnlockFormComponent],
  host: { '(document:keydown.escape)': 'keepOpen($event)' },
  template: `
    @if (keyring.lockedByInactivity()) {
      <app-modal-dialog heading="Sblocca le chiavi">
        <p>
          Le chiavi si sono richiuse dopo 15 minuti di inattività. Inserisci la password per
          riaprirle.
        </p>
        <app-unlock-form />
      </app-modal-dialog>
    }
  `,
})
export class UnlockDialogComponent {
  protected readonly keyring = inject(KeyringService);

  /** Browsers close a dialog at the second Escape even if its `cancel` is prevented. */
  protected keepOpen(event: Event): void {
    if (this.keyring.lockedByInactivity()) event.preventDefault();
  }
}
