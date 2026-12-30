import {
  afterNextRender,
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  input,
  OnDestroy,
  output,
  viewChild,
} from '@angular/core';
import { currentOpener, rememberOpener, restoreFocus } from './dialog-focus';

let nextId = 0;

/**
 * Modal dialog on top of the native `<dialog>` element (focus trap, Escape,
 * inert background for free). Render it with `@if` and remove it on
 * `closed`: it opens itself when created. Its accessible name is `heading`.
 * Once removed it gives the focus back (see `dialog-focus.ts`).
 */
@Component({
  selector: 'app-modal-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <dialog #dialog [attr.aria-labelledby]="headingId" (cancel)="onCancel($event)">
      <h2 [id]="headingId">{{ heading() }}</h2>
      <ng-content />
    </dialog>
  `,
  styles: `
    dialog {
      width: min(36rem, calc(100vw - 2rem));
      max-height: calc(100vh - 2rem);
      border: 1px solid var(--line);
      border-radius: var(--radius);
      padding: 1.5rem;
      color: var(--ink);
      background: var(--surface);
    }
    /* Focused itself while it has no control yet: not interactive, no ring. */
    dialog:focus {
      outline: none;
    }
    dialog::backdrop {
      background: rgb(15 22 32 / 55%);
    }
    h2 {
      margin: 0 0 1rem;
      font-size: 1.375rem;
    }
  `,
})
export class ModalDialogComponent implements OnDestroy {
  /** Title of the dialog, also its accessible name. */
  readonly heading = input.required<string>();
  /** Emitted when the user dismisses the dialog with Escape. */
  readonly dismissed = output<void>();

  protected readonly headingId = `modal-title-${++nextId}`;
  private readonly dialog = viewChild.required<ElementRef<HTMLDialogElement>>('dialog');

  constructor() {
    const opener = currentOpener();
    afterNextRender(() => {
      const el = this.dialog().nativeElement;
      rememberOpener(el, opener);
      if (!el.open) el.showModal();
    });
  }

  protected onCancel(event: Event): void {
    event.preventDefault();
    this.dismissed.emit();
  }

  ngOnDestroy(): void {
    const el = this.dialog().nativeElement;
    if (el.open) el.close();
    restoreFocus(el);
  }
}
