import { ChangeDetectionStrategy, Component, computed, input, model } from '@angular/core';
import { LookupReason } from '../../core/api';

const REASONS: { value: LookupReason; label: string }[] = [
  { value: 'teaching_support', label: 'Supporto didattico' },
  { value: 'security', label: 'Sicurezza' },
  { value: 'audit', label: 'Verifica (audit)' },
];

/** «Causale» (required) and «Nota (facoltativa)» of every lookup. */
@Component({
  selector: 'app-lookup-reason-fields',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="field">
      <label for="lk-reason">Causale</label>
      <select
        id="lk-reason"
        aria-required="true"
        [attr.aria-invalid]="missing() ? 'true' : null"
        [attr.aria-describedby]="missing() ? 'lk-reason-error' : null"
        (change)="reason.set($any($event.target).value)"
      >
        <option value="" [selected]="reason() === ''">Scegli…</option>
        @for (r of reasons; track r.value) {
          <option [value]="r.value" [selected]="reason() === r.value">{{ r.label }}</option>
        }
      </select>
      @if (missing()) {
        <span id="lk-reason-error" class="error">Scegli una causale</span>
      }
    </div>
    <div class="field">
      <label for="lk-note">Nota (facoltativa)</label>
      <input
        id="lk-note"
        type="text"
        maxlength="500"
        autocomplete="off"
        [value]="note()"
        (input)="note.set($any($event.target).value)"
      />
    </div>
  `,
})
export class LookupReasonFieldsComponent {
  readonly reason = model<LookupReason | ''>('');
  readonly note = model('');
  /** The form has been submitted: a missing reason is an error. */
  readonly submitted = input(false);

  protected readonly reasons = REASONS;
  protected readonly missing = computed(() => this.submitted() && this.reason() === '');
}
