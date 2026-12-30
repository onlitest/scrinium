import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  output,
  signal,
} from '@angular/core';
import { currentSchoolYearLabel, isValidSchoolYearLabel } from '../../core/years/school-year-label';
import { OpenYearComponent } from '../year/opening/open-year.component';
import { YearOpeningService } from '../year/opening/year-opening.service';

/**
 * Step 5 «Foglio di recupero dell'anno AAAA/AAAA»: opens the school year, shows
 * and prints the sheet, then checks the code typed from the printed copy
 * (US-09, US-10).
 */
@Component({
  selector: 'app-recovery-step',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [YearOpeningService],
  imports: [OpenYearComponent],
  template: `
    <h1>Foglio di recupero dell'anno {{ heading() }}</h1>
    <app-open-year action="Genera il foglio" [(label)]="yearLabel" (verified)="next.emit()" />
  `,
})
export class RecoveryStepComponent {
  private readonly opening = inject(YearOpeningService);
  /** Emitted once the check code is verified. */
  readonly next = output<void>();

  private readonly defaultLabel = currentSchoolYearLabel();
  protected readonly yearLabel = signal(this.defaultLabel);
  protected readonly heading = computed(() => {
    const opened = this.opening.opened();
    if (opened) return opened.year.label;
    return isValidSchoolYearLabel(this.yearLabel()) ? this.yearLabel().trim() : this.defaultLabel;
  });
}
