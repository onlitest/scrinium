import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  inject,
  output,
  signal,
} from '@angular/core';
import { RequiredNoteComponent } from '../../../shared/required-note.component';
import { DecisionGroupComponent, isComplete } from './decision-group.component';
import { SkippedHoldersComponent } from './skipped-holders.component';
import { YearClosingStore } from './year-closing.store';

/** Step 2 «Iniziative oltre la fine dell'anno»: a decision and a reason for each one. */
@Component({
  selector: 'app-decisions-step',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [DecisionGroupComponent, RequiredNoteComponent, SkippedHoldersComponent],
  template: `
    <h2>Iniziative oltre la fine dell'anno</h2>
    @if (store.error()) {
      <p class="alert" role="alert">{{ store.error() }}</p>
    }
    <form (submit)="submit($event)" novalidate>
      <app-required-note />
      @for (d of store.decisions(); track d.initiative.id) {
        <app-decision-group
          [initiative]="d.initiative"
          [choice]="d"
          [obstacle]="store.renewalObstacle(d.initiative.id)"
          [submitted]="submitted()"
          (changed)="store.choose(d.initiative.id, $event)"
        />
      }
      <app-skipped-holders [holders]="store.skipped()" />
      <div class="actions">
        <button class="btn btn-secondary" type="button" (click)="store.back()">Indietro</button>
        <span class="spacer"></span>
        <button class="btn btn-secondary" type="button" (click)="cancelled.emit()">Annulla</button>
        <button class="btn" type="submit">Avanti</button>
      </div>
    </form>
  `,
})
export class DecisionsStepComponent {
  readonly cancelled = output<void>();
  protected readonly store = inject(YearClosingStore);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  protected readonly submitted = signal(false);

  protected submit(event: Event): void {
    event.preventDefault();
    this.submitted.set(true);
    if (this.store.decisions().every(isComplete)) {
      this.store.next();
      return;
    }
    // After the next render, when the fields are marked.
    setTimeout(() =>
      this.host.nativeElement.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus(),
    );
  }
}
