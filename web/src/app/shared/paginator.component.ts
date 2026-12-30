import { ChangeDetectionStrategy, Component, ElementRef, inject, input } from '@angular/core';
import { PAGE_SIZE, Pager } from './pager';

/**
 * «Precedente» and «Successiva» of a list. Place it right after the table: a
 * page change brings the start of the table back into view. Shows nothing when
 * the list fits in one page.
 */
@Component({
  selector: 'app-paginator',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (pager().total() > pageSize) {
      <nav [attr.aria-label]="label()">
        <button
          class="btn btn-secondary"
          type="button"
          [disabled]="pager().page() === 1"
          (click)="go(-1)"
        >
          Precedente
        </button>
        <span aria-live="polite"
          >{{ pager().from() }}–{{ pager().to() }} di {{ pager().total() }} · Pagina
          {{ pager().page() }} di {{ pager().pageCount() }}</span
        >
        <button
          class="btn btn-secondary"
          type="button"
          [disabled]="pager().page() === pager().pageCount()"
          (click)="go(1)"
        >
          Successiva
        </button>
      </nav>
    }
  `,
  styles: `
    nav {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      justify-content: center;
      gap: 0.5rem 1rem;
      margin-top: 1rem;
      font-variant-numeric: tabular-nums;
    }
  `,
})
export class PaginatorComponent {
  readonly pager = input.required<Pager<unknown>>();
  /** Accessible name, e.g. «Pagine degli studenti». */
  readonly label = input.required<string>();

  protected readonly pageSize = PAGE_SIZE;
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);

  protected go(step: number): void {
    this.pager().goTo(this.pager().page() + step);
    this.host.nativeElement.previousElementSibling?.scrollIntoView({ block: 'start' });
  }
}
