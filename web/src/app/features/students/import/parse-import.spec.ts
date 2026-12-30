// Spec: docs/specs/fetta-1.md §8 (Import da Excel) — parseImport(sheets, yearStart).
//
// Only the parts of ImportPreview fixed by §8 are asserted directly: fileErrors,
// classes.length, students.length and RowError {sheet, row, messages}.
// The content of ParsedClass / ParsedStudent is checked through buildImportRows
// in build-import.spec.ts, not here.
//
// Assumptions (not spelled out in §8):
// - one RowError per invalid row (its messages may be several);
// - `classes` holds the distinct valid classes of the file (one per triple),
//   and `students` holds only the valid students;
// - when there is a file error no class or student is returned;
// - for a duplicate IDENTIFICATIVO_UNIVOCO every row involved is invalid, as
//   §8 says for duplicate students;
// - the duplicate-student rule compares against every row of the file, even
//   rows that are invalid for other reasons (§8: «un'altra riga del file»).
import { parseImport, type ImportPreview } from './parse-import';

const YEAR = 2026;
const CLASS_HEADERS = [
  'ANNO_SCOLASTICO',
  'INDIRIZZO',
  'CLASSE',
  'SEZIONE',
  'IDENTIFICATIVO_UNIVOCO',
];
const STUDENT_HEADERS = ['IDENTIFICATIVO_CLASSE', 'COGNOME', 'NOME', 'MAIL', 'CODICE_REGISTRO'];

/** [anno, indirizzo, classe, sezione, identificativo] */
type ClassRow = [string, string, string, string, string];
/** [identificativo classe, cognome, nome, mail, codice registro] */
type StudentRow = [string, string, string, string, string];

const cls = (
  grade: string,
  section: string,
  id: string,
  track = '',
  year = String(YEAR),
): ClassRow => [year, track, grade, section, id];
const stu = (classId: string, last: string, first = '', email = '', ext = ''): StudentRow => [
  classId,
  last,
  first,
  email,
  ext,
];

function sheets(classes: string[][], students: string[][]): Record<string, string[][]> {
  return {
    DATI_CLASSI: [CLASS_HEADERS, ...classes],
    DATI_STUDENTI: [STUDENT_HEADERS, ...students],
  };
}

/** Sorted Excel row numbers with an error in `sheet`. */
function errorRows(p: ImportPreview, sheet: 'DATI_CLASSI' | 'DATI_STUDENTI'): number[] {
  return p.rowErrors
    .filter((e) => e.sheet === sheet)
    .map((e) => e.row)
    .sort((a, b) => a - b);
}

function expectNoErrors(p: ImportPreview): void {
  expect(p.fileErrors).toEqual([]);
  expect(p.rowErrors).toEqual([]);
}

