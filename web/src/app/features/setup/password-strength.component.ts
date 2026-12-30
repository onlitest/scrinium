import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { PasswordStrength, passwordStrength } from '../../core/crypto';
import { missingText } from './password-rules';

const LABELS: Record<Exclude<PasswordStrength, 'incomplete'>, string> = {
  too_short: 'Troppo corta',
  fair: 'Accettabile',
  strong: 'Robusta',
};

/** Strength indicator of a password (text plus a three-segment bar). */
@Component({
  selector: 'app-password-strength',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (password()) {
      <p class="strength" [attr.data-level]="level()" aria-live="polite">
        <span class="bar" aria-hidden="true"><span></span><span></span><span></span></span>
        Robustezza: <strong>{{ label() }}</strong>
      </p>
    }
  `,
  styles: `
    .strength {
      display: flex;
      align-items: center;
      gap: 0.5rem;
      margin: 0.25rem 0 0;
      font-size: 0.875rem;
    }
    .bar {
      display: inline-flex;
      gap: 3px;
    }
    .bar span {
      width: 1.6rem;
      height: 0.4rem;
      border-radius: 2px;
      background: var(--line);
    }
    [data-level='too_short'] .bar span:nth-child(1),
    [data-level='incomplete'] .bar span:nth-child(1) {
      background: var(--danger);
    }
    [data-level='fair'] .bar span:nth-child(-n + 2) {
      background: var(--warning-ink);
    }
    [data-level='strong'] .bar span {
      background: var(--success);
    }
  `,
})
export class PasswordStrengthComponent {
  /** The password being typed. */
  readonly password = input.required<string>();

  protected readonly level = computed(() => passwordStrength(this.password()));
  protected readonly label = computed(() => {
    const level = this.level();
    if (level !== 'incomplete') return LABELS[level];
    const missing = missingText(this.password());
    return missing[0].toUpperCase() + missing.slice(1);
  });
}
