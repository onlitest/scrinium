// Spec: docs/specs/modelli-iniziativa.md §3 (form), §4 (first and last name), §4.1
// (recovery email), §5 (instructions), §9 (signatures). The spec gives no text for
// the errors: only whether there is one.
import { formatAiId, generateAiId } from '../../../../core/crypto';
import { instructionsError } from '../../print/student-instructions';
import {
  type GoogleService,
  accountLabelError,
  aiSystemFor,
  domainError,
  instructionsFor,
  orgUnitError,
  prefixError,
  proposedAccountLabel,
  recoveryEmailError,
} from './google-params';

const GEMINI: GoogleService[] = ['gemini'];
const NOTEBOOK: GoogleService[] = ['gemini-notebook'];
const BOTH: GoogleService[] = ['gemini', 'gemini-notebook'];
const REVERSED: GoogleService[] = ['gemini-notebook', 'gemini'];

/** NUL, tab, line feed, carriage return, escape, DEL and one of the C1 range. */
const CONTROLS = ['\u0000', '\t', '\n', '\r', '\u001b', '\u007f', '\u0085'];

const expectValid = (check: (text: string) => string | null, texts: string[]) => {
  for (const text of texts) expect(check(text), JSON.stringify(text)).toBeNull();
};
const expectInvalid = (check: (text: string) => string | null, texts: string[]) => {
  for (const text of texts) expect(check(text) ?? '', JSON.stringify(text)).toMatch(/\S/);
};

describe('aiSystemFor', () => {
  it('names the chosen services', () => {
    expect(aiSystemFor(GEMINI)).toBe('Gemini');
    expect(aiSystemFor(NOTEBOOK)).toBe('Gemini Notebook');
    expect(aiSystemFor(BOTH)).toBe('Gemini e Gemini Notebook');
  });

  it('does not depend on the order of the choice', () => {
    expect(aiSystemFor(REVERSED)).toBe('Gemini e Gemini Notebook');
  });
});

describe('instructionsFor', () => {
  const text = (access: string) =>
    [
      'Usa un profilo del browser diverso da quello personale.',
      access,
      "Su Google il tuo nome è l'inizio del nome utente.",
      'Se Google chiede telefono o mail, avvisa il docente.',
    ].join('\n');

  it('has the points of the spec, the second one according to the services', () => {
    expect(instructionsFor(GEMINI)).toBe(text('Accedi a gemini.google.com'));
    expect(instructionsFor(NOTEBOOK)).toBe(text('Accedi a notebook.google.com'));
    const both = text('Accedi a gemini.google.com o notebook.google.com');
    expect(instructionsFor(BOTH)).toBe(both);
    expect(instructionsFor(REVERSED)).toBe(both);
  });

  it('stays within 4 lines of 60 characters', () => {
    for (const services of [GEMINI, NOTEBOOK, BOTH]) {
      const lines = instructionsFor(services).split('\n');
      expect(lines.length).toBeLessThanOrEqual(4);
      for (const line of lines) expect([...line].length, line).toBeLessThanOrEqual(60);
      expect(instructionsError(instructionsFor(services))).toBeNull();
    }
  });
});

