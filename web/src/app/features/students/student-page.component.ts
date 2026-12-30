import {
  ChangeDetectionStrategy,
  Component,
  computed,
  ElementRef,
  inject,
  Injector,
  input,
  OnInit,
  signal,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { StudentInitiative, StudentsApi } from '../../core/api';
import { KeyringService } from '../../core/session/keyring.service';
import { displayName, StudentProfile } from '../../core/students/profile';
import { readProfile } from '../../core/students/read-profile';
import { CurrentYearService } from '../../core/years/current-year.service';
import { reloadOnYearChange } from '../../core/years/reload-on-year-change';
import { focusHeading } from '../../shared/focus-heading';
import {
  CREDENTIAL_STATUS_LABELS,
  INITIATIVE_STATUS_LABELS,
} from '../initiatives/initiative-labels';
import { LookupOutcomeComponent } from '../lookup/lookup-outcome.component';
import { LookupStore } from '../lookup/lookup.store';
import { RecoverDialogComponent, RecoverRequest } from './recover-dialog.component';
import { StudentDialogComponent } from './student-dialog.component';
import { StudentRow } from './student-filters';
import { classLabel, StudentsStore } from './students.store';
import { TableWrapDirective } from '../../shared/table-wrap.directive';

/**
 * `/studenti/:id`: the data of a student, which can be edited here (US-13), the
 * initiatives in which they have a credential, and the recovery of one
 * pseudonym at a time, with a reason (US-14, US-27).
 */
@Component({
  selector: 'app-student-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [LookupStore, StudentsStore],
  imports: [
    TableWrapDirective,
    RouterLink,
    LookupOutcomeComponent,
    RecoverDialogComponent,
    StudentDialogComponent,
  ],
  templateUrl: './student-page.component.html',
  styleUrl: '../initiatives/initiatives.scss',
  styles: `
    .act {
      text-align: right;
      white-space: nowrap;
    }
    .contacts {
      display: flex;
      flex-wrap: wrap;
      gap: 0.5rem 2rem;
      margin: 0 0 1.5rem;
    }
    .contacts dt {
      font-size: 0.875rem;
      color: var(--ink-soft);
    }
    .contacts dd {
      margin: 0;
      overflow-wrap: anywhere;
    }
  `,
})
export class StudentPageComponent implements OnInit {
  /** Student id, from the route. */
  readonly id = input.required<string>();

  protected readonly lookup = inject(LookupStore);
  /** Used by the dialog; loaded only when it opens. */
  private readonly students = inject(StudentsStore);
  private readonly api = inject(StudentsApi);
  private readonly currentYear = inject(CurrentYearService);
  private readonly keyring = inject(KeyringService);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);

  protected readonly state = signal<'loading' | 'ready' | 'not-found' | 'error'>('loading');
  protected readonly profile = signal<StudentProfile>({});
  protected readonly name = computed(() => displayName(this.profile()) || '—');
  protected readonly classes = signal('');
  private readonly items = signal<StudentInitiative[]>([]);
  /** The initiative whose recovery dialog is open. */
  protected readonly recovering = signal<StudentInitiative | null>(null);

  /** The student in the open «Modifica studente» dialog. */
  protected readonly editing = signal<StudentRow | null>(null);
  protected readonly editError = signal('');
  private openingEdit = false;

  protected readonly initiativeStatus = INITIATIVE_STATUS_LABELS;
  protected readonly credentialStatus = CREDENTIAL_STATUS_LABELS;

  protected readonly rows = computed(() => {
    // Active initiatives whose key is available here.
    const usable = new Set(this.lookup.initiatives().map((i) => i.id));
    return this.items().map((item) => ({ item, canRecover: usable.has(item.initiative_id) }));
  });

  /** Incremented by load(): the data of a previous year that arrive late are dropped. */
  private loads = 0;

  constructor() {
    reloadOnYearChange(() => {
      this.recovering.set(null);
      this.editing.set(null);
      void this.load();
    });
  }

  ngOnInit(): void {
    void this.load();
  }

  protected async load(): Promise<void> {
    const run = ++this.loads;
    this.state.set('loading');
    try {
      const year = await this.currentYear.ensure();
      const students = year
        ? await firstValueFrom(this.api.list({ school_year_id: year.id, include_unassigned: true }))
        : [];
      if (run !== this.loads) return;
      const student = students.find((s) => s.id === this.id());
      if (!year || !student) {
        this.state.set('not-found');
        return;
      }
      const [profile, items] = await Promise.all([
        readProfile(this.keyring.registryKey(), student.encrypted_profile),
        firstValueFrom(this.api.initiatives(student.id, year.id)),
        this.lookup.load(),
      ]);
      if (run !== this.loads) return;
      if (this.lookup.state() === 'error') throw new Error('Initiatives not available');
      this.show(profile, student.classes);
      this.items.set(items);
      this.state.set('ready');
    } catch {
      if (run === this.loads) this.state.set('error');
    }
  }

  private show(profile: StudentProfile, classes: { name: string; track: string }[]): void {
    this.profile.set(profile);
    this.classes.set(classes.map(classLabel).join(', ') || 'Senza classe');
  }

  /** Opens the dialog on fresh data: someone else may have changed them. */
  protected async edit(): Promise<void> {
    if (this.openingEdit) return;
    this.openingEdit = true;
    this.editError.set('');
    const run = this.loads;
    await this.students.load();
    this.openingEdit = false;
    if (run !== this.loads) return;
    const row = this.savedRow();
    if (row) this.editing.set(row);
    else
      this.editError.set('Non è stato possibile aprire i dati dello studente: riprova tra poco.');
  }

  protected onEdited(saved: boolean): void {
    this.editing.set(null);
    const row = this.savedRow();
    if (saved && row) this.show(row.profile, row.classes);
  }

  /** This student in the store, or null when its data are not loaded. */
  private savedRow(): StudentRow | null {
    if (this.students.state() !== 'ready') return null;
    return this.students.students([this.id()])[0] ?? null;
  }

  protected openRecovery(item: StudentInitiative): void {
    this.lookup.clear();
    this.recovering.set(item);
  }

  protected onRecovery(request: RecoverRequest | null): void {
    const item = this.recovering();
    this.recovering.set(null);
    if (!item || !request) return;
    void this.lookup.search({
      kind: 'student',
      ...request,
      initiativeId: item.initiative_id,
      studentId: this.id(),
    });
  }

  protected focusTitle(): void {
    focusHeading(this.host.nativeElement, this.injector);
  }
}
