// Spec: docs/specs/modelli-iniziativa.md §6 (file for Google), §6.3 (check before
// saving), §9 (exports).
import { formatAiId, generateAiId, generateInitialPassword } from '../../../../core/crypto';
import type { AccountRow, AccountsFileOptions } from '../initiative-template';
import { GOOGLE_HEADER } from './google-file';
import { GOOGLE_WORKSPACE } from './google-workspace';

type Kind = 'accounts' | 'withdrawal';
const KINDS: Kind[] = ['accounts', 'withdrawal'];

const HEADER =
  'First Name [Required],Last Name [Required],Email Address [Required],Password [Required],Password Hash Function [UPLOAD ONLY],Org Unit Path [Required],New Primary Email [UPLOAD ONLY],Recovery Email,Home Secondary Email,Work Secondary Email,Recovery Phone [MUST BE IN THE E.164 FORMAT],Work Phone,Home Phone,Mobile Phone,Work Address,Home Address,Employee ID,Employee Type,Employee Title,Manager Email,Department,Cost Center,Building ID,Floor Name,Floor Section,Change Password at Next Sign-In,New Status [UPLOAD ONLY],New Licenses [UPLOAD ONLY],Advanced Protection Program enrollment';
const COLUMNS = HEADER.split(',');
const FIRST = 'First Name [Required]';
const LAST = 'Last Name [Required]';
const EMAIL = 'Email Address [Required]';
const PASSWORD = 'Password [Required]';
const UNIT = 'Org Unit Path [Required]';
const RECOVERY = 'Recovery Email';
const CHANGE = 'Change Password at Next Sign-In';
const STATUS = 'New Status [UPLOAD ONLY]';

const BOM = '\uFEFF';
const SUFFIX = '@ia.scuola.example';
const SYL_1 = 'tupot-ruroz-babad-bamag-zuris-ropim-linih-gamib';
const SYL_2 = 'babad-bamag-bibaj-bimal-boban-bomar-bubat-bumaz';
const PW_1 = 'Ab3dEf7hJm9n';
const PW_2 = 'Qr4tYa5bDe6f';
const LABEL = 'Laboratorio di scrittura';
const MAILBOX = 'recupero@scuola.example';

const options = (
  params: Partial<Record<'org_unit' | 'account_label' | 'recovery_email', string>> = {},
  shape: Partial<Pick<AccountsFileOptions, 'format' | 'prefix' | 'suffix'>> = {},
): AccountsFileOptions => ({
  format: 'syllables',
  prefix: '',
  suffix: SUFFIX,
  ...shape,
  params: {
    services: ['gemini'],
    org_unit: '/IA/Studenti',
    account_label: LABEL,
    recovery_email: MAILBOX,
    ...params,
  },
});
const O = options();
const ROWS: AccountRow[] = [
  { aiId: SYL_1 + SUFFIX, password: PW_1 },
  { aiId: SYL_2 + SUFFIX, password: PW_2 },
];

const build = (kind: Kind, rows: AccountRow[], o: AccountsFileOptions) =>
  kind === 'accounts'
    ? GOOGLE_WORKSPACE.accountsFile(rows, o)
    : GOOGLE_WORKSPACE.withdrawalFile(rows, o);

// The expected files are written here, not taken from the module: the check is
// tried on them alone.

type Cells = Record<string, string>;
const line = (cells: Cells) => COLUMNS.map((c) => cells[c] ?? '').join(',');
const file = (rows: Cells[], header = HEADER) => [header, ...rows.map(line), ''].join('\r\n');

