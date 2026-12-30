/**
 * Validation of the Excel import of classes and students (spec fetta-1 §8).
 *
 * Pure: no I/O, no crypto. Input is the text grid produced by
 * `readWorkbook`; output is the preview shown to the user and the material
 * that `buildImportRows` encrypts.
 */
import { normalizeLookupValue } from '../../../core/crypto/hmac';
import { lookupValue, StudentProfile, validateProfile } from '../../../core/students/profile';

/** The two sheets read by the import. */
export type ImportSheet = 'DATI_CLASSI' | 'DATI_STUDENTI';

/** Columns of `DATI_CLASSI`, as written in the header row. */
export const CLASS_COLUMNS = [
  'ANNO_SCOLASTICO',
  'INDIRIZZO',
  'CLASSE',
  'SEZIONE',
  'IDENTIFICATIVO_UNIVOCO',
] as const;

/** Columns of `DATI_STUDENTI`, as written in the header row. */
export const STUDENT_COLUMNS = [
  'IDENTIFICATIVO_CLASSE',
  'COGNOME',
  'NOME',
  'MAIL',
  'CODICE_REGISTRO',
] as const;

/** Names of the sheets the import reads; every other sheet is ignored. */
export const IMPORT_SHEETS: readonly ImportSheet[] = ['DATI_CLASSI', 'DATI_STUDENTI'];

/** Maximum length of `INDIRIZZO` (class track). */
export const MAX_TRACK_LENGTH = 60;

/** A class of the file, normalised as the server stores it. */
export interface ParsedClass {
  /** Year of study, 1–5. */
  grade: number;
  /** 1–3 uppercase letters. */
  section: string;
  /** Track, trimmed; `''` when absent. */
  track: string;
}

/** A valid student row. */
export interface ParsedStudent {
  /** Excel row number (1-based) in `DATI_STUDENTI`. */
  row: number;
  /** Trimmed profile; empty fields are omitted. */
  profile: StudentProfile;
  /** Class to enroll the student in, or null. */
  class: ParsedClass | null;
}

/** An invalid row, excluded from the import. */
export interface RowError {
  sheet: ImportSheet;
  /** Excel row number, 1-based (the header is row 1). */
  row: number;
  /** Every reason the row is invalid, in Italian. */
  messages: string[];
}

/** Result of {@link parseImport}. */
export interface ImportPreview {
  /** Errors that make the whole file unusable; when non-empty nothing else is returned. */
  fileErrors: string[];
  /** Distinct valid classes (one per grade, section and track). */
  classes: ParsedClass[];
  /** Valid students only. */
  students: ParsedStudent[];
  /** Invalid rows of both sheets, sorted by sheet and row. */
  rowErrors: RowError[];
}

type ClassColumn = (typeof CLASS_COLUMNS)[number];
type StudentColumn = (typeof STUDENT_COLUMNS)[number];

/** A data row: its Excel number and the trimmed cells of the expected columns. */
interface DataRow<C extends string> {
  row: number;
  cells: Record<C, string>;
}

/** Outcome of the class sheet, used to link the students. */
interface ClassIndex {
  /** Valid classes by normalised identifier. */
  valid: Map<string, ParsedClass>;
  /** Identifiers used by more than one row. */
  duplicated: Set<string>;
  /** Identifiers of rows that are invalid for other reasons. */
  invalid: Set<string>;
}

const SECTION_PATTERN = /^[A-Z]{1,3}$/;
const GRADE_PATTERN = /^[1-5]$/;
const YEAR_PATTERN = /^\d{4}$/;

/** Header comparison key: trimmed and uppercase. */
function headerKey(text: string): string {
  return text.trim().toUpperCase();
}

/** Identifier comparison key: NFC, trimmed, case-insensitive. */
function idKey(text: string): string {
  return text.normalize('NFC').trim().toLowerCase();
}

function isBlankRow(row: readonly string[]): boolean {
  return row.every((cell) => (cell ?? '').trim() === '');
}

/**
 * Column positions of `columns` in the header row, or the file errors for the
 * columns that are missing.
 */
function locateColumns<C extends string>(
  sheet: ImportSheet,
  header: readonly string[],
  columns: readonly C[],
): { index: Record<C, number> } | { errors: string[] } {
  const keys = header.map((h) => headerKey(h ?? ''));
  const index = {} as Record<C, number>;
  const errors: string[] = [];
  for (const column of columns) {
    const at = keys.indexOf(column);
    if (at < 0)
      errors.push(`Manca la colonna \u201c${column}\u201d nel foglio \u201c${sheet}\u201d`);
    else index[column] = at;
  }
  return errors.length > 0 ? { errors } : { index };
}