describe('parseImport · file errors', () => {
  it('accepts a well-formed file', () => {
    const p = parseImport(sheets([cls('1', 'A', 'C1')], [stu('C1', 'Alfa', 'Uno')]), YEAR);
    expectNoErrors(p);
    expect(p.classes.length).toBe(1);
    expect(p.students.length).toBe(1);
  });

  it('accepts sheets with only the header row', () => {
    const p = parseImport(sheets([], []), YEAR);
    expectNoErrors(p);
    expect(p.classes.length).toBe(0);
    expect(p.students.length).toBe(0);
  });

  it('reports a missing DATI_CLASSI sheet', () => {
    const p = parseImport({ DATI_STUDENTI: [STUDENT_HEADERS, stu('', 'Alfa')] }, YEAR);
    expect(p.fileErrors).toContain('Manca il foglio \u201cDATI_CLASSI\u201d');
    expect(p.students.length).toBe(0);
  });

  it('reports a missing DATI_STUDENTI sheet', () => {
    const p = parseImport({ DATI_CLASSI: [CLASS_HEADERS, cls('1', 'A', 'C1')] }, YEAR);
    expect(p.fileErrors).toContain('Manca il foglio \u201cDATI_STUDENTI\u201d');
    expect(p.students.length).toBe(0);
  });

  it('reports both missing sheets', () => {
    const p = parseImport({ ISTRUZIONI: [['testo']] }, YEAR);
    expect(p.fileErrors).toContain('Manca il foglio \u201cDATI_CLASSI\u201d');
    expect(p.fileErrors).toContain('Manca il foglio \u201cDATI_STUDENTI\u201d');
  });

  it('matches sheet names exactly', () => {
    const p = parseImport(
      { dati_classi: [CLASS_HEADERS], DATI_STUDENTI: [STUDENT_HEADERS, stu('', 'Alfa')] },
      YEAR,
    );
    expect(p.fileErrors).toContain('Manca il foglio \u201cDATI_CLASSI\u201d');
  });

  it('ignores other sheets', () => {
    const p = parseImport(
      { ...sheets([], [stu('', 'Alfa')]), ISTRUZIONI: [['qualunque'], ['cosa']], ALTRO: [] },
      YEAR,
    );
    expectNoErrors(p);
    expect(p.students.length).toBe(1);
  });

  for (const col of CLASS_HEADERS) {
    it(`reports the missing column ${col} in DATI_CLASSI`, () => {
      const headers = CLASS_HEADERS.filter((h) => h !== col);
      const p = parseImport(
        { DATI_CLASSI: [headers], DATI_STUDENTI: [STUDENT_HEADERS, stu('', 'Alfa')] },
        YEAR,
      );
      expect(p.fileErrors).toContain(
        `Manca la colonna \u201c${col}\u201d nel foglio \u201cDATI_CLASSI\u201d`,
      );
      expect(p.students.length).toBe(0);
    });
  }

  for (const col of STUDENT_HEADERS) {
    it(`reports the missing column ${col} in DATI_STUDENTI`, () => {
      const headers = STUDENT_HEADERS.filter((h) => h !== col);
      const p = parseImport({ DATI_CLASSI: [CLASS_HEADERS], DATI_STUDENTI: [headers] }, YEAR);
      expect(p.fileErrors).toContain(
        `Manca la colonna \u201c${col}\u201d nel foglio \u201cDATI_STUDENTI\u201d`,
      );
      expect(p.students.length).toBe(0);
    });
  }

  it('does not accept the old name of CODICE_REGISTRO', () => {
    const headers = STUDENT_HEADERS.map((h) =>
      h === 'CODICE_REGISTRO' ? 'IDENTIFICATIVO_ESTERNO' : h,
    );
    const p = parseImport(
      { DATI_CLASSI: [CLASS_HEADERS], DATI_STUDENTI: [headers, stu('', 'Alfa', '', '', 'X1')] },
      YEAR,
    );
    expect(p.fileErrors).toEqual([
      'Manca la colonna \u201cCODICE_REGISTRO\u201d nel foglio \u201cDATI_STUDENTI\u201d',
    ]);
    expect(p.students.length).toBe(0);
  });

  it('reports a sheet without a header row as missing its columns', () => {
    const p = parseImport({ DATI_CLASSI: [], DATI_STUDENTI: [STUDENT_HEADERS] }, YEAR);
    expect(p.fileErrors).toContain(
      'Manca la colonna \u201cANNO_SCOLASTICO\u201d nel foglio \u201cDATI_CLASSI\u201d',
    );
  });
});

describe('parseImport · headers', () => {
  it('finds headers in any order, ignoring case and surrounding spaces', () => {
    const p = parseImport(
      {
        DATI_CLASSI: [
          [' identificativo_univoco ', 'Sezione', 'classe', '  INDIRIZZO', 'Anno_Scolastico '],
          ['C1', 'B', '2', 'Musicale', String(YEAR)],
        ],
        DATI_STUDENTI: [
          ['mail ', 'Codice_Registro', ' nome', 'COGNOME', 'identificativo_classe'],
          ['alfa@example.org', 'X1', 'Uno', 'Alfa', 'C1'],
        ],
      },
      YEAR,
    );
    expectNoErrors(p);
    expect(p.classes.length).toBe(1);
    expect(p.students.length).toBe(1);
  });

  it('ignores extra columns', () => {
    const p = parseImport(
      {
        DATI_CLASSI: [
          ['NOTE', ...CLASS_HEADERS, 'ALTRO'],
          ['nota interna', ...cls('1', 'A', 'C1'), 'x'],
        ],
        DATI_STUDENTI: [
          ['CODICE_FISCALE', ...STUDENT_HEADERS, 'TELEFONO'],
          ['SNTALF00A00A000A', ...stu('C1', 'Alfa', 'Uno'), '000 0000000'],
        ],
      },
      YEAR,
    );
    expectNoErrors(p);
    expect(p.students.length).toBe(1);
  });
});

