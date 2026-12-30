import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { RouterLink } from '@angular/router';
import { ClosingInitiative } from '../../../core/api';
import { itDate } from '../../../shared/date-time';
import { CLOSING_OPTIONS } from './closing-actions';
import { ClosingChoice } from './year-closing.store';

/** Limit of the API, after trim. */
const REASON_MAX = 500;

/** True when the choice can be sent. */
export function isComplete(choice: ClosingChoice): boolean {
  return choice.action !== null && choice.reason.trim() !== '';
}

/** What to do with an initiative that expires after the end of the year, and why. */
@Component({
  selector: 'app-decision-group',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RouterLink],
  template: `
    <fieldset [attr.aria-describedby]="actionMissing() ? id() + '-error' : null">
      <legend>{{ initiative().name }}</legend>
      <p class="hint">
        Scade il {{ date(initiative().expires_on) }} · Credenziali: {{ initiative().credentials }}
      </p>
      @if (actionMissing()) {
        <p class="error" [id]="id() + '-error'">Scegli che cosa fare con questa iniziativa.</p>
      }
      @for (option of options; track option.action) {
        <div class="option" [class.selected]="choice().action === option.action">
          <label class="check">
            <input
              type="radio"
              [name]="id() + '-action'"
              [value]="option.action"
              [checked]="choice().action === option.action"
              [disabled]="!!obstacle() && option.action !== 'close'"
              [attr.aria-invalid]="actionMissing() ? 'true' : null"
              [attr.aria-describedby]="describedBy(option.action)"
              (change)="changed.emit({ action: option.action })"
            />
            {{ option.label }}
          </label>
          <div [id]="id() + '-' + option.action">
            <p>{{ option.description }}</p>
            @if (option.warning) {
              <p class="notice">{{ option.warning }}</p>
            }
          </div>
        </div>
      }
      @if (obstacle()) {
        <p [id]="id() + '-obstacle'">
          {{ obstacle() }} <a routerLink="/anno">Vai ad «Anno scolastico»</a>
        </p>
      }
      <div class="field">
        <label [for]="id() + '-reason'">Motivazione</label>
        <textarea
          rows="2"
          aria-required="true"
          [id]="id() + '-reason'"
          [attr.maxlength]="reasonMax"
          [attr.aria-invalid]="reasonMissing() ? 'true' : null"
          [attr.aria-describedby]="reasonMissing() ? id() + '-reason-error' : null"
          [value]="choice().reason"
          (input)="changed.emit({ reason: $any($event.target).value })"
        ></textarea>
        @if (reasonMissing()) {
          <span class="error" [id]="id() + '-reason-error'">Scrivi la motivazione.</span>
        }
      </div>
    </fieldset>
  `,
  styles: `
    fieldset {
      min-width: 0;
      margin: 0 0 1.25rem;
      padding: 0.5rem 1.25rem 0.25rem;
      border: 1px solid var(--line);
      border-radius: var(--radius);
    }
    legend {
      padding: 0 0.4rem;
      font-weight: 700;
    }
    .hint {
      margin: 0 0 0.75rem;
      font-size: 0.875rem;
      color: var(--ink-soft);
    }
    .error {
      font-size: 0.875rem;
      font-weight: 600;
      color: var(--danger);
    }
    .option {
      margin-bottom: 0.75rem;
      padding: 0.5rem 1rem 0.75rem;
      border: 1px solid var(--line);
      border-radius: var(--radius);
    }
    .option.selected {
      border-color: var(--accent);
      background: var(--accent-soft);
    }
    .option p {
      margin: 0 0 0 2rem;
    }
    .option .notice {
      margin-top: 0.5rem;
    }
  `,
})
export class DecisionGroupComponent {
  readonly initiative = input.required<ClosingInitiative>();
  readonly choice = input.required<ClosingChoice>();
  /** Why the renewals are not available, or empty. */
  readonly obstacle = input('');
  /** The step was submitted: shows what is missing. */
  readonly submitted = input(false);
  readonly changed = output<Partial<ClosingChoice>>();

  protected readonly options = CLOSING_OPTIONS;
  protected readonly reasonMax = REASON_MAX;
  protected readonly date = itDate;
  protected readonly id = computed(() => `cd-${this.initiative().id}`);
  protected readonly actionMissing = computed(
    () => this.submitted() && this.choice().action === null,
  );
  protected readonly reasonMissing = computed(
    () => this.submitted() && this.choice().reason.trim() === '',
  );

  protected describedBy(action: string): string {
    const description = `${this.id()}-${action}`;
    return this.obstacle() && action !== 'close'
      ? `${description} ${this.id()}-obstacle`
      : description;
  }
}
