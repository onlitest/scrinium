import { HttpErrorResponse } from '@angular/common/http';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  OnInit,
  output,
  signal,
} from '@angular/core';
import { ApiErrorBody, Grant, User } from '../../../core/api';
import { KeyCheck, RecipientKeysService } from '../../../core/access/recipient-keys.service';
import { ModalDialogComponent } from '../../../shared/modal-dialog.component';
import { accessError } from '../../teachers/access-errors';
import { KeyCheckComponent } from '../../teachers/key-check.component';
import { fullName } from '../../teachers/teacher-labels';
import { todayRome } from '../initiative-labels';
import { GrantPeriodErrors, validateGrantPeriod } from './grant-period';
import { GrantsStore } from './grants.store';
import { RequiredNoteComponent } from '../../../shared/required-note.component';

/**
 * «Abilita un docente» (new grant) or «Modifica periodo» (`grant` given)
 * (US-07). The fingerprint comparison appears only when the attestation of
 * the user's key is missing or wrong.
 */
@Component({
  selector: 'app-grant-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RequiredNoteComponent, ModalDialogComponent, KeyCheckComponent],
  template: `
    <app-modal-dialog
      [heading]="grant() ? 'Modifica periodo' : 'Abilita un docente'"
      (dismissed)="cancel()"
    >
      @if (!grant() && store.candidates().length === 0) {
        <p>Nessun docente disponibile: consegna prima le chiavi dalla pagina Utenti.</p>
        <div class="actions">
          <span class="spacer"></span>
          <button class="btn btn-secondary" type="button" (click)="cancel()">Annulla</button>
        </div>
      } @else {
        <form (submit)="submit($event)" novalidate>
          <app-required-note />
          @if (grant(); as g) {
            <p>
              <strong>{{ name(g) }}</strong>
            </p>
          } @else {
            <div class="field">
              <label for="gr-user">Docente</label>
              <select
                id="gr-user"
                aria-required="true"
                [attr.aria-invalid]="userMissing() ? 'true' : null"
                [attr.aria-describedby]="userMissing() ? 'gr-user-error' : null"
                (change)="userId.set($any($event.target).value)"
              >
                <option value="" [selected]="userId() === ''">Scegli…</option>
                @for (u of store.candidates(); track u.id) {
                  <option [value]="u.id" [selected]="userId() === u.id">{{ name(u) }}</option>
                }
              </select>
              @if (userMissing()) {
                <span id="gr-user-error" class="error">Scegli un docente.</span>
              }
            </div>
          }
          <div class="field">
            <label for="gr-from">Dal</label>
            <input
              id="gr-from"
              aria-required="true"
              type="date"
              [attr.aria-invalid]="errors().startsOn ? 'true' : null"
              [attr.aria-describedby]="errors().startsOn ? 'gr-from-error' : null"
              [value]="startsOn()"
              (input)="startsOn.set($any($event.target).value)"
            />
            @if (errors().startsOn; as e) {
              <span id="gr-from-error" class="error">{{ e }}</span>
            }
          </div>
          <div class="field">
            <label for="gr-to">Al</label>
            <input
              id="gr-to"
              aria-required="true"
              type="date"
              [attr.aria-invalid]="errors().endsOn ? 'true' : null"
              [attr.aria-describedby]="errors().endsOn ? 'gr-to-error' : null"
              [value]="endsOn()"
              (input)="endsOn.set($any($event.target).value)"
            />
            @if (errors().endsOn; as e) {
              <span id="gr-to-error" class="error">{{ e }}</span>
            }
          </div>
          @if (user(); as u) {
            <app-key-check [user]="u" [submitted]="submitted()" [(accepted)]="accepted" />
          }
          @if (error()) {
            <p class="alert" role="alert">{{ error() }}</p>
          }
          <div class="actions">
            <span class="spacer"></span>
            <button class="btn btn-secondary" type="button" (click)="cancel()">Annulla</button>
            <button class="btn" type="submit" [disabled]="busy()">
              {{ grant() ? 'Salva' : 'Abilita' }}
            </button>
          </div>
        </form>
      }
    </app-modal-dialog>
  `,
})
export class GrantDialogComponent implements OnInit {
  /** The grant to change, or null for a new one. */
  readonly grant = input<Grant | null>(null);
  /** Expiry of the initiative, the last possible day (ISO date). */
  readonly expiresOn = input.required<string>();
  /** True if the grant was saved. */
  readonly closed = output<boolean>();

  protected readonly store = inject(GrantsStore);
  private readonly keys = inject(RecipientKeysService);
  protected readonly name = fullName;

  protected readonly userId = signal('');
  protected readonly startsOn = signal('');
  protected readonly endsOn = signal('');
  protected readonly accepted = signal(false);
  protected readonly submitted = signal(false);
  protected readonly errors = signal<GrantPeriodErrors>({});
  protected readonly busy = signal(false);
  protected readonly error = signal('');

  protected readonly user = computed<User | null>(() => this.store.user(this.userId()));
  protected readonly userMissing = computed(() => this.submitted() && this.userId() === '');

  ngOnInit(): void {
    const grant = this.grant();
    this.userId.set(grant?.user_id ?? '');
    this.startsOn.set(grant?.starts_on ?? todayRome());
    this.endsOn.set(grant?.ends_on ?? this.expiresOn());
  }

  protected cancel(): void {
    if (!this.busy()) this.closed.emit(false);
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    if (this.busy()) return;
    this.submitted.set(true);
    this.error.set('');
    const period = { startsOn: this.startsOn(), endsOn: this.endsOn() };
    this.errors.set(
      validateGrantPeriod(period, {
        today: todayRome(),
        expiresOn: this.expiresOn(),
        storedStart: this.grant()?.starts_on,
      }),
    );
    const user = this.user();
    if (this.userId() && !user) {
      this.error.set("L'account non esiste più: ricarica la pagina.");
      return;
    }
    if (!user || !this.accepted() || Object.keys(this.errors()).length > 0) return;
    this.busy.set(true);
    try {
      const check: KeyCheck = await this.keys.check(user);
      await this.store.put(user, period, check !== 'verified');
      this.closed.emit(true);
    } catch (error) {
      this.showError(error);
    } finally {
      this.busy.set(false);
    }
  }

  /** Field errors of the server next to their field, the others below the form. */
  private showError(error: unknown): void {
    const fields =
      error instanceof HttpErrorResponse && error.status === 400
        ? ((error.error as Partial<ApiErrorBody> | null)?.error?.fields ?? {})
        : {};
    const errors: GrantPeriodErrors = {};
    if (fields['starts_on']) errors.startsOn = 'La data di inizio non è valida.';
    if (fields['ends_on']) errors.endsOn = 'La data di fine non è valida.';
    this.errors.set(errors);
    if (Object.keys(errors).length === 0) this.error.set(accessError(error) ?? '');
  }
}