describe('parseImport · rows', () => {
  it('numbers rows as in Excel: header is row 1, first data row is row 2', () => {
    const p = parseImport(
      sheets(
        [cls('1', 'A', 'C1'), cls('9', 'A', 'C2'), cls('2', 'A', 'C3')],
        [stu('C1', 'Alfa'), stu('C1', 'Beta'), stu('C1', ''), stu('C1', 'Gamma')],
      ),
      YEAR,
    );
    expect(errorRows(p, 'DATI_CLASSI')).toEqual([3]);
    expect(errorRows(p, 'DATI_STUDENTI')).toEqual([4]);
    expect(p.rowErrors.length).toBe(2);
    for (const e of p.rowErrors) expect(e.messages.length).toBeGreaterThan(0);
    expect(p.students.length).toBe(3);
  });

  it('stops at the first fully empty row', () => {
    const p = parseImport(
      sheets(
        [cls('1', 'A', 'C1'), ['', '', '', '', ''], cls('2', 'B', 'C2'), cls('9', 'Z', 'C3')],
        [stu('C1', 'Alfa'), ['  ', '', '', '', ''], stu('C2', 'Beta'), stu('', '')],
      ),
      YEAR,
    );
    expectNoErrors(p);
    expect(p.classes.length).toBe(1);
    expect(p.students.length).toBe(1);
  });

  it('stops at an empty (zero-length) row', () => {
    const p = parseImport(
      sheets([cls('1', 'A', 'C1'), []], [stu('', 'Alfa'), [], stu('', '')]),
      YEAR,
    );
    expectNoErrors(p);
    expect(p.students.length).toBe(1);
  });

  it('treats missing trailing cells as empty', () => {
    const p = parseImport(
      sheets(
        [cls('1', 'A', 'C1')],
        [
          ['C1', 'Alfa'],
          ['', '', 'Uno'],
        ],
      ),
      YEAR,
    );
    expectNoErrors(p);
    expect(p.students.length).toBe(2);
  });

  it('trims cells', () => {
    const p = parseImport(
      sheets(
        [[` ${YEAR} `, '  Musicale  ', ' 3 ', ' c ', '  C1  ']],
        [['C1', '  Alfa ', ' Uno ', '  alfa@example.org ', ' X1 ']],
      ),
      YEAR,
    );
    expectNoErrors(p);
    expect(p.classes.length).toBe(1);
    expect(p.students.length).toBe(1);
  });
});

