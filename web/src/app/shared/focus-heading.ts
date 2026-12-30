import { afterNextRender, Injector } from '@angular/core';

/**
 * After the next render, moves the focus to the `h1` (or the first
 * `selector`) inside `host`: tells screen-reader and keyboard users that a page
 * has changed step.
 */
export function focusHeading(host: HTMLElement, injector: Injector, selector = 'h1'): void {
  afterNextRender(
    () => {
      const heading = host.querySelector<HTMLElement>(selector);
      if (!heading) return;
      heading.tabIndex = -1;
      heading.focus();
    },
    { injector },
  );
}
