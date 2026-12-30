// Spec: docs/specs/fetta-2.md §5.7 (student-instructions.ts), §6 «Nuova iniziativa e modifica»
// (messages) and «Tagliando» (default points).
import {
  MAX_INSTRUCTION_LENGTH,
  MAX_INSTRUCTION_LINES,
  defaultInstructions,
  instructionLines,
  instructionsError,
  instructionsToStore,
  printedInstructions,
} from './student-instructions';

const WITH_PASSWORD = [
  'Accedi con le credenziali di questo tagliando.',
  'Non condividere la password e cambiala al primo accesso.',
  'Se qualcosa non funziona, avvisa il docente.',
];
const WITHOUT_PASSWORD = [
  'Accedi con il nome utente di questo tagliando.',
  'Se qualcosa non funziona, avvisa il docente.',
];
const CASES = [
  { withPassword: true, defaults: WITH_PASSWORD, others: WITHOUT_PASSWORD },
  { withPassword: false, defaults: WITHOUT_PASSWORD, others: WITH_PASSWORD },
];
const TOO_MANY = 'Al massimo 4 righe.';
const tooLong = (line: number) => `Riga ${line}: al massimo 60 caratteri.`;
/** One Unicode character, two UTF-16 units. */
const ASTRAL = '\u{1F512}';

describe('constants', () => {
  it('are those of the spec', () => {
    expect(MAX_INSTRUCTION_LINES).toBe(4);
    expect(MAX_INSTRUCTION_LENGTH).toBe(60);
  });
});

describe('defaultInstructions', () => {
  it.each(CASES)('withPassword = $withPassword: the points of the spec', (c) => {
    expect([...defaultInstructions(c.withPassword)]).toEqual(c.defaults);
    expect(instructionsError(c.defaults.join('\n'))).toBeNull();
  });

  it('does not mention the password when there is none', () => {
    expect(defaultInstructions(false).join(' ')).not.toMatch(/password|credenziali/i);
  });
});

describe('instructionLines', () => {
  it('splits on \\n and on \\r\\n, also mixed', () => {
    expect(instructionLines('uno\ndue\ntre')).toEqual(['uno', 'due', 'tre']);
    expect(instructionLines('uno\r\ndue\r\ntre')).toEqual(['uno', 'due', 'tre']);
    expect(instructionLines('uno\r\ndue\ntre\r\n')).toEqual(['uno', 'due', 'tre']);
  });

  it('trims every line and keeps the spaces inside', () => {
    expect(instructionLines('  uno  due \n\ttre\t')).toEqual(['uno  due', 'tre']);
  });

  it('drops empty and blank lines', () => {
    expect(instructionLines('\n\nuno\n   \n\t\r\n\r\ndue\n')).toEqual(['uno', 'due']);
  });

  it('gives no lines for an empty or blank text', () => {
    for (const text of ['', ' ', '\n', '\r\n \t\r\n']) expect(instructionLines(text)).toEqual([]);
  });

  it('does not cut lines over the limits', () => {
    const lines = ['a'.repeat(61), 'b', 'c', 'd', 'e'];
    expect(instructionLines(lines.join('\n'))).toEqual(lines);
  });
});

describe.each(CASES)(
  'printedInstructions, withPassword = $withPassword',
  ({ withPassword, defaults }) => {
    it('gives the default points for an empty or blank text', () => {
      for (const stored of ['', '  \r\n\n ']) {
        expect([...printedInstructions(stored, withPassword)]).toEqual(defaults);
      }
    });

    it('gives only the points of the text otherwise', () => {
      expect([...printedInstructions('Porta il tablet.', withPassword)]).toEqual([
        'Porta il tablet.',
      ]);
      expect([...printedInstructions(' uno \r\n\r\n due ', withPassword)]).toEqual(['uno', 'due']);
    });
  },
);

describe.each(CASES)(
  'instructionsToStore, withPassword = $withPassword',
  ({ withPassword, defaults, others }) => {
    const store = (text: string) => instructionsToStore(text, withPassword);

    it('normalizes and joins with \\n', () => {
      expect(store('  uno \r\n\r\n\tdue\n\n')).toBe('uno\ndue');
    });

    it("is '' for an empty or blank text", () => {
      for (const text of ['', '   ', '\r\n\n \n']) expect(store(text)).toBe('');
    });

    it("is '' when the text equals the default points, after normalization", () => {
      expect(store(defaults.join('\n'))).toBe('');
      expect(store(defaults.join('\r\n'))).toBe('');
      expect(store(`\n  ${defaults.join('  \n\n  ')}  \n`)).toBe('');
    });

    it('keeps the default points of the other case, written by hand', () => {
      expect(store(others.join('\n'))).toBe(others.join('\n'));
    });

    it('keeps a text that only resembles the default points', () => {
      for (const lines of [
        defaults.slice(0, -1),
        [...defaults].reverse(),
        [...defaults, 'Porta il tablet.'],
        defaults.map((l) => l.toUpperCase()),
        [defaults.join(' ')],
      ]) {
        expect(store(lines.join('\n'))).toBe(lines.join('\n'));
      }
    });

    it('is stable, and prints what was written', () => {
      for (const text of ['', ' uno \r\n due ', defaults.join('\r\n'), others.join('\n')]) {
        const stored = store(text);
        expect(store(stored)).toBe(stored);
        const written = instructionLines(text);
        expect([...printedInstructions(stored, withPassword)]).toEqual(
          written.length ? written : defaults,
        );
      }
    });
  },
);

describe('instructionsError', () => {
  it('accepts an empty text and up to 4 lines of 60 characters', () => {
    expect(instructionsError('')).toBeNull();
    expect(instructionsError(' \r\n ')).toBeNull();
    expect(instructionsError(Array(4).fill('a'.repeat(60)).join('\n'))).toBeNull();
    expect(instructionsError(Array(4).fill('a'.repeat(60)).join('\r\n'))).toBeNull();
  });

  it('refuses more than 4 lines', () => {
    expect(instructionsError('a\nb\nc\nd\ne')).toBe(TOO_MANY);
  });

  it('empty lines do not count towards the 4', () => {
    expect(instructionsError('\na\n\nb\n \nc\r\n\r\nd\n\n')).toBeNull();
  });

  it('refuses a line over 60 characters and tells which', () => {
    const long = 'a'.repeat(61);
    expect(instructionsError(long)).toBe(tooLong(1));
    expect(instructionsError(`uno\ndue\ntre\n${long}`)).toBe(tooLong(4));
  });

  it('tells the first line that is too long', () => {
    expect(instructionsError(`uno\n${'a'.repeat(61)}\n${'b'.repeat(90)}`)).toBe(tooLong(2));
  });

  it('the line number counts only the lines that are not empty', () => {
    expect(instructionsError(`\nuno\n\n  \n${'a'.repeat(61)}`)).toBe(tooLong(2));
  });

  it('measures the lines after trimming', () => {
    expect(instructionsError(`   ${'a'.repeat(60)}   `)).toBeNull();
  });

  it('counts Unicode characters, not UTF-16 units or bytes', () => {
    expect(instructionsError('è'.repeat(60))).toBeNull();
    expect(instructionsError('è'.repeat(61))).toBe(tooLong(1));
    expect(instructionsError(ASTRAL.repeat(60))).toBeNull();
    expect(instructionsError(ASTRAL.repeat(61))).toBe(tooLong(1));
  });
});
