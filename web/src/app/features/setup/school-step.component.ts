import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  output,
  signal,
} from '@angular/core';
import { SetupFlowService } from './setup-flow.service';
import { isValidSchoolCode } from './setup-steps';
import { RequiredNoteComponent } from '../../shared/required-note.component';

/** Step 2 «La scuola»: ministry code and name (US-02). */
@Component({
  selector: 'app-school-step',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RequiredNoteComponent],
  template: `
    <h1>La scuola</h1>
    <form (submit)="submit($event)" novalidate>
      <app-required-note />
      <div class="field">
        <label for="school-code">Codice meccanografico</label>
        <input
          id="school-code"
          aria-required="true"
          type="text"
          autocapitalize="characters"
          spellcheck="false"
          maxlength="10"
          aria-describedby="school-code-hint school-code-error"
          [attr.aria-invalid]="codeError() ? 'true' : null"
          [value]="flow.school().code"
          (input)="update('code', $event)"
          (blur)="touched.set(true)"
        />
        <span id="school-code-hint" class="hint">10 caratteri, per esempio RMIC81500X.</span>
        @if (codeError()) {
          <span id="school-code-error" class="error"
            >Il codice meccanografico ha 4 lettere seguite da 6 lettere o cifre</span
          >
        }
      </div>
      <div class="field">
        <label for="school-name">Denominazione</label>
        <input
          id="school-name"
          aria-required="true"
          type="text"
          maxlength="200"
          [value]="flow.school().name"
          (input)="update('name', $event)"
        />
      </div>
      <div class="actions">
        <button class="btn btn-secondary" type="button" (click)="back.emit()">Indietro</button>
        <span class="spacer"></span>
        <button class="btn" type="submit" [disabled]="!valid()">Avanti</button>
      </div>
    </form>
  `,
})
export class SchoolStepComponent {
  protected readonly flow = inject(SetupFlowService);
  /** The user goes on to the next step. */
  readonly next = output<void>();
  /** The user goes back. */
  readonly back = output<void>();

  protected readonly touched = signal(false);
  protected readonly valid = computed(
    () => isValidSchoolCode(this.flow.school().code) && this.flow.school().name.trim() !== '',
  );
  protected readonly codeError = computed(
    () =>
      this.touched() &&
      this.flow.school().code !== '' &&
      !isValidSchoolCode(this.flow.school().code),
  );

  protected update(key: 'code' | 'name', event: Event): void {
    const value = (event.target as HTMLInputElement).value;
    this.flow.school.update((s) => ({ ...s, [key]: value }));
  }

  protected submit(event: Event): void {
    event.preventDefault();
    this.touched.set(true);
    if (this.valid()) this.next.emit();
  }
}
