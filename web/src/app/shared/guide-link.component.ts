import {
  booleanAttribute,
  ChangeDetectionStrategy,
  Component,
  computed,
  input,
} from '@angular/core';
import { GuideName, GUIDES, guideUrl } from '../core/links';
import { ExternalLinkDirective } from './external-link.directive';

/** Circled question mark, beside the heading of a page, that opens a guide of the site (US-41). */
@Component({
  selector: 'app-guide-link',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ExternalLinkDirective],
  host: { class: 'no-print' },
  template: `
    <a appExternalLink [href]="url()" [attr.aria-label]="name()" [title]="name()">
      <span class="mark" aria-hidden="true">?</span>
      @if (showTitle()) {
        <span class="title">{{ title() }}</span>
      }
    </a>
  `,
  styles: `
    a {
      position: relative;
      display: inline-flex;
      align-items: baseline;
      gap: 0.375rem;
      text-decoration: none;
    }
    /* The area to press is as large as a button; the mark stays small. */
    a::after {
      content: '';
      position: absolute;
      inset: 50% auto auto 50%;
      width: max(100%, var(--touch));
      height: var(--touch);
      transform: translate(-50%, -50%);
    }
    .mark {
      display: inline-block;
      box-sizing: border-box;
      width: 1.5rem;
      height: 1.5rem;
      border: 2px solid currentColor;
      border-radius: 50%;
      font-size: 1rem;
      font-weight: 700;
      line-height: 1.25rem;
      text-align: center;
    }
    .title {
      text-decoration: underline;
    }
    a:hover .mark {
      color: var(--on-accent);
      background: var(--accent);
      border-color: var(--accent);
    }
  `,
})
export class GuideLinkComponent {
  readonly guide = input.required<GuideName>();
  /** Shows the title too, where a page has more than one guide. */
  readonly showTitle = input(false, { transform: booleanAttribute });
  protected readonly url = computed(() => guideUrl(this.guide()));
  protected readonly title = computed(() => GUIDES[this.guide()]);
  protected readonly name = computed(() => `Guida: ${this.title()}`);
}
