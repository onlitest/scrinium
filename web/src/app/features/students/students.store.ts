import { computed, inject, Injectable, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import {
  ClassesApi,
  ClassInput,
  ImportResult,
  SchoolClass,
  SchoolYear,
  StudentDto,
  StudentInput,
  StudentsApi,
} from '../../core/api';
import { fromBase64Url, lookupHmac, openJson, sealJson, toBase64Url } from '../../core/crypto';
import { KeyringService } from '../../core/session/keyring.service';
import { lookupValue, StudentProfile } from '../../core/students/profile';
import { CurrentYearService } from '../../core/years/current-year.service';
import { reloadOnYearChange } from '../../core/years/reload-on-year-change';
import { createPager } from '../../shared/pager';
import { buildImportRows } from './import/build-import';
import type { ImportPreview } from './import/parse-import';
import {
  filledColumns,
  filterStudents,
  hasFilters,
  sortStudents,
  StudentClass,
  StudentFilters,
  StudentRow,
  StudentSort,
} from './student-filters';
import { StudentFiltersService } from './student-filters.service';

/** Loading state of the students page. */
export type StudentsLoadState = 'loading' | 'ready' | 'no-year' | 'error';

/** Removes empty fields and trims the others. */
export function cleanProfile(profile: StudentProfile): StudentProfile {
  const clean: StudentProfile = {};
  for (const key of ['last_name', 'first_name', 'email', 'external_id'] as const) {
    const value = (profile[key] ?? '').trim();
    if (value !== '') clean[key] = value;
  }
  return clean;
}

/** Label of a class in lists and selects: «1A · Informatico» or «1A». */
export function classLabel(c: { name: string; track: string }): string {
  return c.track ? `${c.name} · ${c.track}` : c.name;
}

function toStudentClass(c: SchoolClass): StudentClass {
  return { id: c.id, grade: c.grade, section: c.section, track: c.track ?? '', name: c.name };
}

function sortClasses(classes: SchoolClass[]): SchoolClass[] {
  return [...classes].sort(
    (a, b) =>
      a.grade - b.grade ||
      a.section.localeCompare(b.section) ||
      a.track.localeCompare(b.track, 'it'),
  );
}

/**
 * State of the students page: classes and students of the current year, with
 * the profiles decrypted in the browser. Profiles are sealed with the registry
 * key and deduplicated with a blind index before they leave the browser
 * (US-13). Provided by the page component.
 */
@Injectable()
export class StudentsStore {
  private readonly studentsApi = inject(StudentsApi);
  private readonly classesApi = inject(ClassesApi);
  private readonly keyring = inject(KeyringService);
  private readonly currentYear = inject(CurrentYearService);
  private readonly listState = inject(StudentFiltersService);

  private readonly yearState = signal<SchoolYear | null>(null);
  private readonly classesState = signal<SchoolClass[]>([]);
  private readonly rowsState = signal<StudentRow[]>([]);

  /** Loading state. */
  readonly state = signal<StudentsLoadState>('loading');
  /** The school year shown. */
  readonly year = this.yearState.asReadonly();
  /** Classes of the year, by grade, section, track. */
  readonly classes = this.classesState.asReadonly();
  /** Active filters, kept while the user visits other pages. */
  readonly filters = this.listState.filters;
  /** Order of the list, kept like the filters. */
  readonly sort = this.listState.sort.asReadonly();

  /** True when at least one filter is set. */
  readonly filtersActive = computed(() => hasFilters(this.filters()));
  /** Students to show: filtered, then sorted. */
  readonly visibleRows = computed(() =>
    sortStudents(filterStudents(this.rowsState(), this.filters()), this.sort()),
  );
  /** Columns of the table, from all the students: they do not change while filtering. */
  readonly columns = computed(() => filledColumns(this.rowsState()));
  /** The page of {@link visibleRows} on screen. */
  readonly pager = createPager(this.visibleRows, this.listState.page);

  /** Incremented by load(): the data of a previous year that arrive late are dropped. */
  private loads = 0;

  constructor() {
    reloadOnYearChange(() => void this.load());
  }

  /** Loads the current year, its classes and its students (also those without a class). */
  async load(): Promise<void> {
    const run = ++this.loads;
    this.state.set('loading');
    try {
      const year = await this.currentYear.ensure();
      if (run !== this.loads) return;
      this.yearState.set(year);
      if (!year) {
        this.state.set('no-year');
        return;
      }
      const [classes, students] = await Promise.all([
        firstValueFrom(this.classesApi.list(year.id)),
        firstValueFrom(
          this.studentsApi.list({ school_year_id: year.id, include_unassigned: true }),
        ),
      ]);
      const rows = await Promise.all(students.map((s) => this.decrypt(s)));
      if (run !== this.loads) return;
      this.classesState.set(sortClasses(classes));
      this.rowsState.set(rows);
      this.state.set('ready');
    } catch {
      if (run === this.loads) this.state.set('error');
    }
  }

  /** Students of the school among `ids`, by last and first name; those unknown here are left out. */
  students(ids: string[]): StudentRow[] {
    const wanted = new Set(ids);
    return sortStudents(this.rowsState().filter((row) => wanted.has(row.id)));
  }

  /** Replaces the filters and goes back to the first page. */
  setFilters(filters: StudentFilters): void {
    this.filters.set(filters);
    this.pager.goTo(1);
  }

  /** Sorts by a column, ascending; the column in use changes direction. Back to the first page. */
  sortBy(key: StudentSort['key']): void {
    this.listState.sort.update((sort) => ({
      key,
      direction: sort.key === key && sort.direction === 'asc' ? 'desc' : 'asc',
    }));
    this.pager.goTo(1);
  }

  /**
   * Creates a class in the current year and adds it to the list.
   *
   * @throws the HTTP error (`409 class_exists`, `400 invalid_request`).
   */
  async createClass(input: ClassInput): Promise<SchoolClass> {
    const year = this.requireYear();
    const created = await firstValueFrom(
      this.classesApi.create(year.id, {
        grade: input.grade,
        section: input.section.trim().toUpperCase(),
        track: (input.track ?? '').trim(),
      }),
    );
    this.classesState.update((list) => sortClasses([...list, created]));
    return created;
  }

  /**
   * Encrypts and saves a student (new when `studentId` is null). The profile
   * is sealed with the registry key; the lookup HMAC is computed from the
   * register code or the email.
   *
   * @throws the HTTP error (`409 student_exists`, …).
   */
  async saveStudent(
    studentId: string | null,
    profile: StudentProfile,
    classId: string | null,
  ): Promise<void> {
    const year = this.requireYear();
    const clean = cleanProfile(profile);
    const registryKey = this.keyring.registryKey();
    const lookup = lookupValue(clean);
    const input: StudentInput = {
      school_year_id: year.id,
      encrypted_profile: toBase64Url(await sealJson(registryKey, clean)),
      lookup_hmac: lookup === null ? null : toBase64Url(await lookupHmac(registryKey, lookup)),
      class_ids: classId ? [classId] : [],
    };
    const saved = await firstValueFrom(
      studentId ? this.studentsApi.update(studentId, input) : this.studentsApi.create(input),
    );
    const row: StudentRow = {
      id: saved.id,
      profile: clean,
      classes: saved.classes.map(toStudentClass),
    };
    this.rowsState.update((rows) =>
      studentId ? rows.map((r) => (r.id === studentId ? row : r)) : [...rows, row],
    );
  }

  /**
   * First year of the school year shown (2026 for 2026/2027), or null: the
   * value `ANNO_SCOLASTICO` must have in the Excel import (spec §8).
   */
  yearStart(): number | null {
    const label = this.yearState()?.label ?? '';
    const start = Number(label.split('/')[0]);
    return Number.isInteger(start) && start > 0 ? start : null;
  }

  /**
   * Encrypts the valid students of an Excel import and sends them to the
   * server in one all-or-nothing request, then reloads the list. Only
   * ciphertexts, lookup HMACs and class attributes leave the browser.
   *
   * @throws the HTTP error (`400 invalid_request`, …).
   */
  async importStudents(preview: ImportPreview): Promise<ImportResult> {
    const year = this.requireYear();
    const rows = await buildImportRows(preview, this.keyring.registryKey());
    const result = await firstValueFrom(this.studentsApi.import({ school_year_id: year.id, rows }));
    await this.load();
    return result;
  }

  private async decrypt(student: StudentDto): Promise<StudentRow> {
    let profile: StudentProfile = {};
    try {
      profile = await openJson<StudentProfile>(
        this.keyring.registryKey(),
        fromBase64Url(student.encrypted_profile),
      );
    } catch {
      // Unreadable profile (wrong key): shown as an empty row rather than failing the list.
    }
    return { id: student.id, profile, classes: student.classes.map(toStudentClass) };
  }

  private requireYear(): SchoolYear {
    const year = this.yearState();
    if (!year) throw new Error('No school year');
    return year;
  }
}