describe('proposedAccountLabel', () => {
  it('is the name of the initiative when every character is allowed', () => {
    for (const name of [
      'Laboratorio di scrittura',
      "L'IA in classe: prove (2026)",
      'A-B = C+D @ E',
      'a'.repeat(60),
    ]) {
      expect(proposedAccountLabel(name)).toBe(name);
    }
  });

  it('keeps the accents', () => {
    expect(proposedAccountLabel('Attività: perché sì')).toBe('Attività: perché sì');
  });

  it('drops the characters that are not allowed', () => {
    expect(proposedAccountLabel('Lab <IA>, "prova"')).toBe('Lab IA prova');
    for (const c of ['<', '>', '"', ',', ...CONTROLS]) {
      const label = proposedAccountLabel(`Laboratorio ${c} IA`);
      expect(label, JSON.stringify(c)).not.toContain(c);
      expect(label).toMatch(/^Laboratorio\s+IA$/);
      expect(accountLabelError(label)).toBeNull();
    }
  });

  it('drops = + - @ at the beginning only', () => {
    for (const c of ['=', '+', '-', '@']) {
      expect(proposedAccountLabel(`${c}Laboratorio ${c} IA`)).toBe(`Laboratorio ${c} IA`);
    }
    for (const name of ['=+-@Laboratorio', '- Laboratorio', '  = - Laboratorio', '"-Laboratorio']) {
      expect(proposedAccountLabel(name), name).toBe('Laboratorio');
    }
  });

  it('trims the spaces around', () => {
    expect(proposedAccountLabel('  Laboratorio di IA  ')).toBe('Laboratorio di IA');
  });

  it('cuts at 60 characters', () => {
    expect(proposedAccountLabel('a'.repeat(61))).toBe('a'.repeat(60));
    expect(proposedAccountLabel('à'.repeat(120))).toBe('à'.repeat(60));
    // The characters that are dropped do not count.
    expect(proposedAccountLabel(`="${'a'.repeat(60)}`)).toBe('a'.repeat(60));
  });

  it('leaves neither a space at the end nor half a character where it cuts', () => {
    expect(proposedAccountLabel(`${'a'.repeat(59)} bcd`)).toBe('a'.repeat(59));
    const astral = proposedAccountLabel(`${'a'.repeat(59)}\u{1F512}\u{1F512}`);
    expect(astral).not.toMatch(/\p{Cs}/u);
    expect(accountLabelError(astral)).toBeNull();
  });

  it('is empty when nothing is left', () => {
    for (const name of ['', '   ', '<>,"', '=+-@']) expect(proposedAccountLabel(name)).toBe('');
  });
});

describe('domainError', () => {
  /** A domain of `length` characters in two labels. */
  const domainOf = (length: number) => `${'a'.repeat(20)}.${'b'.repeat(length - 21)}`;

  it('accepts a domain with a dot', () => {
    expectValid(domainError, ['scuola.example', 'ia.scuola.example', 'ia-2026.scuola.example']);
  });

  it('accepts uppercase letters, which are converted', () => {
    expectValid(domainError, ['IA.Scuola.Example']);
  });

  it('is required', () => {
    expectInvalid(domainError, ['', '   ']);
  });

  it('rejects the @, also in front', () => {
    expectInvalid(domainError, ['@ia.scuola.example', 'ia@scuola.example']);
  });

  it('needs at least one dot', () => {
    expectInvalid(domainError, ['scuola', 'localhost']);
  });

  it('allows at most 63 characters, so that the suffix has at most 64', () => {
    expect(domainOf(63)).toHaveLength(63);
    expectValid(domainError, [domainOf(63)]);
    expectInvalid(domainError, [domainOf(64)]);
  });

  it('rejects what a suffix cannot have (slice 2)', () => {
    expectInvalid(domainError, [
      'ia scuola.example',
      'ia,scuola.example',
      'ia"scuola.example',
      'ia/scuola.example',
      'attività.scuola.example',
      'ia\n.scuola.example',
    ]);
  });
});

describe('orgUnitError', () => {
  it('accepts a path that starts with /', () => {
    expectValid(orgUnitError, ['/', '/IA', '/IA/Studenti', '/IA/Classi prime', '/IA/Attività']);
  });

  it('ignores the spaces around', () => {
    expectValid(orgUnitError, ['  /IA/Studenti  ']);
  });

  it('is required and starts with /', () => {
    expectInvalid(orgUnitError, ['', '   ', 'IA', 'IA/Studenti', '\\IA']);
  });

  it('allows at most 200 characters', () => {
    expectValid(orgUnitError, [`/${'a'.repeat(199)}`]);
    expectInvalid(orgUnitError, [`/${'a'.repeat(200)}`]);
  });

  it('rejects commas, quotes and control characters', () => {
    expectInvalid(orgUnitError, ['/IA,Studenti', '/IA/"Studenti"']);
    expectInvalid(
      orgUnitError,
      CONTROLS.map((c) => `/IA${c}Studenti`),
    );
  });
});

