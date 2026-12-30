import { ChangeDetectionStrategy, Component, inject, output, signal } from '@angular/core';
import { Invitation, Role } from '../../core/api';
import { ModalDialogComponent } from '../../shared/modal-dialog.component';
import { accessError } from './access-errors';
import { TeachersStore } from './teachers.store';
import { RequiredNoteComponent } from '../../shared/required-note.component';

/** «Invita un utente» (US-04): name and role of the new account. */
@Component({
  selector: 'app-invite-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RequiredNoteComponent, ModalDialogComponent],
  template: `
    <app-modal-dialog heading="Invita un utente" (dismissed)="cancel()">
      <form (submit)="submit($event)" novalidate>
        <app-required-note />
        <div class="field">
          <label for="iv-last">Cognome</label>
          <input
            id="iv-last"
            aria-required="true"
            type="text"
            maxlength="100"
            autocomplete="off"
            [attr.aria-invalid]="missing(lastName()) ? 'true' : null"
            [attr.aria-describedby]="missing(lastName()) ? 'iv-last-error' : null"
            [value]="lastName()"
            (input)="lastName.set($any($event.target).value)"
          />
          @if (missing(lastName())) {
            <span id="iv-last-error" class="error">Scrivi il cognome.</span>
          }
        </div>
        <div class="field">
          <label for="iv-first">Nome</label>
          <input
            id="iv-first"
            aria-required="true"
            type="text"
            maxlength="100"
            autocomplete="off"
            [attr.aria-invalid]="missing(firstName()) ? 'true' : null"
            [attr.aria-describedby]="missing(firstName()) ? 'iv-first-error' : null"
            [value]="firstName()"
            (input)="firstName.set($any($event.target).value)"
          />
          @if (missing(firstName())) {
            <span id="iv-first-error" class="error">Scrivi il nome.</span>
          }
        </div>
        <div class="field">
          <label for="iv-role">Ruolo</label>
          <select id="iv-role" (change)="role.set($any($event.target).value)">
            <option value="teacher" [selected]="role() === 'teacher'">Docente</option>
            <option value="principal" [selected]="role() === 'principal'">Dirigente</option>
          </select>
        </div>
        <p class="handover">Dopo l'invito vedrai un codice da consegnare di persona.</p>
        @if (error()) {
          <p class="alert" role="alert">{{ error() }}</p>
        }
        <div class="actions">
          <span class="spacer"></span>
          <button class="btn btn-secondary" type="button" (click)="cancel()">Annulla</button>
          <button class="btn" type="submit" [disabled]="busy()">Invita</button>
        </div>
      </form>
    </app-modal-dialog>
  `,
  styles: `
    .handover {
      color: var(--ink-soft);
    }
  `,
})
export class InviteDialogComponent {
  /** The invitation with its one-time code, or null if cancelled. */
  readonly closed = output<Invitation | null>();

  private readonly store = inject(TeachersStore);
  protected readonly lastName = signal('');
  protected readonly firstName = signal('');
  protected readonly role = signal<Role>('teacher');
  protected readonly submitted = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal('');

  protected missing(value: string): boolean {
    return this.submitted() && value.trim() === '';
  }

  protected cancel(): void {
    if (!this.busy()) this.closed.emit(null);
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    this.submitted.set(true);
    const request = {
      last_name: this.lastName().trim(),
      first_name: this.firstName().trim(),
      role: this.role(),
    };
    if (!request.last_name || !request.first_name || this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    try {
      this.closed.emit(await this.store.invite(request));
    } catch (error) {
      this.error.set(accessError(error) ?? '');
    } finally {
      this.busy.set(false);
    }
  }
}