/** Data rows after the header, up to the first fully empty row; cells trimmed. */
function dataRows<C extends string>(
  rows: readonly (readonly string[])[],
  index: Record<C, number>,
): DataRow<C>[] {
  const out: DataRow<C>[] = [];
  for (let i = 1; i < rows.length; i++) {
    const row = rows[i] ?? [];
    if (isBlankRow(row)) break;
    const cells = {} as Record<C, string>;
    for (const column of Object.keys(index) as C[]) {
      cells[column] = (row[index[column]] ?? '').trim();
    }
    out.push({ row: i + 1, cells });
  }
  return out;
}

/** Keys that occur more than once in `keys` (empty keys ignored). */
function repeated(keys: readonly (string | null)[]): Set<string> {
  const seen = new Set<string>();
  const dup = new Set<string>();
  for (const key of keys) {
    if (key === null || key === '') continue;
    if (seen.has(key)) dup.add(key);
    seen.add(key);
  }
  return dup;
}

/** Validates the class attributes of one `DATI_CLASSI` row. */
function validateClass(
  cells: Record<ClassColumn, string>,
  yearStart: number,
): { value: ParsedClass | null; messages: string[] } {
  const messages: string[] = [];
  const year = cells.ANNO_SCOLASTICO;
  if (!YEAR_PATTERN.test(year) || Number(year) !== yearStart) {
    messages.push(
      `ANNO_SCOLASTICO deve essere ${yearStart} (primo anno dell'anno scolastico ${yearStart}/${yearStart + 1})`,
    );
  }
  if (!GRADE_PATTERN.test(cells.CLASSE)) {
    messages.push('CLASSE deve essere un numero intero da 1 a 5');
  }
  const section = cells.SEZIONE.toUpperCase();
  if (!SECTION_PATTERN.test(section)) {
    messages.push('SEZIONE deve contenere da 1 a 3 lettere');
  }
  const track = cells.INDIRIZZO;
  if (track.length > MAX_TRACK_LENGTH) {
    messages.push(`INDIRIZZO può contenere al massimo ${MAX_TRACK_LENGTH} caratteri`);
  }
  if (cells.IDENTIFICATIVO_UNIVOCO === '') {
    messages.push('IDENTIFICATIVO_UNIVOCO è obbligatorio');
  }
  const value = messages.length === 0 ? { grade: Number(cells.CLASSE), section, track } : null;
  return { value, messages };
}

/** Validates `DATI_CLASSI` and indexes its classes by identifier. */
function parseClasses(
  rows: DataRow<ClassColumn>[],
  yearStart: number,
  errors: RowError[],
): { index: ClassIndex; classes: ParsedClass[] } {
  const duplicated = repeated(rows.map((r) => idKey(r.cells.IDENTIFICATIVO_UNIVOCO)));
  const index: ClassIndex = { valid: new Map(), duplicated, invalid: new Set() };
  const distinct = new Map<string, ParsedClass>();
  for (const { row, cells } of rows) {
    const id = idKey(cells.IDENTIFICATIVO_UNIVOCO);
    const { value, messages } = validateClass(cells, yearStart);
    if (duplicated.has(id)) {
      messages.push(
        `IDENTIFICATIVO_UNIVOCO \u201c${cells.IDENTIFICATIVO_UNIVOCO}\u201d è usato in più righe`,
      );
    }
    if (value === null || messages.length > 0) {
      errors.push({ sheet: 'DATI_CLASSI', row, messages });
      if (id !== '') index.invalid.add(id);
      continue;
    }
    index.valid.set(id, value);
    const key = classKey(value);
    if (!distinct.has(key)) distinct.set(key, value);
  }
  return { index, classes: [...distinct.values()] };
}

/**
 * Identity of a class within a school year: grade, section and track (the
 * server's uniqueness rule, spec §3.6).
 */
export function classKey(c: ParsedClass): string {
  return `${c.grade}|${c.section}|${c.track}`;
}

