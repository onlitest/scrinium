/**
 * Client-side filtering and sorting of the decrypted student list
 * (spec fetta-1 §5 and §6 "Studenti"). Names are encrypted on the server, so
 * the last-name search and the alphabetical order can only happen here.
 */
import { StudentProfile } from '../../core/students/profile';

/**
 * Active filters. An absent value, or an empty string, means "no filter".
 * All filters are combined with AND.
 */
export interface StudentFilters {
  grade?: number;
  section?: string;
  track?: string;
  /** Case- and accent-insensitive prefix of the last name. */
  lastName?: string;
}

/** A class of the selected school year, as listed with a student. */
export interface StudentClass {
  id: string;
  grade: number;
  section: string;
  /** Empty string when the class has no track. */
  track: string;
  /** `grade` + `section`, e.g. "1A". */
  name: string;
}

/** A student with the decrypted profile and the classes of the selected year. */
export interface StudentRow {
  id: string;
  profile: StudentProfile;
  classes: StudentClass[];
}

const collator = new Intl.Collator('it', { sensitivity: 'base' });

/** Lowercase, accent-free form used for prefix matching. */
function fold(text: string): string {
  return text.normalize('NFD').replace(/\p{M}/gu, '').toLocaleLowerCase('it');
}

function isSet<T>(value: T | undefined | null | ''): value is T {
  return value !== undefined && value !== null && value !== '';
}

function hasClassFilter(f: StudentFilters): boolean {
  return isSet(f.grade) || isSet(f.section) || isSet(f.track);
}

/** True if one class satisfies every class-related filter at once. */
function classMatches(c: StudentClass, f: StudentFilters): boolean {
  return (
    (!isSet(f.grade) || c.grade === f.grade) &&
    (!isSet(f.section) || c.section === f.section) &&
    (!isSet(f.track) || c.track === f.track)
  );
}

function lastNameMatches(row: StudentRow, foldedPrefix: string): boolean {
  const lastName = row.profile.last_name?.trim() ?? '';
  return lastName !== '' && fold(lastName).startsWith(foldedPrefix);
}

/**
 * Returns the rows matching the filters, in the input order (the input is not
 * modified). `grade`, `section` and `track` match when ONE class of the row
 * satisfies all of them together, the same semantics as `GET /api/v1/students`; rows without classes never match a class filter.
 * `lastName` is a case- and accent-insensitive prefix match on `last_name`.
 */
export function filterStudents(rows: StudentRow[], f: StudentFilters): StudentRow[] {
  const byClass = hasClassFilter(f);
  const prefix = fold(f.lastName?.trim() ?? '');
  return rows.filter(
    (row) =>
      (!byClass || row.classes.some((c) => classMatches(c, f))) &&
      (prefix === '' || lastNameMatches(row, prefix)),
  );
}

/** Column and direction of the students list. */
export interface StudentSort {
  key: 'name' | 'class';
  direction: 'asc' | 'desc';
}

/** The order of the list until the user chooses another one. */
export const DEFAULT_SORT: StudentSort = { key: 'name', direction: 'asc' };

function compareNames(a: StudentRow, b: StudentRow): number {
  return (
    collator.compare(a.profile.last_name ?? '', b.profile.last_name ?? '') ||
    collator.compare(a.profile.first_name ?? '', b.profile.first_name ?? '')
  );
}

/** By grade, section and track; classes without a track come first. */
function compareClasses(a: StudentClass, b: StudentClass): number {
  return (
    a.grade - b.grade ||
    collator.compare(a.section, b.section) ||
    collator.compare(a.track, b.track)
  );
}

/** The class a student is sorted by: the first one in ascending order. */
function firstClass(row: StudentRow): StudentClass | undefined {
  return [...row.classes].sort(compareClasses)[0];
}

/**
 * Returns a new array sorted by name (last, then first) or by class, with
 * Italian collation, ignoring case and accents. By class, students without
 * one are last in both directions and classmates are always by name
 * ascending. Equal rows keep their input order.
 */
export function sortStudents(rows: StudentRow[], sort: StudentSort = DEFAULT_SORT): StudentRow[] {
  const sign = sort.direction === 'desc' ? -1 : 1;
  if (sort.key === 'name') return [...rows].sort((a, b) => sign * compareNames(a, b));
  return rows
    .map((row) => ({ row, first: firstClass(row) }))
    .sort((a, b) => {
      const byClass =
        a.first && b.first
          ? sign * compareClasses(a.first, b.first)
          : Number(!a.first) - Number(!b.first);
      return byClass || compareNames(a.row, b.row);
    })
    .map(({ row }) => row);
}

/** Which optional columns of the students table have something to show. */
export interface StudentColumns {
  classes: boolean;
  email: boolean;
  external_id: boolean;
}

/** A column is worth showing when at least one of `rows` has its datum. */
export function filledColumns(rows: StudentRow[]): StudentColumns {
  const filled = (field: 'email' | 'external_id') =>
    rows.some((row) => (row.profile[field] ?? '').trim() !== '');
  return {
    classes: rows.some((row) => row.classes.length > 0),
    email: filled('email'),
    external_id: filled('external_id'),
  };
}

/** Options of the filter selects. */
export interface FilterOptions {
  grades: number[];
  sections: string[];
  tracks: string[];
}

/** The distinct grades, sections and tracks of the classes of the year, sorted. */
export function filterOptions(
  classes: { grade: number; section: string; track: string }[],
): FilterOptions {
  const distinct = <T>(values: T[]) => [...new Set(values)];
  return {
    grades: distinct(classes.map((c) => c.grade)).sort((a, b) => a - b),
    sections: distinct(classes.map((c) => c.section)).sort(),
    tracks: distinct(classes.map((c) => c.track).filter((t) => t !== '')).sort((a, b) =>
      a.localeCompare(b, 'it'),
    ),
  };
}

/** True when at least one filter is set. */
export function hasFilters(f: StudentFilters): boolean {
  return Object.values(f).some(isSet);
}