/** The two rows of ROWS as they must be in a file of `kind`. */
const cellsOf = (kind: Kind): [Cells, Cells] => {
  const row = (first: string, email: string, password: string): Cells => ({
    [FIRST]: first,
    [LAST]: LABEL,
    [EMAIL]: email,
    [UNIT]: '/IA/Studenti',
    ...(kind === 'accounts'
      ? { [PASSWORD]: password, [RECOVERY]: MAILBOX, [CHANGE]: 'TRUE' }
      : { [PASSWORD]: '****', [STATUS]: 'Suspended' }),
  });
  return [row('tupot', SYL_1 + SUFFIX, PW_1), row('babad', SYL_2 + SUFFIX, PW_2)];
};
const good = (kind: Kind) => file(cellsOf(kind));
/** The good file with some cells of one row changed. */
const altered = (kind: Kind, index: 0 | 1, change: Cells) => {
  const rows = cellsOf(kind);
  rows[index] = { ...rows[index], ...change };
  return file(rows);
};

const expectOk = (csv: string, kind: Kind, o = O) => {
  const r = GOOGLE_WORKSPACE.check(csv, kind, o);
  expect(r.problems).toEqual([]);
  expect(r.ok).toBe(true);
};
const expectBad = (csv: string, kind: Kind, o = O, what = '') => {
  const r = GOOGLE_WORKSPACE.check(csv, kind, o);
  expect(r.ok, what || csv).toBe(false);
  expect(r.problems.length).toBeGreaterThan(0);
};
/** On the first row alone and on the second one alone. */
const expectBadCells = (kind: Kind, change: Cells) => {
  for (const index of [0, 1] as const) {
    expectBad(altered(kind, index, change), kind, O, `row ${index}: ${JSON.stringify(change)}`);
  }
};

describe('GOOGLE_HEADER', () => {
  it('is the one of the template of Google: 29 columns, no BOM, no line end', () => {
    expect(GOOGLE_HEADER).toBe(HEADER);
    expect(GOOGLE_HEADER.split(',')).toHaveLength(29);
  });
});

describe('accountsFile', () => {
  it('known values', () => {
    expect(GOOGLE_WORKSPACE.accountsFile(ROWS, O)).toBe(
      `${HEADER}\r\n` +
        `tupot,${LABEL},${SYL_1}${SUFFIX},${PW_1},,/IA/Studenti,,${MAILBOX},,,,,,,,,,,,,,,,,,TRUE,,,\r\n` +
        `babad,${LABEL},${SYL_2}${SUFFIX},${PW_2},,/IA/Studenti,,${MAILBOX},,,,,,,,,,,,,,,,,,TRUE,,,\r\n`,
    );
  });

  it('leaves the recovery email empty when there is none', () => {
    const [first] = cellsOf('accounts');
    expect(GOOGLE_WORKSPACE.accountsFile([ROWS[0]!], options({ recovery_email: '' }))).toBe(
      file([{ ...first, [RECOVERY]: '' }]),
    );
  });
});

describe('withdrawalFile', () => {
  it('known values: password ****, status Suspended, no recovery email', () => {
    const expected =
      `${HEADER}\r\n` +
      `tupot,${LABEL},${SYL_1}${SUFFIX},****,,/IA/Studenti,,,,,,,,,,,,,,,,,,,,,Suspended,,\r\n` +
      `babad,${LABEL},${SYL_2}${SUFFIX},****,,/IA/Studenti,,,,,,,,,,,,,,,,,,,,,Suspended,,\r\n`;
    const withoutPasswords = ROWS.map(({ aiId }) => ({ aiId }));
    expect(GOOGLE_WORKSPACE.withdrawalFile(withoutPasswords, O)).toBe(expected);
    // A password that is there anyway does not get into the file.
    expect(GOOGLE_WORKSPACE.withdrawalFile(ROWS, O)).toBe(expected);
  });
});

