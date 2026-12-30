// Spec: docs/specs/fetta-1.md §5 (student-filters) and §6 (Studenti).
import { filledColumns, filterStudents, sortStudents, StudentRow } from './student-filters';

type Cls = StudentRow['classes'][number];

const c1A: Cls = { id: 'c-1a', grade: 1, section: 'A', track: 'Scientifico', name: '1A' };
const c1B: Cls = { id: 'c-1b', grade: 1, section: 'B', track: 'Classico', name: '1B' };
const c2A: Cls = { id: 'c-2a', grade: 2, section: 'A', track: 'Scientifico', name: '2A' };
const c3C: Cls = { id: 'c-3c', grade: 3, section: 'C', track: 'Linguistico', name: '3C' };

function row(
  id: string,
  last: string | undefined,
  first: string | undefined,
  classes: Cls[],
): StudentRow {
  return { id, profile: { last_name: last, first_name: first }, classes };
}

const rows: StudentRow[] = [
  row('s1', 'Rossi', 'Mario', [c1A]),
  row('s2', 'Bianchi', 'Anna', [c1B]),
  row('s3', '\u00c8rcole', 'Luca', [c2A]),
  row('s4', 'Rossetti', 'Carla', [c3C, c1B]), // in two classes
  row('s5', 'Brossi', 'Paolo', [c2A]),
  row('s6', 'Esposito', 'Giulia', []),
  row('s7', undefined, undefined, [c1A]), // email-only student
];

const ids = (rs: StudentRow[]) => rs.map((r) => r.id);

describe('filterStudents', () => {
  it('returns all rows with empty filters', () => {
    expect(ids(filterStudents(rows, {}))).toEqual(ids(rows));
  });

  it('treats an empty lastName as no filter', () => {
    expect(ids(filterStudents(rows, { lastName: '' }))).toEqual(ids(rows));
  });

  it('filters by grade', () => {
    expect(ids(filterStudents(rows, { grade: 1 }))).toEqual(['s1', 's2', 's4', 's7']);
  });

  it('filters by section', () => {
    expect(ids(filterStudents(rows, { section: 'A' }))).toEqual(['s1', 's3', 's5', 's7']);
  });

  it('filters by track', () => {
    expect(ids(filterStudents(rows, { track: 'Linguistico' }))).toEqual(['s4']);
  });

  it('finds one class by grade, section and track', () => {
    expect(ids(filterStudents(rows, { grade: 2, section: 'A' }))).toEqual(['s3', 's5']);
    expect(ids(filterStudents(rows, { grade: 1, section: 'A', track: 'Scientifico' }))).toEqual([
      's1',
      's7',
    ]);
  });

  it('matches a row if any of its classes matches', () => {
    expect(ids(filterStudents(rows, { grade: 1, section: 'B' }))).toEqual(['s2', 's4']);
    expect(ids(filterStudents(rows, { grade: 3 }))).toEqual(['s4']);
    expect(ids(filterStudents(rows, { track: 'Classico' }))).toEqual(['s2', 's4']);
  });

  it('wants one class to match grade, section and track together', () => {
    // s4 is in 3C Linguistico and 1B Classico.
    expect(ids(filterStudents(rows, { grade: 3, section: 'B' }))).toEqual([]);
    expect(ids(filterStudents(rows, { grade: 1, track: 'Linguistico' }))).toEqual([]);
    expect(ids(filterStudents(rows, { grade: 3, section: 'C', track: 'Linguistico' }))).toEqual([
      's4',
    ]);
  });

  it('excludes rows without classes when a class filter is set', () => {
    expect(ids(filterStudents(rows, { grade: 1 }))).not.toContain('s6');
    expect(ids(filterStudents(rows, { track: 'Scientifico' }))).not.toContain('s6');
  });

  it('lastName is a case-insensitive prefix match on last_name', () => {
    expect(ids(filterStudents(rows, { lastName: 'ros' }))).toEqual(['s1', 's4']);
    expect(ids(filterStudents(rows, { lastName: 'ROSSI' }))).toEqual(['s1']);
    expect(ids(filterStudents(rows, { lastName: 'rossi' }))).not.toContain('s5'); // Brossi: not a prefix
  });

  it('lastName is accent-insensitive in both directions', () => {
    expect(ids(filterStudents(rows, { lastName: 'erc' }))).toEqual(['s3']);
    expect(ids(filterStudents(rows, { lastName: '\u00e8r' }))).toEqual(['s3']);
    expect(ids(filterStudents(rows, { lastName: '\u00e9sp' }))).toEqual(['s6']);
  });

  it('lastName does not match rows without a last name', () => {
    expect(ids(filterStudents(rows, { lastName: 'm' }))).toEqual([]);
  });

  it('combines filters with AND', () => {
    expect(ids(filterStudents(rows, { grade: 1, lastName: 'ro' }))).toEqual(['s1', 's4']);
    expect(ids(filterStudents(rows, { grade: 2, section: 'A', lastName: 'b' }))).toEqual(['s5']);
    expect(ids(filterStudents(rows, { track: 'Scientifico', lastName: 'bia' }))).toEqual([]);
    expect(ids(filterStudents(rows, { grade: 2, section: 'B' }))).toEqual([]);
  });

  it('does not modify the input', () => {
    const before = ids(rows);
    filterStudents(rows, { grade: 1 });
    expect(ids(rows)).toEqual(before);
  });
});