describe('accountLabelError', () => {
  it('accepts a text of 1 to 60 characters after trimming', () => {
    expectValid(accountLabelError, [
      'a',
      'Laboratorio di scrittura',
      'Attività: perché sì',
      "L'IA in classe",
      'a'.repeat(60),
      `  ${'a'.repeat(60)}  `,
    ]);
    expectInvalid(accountLabelError, ['', '   ', 'a'.repeat(61)]);
  });

  it('rejects < > " and the comma anywhere', () => {
    for (const c of ['<', '>', '"', ',']) {
      expectInvalid(accountLabelError, [`${c}Lab`, `La${c}b`, `Lab${c}`]);
    }
  });

  it('rejects control characters', () => {
    expectInvalid(
      accountLabelError,
      CONTROLS.map((c) => `La${c}b`),
    );
  });

  it('rejects = + - @ at the beginning only', () => {
    for (const c of ['=', '+', '-', '@']) {
      expectInvalid(accountLabelError, [`${c}Lab`, ` ${c}Lab`, c]);
      expectValid(accountLabelError, [`La${c}b`, `Lab${c}`]);
    }
  });
});

describe('recoveryEmailError', () => {
  const O = { format: 'syllables', prefix: 'lab-', suffix: '@ia.scuola.example' } as const;
  const check = (text: string) => recoveryEmailError(text, O);

  it('is optional', () => {
    expectValid(check, ['']);
  });

  it('accepts one address, also in uppercase', () => {
    expectValid(check, [
      'recupero@scuola.example',
      'recupero.ia-2026@posta.scuola.example',
      // On the same domain as the accounts, but not a pseudonym.
      'recupero@ia.scuola.example',
      'Recupero.IA@Scuola.Example',
    ]);
  });

  it('allows at most 254 characters', () => {
    const address = (last: number) =>
      `${'a'.repeat(64)}@${['b', 'c', 'd'].map((c) => c.repeat(60)).join('.')}.${'e'.repeat(last)}`;
    expect(address(6)).toHaveLength(254);
    expectValid(check, [address(6)]);
    expectInvalid(check, [address(7)]);
  });

  it('rejects what is not name@domain with a dot in the domain', () => {
    expectInvalid(check, [
      'recupero',
      'scuola.example',
      '@scuola.example',
      'recupero@',
      'recupero@scuola',
      'nome.recupero@scuola',
      'recupero@@scuola.example',
      'recupero@scuola@example.org',
    ]);
  });

  it('rejects spaces, commas, quotes, control characters and a second address', () => {
    expectInvalid(check, [
      'recupero ia@scuola.example',
      'recupero@scuola .example',
      'recupero,ia@scuola.example',
      'recupero@scuola.example,',
      '"recupero"@scuola.example',
      'recupero@scuola.example,altra@scuola.example',
      'recupero@scuola.example altra@scuola.example',
    ]);
    expectInvalid(
      check,
      CONTROLS.map((c) => `recupero${c}ia@scuola.example`),
    );
  });

  it('accepts ASCII only', () => {
    expectInvalid(check, ['attività@scuola.example', 'recupero@città.example']);
  });

  it('rejects = + - @ at the beginning only', () => {
    expectInvalid(
      check,
      ['=', '+', '-', '@'].map((c) => `${c}recupero@scuola.example`),
    );
    expectValid(check, ['recupero-ia@scuola.example', 'recupero+ia@scuola.example']);
  });

  it('rejects a pseudonym of the initiative, in any case', () => {
    for (const format of ['syllables', 'hex'] as const) {
      for (const prefix of ['', 'lab-']) {
        const o = { format, prefix, suffix: O.suffix };
        const id = formatAiId(generateAiId(), format, prefix, O.suffix);
        expectInvalid((text) => recoveryEmailError(text, o), [id, id.toUpperCase()]);
      }
    }
  });
});

describe('prefixError', () => {
  it('accepts up to 16 lowercase letters, digits, _ and -', () => {
    expectValid(prefixError, ['', 'a', 'lab-', 'lab_26-', '-_', '0123456789abcdef']);
  });

  it('rejects a longer one', () => {
    expectInvalid(prefixError, ['0123456789abcdefg']);
  });

  it('rejects uppercase letters, which Google would change, and other characters', () => {
    expectInvalid(prefixError, ['Lab-', 'LAB', 'lab.', 'lab 1', 'lab@', 'lab,', 'là-', 'lab\n']);
  });
});
