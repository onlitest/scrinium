import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  inject,
  input,
  signal,
  viewChild,
} from '@angular/core';

let nextId = 0;

/**
 * A button with a related, less frequent action behind an arrow. Project the
 * main `.btn` with the attribute `main`; the rest of the content
 * goes in the panel. The panel closes after a choice, with Escape, and with a
 * click or the focus elsewhere.
 */
@Component({
  selector: 'app-split-button',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    '(document:click)': 'onDocumentClick($event)',
    '(focusout)': 'onFocusOut($event)',
    '(keydown.escape)': 'onEscape()',
  },
  template: `
    <ng-content select="[main]" />
    <button
      #toggle
      class="btn toggle"
      [class.btn-secondary]="!primary()"
      [class.primary]="primary()"
      type="button"
      [disabled]="disabled()"
      [attr.aria-label]="label()"
      [attr.aria-expanded]="open()"
      [attr.aria-controls]="panelId"
      (click)="open.set(!open())"
    >
      <svg width="12" height="8" viewBox="0 0 12 8" aria-hidden="true">
        <path d="M1 1l5 5 5-5" fill="none" stroke="currentColor" stroke-width="2" />
      </svg>
    </button>
    <!-- Hidden, not removed: a download link must survive its own click. -->
    <div
      class="panel"
      [class.end]="alignEnd()"
      [id]="panelId"
      [hidden]="!open()"
      (click)="open.set(false)"
    >
      <ng-content />
    </div>
  `,
  styles: `
    :host {
      position: relative;
      display: inline-flex;
    }
    :host ::ng-deep > [main] {
      border-start-end-radius: 0;
      border-end-end-radius: 0;
    }
    .toggle {
      margin-inline-start: -1px;
      padding: 0;
      border-start-start-radius: 0;
      border-end-start-radius: 0;
    }
    .panel {
      position: absolute;
      z-index: 10;
      top: calc(100% + 0.25rem);
      left: 0;
      min-width: 100%;
      border: 1px solid var(--control);
      border-radius: var(--radius);
      background: var(--surface);
      white-space: nowrap;
    }
    .toggle.primary {
      margin-inline-start: 1px;
    }
    .panel.end {
      right: 0;
      left: auto;
    }
    .panel[hidden] {
      display: none;
    }
  `,
})
export class SplitButtonComponent {
  /** Accessible name of the arrow, e.g. «Altre opzioni per l'importazione». */
  readonly label = input.required<string>();

  /** The main button is the primary one of the page. */
  readonly primary = input(false);
  readonly disabled = input(false);
  /** Aligns the panel with the right edge, for a button on the right of the page. */
  readonly alignEnd = input(false);

  protected readonly open = signal(false);
  protected readonly panelId = `split-button-${nextId++}`;
  private readonly toggle = viewChild.required<ElementRef<HTMLButtonElement>>('toggle');
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);

  protected onDocumentClick(event: Event): void {
    if (!this.contains(event.target)) this.open.set(false);
  }

  /** WebKit gives no `relatedTarget` when a click does not move the focus. */
  protected onFocusOut(event: FocusEvent): void {
    if (event.relatedTarget && !this.contains(event.relatedTarget)) this.open.set(false);
  }

  protected onEscape(): void {
    if (!this.open()) return;
    this.open.set(false);
    this.toggle().nativeElement.focus();
  }

  private contains(target: EventTarget | null): boolean {
    return target instanceof Node && this.host.nativeElement.contains(target);
  }
}