describe('sortStudents', () => {
  it('sorts by last name with Italian collation, case- and accent-insensitive', () => {
    const input = [
      row('a', 'rossi', 'Mario', []),
      row('b', 'Esposito', 'Carla', []),
      row('c', '\u00c8rcole', 'Luca', []),
      row('d', 'Bianchi', 'Anna', []),
      row('e', 'Zanetti', 'Ugo', []),
      row('f', 'Ercolani', 'Sara', []),
    ];
    // Èrcole sorts with E; "Ercolani" < "Èrcole" because "a" < "e" at index 5.
    expect(ids(sortStudents(input))).toEqual(['d', 'f', 'c', 'b', 'a', 'e']);
  });

  it('places accented initials with their base letter, not after Z', () => {
    const input = [
      row('z', 'Zeta', 'A', []),
      row('e', '\u00c8rcole', 'A', []),
      row('f', 'Fabbri', 'A', []),
    ];
    expect(ids(sortStudents(input))).toEqual(['e', 'f', 'z']);
  });

  it('breaks ties on last name by first name', () => {
    const input = [
      row('1', 'Rossi', 'Mario', []),
      row('2', 'rossi', 'anna', []),
      row('3', 'Rossi', 'Carlo', []),
    ];
    expect(ids(sortStudents(input))).toEqual(['2', '3', '1']);
  });

  it('is case-insensitive', () => {
    const input = [
      row('1', 'bianchi', 'A', []),
      row('2', 'Alberti', 'A', []),
      row('3', 'Conti', 'A', []),
    ];
    expect(ids(sortStudents(input))).toEqual(['2', '1', '3']);
  });

  it('does not modify the input array', () => {
    const input = [row('1', 'Rossi', 'A', []), row('2', 'Bianchi', 'A', [])];
    const out = sortStudents(input);
    expect(ids(input)).toEqual(['1', '2']);
    expect(ids(out)).toEqual(['2', '1']);
  });
});

