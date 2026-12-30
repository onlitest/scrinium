import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  model,
  output,
  signal,
} from '@angular/core';
import { apiErrorCode } from '../../../core/api';
import { SessionService } from '../../../core/session/session.service';
import { isValidSchoolYearLabel } from '../../../core/years/school-year-label';
import { RecoverySheetCheckComponent } from '../../recovery-sheet/recovery-sheet-check.component';
import { YearOpeningService } from './year-opening.service';

const OPEN_ERRORS: Record<string, string> = {
  year_already_open: "C'è già un anno scolastico aperto",
  year_exists: 'Questo anno scolastico esiste già',
  invalid_request: "Scrivi l'anno nella forma AAAA/AAAA",
  forbidden: 'Solo il dirigente può aprire un anno scolastico',
  registry_key_exists:
    "Non hai la chiave dell'anagrafica: l'anno lo deve aprire un dirigente che ce l'ha",
};

/**
 * Opens a school year, then shows, prints and checks its recovery sheet (US-09,
 * US-10). Shared by the first run and `/anno`; the parent has the heading and
 * provides {@link YearOpeningService}.
 */
@Component({
  selector: 'app-open-year',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RecoverySheetCheckComponent],
  templateUrl: './open-year.component.html',
})
export class OpenYearComponent {
  /** The year to open, as typed. */
  readonly label = model.required<string>();
  /** Text of the button that opens the year. */
  readonly action = input.required<string>();
  /** Emitted once the check code is verified. */
  readonly verified = output<void>();

  protected readonly opening = inject(YearOpeningService);
  private readonly session = inject(SessionService);

  protected readonly touched = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal('');
  protected readonly valid = computed(() => isValidSchoolYearLabel(this.label()));
  protected readonly labelError = computed(() => this.touched() && !this.valid());
  protected readonly school = computed(() => this.session.session()?.school ?? null);
  protected readonly verify = (code: string): Promise<void> => this.opening.verify(code);

  protected async open(): Promise<void> {
    this.touched.set(true);
    if (!this.valid() || this.busy()) return;
    this.busy.set(true);
    this.error.set('');
    try {
      await this.opening.open(this.label());
    } catch (error) {
      this.error.set(
        OPEN_ERRORS[apiErrorCode(error) ?? ''] ??
          "Non è stato possibile aprire l'anno: riprova tra poco",
      );
    } finally {
      this.busy.set(false);
    }
  }
}
