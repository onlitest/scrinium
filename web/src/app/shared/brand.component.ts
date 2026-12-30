import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

const FILES = {
  /** Side bar and pages without the side bar. */
  horizontal: { file: 'lockup-horizontal', alt: 'Scrinium' },
  /** Start screens only, never the working pages (docs/13-stile.md). */
  endorsed: { file: 'lockup-endorsed', alt: 'Scrinium, un progetto Onlitest' },
  /** The mark alone, where the name is already written. */
  mark: { file: 'mark-small', alt: '' },
} as const;

/** The logo of Scrinium, in the version for the light or the dark theme. */
@Component({
  selector: 'app-brand',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[attr.data-kind]': 'kind()' },
  template: `
    <picture>
      <source
        media="screen and (prefers-color-scheme: dark)"
        [attr.srcset]="'/brand/' + logo().file + '-negative.svg'"
      />
      <img [src]="'/brand/' + logo().file + '.svg'" [alt]="logo().alt" />
    </picture>
  `,
  styles: `
    :host {
      display: block;
    }
    img {
      display: block;
      width: 11rem;
      height: auto;
    }
    :host([data-kind='endorsed']) img {
      width: 13rem;
    }
    :host([data-kind='mark']) img {
      width: 2.25rem;
    }
  `,
})
export class BrandComponent {
  readonly kind = input<keyof typeof FILES>('horizontal');
  protected readonly logo = computed(() => FILES[this.kind()]);
}
