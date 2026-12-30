import {
  ChangeDetectionStrategy,
  Component,
  effect,
  ElementRef,
  inject,
  Injector,
  input,
  OnInit,
} from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { focusHeading } from '../../../shared/focus-heading';
import { ClosedStepComponent } from './closed-step.component';
import { ConfirmStepComponent } from './confirm-step.component';
import { ConsequencesStepComponent } from './consequences-step.component';
import { DecisionsStepComponent } from './decisions-step.component';
import { ClosingStep, YearClosingStore } from './year-closing.store';
import { YearClosingService } from './year-closing.service';

/** `/anno/:id/chiudi`: the closing of a school year, one step at a time (US-35). */
@Component({
  selector: 'app-closing-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [YearClosingStore, YearClosingService],
  imports: [
    RouterLink,
    ConsequencesStepComponent,
    DecisionsStepComponent,
    ConfirmStepComponent,
    ClosedStepComponent,
  ],
  template: `
    @switch (store.state()) {
      @case ('loading') {
        <h1>Chiudi l'anno</h1>
        <p role="status">Caricamento…</p>
      }
      @case ('not-open') {
        <h1>Chiudi l'anno</h1>
        <p class="alert" role="alert">Questo anno scolastico non è aperto.</p>
        <p><a routerLink="/anno">Torna ad «Anno scolastico»</a></p>
      }
      @case ('error') {
        <h1>Chiudi l'anno</h1>
        <p class="alert" role="alert">Non è stato possibile caricare i dati dell'anno.</p>
        <button class="btn btn-secondary" type="button" (click)="store.load(id())">Riprova</button>
      }
      @case ('ready') {
        @if (store.closing(); as closing) {
          <div class="procedure">
            @if (store.step() === 'closed') {
              <h1>Anno {{ closing.school_year.label }} chiuso</h1>
              <app-closed-step />
            } @else {
              <h1>Chiudi l'anno {{ closing.school_year.label }}</h1>
              <section class="card">
                @switch (store.step()) {
                  @case ('consequences') {
                    <app-consequences-step (cancelled)="leave()" />
                  }
                  @case ('decisions') {
                    <app-decisions-step (cancelled)="leave()" />
                  }
                  @case ('confirm') {
                    <app-confirm-step (cancelled)="leave()" />
                  }
                }
              </section>
            }
          </div>
        }
      }
    }
  `,
  styles: `
    .procedure {
      max-width: 48rem;
    }
  `,
})
export class ClosingPageComponent implements OnInit {
  /** School year id, from the route. */
  readonly id = input.required<string>();

  protected readonly store = inject(YearClosingStore);
  private readonly router = inject(Router);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);

  constructor() {
    let shown: ClosingStep = this.store.step();
    effect(() => {
      const step = this.store.step();
      if (step === shown) return;
      shown = step;
      focusHeading(this.host.nativeElement, this.injector, step === 'closed' ? 'h1' : 'h2');
    });
  }

  ngOnInit(): void {
    void this.store.load(this.id());
  }

  protected leave(): void {
    void this.router.navigateByUrl('/anno');
  }
}