describe.each(KINDS)('format of the file: %s', (kind) => {
  it('29 columns on every line, CRLF, no quotes', () => {
    const csv = build(kind, ROWS, O);
    expect(csv.endsWith('\r\n')).toBe(true);
    expect(csv.replace(/\r\n/g, '')).not.toMatch(/[\r\n"]/);
    const lines = csv.slice(0, -2).split('\r\n');
    expect(lines).toHaveLength(3);
    for (const l of lines) expect(l.split(',')).toHaveLength(29);
  });

  it('BOM only with characters outside ASCII', () => {
    expect(build(kind, ROWS, O).startsWith(BOM)).toBe(false);
    for (const params of [{ account_label: 'Attività' }, { org_unit: '/IA/Città' }]) {
      const csv = build(kind, ROWS, options(params));
      expect(csv.startsWith(`${BOM}${HEADER}\r\n`)).toBe(true);
      expect(csv.lastIndexOf(BOM)).toBe(0);
      expect(csv).toContain(Object.values(params)[0]);
    }
  });

  it('the first name is the first group, without the prefix', () => {
    for (const [format, prefix, digits, first] of [
      ['syllables', 'lab-', SYL_1, 'tupot'],
      ['syllables', 'lab', SYL_1, 'tupot'],
      ['syllables', 'a-b_c-', SYL_1, 'tupot'],
      ['hex', '', 'deadbeef-0001-0203-fedc-ba9876543210', 'deadbeef'],
      ['hex', '26-', 'deadbeef-0001-0203-fedc-ba9876543210', 'deadbeef'],
    ] as const) {
      const o = options({}, { format, prefix });
      const csv = build(kind, [{ aiId: prefix + digits + SUFFIX, password: PW_1 }], o);
      const cells = csv.split('\r\n')[1]!.split(',');
      expect(cells[0], prefix).toBe(first);
      expect(cells[2]).toBe(prefix + digits + SUFFIX);
      expectOk(csv, kind, o);
    }
  });
});

describe.each(KINDS)('check accepts: %s', (kind) => {
  it('the known file', () => {
    expectOk(good(kind), kind);
  });

  it('the files of the module', () => {
    for (const format of ['syllables', 'hex'] as const) {
      for (const prefix of ['', 'lab-', '0123456789abcde-']) {
        for (const params of [
          {},
          { recovery_email: '' },
          { account_label: 'Attività di prova', org_unit: '/Città/IA' },
        ]) {
          const o = options(params, { format, prefix });
          const rows = Array.from({ length: 20 }, () => ({
            aiId: formatAiId(generateAiId(), format, prefix, SUFFIX),
            password: generateInitialPassword(),
          }));
          expectOk(build(kind, rows, o), kind, o);
        }
      }
    }
  });
});

describe.each(KINDS)('check rejects: %s', (kind) => {
  it('a wrong or missing header', () => {
    const rows = cellsOf(kind);
    const swapped = [COLUMNS[1], COLUMNS[0], ...COLUMNS.slice(2)].join(',');
    for (const header of [
      HEADER.toLowerCase(),
      HEADER.replace('Recovery Email', 'Recovery E-mail'),
      swapped,
      COLUMNS.slice(0, 28).join(','),
      `${HEADER},Note`,
      ` ${HEADER}`,
      'username,password',
      '',
    ]) {
      expectBad(file(rows, header), kind, O, `header: ${header}`);
    }
    expectBad(`${rows.map(line).join('\r\n')}\r\n`, kind);
    expectBad('', kind);
  });

  it('a missing or an extra column', () => {
    const [first, second] = cellsOf(kind).map(line) as [string, string];
    for (const bad of [
      second.slice(0, -1), // 28 columns
      `${second},`, // 30 columns
      `${second},Rossi`,
      `,${second}`,
      second.replace(LABEL, `${LABEL},3A`),
    ]) {
      expectBad(`${[HEADER, first, bad].join('\r\n')}\r\n`, kind, O, bad);
      expectBad(`${[HEADER, bad, first].join('\r\n')}\r\n`, kind, O, bad);
    }
  });

  it('an unused column that is filled', () => {
    const used = Object.keys(cellsOf(kind)[0]);
    const unused = COLUMNS.filter((c) => !used.includes(c));
    expect(unused).toHaveLength(kind === 'accounts' ? 22 : 23);
    for (const column of unused) {
      expectBadCells(kind, { [column]: 'x' });
      expectBadCells(kind, { [column]: ' ' });
    }
  });

  it('an address that is not a pseudonym of the initiative', () => {
    for (const email of [
      '',
      'mario.rossi@ia.scuola.example',
      'tupot@ia.scuola.example',
      SYL_1, // no domain
      `${SYL_1}@altra.scuola.example`,
      `lab-${SYL_1}${SUFFIX}`, // a prefix that is not expected
      `${SYL_1.toUpperCase()}${SUFFIX}`,
      `${SYL_1.slice(0, -6)}${SUFFIX}`, // 7 groups
      `deadbeef-0001-0203-fedc-ba9876543210${SUFFIX}`,
    ]) {
      expectBadCells(kind, { [EMAIL]: email });
    }
  });

  it('a first name that is not the first group of that row', () => {
    // The one of the other row, on one row only and on both.
    expectBad(altered(kind, 0, { [FIRST]: 'babad' }), kind);
    expectBad(altered(kind, 1, { [FIRST]: 'tupot' }), kind);
    const [first, second] = cellsOf(kind);
    expectBad(
      file([
        { ...first, [FIRST]: 'babad' },
        { ...second, [FIRST]: 'tupot' },
      ]),
      kind,
    );
    // The second group, another case, a longer text, a name.
    for (const name of ['', 'ruroz', 'TUPOT', 'tupot-ruroz', 'tupot ', 'Maria']) {
      expectBadCells(kind, { [FIRST]: name });
    }
  });

  it('a first name with the prefix', () => {
    const o = options({}, { prefix: 'lab-' });
    const [first] = cellsOf(kind);
    const row = { ...first, [EMAIL]: `lab-${SYL_1}${SUFFIX}` };
    expectOk(file([row]), kind, o);
    expectBad(file([{ ...row, [FIRST]: 'lab-tupot' }]), kind, o);
    expectBad(file([{ ...row, [FIRST]: 'lab' }]), kind, o);
  });

  it('another last name or unit, also on one row only', () => {
    for (const label of ['', 'Rossi', `${LABEL} 3A`, LABEL.toLowerCase(), ` ${LABEL}`]) {
      expectBadCells(kind, { [LAST]: label });
    }
    for (const unit of ['', '/', '/IA', '/IA/Docenti', '/ia/studenti']) {
      expectBadCells(kind, { [UNIT]: unit });
    }
    // The same on every row, but not the one of the initiative.
    const everywhere = (change: Cells) => file(cellsOf(kind).map((c) => ({ ...c, ...change })));
    expectBad(everywhere({ [LAST]: 'Altro' }), kind);
    expectBad(everywhere({ [UNIT]: '/IA/Docenti' }), kind);
  });

  it('a wrong recovery email, also on one row only', () => {
    const wrong = ['altra@scuola.example', 'maria.rossi@example.org', MAILBOX.toUpperCase()];
    // Missing from the accounts, there in the withdrawal.
    for (const email of [...wrong, kind === 'accounts' ? '' : MAILBOX]) {
      expectBadCells(kind, { [RECOVERY]: email });
    }
    // The initiative has none.
    const none = options({ recovery_email: '' });
    const [first, second] = cellsOf(kind).map((c): Cells => ({ ...c, [RECOVERY]: '' }));
    expectOk(file([first!, second!]), kind, none);
    expectBad(file([first!, { ...second, [RECOVERY]: MAILBOX }]), kind, none);
  });

  it('a wrong password', () => {
    const wrong = [
      '',
      '***',
      '*****',
      'Ab3dEf7hJm9', // 11 symbols
      'Ab3dEf7hJm9nn', // 13 symbols
      'Ab3dEf7hJm0n', // 0 is not in the alphabet
      'Ab3d-Ef7h-Jm',
      ' Ab3dEf7hJm9n',
      kind === 'accounts' ? '****' : PW_1,
    ];
    for (const password of wrong) expectBadCells(kind, { [PASSWORD]: password });
  });

  it('a wrong status or password change', () => {
    const wrongStatus = kind === 'accounts' ? ['Suspended', 'Active'] : ['', 'Active', 'suspended'];
    for (const status of wrongStatus) expectBadCells(kind, { [STATUS]: status });
    const wrongChange = kind === 'accounts' ? ['', 'FALSE', 'true'] : ['TRUE', 'FALSE'];
    for (const change of wrongChange) expectBadCells(kind, { [CHANGE]: change });
  });

  it('a BOM that is missing or not needed', () => {
    expectBad(BOM + good(kind), kind);

    const o = options({ account_label: 'Attività' });
    const accented = file(cellsOf(kind).map((c) => ({ ...c, [LAST]: 'Attività' })));
    expectOk(BOM + accented, kind, o);
    expectBad(accented, kind, o);
    expectBad(BOM + BOM + accented, kind, o);
  });

  it('other line ends and empty lines', () => {
    const csv = good(kind);
    const [header, first, second] = csv.split('\r\n') as [string, string, string];
    for (const bad of [
      csv.replaceAll('\r\n', '\n'),
      csv.replaceAll('\r\n', '\r'),
      csv.slice(0, -2), // the last line is not closed
      `${csv}\r\n`,
      [header, first, '', second, ''].join('\r\n'),
      [header, '', first, second, ''].join('\r\n'),
    ]) {
      expectBad(bad, kind, O, JSON.stringify(bad));
    }
  });

  it('quotes', () => {
    expectBadCells(kind, { [LAST]: `"${LABEL}"` });
    expectBadCells(kind, { [FIRST]: '"tupot"' });
  });

  it('a file of the other kind', () => {
    const other = kind === 'accounts' ? 'withdrawal' : 'accounts';
    expectBad(good(other), kind);
    expectBad(build(other, ROWS, O), kind);
    // One row of the other kind among the good ones.
    expectBad(file([cellsOf(kind)[0], cellsOf(other)[1]]), kind);
  });
});

describe.each(KINDS)('values that try to add columns or rows: %s', (kind) => {
  /** The file is not built, or the check stops it: it is never saved. */
  const expectNeverSaved = (rows: AccountRow[], o: AccountsFileOptions, what: string) => {
    let csv: string;
    try {
      csv = build(kind, rows, o);
    } catch {
      return;
    }
    expectBad(csv, kind, o, what);
  };

  it('from the last name and the unit', () => {
    for (const extra of [',x', ',', '\r\nx', '\n']) {
      const what = JSON.stringify(extra);
      expectNeverSaved(ROWS, options({ account_label: LABEL + extra }), what);
      expectNeverSaved(ROWS, options({ org_unit: `/IA${extra}` }), what);
    }
  });

  it('from the username', () => {
    for (const aiId of [`${SYL_1}${SUFFIX},x`, `x,${SYL_1}${SUFFIX}`, `${SYL_1}${SUFFIX}\r\n`]) {
      expectNeverSaved([ROWS[1]!, { aiId, password: PW_1 }], O, JSON.stringify(aiId));
    }
  });
});

describe('accounts: values that are in this file only', () => {
  const expectNeverSaved = (rows: AccountRow[], o: AccountsFileOptions) => {
    let csv: string;
    try {
      csv = GOOGLE_WORKSPACE.accountsFile(rows, o);
    } catch {
      return;
    }
    expectBad(csv, 'accounts', o);
  };

  it('a recovery email that tries to add columns or rows', () => {
    for (const extra of [',x', ',', ',altra@scuola.example', '\r\nx']) {
      expectNeverSaved(ROWS, options({ recovery_email: MAILBOX + extra }));
    }
  });

  it('a password that is missing or tries to add columns', () => {
    expectNeverSaved([ROWS[0]!, { aiId: ROWS[1]!.aiId }], O);
    expectNeverSaved([ROWS[0]!, { aiId: ROWS[1]!.aiId, password: `${PW_2},x` }], O);
  });
});
