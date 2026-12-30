import { afterNextRender, DestroyRef, Directive, ElementRef, inject } from '@angular/core';

/**
 * Container of a table whose column names stay visible (docs/13-stile.md). A
 * box that scrolls sideways would keep them from following the page, so it only
 * scrolls when the table does not fit: `fits` says that it does.
 */
@Directive({ selector: '.table-wrap' })
export class TableWrapDirective {
  constructor() {
    const host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
    const destroyRef = inject(DestroyRef);
    afterNextRender(() => {
      const table = host.querySelector('table');
      if (!table || typeof ResizeObserver === 'undefined') return;
      const observer = new ResizeObserver(() =>
        host.classList.toggle('fits', table.offsetWidth <= host.clientWidth),
      );
      observer.observe(host);
      observer.observe(table);
      destroyRef.onDestroy(() => observer.disconnect());
    });
  }
}
