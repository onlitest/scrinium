import {
  ChangeDetectionStrategy,
  Component,
  inject,
  input,
  linkedSignal,
  output,
  signal,
} from '@angular/core';
import { apiErrorCode } from '../../core/api';
import { ACCOUNT_LOCKED_MESSAGE } from '../../core/session/messages';
import { StepUpCancelled } from '../../core/session/step-up.service';
import { ModalDialogComponent } from '../../shared/modal-dialog.component';
import { RequiredNoteComponent } from '../../shared/required-note.component';
import type { ExportChoices } from './export/export-choices';
import { CredentialRow, ExportOutcome, InitiativeDetailStore } from './initiative-detail.store';
import { MarkedTextComponent } from './print/marked-text.component';

const OPERATION_ERRORS: Record<string, string> = {
  account_locked: ACCOUNT_LOCKED_MESSAGE,
  initiative_not_active: "L'iniziativa non è attiva.",
  invalid_transition: 'La credenziale non è più attiva: ricarica la pagina.',
  credential_exists: 'Alcuni studenti hanno già una credenziale attiva: ricarica la pagina.',
  ai_id_collision: 'Non è stato possibile creare uno pseudonimo univoco: riprova.',
  forbidden: 'Operazione riservata al dirigente scolastico.',
  not_found: 'La credenziale o l’iniziativa non esiste più: ricarica la pagina.',
};

/**
 * Italian message for a failed credential operation, or null when the user
 * cancelled the step-up (no message is shown then).
 */
export function operationError(error: unknown): string | null {
  if (error instanceof StepUpCancelled) return null;
  const code = apiErrorCode(error);
  if (code && OPERATION_ERRORS[code]) return OPERATION_ERRORS[code];
  if (error instanceof Error && /^No key available/.test(error.message)) {
    return "La chiave dell'iniziativa non è disponibile: esci e accedi di nuovo.";
  }
  return 'Operazione non riuscita: riprova tra poco.';
}

/** Export of the accounts (US-21, US-42): what, reason and note, then export with step-up. */
@Component({
  selector: 'app-export-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ModalDialogComponent],
  template: `
    <app-modal-dialog [heading]="choices().heading" (dismissed)="close(null)">
      <form (submit)="submit($event)" novalidate>
        <p>{{ choices().intro }}</p>
        @if (choices().scopes.length > 1) {
          <fieldset class="scopes">
            <legend>Account da esportare</legend>
            @for (s of choices().scopes; track s.value) {
              <label class="check">
                <input
                  type="radio"
                  name="ex-scope"
                  [value]="s.value"
                  [checked]="scope() === s.value"
                  [attr.aria-describedby]="s.warning ? 'ex-warning-' + s.value : null"
                  (change)="scope.set(s.value)"
                />
                {{ s.label }}
              </label>
              @if (s.warning) {
                <p class="hint" [id]="'ex-warning-' + s.value">{{ s.warning }}</p>
              }
            }
          </fieldset>
        }
        @if (choices().reasons.length > 1) {
          <div class="field">
            <label for="ex-reason">Causale</label>
            <select id="ex-reason" (change)="reason.set($any($event.target).value)">
              @for (r of choices().reasons; track r.value) {
                <option [value]="r.value" [selected]="reason() === r.value">{{ r.label }}</option>
              }
            </select>
          </div>
        }
        <div class="field">
          <label for="ex-note">Nota (facoltativa)</label>
          <input
            id="ex-note"
            type="text"
            maxlength="500"
            autocomplete="off"
            [value]="note()"
            (input)="note.set($any($event.target).value)"
          />
        </div>
        @if (error()) {
          <p class="alert" role="alert">{{ error() }}</p>
        }
        <div class="actions">
          <span class="spacer"></span>
          <button class="btn btn-secondary" type="button" (click)="close(null)">Annulla</button>
          <button class="btn" type="submit" [disabled]="busy()">Esporta</button>
        </div>
      </form>
    </app-modal-dialog>
  `,
  styles: `
    .scopes {
      margin: 0 0 1rem;
      padding: 0;
      border: 0;
    }
    .scopes legend {
      padding: 0;
      font-weight: 600;
    }
    .scopes .hint {
      margin: 0 0 0 1.75rem;
    }
  `,
})
export class ExportDialogComponent {
  readonly choices = input.required<ExportChoices>();
  /** Outcome of the export, or null if cancelled. */
  readonly closed = output<ExportOutcome | null>();

  private readonly store = inject(InitiativeDetailStore);
  protected readonly scope = linkedSignal(() => this.choices().scopes[0].value);
  protected readonly reason = linkedSignal(() => this.choices().reasons[0].value);
  protected readonly note = signal('');
  protected readonly busy = signal(false);
  protected readonly error = signal('');

