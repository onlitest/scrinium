import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  inject,
  Injector,
  OnInit,
} from '@angular/core';
import { reloadOnYearChange } from '../../core/years/reload-on-year-change';
import { focusHeading } from '../../shared/focus-heading';
import { LookupFormComponent } from './lookup-form.component';
import { LookupOutcomeComponent } from './lookup-outcome.component';
import { LookupStore } from './lookup.store';
import { GuideLinkComponent } from '../../shared/guide-link.component';

/** `/ricerca`: from a pseudonym to the student, with a reason (US-26). */
@Component({
  selector: 'app-lookup-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [LookupStore],
  imports: [GuideLinkComponent, LookupFormComponent, LookupOutcomeComponent],
  template: `
    <h1>Ricerca pseudonimo</h1>
    <app-guide-link guide="consultare-la-tabella" />
    <p>Ogni ricerca viene registrata.</p>

    @switch (store.state()) {
      @case ('loading') {
        <p role="status">Caricamento e decifratura…</p>
      }
      @case ('error') {
        <p class="alert" role="alert">Non è stato possibile preparare la ricerca.</p>
        <button class="btn btn-secondary" type="button" (click)="store.load()">Riprova</button>
      }
      @case ('ready') {
        @if (store.initiatives().length === 0) {
          <p class="notice">Non ci sono iniziative attive in cui puoi cercare.</p>
        }
        <app-lookup-form
          [busy]="store.busy()"
          [invalidFormat]="store.failure()?.kind === 'invalid_format'"
          (attempted)="store.clear()"
          (search)="store.search($event)"
        />
        <app-lookup-outcome (dismissed)="focusTitle()" />
      }
    }
  `,
})
export class LookupPageComponent implements OnInit {
  protected readonly store = inject(LookupStore);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);

  constructor() {
    reloadOnYearChange(() => void this.store.load());
  }

  ngOnInit(): void {
    void this.store.load();
  }

  protected focusTitle(): void {
    focusHeading(this.host.nativeElement, this.injector);
  }
}
