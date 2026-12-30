import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  inject,
  input,
  output,
} from '@angular/core';

export interface Tab<Id extends string = string> {
  id: Id;
  label: string;
}

/**
 * Row of tabs (ARIA tabs pattern: arrows, Home and End move and select). The
 * page renders the panels: `role="tabpanel"`, id `panel-<id>`,
 * `aria-labelledby="tab-<id>"`, hidden unless selected.
 */
@Component({
  selector: 'app-tabs',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div role="tablist" [attr.aria-label]="label()" (keydown)="onKeydown($event)">
      @for (tab of tabs(); track tab.id) {
        <button
          role="tab"
          type="button"
          [id]="'tab-' + tab.id"
          [attr.aria-controls]="'panel-' + tab.id"
          [attr.aria-selected]="tab.id === selected()"
          [tabindex]="tab.id === selected() ? 0 : -1"
          (click)="selectedChange.emit(tab.id)"
        >
          {{ tab.label }}
        </button>
      }
    </div>
  `,
  styles: `
    [role='tablist'] {
      display: flex;
      flex-wrap: wrap;
      gap: 0.25rem;
      border-bottom: 1px solid var(--line);
    }
    button {
      min-height: var(--touch);
      margin-bottom: -1px;
      padding: 0 1.25rem;
      border: 1px solid transparent;
      border-radius: var(--radius) var(--radius) 0 0;
      font: inherit;
      color: var(--ink);
      background: none;
      cursor: pointer;
    }
    button:hover {
      background: var(--sand);
    }
    button[aria-selected='true'] {
      border-color: var(--line);
      font-weight: 600;
      background: var(--selected);
    }
  `,
})
export class TabsComponent {
  readonly tabs = input.required<readonly Tab[]>();
  readonly selected = input.required<string>();
  /** Accessible name of the row. */
  readonly label = input.required<string>();
  /** Id of the tab chosen by the user. */
  readonly selectedChange = output<string>();

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);

  protected onKeydown(event: KeyboardEvent): void {
    const tabs = this.tabs();
    const current = tabs.findIndex((tab) => tab.id === this.selected());
    const target: Record<string, number> = {
      ArrowRight: (current + 1) % tabs.length,
      ArrowLeft: (current - 1 + tabs.length) % tabs.length,
      Home: 0,
      End: tabs.length - 1,
    };
    const next = target[event.key];
    if (next === undefined) return;
    event.preventDefault();
    this.selectedChange.emit(tabs[next].id);
    this.host.nativeElement.querySelectorAll<HTMLElement>('[role=tab]')[next].focus();
  }
}