  protected close(outcome: ExportOutcome | null): void {
    if (!this.busy()) this.closed.emit(outcome);
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    if (this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    let outcome: ExportOutcome | null = null;
    try {
      outcome = await this.store.exportAccounts({
        scope: this.scope(),
        reason: this.reason(),
        note: this.note().trim(),
      });
    } catch (error) {
      this.error.set(operationError(error) ?? '');
    } finally {
      this.busy.set(false);
    }
    if (outcome) this.closed.emit(outcome);
  }
}

/** «Ristampa» (US-22): a reprint needs a written reason. */
@Component({
  selector: 'app-reprint-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ModalDialogComponent, RequiredNoteComponent],
  template: `
    <app-modal-dialog heading="Ristampa" (dismissed)="closed.emit(null)">
      <form (submit)="submit($event)" novalidate>
        <p>Alcuni tagliandi sono già stati stampati. La ristampa viene registrata con il motivo.</p>
        <app-required-note />
        <div class="field">
          <label for="rp-note">Motivo della ristampa</label>
          <input
            id="rp-note"
            aria-required="true"
            type="text"
            maxlength="500"
            autocomplete="off"
            [attr.aria-invalid]="invalid() ? 'true' : null"
            [attr.aria-describedby]="invalid() ? 'rp-note-error' : null"
            [value]="note()"
            (input)="note.set($any($event.target).value)"
          />
          @if (invalid()) {
            <span id="rp-note-error" class="error">Scrivi il motivo della ristampa.</span>
          }
        </div>
        <div class="actions">
          <span class="spacer"></span>
          <button class="btn btn-secondary" type="button" (click)="closed.emit(null)">
            Annulla
          </button>
          <button class="btn" type="submit">Ristampa</button>
        </div>
      </form>
    </app-modal-dialog>
  `,
})
export class ReprintDialogComponent {
  /** The reason, or null if cancelled. */
  readonly closed = output<string | null>();
  protected readonly note = signal('');
  protected readonly invalid = signal(false);

  protected submit(event: Event): void {
    event.preventDefault();
    const note = this.note().trim();
    this.invalid.set(note === '');
    if (note) this.closed.emit(note);
  }
}

/** «Revoca la credenziale» (US-24): reason required, then revoke with step-up. */
@Component({
  selector: 'app-revoke-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ModalDialogComponent, RequiredNoteComponent],
  template: `
    <app-modal-dialog heading="Revoca la credenziale" (dismissed)="close(false)">
      <form (submit)="submit($event)" novalidate>
        <p>
          Studente: <strong>{{ row().name }}</strong>. La credenziale non potrà più essere usata.
        </p>
        <app-required-note />
        <div class="field">
          <label for="rv-reason">Motivo della revoca</label>
          <input
            id="rv-reason"
            aria-required="true"
            type="text"
            maxlength="500"
            autocomplete="off"
            [attr.aria-invalid]="invalid() ? 'true' : null"
            [attr.aria-describedby]="invalid() ? 'rv-reason-error' : null"
            [value]="reason()"
            (input)="reason.set($any($event.target).value)"
          />
          @if (invalid()) {
            <span id="rv-reason-error" class="error">Scrivi il motivo della revoca.</span>
          }
        </div>
        @if (error()) {
          <p class="alert" role="alert">{{ error() }}</p>
        }
        <div class="actions">
          <span class="spacer"></span>
          <button class="btn btn-secondary" type="button" (click)="close(false)">Annulla</button>
          <button class="btn btn-danger" type="submit" [disabled]="busy()">Revoca</button>
        </div>
      </form>
    </app-modal-dialog>
  `,
})
export class RevokeDialogComponent {
  readonly row = input.required<CredentialRow>();
  /** True if the credential was revoked. */
  readonly closed = output<boolean>();

  private readonly store = inject(InitiativeDetailStore);
  protected readonly reason = signal('');
  protected readonly invalid = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal('');

  protected close(done: boolean): void {
    if (!this.busy()) this.closed.emit(done);
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    const reason = this.reason().trim();
    this.invalid.set(reason === '');
    if (!reason || this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    let done = false;
    try {
      await this.store.revoke(this.row(), reason);
      done = true;
    } catch (error) {
      this.error.set(operationError(error) ?? '');
    } finally {
      this.busy.set(false);
    }
    if (done) this.closed.emit(true);
  }
}

/**
 * «Nuova password» (US-23): shows the new password once. The parent drops
 * the password when the dialog closes.
 */
@Component({
  selector: 'app-new-password-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ModalDialogComponent, MarkedTextComponent],
  template: `
    <app-modal-dialog heading="Nuova password" (dismissed)="closed.emit()">
      <p>
        Studente: <strong>{{ studentName() }}</strong>
      </p>
      <p class="pw">
        <app-marked-text [text]="password()" [grouped]="true" label="Password iniziale" />
      </p>
      <p class="notice">Aggiorna la password anche sulla piattaforma IA.</p>
      <div class="actions">
        <span class="spacer"></span>
        <button class="btn" type="button" (click)="closed.emit()">Chiudi</button>
      </div>
    </app-modal-dialog>
  `,
  styles: `
    .pw {
      font-size: 1.5rem;
      letter-spacing: 0.05em;
    }
  `,
})
export class NewPasswordDialogComponent {
  readonly studentName = input.required<string>();
  readonly password = input.required<string>();
  readonly closed = output<void>();
}
