import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { passwordGroups } from '../../../core/crypto';
import { markDigits } from './delivery-layout';

/**
 * A pseudonym or a password in monospace with the digits in bold (spec
 * fetta-2 §5.7), optionally split into groups of 4 separated by spaces.
 * The host carries the accessible name given by `label`.
 */
@Component({
  selector: 'app-marked-text',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[attr.aria-label]': 'label()', class: 'marked' },
  template: `
    @for (group of groups(); track $index) {
      @if (!$first) {
        {{ ' ' }}
      }
      @for (run of group; track $index) {
        @if (run.digit) {
          <b>{{ run.text }}</b>
        } @else {
          <span>{{ run.text }}</span>
        }
      }
    }
  `,
  styles: `
    :host {
      font-family: var(--mono);
      font-weight: 400;
      overflow-wrap: anywhere;
    }
    span {
      font-size: var(--font-size);
    }
    b {
      font-weight: 700;
      font-size: var(--font-size);
    }
  `,
})
export class MarkedTextComponent {
  /** Text to show. */
  readonly text = input.required<string>();
  /** Accessible name of the element. */
  readonly label = input.required<string>();
  /** Show the text in groups of 4 (passwords). */
  readonly grouped = input(false);

  protected readonly groups = computed(() =>
    (this.grouped() ? passwordGroups(this.text()) : [this.text()]).map(markDigits),
  );
}