describe('sortStudents with a chosen order', () => {
  const byClass = (input: StudentRow[], direction: 'asc' | 'desc') =>
    ids(sortStudents(input, { key: 'class', direction }));
  const cls = (grade: number, section: string, track = ''): Cls => {
    const name = `${grade}${section}`;
    return { ...c1A, id: `c-${name}-${track}`, grade, section, track, name };
  };

  it('is by name ascending by default', () => {
    expect(sortStudents(rows.slice(0, 6))).toEqual(
      sortStudents(rows.slice(0, 6), { key: 'name', direction: 'asc' }),
    );
  });

  it('name descending reverses last and first names', () => {
    const input = [
      row('1', 'Rossi', 'Anna', []),
      row('2', 'Èrcole', 'Luca', []),
      row('3', 'rossi', 'Mario', []),
      row('4', 'Zeta', 'Ugo', []),
    ];
    expect(ids(sortStudents(input, { key: 'name', direction: 'desc' }))).toEqual([
      '4',
      '3',
      '1',
      '2',
    ]);
  });

  it('class: grade as a number, then section, then track with no track first', () => {
    const input = [
      row('10A', 'Alfa', 'A', [cls(10, 'A')]),
      row('2B', 'Beta', 'A', [cls(2, 'B')]),
      row('2A-sci', 'Gamma', 'A', [cls(2, 'A', 'Scientifico')]),
      row('2A-cla', 'Delta', 'A', [cls(2, 'A', 'Classico')]),
      row('2A', 'Epsilon', 'A', [cls(2, 'A')]),
      row('1C', 'Zeta', 'A', [cls(1, 'C')]),
    ];
    const ascending = ['1C', '2A', '2A-cla', '2A-sci', '2B', '10A'];
    expect(byClass(input, 'asc')).toEqual(ascending);
    expect(byClass(input, 'desc')).toEqual([...ascending].reverse());
  });

  it('a student with more classes counts with the first of them in both directions', () => {
    const input = [
      row('2A', 'Alfa', 'A', [c2A]),
      row('3C+1B', 'Beta', 'A', [c3C, c1B]),
      row('1A', 'Gamma', 'A', [c1A]),
    ];
    expect(byClass(input, 'asc')).toEqual(['1A', '3C+1B', '2A']);
    expect(byClass(input, 'desc')).toEqual(['2A', '3C+1B', '1A']);
  });

  it('students without a class are last, and ties are by name ascending, in both directions', () => {
    const input = [
      row('none-b', 'Bruni', 'A', []),
      row('1A-r2', 'Rossi', 'Mario', [c1A]),
      row('none-a', 'Alberti', 'A', []),
      row('2A', 'Conti', 'A', [c2A]),
      row('1A-r1', 'rossi', 'Anna', [c1A]),
      row('1A-b', 'Bianchi', 'Zoe', [c1A]),
    ];
    const first = ['1A-b', '1A-r1', '1A-r2'];
    expect(byClass(input, 'asc')).toEqual([...first, '2A', 'none-a', 'none-b']);
    expect(byClass(input, 'desc')).toEqual(['2A', ...first, 'none-a', 'none-b']);
  });

  it('keeps the input order of equal rows and does not modify the input', () => {
    const input = [
      row('z', 'Rossi', 'Anna', [c1A]),
      row('a', 'Rossi', 'Anna', [c1A]),
      row('m', 'Rossi', 'Anna', [c1A]),
    ];
    for (const key of ['name', 'class'] as const) {
      for (const direction of ['asc', 'desc'] as const) {
        const out = sortStudents(input, { key, direction });
        expect(ids(out)).toEqual(['z', 'a', 'm']);
        expect(out).not.toBe(input);
      }
    }
    const mixed = [row('1', 'Bianchi', 'A', [c1A]), row('2', 'Rossi', 'A', [c2A])];
    sortStudents(mixed, { key: 'class', direction: 'desc' });
    expect(ids(mixed)).toEqual(['1', '2']);
  });
});

describe('filledColumns', () => {
  const none = { classes: false, email: false, external_id: false };
  const withProfile = (id: string, profile: StudentRow['profile']): StudentRow => ({
    id,
    profile,
    classes: [],
  });

  it('is all false without rows', () => {
    expect(filledColumns([])).toEqual(none);
  });

  it('is all false when students have only a name', () => {
    expect(
      filledColumns([row('1', 'Rossi', 'Mario', []), row('2', 'Bianchi', 'Anna', [])]),
    ).toEqual(none);
  });

  it('reports each datum on its own', () => {
    expect(filledColumns([row('1', 'Rossi', 'Mario', [c1A])])).toEqual({ ...none, classes: true });
    expect(filledColumns([withProfile('1', { email: 'mario@example.org' })])).toEqual({
      ...none,
      email: true,
    });
    expect(filledColumns([withProfile('1', { external_id: 'R001' })])).toEqual({
      ...none,
      external_id: true,
    });
  });

  it('needs only one row with the datum, wherever it is', () => {
    const input = [
      row('1', 'Rossi', 'Mario', []),
      withProfile('2', { last_name: 'Bianchi', external_id: 'R002' }),
      withProfile('3', { last_name: 'Conti', email: 'conti@example.org' }),
      row('4', 'Verdi', 'Anna', [c2A]),
    ];
    const all = { classes: true, email: true, external_id: true };
    expect(filledColumns(input)).toEqual(all);
    expect(filledColumns([...input].reverse())).toEqual(all);
  });

  it('does not count blank values', () => {
    expect(
      filledColumns([
        withProfile('1', { last_name: 'Rossi', email: '', external_id: '' }),
        withProfile('2', { last_name: 'Bianchi', email: '  ', external_id: ' \t' }),
      ]),
    ).toEqual(none);
  });
});