describe('parseImport · DATI_CLASSI', () => {
  it('requires ANNO_SCOLASTICO to be the first year of the current school year', () => {
    const p = parseImport(
      sheets(
        [
          cls('1', 'A', 'C1', '', String(YEAR)),
          cls('1', 'B', 'C2', '', String(YEAR - 1)),
          cls('1', 'C', 'C3', '', String(YEAR + 1)),
          cls('1', 'D', 'C4', '', `${YEAR}/${YEAR + 1}`),
          cls('1', 'E', 'C5', '', ''),
          cls('1', 'F', 'C6', '', 'duemila'),
        ],
        [stu('C1', 'Alfa')],
      ),
      YEAR,
    );
    expect(errorRows(p, 'DATI_CLASSI')).toEqual([3, 4, 5, 6, 7]);
    expect(p.classes.length).toBe(1);
  });

  // yearStart is the first year of the school year selected in the app, not the
  // calendar year of the import (in February 2027 the year 2026/2027 still wants 2026).
  it('uses the yearStart argument', () => {
    const rows = sheets([cls('1', 'A', 'C1', '', '2031')], [stu('C1', 'Alfa')]);
    expect(errorRows(parseImport(rows, 2031), 'DATI_CLASSI')).toEqual([]);
    expect(errorRows(parseImport(rows, 2030), 'DATI_CLASSI')).toEqual([2]);
  });

  it('requires CLASSE to be an integer from 1 to 5', () => {
    const p = parseImport(
      sheets(
        [
          cls('1', 'A', 'C1'),
          cls('5', 'A', 'C2'),
          cls('0', 'A', 'C3'),
          cls('6', 'A', 'C4'),
          cls('2.5', 'A', 'C5'),
          cls('due', 'A', 'C6'),
          cls('', 'A', 'C7'),
          cls('-1', 'A', 'C8'),
        ],
        [stu('C1', 'Alfa'), stu('C2', 'Beta')],
      ),
      YEAR,
    );
    expect(errorRows(p, 'DATI_CLASSI')).toEqual([4, 5, 6, 7, 8, 9]);
    expect(p.classes.length).toBe(2);
  });

  it('accepts 1–3 letters in SEZIONE, case-insensitively, and rejects anything else', () => {
    const p = parseImport(
      sheets(
        [
          cls('1', 'a', 'C1'),
          cls('1', 'Bc', 'C2'),
          cls('1', 'XYZ', 'C3'),
          cls('1', 'ABCD', 'C4'),
          cls('1', 'A1', 'C5'),
          cls('1', '', 'C6'),
          cls('1', 'A B', 'C7'),
          cls('1', '1', 'C8'),
        ],
        [stu('C1', 'Alfa'), stu('C2', 'Beta'), stu('C3', 'Gamma')],
      ),
      YEAR,
    );
    expect(errorRows(p, 'DATI_CLASSI')).toEqual([5, 6, 7, 8, 9]);
    expect(p.classes.length).toBe(3);
    expect(p.students.length).toBe(3);
  });

  it('accepts INDIRIZZO up to 60 characters (empty allowed)', () => {
    const p = parseImport(
      sheets(
        [
          cls('1', 'A', 'C1', ''),
          cls('1', 'A', 'C2', 'x'.repeat(60)),
          cls('1', 'A', 'C3', 'x'.repeat(61)),
        ],
        [stu('C1', 'Alfa'), stu('C2', 'Beta')],
      ),
      YEAR,
    );
    expect(errorRows(p, 'DATI_CLASSI')).toEqual([4]);
    expect(p.classes.length).toBe(2);
  });

  it('counts INDIRIZZO length after trim', () => {
    const p = parseImport(
      sheets([cls('1', 'A', 'C1', `  ${'x'.repeat(60)}  `)], [stu('C1', 'Alfa')]),
      YEAR,
    );
    expectNoErrors(p);
  });

  it('requires IDENTIFICATIVO_UNIVOCO', () => {
    const p = parseImport(
      sheets([cls('1', 'A', 'C1'), cls('1', 'B', '')], [stu('C1', 'Alfa')]),
      YEAR,
    );
    expect(errorRows(p, 'DATI_CLASSI')).toEqual([3]);
  });

  it('rejects every row sharing an IDENTIFICATIVO_UNIVOCO (trimmed, case-insensitive)', () => {
    const p = parseImport(
      sheets(
        [cls('1', 'A', 'C1'), cls('1', 'B', 'dup'), cls('2', 'A', 'C3'), cls('3', 'A', ' DUP ')],
        [stu('C1', 'Alfa'), stu('C3', 'Beta')],
      ),
      YEAR,
    );
    expect(errorRows(p, 'DATI_CLASSI')).toEqual([3, 5]);
    expect(p.classes.length).toBe(2);
    expect(p.students.length).toBe(2);
  });

  it('treats the same (grade, section, track) under two identifiers as one class', () => {
    const p = parseImport(
      sheets(
        [
          cls('1', 'A', 'C1', 'Musicale'),
          cls('1', 'a', 'C2', 'Musicale'),
          cls(' 1 ', 'A', 'C3', ' Musicale '),
        ],
        [stu('C1', 'Alfa'), stu('C2', 'Beta'), stu('C3', 'Gamma')],
      ),
      YEAR,
    );
    expectNoErrors(p);
    expect(p.classes.length).toBe(1);
    expect(p.students.length).toBe(3);
  });

  it('treats the same grade and section with different tracks as different classes', () => {
    const p = parseImport(
      sheets(
        [
          cls('1', 'A', 'C1', 'Musicale'),
          cls('1', 'A', 'C2', 'Linguistico'),
          cls('1', 'A', 'C3', ''),
        ],
        [stu('C1', 'Alfa'), stu('C2', 'Beta'), stu('C3', 'Gamma')],
      ),
      YEAR,
    );
    expectNoErrors(p);
    expect(p.classes.length).toBe(3);
  });
});

