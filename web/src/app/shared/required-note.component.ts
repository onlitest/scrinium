import { ChangeDetectionStrategy, Component } from '@angular/core';

/**
 * Explains the asterisk, at the head of a form. The asterisk itself comes from
 * the global stylesheet, beside every field with `aria-required="true"`.
 */
@Component({
  selector: 'app-required-note',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `<p class="hint">
    I campi con l'asterisco (<span class="mark">*</span>) sono obbligatori.
  </p>`,
  styles: `
    .hint {
      margin: 0 0 1rem;
      font-size: 0.875rem;
      color: var(--ink-soft);
    }
    .mark {
      color: var(--danger);
      font-weight: 600;
    }
  `,
})
export class RequiredNoteComponent {}
