import { ChangeDetectionStrategy, Component, inject, output, signal } from '@angular/core';
import { apiErrorCode, SchoolClass } from '../../core/api';
import { RequiredNoteComponent } from '../../shared/required-note.component';
import { StudentsStore } from './students.store';

const ERRORS: Record<string, string> = {
  class_exists: 'Questa classe esiste già',
  invalid_request: 'Controlla anno di corso (1–5) e sezione (da 1 a 3 lettere)',
};

/**
 * Inline creation of a class from the student dialog: grade, section, track.
 * Not a nested `<form>`: it lives inside the dialog form.
 */
@Component({
  selector: 'app-class-create-form',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RequiredNoteComponent],
  template: `
    <fieldset class="new-class">
      <legend>Nuova classe</legend>
      <app-required-note />
      <div class="row">
        <div class="field">
          <label for="nc-grade">Anno di corso</label>
          <select id="nc-grade" (change)="grade.set(text($event))">
            @for (g of grades; track g) {
              <option [value]="g" [selected]="grade() === g">{{ g }}</option>
            }
          </select>
        </div>
        <div class="field">
          <label for="nc-section">Sezione</label>
          <input
            id="nc-section"
            aria-required="true"
            type="text"
            maxlength="3"
            autocapitalize="characters"
            size="4"
            [attr.aria-invalid]="sectionInvalid() ? 'true' : null"
            [value]="section()"
            (input)="section.set(text($event))"
          />
        </div>
        <div class="field grow">
          <label for="nc-track">Indirizzo</label>
          <input
            id="nc-track"
            type="text"
            maxlength="60"
            aria-describedby="nc-track-hint"
            [value]="track()"
            (input)="track.set(text($event))"
          />
          <span id="nc-track-hint" class="hint">Facoltativo: indirizzo di studio o plesso.</span>
        </div>
      </div>
      @if (error()) {
        <p class="error" role="alert">{{ error() }}</p>
      }
      <button class="btn btn-secondary" type="button" [disabled]="busy()" (click)="create()">
        Crea classe
      </button>
    </fieldset>
  `,
  styles: `
    .new-class {
      margin: 0 0 1rem;
      padding: 0.75rem 1rem 1rem;
      border: 1px solid var(--line);
      border-radius: var(--radius);
    }
    legend {
      font-weight: 600;
      padding: 0 0.25rem;
    }
    .row {
      display: flex;
      flex-wrap: wrap;
      gap: 0 1rem;
    }
    .grow {
      flex: 1 1 10rem;
    }
    .error {
      color: var(--danger);
      font-weight: 600;
      margin: 0 0 0.75rem;
    }
  `,
})
export class ClassCreateFormComponent {
  private readonly store = inject(StudentsStore);
  /** The class was created. */
  readonly created = output<SchoolClass>();

  protected readonly grades = ['1', '2', '3', '4', '5'];
  protected readonly grade = signal('1');
  protected readonly section = signal('');
  protected readonly track = signal('');
  protected readonly busy = signal(false);
  protected readonly error = signal('');
  protected readonly sectionInvalid = signal(false);

  protected text(event: Event): string {
    return (event.target as HTMLInputElement | HTMLSelectElement).value;
  }

  protected async create(): Promise<void> {
    const section = this.section().trim().toUpperCase();
    this.sectionInvalid.set(!/^[A-Z]{1,3}$/.test(section));
    if (this.sectionInvalid()) {
      this.error.set('La sezione è fatta da 1 a 3 lettere');
      return;
    }
    this.busy.set(true);
    this.error.set('');
    try {
      const created = await this.store.createClass({
        grade: Number(this.grade()),
        section,
        track: this.track(),
      });
      this.created.emit(created);
    } catch (error) {
      this.error.set(ERRORS[apiErrorCode(error) ?? ''] ?? 'Non è stato possibile creare la classe');
    } finally {
      this.busy.set(false);
    }
  }
}
