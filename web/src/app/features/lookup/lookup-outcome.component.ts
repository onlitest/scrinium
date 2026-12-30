import { ChangeDetectionStrategy, Component, inject, output } from '@angular/core';
import { LookupResultComponent } from './lookup-result.component';
import { LookupStore } from './lookup.store';

/** Progress and outcome of the last lookup of the page's {@link LookupStore}. */
@Component({
  selector: 'app-lookup-outcome',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [LookupResultComponent],
  template: `
    <div role="status">
      @if (store.busy()) {
        <p>Ricerca in corso…</p>
      } @else if (store.failure()?.kind === 'not_found') {
        <p>Nessuna corrispondenza nelle iniziative a cui sei abilitato.</p>
      }
    </div>
    @if (store.failure(); as f) {
      @if (f.kind === 'error') {
        <p class="alert" role="alert">{{ f.message }}</p>
      }
    }
    @if (store.result(); as r) {
      <app-lookup-result [found]="r" [secondsLeft]="store.secondsLeft()" (dismissed)="hide()" />
    }
  `,
})
export class LookupOutcomeComponent {
  protected readonly store = inject(LookupStore);
  /** The user hid the result: its focused button is gone, the page moves the focus. */
  readonly dismissed = output<void>();

  protected hide(): void {
    this.store.clear();
    this.dismissed.emit();
  }
}
