import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  OnInit,
  output,
  signal,
} from '@angular/core';
import { apiErrorCode, SchoolClass } from '../../core/api';
import { StudentProfile, validateProfile } from '../../core/students/profile';
import { ModalDialogComponent } from '../../shared/modal-dialog.component';
import { ClassCreateFormComponent } from './class-create-form.component';
import { StudentRow } from './student-filters';
import { classLabel, StudentsStore } from './students.store';

const SAVE_ERRORS: Record<string, string> = {
  student_exists: 'Esiste già uno studente con questo codice registro o questa mail',
  invalid_request: 'Alcuni dati non sono validi',
};

type ProfileField = keyof StudentProfile;

/**
 * Dialog «Nuovo studente» / «Modifica studente» (US-13): profile fields, class
 * of the current year, inline creation of a class.
 */
@Component({
  selector: 'app-student-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ModalDialogComponent, ClassCreateFormComponent],
  templateUrl: './student-dialog.component.html',
  styles: `
    .class-row {
      display: flex;
      gap: 0.75rem;
      align-items: flex-end;
      flex-wrap: wrap;
    }
    .class-row .field {
      flex: 1 1 12rem;
    }
    .class-row .btn {
      margin-bottom: 1rem;
    }
  `,
})
export class StudentDialogComponent implements OnInit {
  /** The student to edit, or null for a new one. */
  readonly student = input<StudentRow | null>(null);
  /** The dialog is done (`true` if a student was saved). */
  readonly closed = output<boolean>();

  protected readonly store = inject(StudentsStore);
  protected readonly label = classLabel;

  protected readonly profile = signal<Required<StudentProfile>>({
    last_name: '',
    first_name: '',
    email: '',
    external_id: '',
  });
  protected readonly classId = signal('');
  protected readonly showNewClass = signal(false);
  protected readonly submitted = signal(false);
  protected readonly busy = signal(false);
  protected readonly saveError = signal('');

  protected readonly heading = computed(() =>
    this.student() ? 'Modifica studente' : 'Nuovo studente',
  );
  protected readonly validation = computed(() => validateProfile(this.profile()));
  protected readonly emptyError = computed(
    () => this.submitted() && this.validation().errors._ === 'empty',
  );
  protected readonly emailError = computed(
    () => this.submitted() && this.validation().errors.email === 'invalid_email',
  );

  ngOnInit(): void {
    const row = this.student();
    if (row) {
      const p = row.profile;
      this.profile.set({
        last_name: p.last_name ?? '',
        first_name: p.first_name ?? '',
        email: p.email ?? '',
        external_id: p.external_id ?? '',
      });
      this.classId.set(row.classes[0]?.id ?? '');
    }
  }

  protected set(field: ProfileField, event: Event): void {
    const value = (event.target as HTMLInputElement).value;
    this.profile.update((p) => ({ ...p, [field]: value }));
  }

  protected invalid(field: ProfileField): 'true' | null {
    if (this.emptyError()) return 'true';
    return field === 'email' && this.emailError() ? 'true' : null;
  }

  protected onClassCreated(created: SchoolClass): void {
    this.classId.set(created.id);
    this.showNewClass.set(false);
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    this.submitted.set(true);
    if (!this.validation().ok || this.busy()) return;
    this.busy.set(true);
    this.saveError.set('');
    try {
      await this.store.saveStudent(
        this.student()?.id ?? null,
        this.profile(),
        this.classId() || null,
      );
      this.closed.emit(true);
    } catch (error) {
      this.saveError.set(
        SAVE_ERRORS[apiErrorCode(error) ?? ''] ?? 'Salvataggio non riuscito: riprova tra poco',
      );
    } finally {
      this.busy.set(false);
    }
  }
}
