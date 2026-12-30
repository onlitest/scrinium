import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  ElementRef,
  inject,
  Injector,
  linkedSignal,
  OnInit,
  signal,
} from '@angular/core';
import { SchoolYear } from '../../core/api';
import { itDate } from '../../shared/date-time';
import { focusHeading } from '../../shared/focus-heading';
import { OpenYearsSectionComponent } from './open-years-section.component';
import { OpenYearComponent } from './opening/open-year.component';
import { YearOpeningService } from './opening/year-opening.service';
import { ReportsSectionComponent } from './reports-section.component';
import { SheetDestructionComponent } from './sheet-destruction.component';
import { TechnicalSheetSectionComponent } from './technical-sheet-section.component';
import { YearStore } from './year.store';
import { GuideLinkComponent } from '../../shared/guide-link.component';

/**
 * `/anno` «Anno scolastico» (US-09, US-35, US-36, US-40). Principal only, with or
 * without an open year. The recovery sheet of a year just opened hides the
 * other sections until it is verified, so that only the sheet is printed.
 */
@Component({
  selector: 'app-year-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [YearStore, YearOpeningService],
  imports: [
    GuideLinkComponent,
    OpenYearsSectionComponent,
    OpenYearComponent,
    ReportsSectionComponent,
    SheetDestructionComponent,
    TechnicalSheetSectionComponent,
  ],
  template: `
    <h1>Anno scolastico</h1>
    <app-guide-link guide="chiudere-l-anno" />
    <div role="status">
      @if (message()) {
        <p class="success">{{ message() }}</p>
      }
    </div>
    @switch (store.state()) {
      @case ('loading') {
        <p role="status">Caricamento…</p>
      }
      @case ('error') {
        <p class="alert" role="alert">Non è stato possibile caricare la pagina.</p>
        <button class="btn btn-secondary" type="button" (click)="store.load()">Riprova</button>
      }
      @case ('ready') {
        @if (!sheetShown()) {
          @for (y of store.sheetsToDestroy(); track y.id) {
            <app-sheet-destruction [year]="y" (destroyed)="onDestroyed($event)" />
          }
        }
        <div class="sections">
          @if (!sheetShown()) {
            <app-open-years-section [years]="store.openYears()" />
            <app-technical-sheet-section />
          }
          <section class="card" aria-labelledby="ny-title">
            <h2 id="ny-title">Apri il nuovo anno</h2>
            @if (sheetShown()) {
              <p class="notice no-print">
                Stampa il foglio e verificalo prima di lasciare la pagina: Scrinium non lo salva.
              </p>
            }
            @if (sheetShown() || !store.opensFrom()) {
              <app-open-year action="Apri l'anno" [(label)]="label" (verified)="onVerified()" />
            } @else {
              <p>
                Potrai aprire il nuovo anno dal {{ date(store.opensFrom()!) }} (60 giorni prima
                della fine del corrente) o dopo aver chiuso quello in corso.
              </p>
            }
          </section>
          @if (!sheetShown()) {
            <app-reports-section [reports]="store.reports()" />
          }
        </div>
      }
    }
  `,
  styles: `
    .sections {
      display: grid;
      grid-template-columns: minmax(0, 1fr);
      gap: 1rem;
    }
  `,
})
export class YearPageComponent implements OnInit {
  protected readonly store = inject(YearStore);
  private readonly opening = inject(YearOpeningService);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);

  protected readonly date = itDate;
  protected readonly message = signal('');
  /** The year to open, as typed; the proposal changes with the years. */
  protected readonly label = linkedSignal(() => this.store.proposedLabel());
  protected readonly sheetShown = computed(() => this.opening.opened() !== null);

  constructor() {
    effect(() => {
      if (!this.sheetShown()) return;
      this.message.set('');
      this.focusTitle();
    });
  }

  ngOnInit(): void {
    void this.store.load();
  }

  protected async onVerified(): Promise<void> {
    const label = this.opening.opened()?.year.label;
    // First, or the section would offer to open the same year again.
    await this.store.reload();
    this.opening.close();
    this.message.set(
      `Anno ${label} aperto e foglio verificato. ` +
        'Consegna le chiavi del nuovo anno dalla pagina «Utenti».',
    );
    this.focusTitle();
  }

  protected onDestroyed(year: SchoolYear): void {
    this.store.update(year);
    this.message.set(`Distruzione del foglio dell'anno ${year.label} registrata.`);
    this.focusTitle();
  }

  private focusTitle(): void {
    focusHeading(this.host.nativeElement, this.injector);
  }
}