/** The class a student row points to, or the reason it cannot be linked. */
function linkClass(
  raw: string,
  index: ClassIndex,
): { value: ParsedClass | null; message: string | null } {
  if (raw === '') return { value: null, message: null };
  const id = idKey(raw);
  const value = index.valid.get(id);
  if (value) return { value, message: null };
  if (index.duplicated.has(id)) {
    return {
      value: null,
      message: `La classe \u201c${raw}\u201d è usata in più righe di DATI_CLASSI`,
    };
  }
  if (index.invalid.has(id)) {
    return { value: null, message: `La classe \u201c${raw}\u201d non è valida in DATI_CLASSI` };
  }
  return { value: null, message: `La classe \u201c${raw}\u201d non esiste in DATI_CLASSI` };
}

function profileOf(cells: Record<StudentColumn, string>): StudentProfile {
  const profile: StudentProfile = {};
  if (cells.COGNOME) profile.last_name = cells.COGNOME;
  if (cells.NOME) profile.first_name = cells.NOME;
  if (cells.MAIL) profile.email = cells.MAIL;
  if (cells.CODICE_REGISTRO) profile.external_id = cells.CODICE_REGISTRO;
  return profile;
}

/** Normalised lookup value of a profile, as hashed by `lookupHmac`, or null. */
function lookupKey(profile: StudentProfile): string | null {
  const value = lookupValue(profile);
  return value === null ? null : normalizeLookupValue(value);
}

/** Validates `DATI_STUDENTI` against the classes. */
function parseStudents(
  rows: DataRow<StudentColumn>[],
  classes: ClassIndex,
  errors: RowError[],
): ParsedStudent[] {
  const profiles = rows.map((r) => profileOf(r.cells));
  const lookups = profiles.map(lookupKey);
  const duplicated = repeated(lookups);
  const students: ParsedStudent[] = [];
  rows.forEach(({ row, cells }, i) => {
    const profile = profiles[i];
    const messages: string[] = [];
    const link = linkClass(cells.IDENTIFICATIVO_CLASSE, classes);
    if (link.message) messages.push(link.message);
    const check = validateProfile(profile);
    if (check.errors._ === 'empty') {
      messages.push('Compila almeno uno tra COGNOME, NOME, MAIL e CODICE_REGISTRO');
    }
    if (check.errors.email === 'invalid_email') messages.push('MAIL non valida');
    const lookup = lookups[i];
    if (lookup !== null && duplicated.has(lookup)) {
      messages.push(
        profile.external_id
          ? 'CODICE_REGISTRO usato anche in un\u2019altra riga'
          : 'MAIL usata anche in un\u2019altra riga',
      );
    }
    if (messages.length > 0) errors.push({ sheet: 'DATI_STUDENTI', row, messages });
    else students.push({ row, profile, class: link.value });
  });
  return students;
}

/**
 * Validates the two import sheets of a workbook (spec §8).
 *
 * @param sheets every sheet of the workbook as a grid of text cells (row 0 is
 *   the header); sheets other than `DATI_CLASSI` and `DATI_STUDENTI` are ignored.
 * @param yearStart first year of the school year selected in the app (2026 for
 *   2026/2027): `ANNO_SCOLASTICO` must be equal to it.
 * @returns the preview; with file errors, no class, student or row error.
 */
export function parseImport(sheets: Record<string, string[][]>, yearStart: number): ImportPreview {
  const fileErrors: string[] = [];
  for (const name of IMPORT_SHEETS) {
    if (!Object.hasOwn(sheets, name)) fileErrors.push(`Manca il foglio \u201c${name}\u201d`);
  }
  const classSheet = sheets['DATI_CLASSI'] ?? [];
  const studentSheet = sheets['DATI_STUDENTI'] ?? [];
  const classCols = locateColumns('DATI_CLASSI', classSheet[0] ?? [], CLASS_COLUMNS);
  const studentCols = locateColumns('DATI_STUDENTI', studentSheet[0] ?? [], STUDENT_COLUMNS);
  // Missing columns are reported only for sheets that exist.
  if (Object.hasOwn(sheets, 'DATI_CLASSI') && 'errors' in classCols) {
    fileErrors.push(...classCols.errors);
  }
  if (Object.hasOwn(sheets, 'DATI_STUDENTI') && 'errors' in studentCols) {
    fileErrors.push(...studentCols.errors);
  }
  if (fileErrors.length > 0 || 'errors' in classCols || 'errors' in studentCols) {
    return { fileErrors, classes: [], students: [], rowErrors: [] };
  }

  const rowErrors: RowError[] = [];
  const { index, classes } = parseClasses(
    dataRows(classSheet, classCols.index),
    yearStart,
    rowErrors,
  );
  const students = parseStudents(dataRows(studentSheet, studentCols.index), index, rowErrors);
  return { fileErrors, classes, students, rowErrors };
}
