import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/**
 * A code to read aloud or copy by hand (activation code, key fingerprint):
 * large monospaced text whose accessible name is `label`.
 */
@Component({
  selector: 'app-code-text',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { role: 'group', '[attr.aria-label]': 'label()' },
  template: `{{ text() }}`,
  styles: `
    :host {
      display: block;
      width: fit-content;
      max-width: 100%;
      margin: 0.75rem 0;
      padding: 0.6rem 0.9rem;
      font-family: var(--mono);
      font-size: 1.2rem;
      letter-spacing: 0.05em;
      background: var(--sand);
      border: 1px solid var(--line);
      border-radius: 6px;
    }
  `,
})
export class CodeTextComponent {
  readonly text = input.required<string>();
  /** Accessible name of the element. */
  readonly label = input.required<string>();
}