describe('parseImport · DATI_STUDENTI', () => {
  const classes = [cls('1', 'A', 'C1'), cls('2', 'B', 'C2'), cls('9', 'A', 'BAD')];

  it('accepts a student without a class', () => {
    const p = parseImport(sheets(classes, [stu('', 'Alfa'), stu('   ', 'Beta')]), YEAR);
    expect(errorRows(p, 'DATI_STUDENTI')).toEqual([]);
    expect(p.students.length).toBe(2);
  });

  it('links IDENTIFICATIVO_CLASSE after trim and without case', () => {
    const p = parseImport(sheets(classes, [stu(' c1 ', 'Alfa'), stu('c2', 'Beta')]), YEAR);
    expect(errorRows(p, 'DATI_STUDENTI')).toEqual([]);
    expect(p.students.length).toBe(2);
  });

  it('rejects an unknown class identifier', () => {
    const p = parseImport(sheets(classes, [stu('C1', 'Alfa'), stu('NOPE', 'Beta')]), YEAR);
    expect(errorRows(p, 'DATI_STUDENTI')).toEqual([3]);
    expect(p.students.length).toBe(1);
  });

  it('rejects a class identifier that points to an invalid class row', () => {
    const p = parseImport(sheets(classes, [stu('BAD', 'Alfa'), stu('C1', 'Beta')]), YEAR);
    expect(errorRows(p, 'DATI_CLASSI')).toEqual([4]);
    expect(errorRows(p, 'DATI_STUDENTI')).toEqual([2]);
    expect(p.students.length).toBe(1);
  });

  it('rejects a class identifier that is duplicated in DATI_CLASSI', () => {
    const p = parseImport(
      sheets([cls('1', 'A', 'D'), cls('2', 'A', 'd')], [stu('D', 'Alfa'), stu('', 'Beta')]),
      YEAR,
    );
    expect(errorRows(p, 'DATI_STUDENTI')).toEqual([2]);
    expect(p.students.length).toBe(1);
  });

  it('requires at least one of COGNOME, NOME, MAIL, CODICE_REGISTRO', () => {
    const p = parseImport(
      sheets(classes, [
        stu('C1', '', '', '', ''),
        stu('C1', '  ', ' ', ' ', '  '),
        stu('C1', 'Alfa'),
        stu('C1', '', 'Uno'),
        stu('C1', '', '', 'solo.mail@example.org'),
        stu('C1', '', '', '', 'X9'),
      ]),
      YEAR,
    );
    expect(errorRows(p, 'DATI_STUDENTI')).toEqual([2, 3]);
    expect(p.students.length).toBe(4);
  });

  it('rejects an invalid MAIL', () => {
    const p = parseImport(
      sheets(classes, [
        stu('', 'Alfa', '', 'alfa@example.org'),
        stu('', 'Beta', '', 'beta@example'),
        stu('', 'Gamma', '', 'gamma@@example.org'),
        stu('', 'Delta', '', '@example.org'),
        stu('', 'Epsilon', '', 'epsilon.example.org'),
        stu('', 'Zeta', '', 'zeta@'),
      ]),
      YEAR,
    );
    expect(errorRows(p, 'DATI_STUDENTI')).toEqual([3, 4, 5, 6, 7]);
    expect(p.students.length).toBe(1);
  });

  it('rejects every row sharing a CODICE_REGISTRO (normalised as in lookupHmac)', () => {
    const p = parseImport(
      sheets(classes, [
        stu('C1', 'Alfa', '', '', 'R-001'),
        stu('C1', 'Beta', '', '', 'R-002'),
        stu('C2', 'Gamma', '', '', ' r-001 '),
        stu('C2', 'Delta', '', '', 'R-003'),
        stu('C2', 'Epsilon', '', '', 'R-001'),
      ]),
      YEAR,
    );
    expect(errorRows(p, 'DATI_STUDENTI')).toEqual([2, 4, 6]);
    expect(p.students.length).toBe(2);
  });

  it('collapses inner whitespace when comparing identifiers', () => {
    const p = parseImport(
      sheets(classes, [stu('', 'Alfa', '', '', 'AB  12'), stu('', 'Beta', '', '', 'ab 12')]),
      YEAR,
    );
    expect(errorRows(p, 'DATI_STUDENTI')).toEqual([2, 3]);
  });

  it('rejects every row sharing a MAIL when there is no CODICE_REGISTRO', () => {
    const p = parseImport(
      sheets(classes, [
        stu('', 'Alfa', '', 'stesso@example.org'),
        stu('', 'Beta', '', 'altro@example.org'),
        stu('', 'Gamma', '', ' STESSO@Example.org '),
      ]),
      YEAR,
    );
    expect(errorRows(p, 'DATI_STUDENTI')).toEqual([2, 4]);
    expect(p.students.length).toBe(1);
  });

  it('identifies a student by CODICE_REGISTRO before MAIL (lookupValue)', () => {
    // Same email, different external ids: different students.
    // Same email, one without external id: 'ext:…' and 'email:…' differ, so no clash.
    const p = parseImport(
      sheets(classes, [
        stu('', 'Alfa', '', 'condivisa@example.org', 'E1'),
        stu('', 'Beta', '', 'condivisa@example.org', 'E2'),
        stu('', 'Gamma', '', 'condivisa@example.org', ''),
      ]),
      YEAR,
    );
    expect(errorRows(p, 'DATI_STUDENTI')).toEqual([]);
    expect(p.students.length).toBe(3);
  });

  it('does not deduplicate rows without external id or email', () => {
    const p = parseImport(
      sheets(classes, [stu('C1', 'Alfa', 'Uno'), stu('C1', 'Alfa', 'Uno')]),
      YEAR,
    );
    expect(errorRows(p, 'DATI_STUDENTI')).toEqual([]);
    expect(p.students.length).toBe(2);
  });

  it('applies the duplicate rule also against a row that is invalid for another reason', () => {
    // §8: a row is invalid if its lookupValue is used by another row of the file,
    // whatever the state of that other row.
    const p = parseImport(
      sheets(classes, [stu('NOPE', 'Alfa', '', '', 'K1'), stu('C1', 'Beta', '', '', 'K1')]),
      YEAR,
    );
    expect(errorRows(p, 'DATI_STUDENTI')).toEqual([2, 3]);
    expect(p.students.length).toBe(0);
  });

  it('reports one row error per invalid row with all its reasons', () => {
    const p = parseImport(sheets(classes, [stu('NOPE', 'Alfa', '', 'non-valida')]), YEAR);
    const errs = p.rowErrors.filter((e) => e.sheet === 'DATI_STUDENTI');
    expect(errs.length).toBe(1);
    expect(errs[0].row).toBe(2);
    expect(errs[0].messages.length).toBeGreaterThanOrEqual(2);
  });
});

describe('parseImport · numbers', () => {
  it('accepts numeric-like strings for ANNO_SCOLASTICO and CLASSE', () => {
    // read-workbook returns every cell as text; a numeric cell arrives as e.g. "2026" or "3".
    const p = parseImport(
      sheets([[String(YEAR), '', '3', 'A', '101']], [['101', 'Alfa', '', '', '12345']]),
      YEAR,
    );
    expectNoErrors(p);
    expect(p.classes.length).toBe(1);
    expect(p.students.length).toBe(1);
  });
});
