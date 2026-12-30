// Spec: docs/specs/fetta-2.md §5.6 (CSV export to the AI platform), §5.1, §5.2.
// Assumed module: `./export-csv` (the spec names the folder, not the file).
import { formatAiId, generateAiId, generateInitialPassword } from '../../../core/crypto';
import { buildExportCsv, checkExportCsv, exportFilename, type ExportOptions } from './export-csv';

const HEX: ExportOptions = { format: 'hex', prefix: '', suffix: '', withPassword: false };
const HEX_PW: ExportOptions = { format: 'hex', prefix: '', suffix: '', withPassword: true };
const B32: ExportOptions = { format: 'base32', prefix: '', suffix: '', withPassword: false };
const B32_PREFIX_PW: ExportOptions = {
  format: 'base32',
  prefix: 'lab.3-',
  suffix: '',
  withPassword: true,
};
const SYL: ExportOptions = { format: 'syllables', prefix: '', suffix: '', withPassword: false };
const SYL_EMAIL_PW: ExportOptions = {
  format: 'syllables',
  prefix: 'lab-',
  suffix: '@scuola.example.org',
  withPassword: true,
};
const EMAIL: ExportOptions = {
  format: 'base32',
  prefix: 'lab-',
  suffix: '@scuola.example.org',
  withPassword: false,
};
const EMAIL_PW: ExportOptions = { ...EMAIL, format: 'hex', prefix: '', withPassword: true };

const ID_HEX_1 = 'deadbeef-0001-0203-fedc-ba9876543210';
const ID_HEX_2 = '00010203-0405-0607-0809-0a0b0c0d0e0f';
const ID_B32_1 = '6YNPZ-EY001-081ZX-Q5TK1-V58CGG';
const ID_B32_2 = '00041-06105-0R3GG-28A1C-60T3GF';
const ID_SYL_1 = 'tupot-ruroz-babad-bamag-zuris-ropim-linih-gamib';
const ID_SYL_2 = 'babad-bamag-bibaj-bimal-boban-bomar-bubat-bumaz';
const PW_1 = 'Ab3dEf7hJm9n';
const PW_2 = 'Qr4tYa5bDe6f';

const ids = (o: ExportOptions, n: number) =>
  Array.from({ length: n }, () => formatAiId(generateAiId(), o.format, o.prefix, o.suffix));

describe('buildExportCsv', () => {
  it('without password: header "NOME_UTENTE_IA", one line per row, CRLF, trailing CRLF', () => {
    expect(buildExportCsv([{ aiId: ID_HEX_1 }, { aiId: ID_HEX_2 }], HEX)).toBe(
      `NOME_UTENTE_IA\r\n${ID_HEX_1}\r\n${ID_HEX_2}\r\n`,
    );
  });

  it('with password: header "NOME_UTENTE_IA,PASSWORD_INIZIALE"', () => {
    expect(
      buildExportCsv(
        [
          { aiId: ID_HEX_1, password: PW_1 },
          { aiId: ID_HEX_2, password: PW_2 },
        ],
        HEX_PW,
      ),
    ).toBe(`NOME_UTENTE_IA,PASSWORD_INIZIALE\r\n${ID_HEX_1},${PW_1}\r\n${ID_HEX_2},${PW_2}\r\n`);
  });

  it('keeps the row order and does not quote', () => {
    const csv = buildExportCsv([{ aiId: ID_B32_2 }, { aiId: ID_B32_1 }], B32);
    expect(csv).toBe(`NOME_UTENTE_IA\r\n${ID_B32_2}\r\n${ID_B32_1}\r\n`);
    expect(csv).not.toContain('"');
  });

  it('uses CRLF only (no bare LF)', () => {
    const csv = buildExportCsv([{ aiId: ID_HEX_1 }], HEX);
    expect(csv.replace(/\r\n/g, '')).not.toMatch(/[\r\n]/);
  });

  it('ignores passwords when withPassword is false', () => {
    expect(buildExportCsv([{ aiId: ID_HEX_1, password: PW_1 }], HEX)).toBe(
      `NOME_UTENTE_IA\r\n${ID_HEX_1}\r\n`,
    );
  });
});

describe('checkExportCsv', () => {
  const expectOk = (csv: string, o: ExportOptions) => {
    const r = checkExportCsv(csv, o);
    expect(r.problems).toEqual([]);
    expect(r.ok).toBe(true);
  };
  const expectBad = (csv: string, o: ExportOptions) => {
    const r = checkExportCsv(csv, o);
    expect(r.ok).toBe(false);
    expect(r.problems.length).toBeGreaterThan(0);
  };

  describe('accepts its own output', () => {
    for (const o of [
      HEX,
      HEX_PW,
      B32,
      B32_PREFIX_PW,
      SYL,
      SYL_EMAIL_PW,
      EMAIL,
      EMAIL_PW,
      { format: 'hex', prefix: 'AI_', suffix: '', withPassword: false } as ExportOptions,
    ]) {
      it(`${o.format}, prefix "${o.prefix}", suffix "${o.suffix}", ${o.withPassword ? 'with' : 'without'} password`, () => {
        const rows = ids(o, 30).map((aiId) =>
          o.withPassword ? { aiId, password: generateInitialPassword() } : { aiId },
        );
        expectOk(buildExportCsv(rows, o), o);
      });
    }

    it('known vectors', () => {
      expectOk(`NOME_UTENTE_IA\r\n${ID_HEX_1}\r\n${ID_HEX_2}\r\n`, HEX);
      expectOk(`NOME_UTENTE_IA,PASSWORD_INIZIALE\r\n${ID_HEX_1},${PW_1}\r\n`, HEX_PW);
      expectOk(`NOME_UTENTE_IA\r\n${ID_B32_1}\r\n`, B32);
      expectOk(`NOME_UTENTE_IA,PASSWORD_INIZIALE\r\nlab.3-${ID_B32_1},${PW_2}\r\n`, B32_PREFIX_PW);
      expectOk(`NOME_UTENTE_IA\r\nlab-${ID_B32_1}@scuola.example.org\r\n`, EMAIL);
      expectOk(
        `NOME_UTENTE_IA,PASSWORD_INIZIALE\r\n${ID_HEX_1}@scuola.example.org,${PW_1}\r\n`,
        EMAIL_PW,
      );
      expectOk(`NOME_UTENTE_IA\r\n${ID_SYL_1}\r\n${ID_SYL_2}\r\n`, SYL);
      expectOk(
        `NOME_UTENTE_IA,PASSWORD_INIZIALE\r\nlab-${ID_SYL_1}@scuola.example.org,${PW_1}\r\n`,
        SYL_EMAIL_PW,
      );
    });
  });

  describe('header', () => {
    it('rejects a wrong header', () => {
      expectBad(`nome_utente_ia\r\n${ID_HEX_1}\r\n`, HEX);
      expectBad(`Nome utente IA\r\n${ID_HEX_1}\r\n`, HEX);
      expectBad(`user\r\n${ID_HEX_1}\r\n`, HEX);
      expectBad(`NOME_UTENTE_IA,PASSWORD_INIZIALE\r\n${ID_HEX_1},${PW_1}\r\n`, HEX);
      expectBad(`NOME_UTENTE_IA\r\n${ID_HEX_1}\r\n`, HEX_PW);
      expectBad(`PASSWORD_INIZIALE,NOME_UTENTE_IA\r\n${PW_1},${ID_HEX_1}\r\n`, HEX_PW);
    });

    it('rejects the header of the previous versions', () => {
      expectBad(`username\r\n${ID_HEX_1}\r\n`, HEX);
      expectBad(`username,password\r\n${ID_HEX_1},${PW_1}\r\n`, HEX_PW);
    });

    it('rejects a missing header', () => {
      expectBad(`${ID_HEX_1}\r\n${ID_HEX_2}\r\n`, HEX);
      expectBad('', HEX);
    });
  });

  describe('columns', () => {
    it('rejects an extra column', () => {
      expectBad(`NOME_UTENTE_IA\r\n${ID_HEX_1},3A\r\n`, HEX);
      expectBad(`NOME_UTENTE_IA,PASSWORD_INIZIALE\r\n${ID_HEX_1},${PW_1},Rossi\r\n`, HEX_PW);
      expectBad(
        `NOME_UTENTE_IA,PASSWORD_INIZIALE,email\r\n${ID_HEX_1},${PW_1},x@example.it\r\n`,
        HEX_PW,
      );
    });

    it('rejects a missing column', () => {
      expectBad(`NOME_UTENTE_IA,PASSWORD_INIZIALE\r\n${ID_HEX_1}\r\n`, HEX_PW);
    });
  });

  describe('usernames', () => {
    it('rejects name-like values', () => {
      expectBad('NOME_UTENTE_IA\r\nMario Rossi\r\n', HEX);
      expectBad('NOME_UTENTE_IA\r\nmario.rossi\r\n', B32);
      expectBad('NOME_UTENTE_IA\r\nmario.rossi@example.it\r\n', HEX);
      expectBad(`NOME_UTENTE_IA\r\n${ID_HEX_1}\r\nRossi Mario\r\n`, HEX);
    });

    it('rejects the other format', () => {
      expectBad(`NOME_UTENTE_IA\r\n${ID_B32_1}\r\n`, HEX);
      expectBad(`NOME_UTENTE_IA\r\n${ID_HEX_1}\r\n`, B32);
      expectBad(`NOME_UTENTE_IA\r\n${ID_SYL_1}\r\n`, HEX);
      expectBad(`NOME_UTENTE_IA\r\n${ID_SYL_1}\r\n`, B32);
      expectBad(`NOME_UTENTE_IA\r\n${ID_HEX_1}\r\n`, SYL);
      expectBad(`NOME_UTENTE_IA\r\n${ID_B32_1}\r\n`, SYL);
    });

    it('rejects malformed pseudonyms', () => {
      expectBad(`NOME_UTENTE_IA\r\n${ID_HEX_1.toUpperCase()}\r\n`, HEX); // hex is lowercase
      expectBad(`NOME_UTENTE_IA\r\n${ID_HEX_1.replace(/-/g, '')}\r\n`, HEX); // no grouping
      expectBad(`NOME_UTENTE_IA\r\n${ID_HEX_1.slice(0, -1)}\r\n`, HEX); // too short
      expectBad(`NOME_UTENTE_IA\r\n${ID_HEX_1}0\r\n`, HEX); // too long
      expectBad(`NOME_UTENTE_IA\r\n${ID_B32_1.toLowerCase()}\r\n`, B32);
      expectBad(`NOME_UTENTE_IA\r\n${ID_B32_1.replace('Y', 'U')}\r\n`, B32); // U not in Crockford
      expectBad(`NOME_UTENTE_IA\r\n${ID_B32_1.replace(/-/g, '')}\r\n`, B32);
    });

    it('rejects malformed syllables', () => {
      for (const bad of [
        ID_SYL_1.toUpperCase(), // syllables are lowercase
        ID_SYL_1.replaceAll('-', ''), // no grouping
        ID_SYL_1.replaceAll('-', ' '),
        ID_SYL_1.slice(0, -1), // too short
        ID_SYL_1.slice(6), // 7 groups
        `${ID_SYL_1}b`, // too long
        `${ID_SYL_1}-babab`, // 9 groups
        ID_SYL_1.replace('tupot', 'cupot'), // c is not in the alphabet
        ID_SYL_1.replace('tupot', 'tepot'), // nor is e
        ID_SYL_1.replace('tupot', 'tup0t'), // no digits
        ID_SYL_1.replace('tupot', 'utpot'), // vowel and consonant swapped
        'mario-rossi',
      ]) {
        expectBad(`NOME_UTENTE_IA\r\n${bad}\r\n`, SYL);
        // One wrong line among good ones is enough.
        expectBad(`NOME_UTENTE_IA\r\n${ID_SYL_2}\r\n${bad}\r\n`, SYL);
      }
    });

    it('rejects syllables with a wrong prefix or suffix', () => {
      const line = (username: string) =>
        `NOME_UTENTE_IA,PASSWORD_INIZIALE\r\n${username},${PW_1}\r\n`;
      expectBad(line(`${ID_SYL_1}@scuola.example.org`), SYL_EMAIL_PW);
      expectBad(line(`lab-${ID_SYL_1}`), SYL_EMAIL_PW);
      expectBad(line(`lab-${ID_SYL_1}@altra.example.org`), SYL_EMAIL_PW);
      expectBad(`NOME_UTENTE_IA\r\nlab-${ID_SYL_1}\r\n`, SYL);
    });

    it('rejects a wrong or missing prefix', () => {
      const o: ExportOptions = {
        format: 'base32',
        prefix: 'lab.3-',
        suffix: '',
        withPassword: false,
      };
      expectOk(`NOME_UTENTE_IA\r\nlab.3-${ID_B32_1}\r\n`, o);
      expectBad(`NOME_UTENTE_IA\r\n${ID_B32_1}\r\n`, o);
      expectBad(`NOME_UTENTE_IA\r\nlab.4-${ID_B32_1}\r\n`, o);
      expectBad(`NOME_UTENTE_IA\r\nLAB.3-${ID_B32_1}\r\n`, o);
      // The prefix is literal: '.' is not a wildcard.
      expectBad(`NOME_UTENTE_IA\r\nlabx3-${ID_B32_1}\r\n`, o);
    });

    it('rejects a prefix when none is expected', () => {
      expectBad(`NOME_UTENTE_IA\r\nAI_${ID_HEX_1}\r\n`, HEX);
    });

    it('rejects a wrong or missing suffix', () => {
      for (const suffix of [
        '',
        '@altra.example.org',
        '@scuola.example',
        '@scuola.example.org.it',
        '@SCUOLA.example.org',
        '@scuola.example.org@scuola.example.org',
        // The suffix is literal: '.' is not a wildcard.
        '@scuolaxexample.org',
      ]) {
        expectBad(`NOME_UTENTE_IA\r\nlab-${ID_B32_1}${suffix}\r\n`, EMAIL);
      }
      // One wrong line among good ones is enough.
      expectBad(
        `NOME_UTENTE_IA\r\nlab-${ID_B32_1}@scuola.example.org\r\nlab-${ID_B32_2}\r\n`,
        EMAIL,
      );
    });

    it('rejects a name in front of the expected suffix', () => {
      expectBad('NOME_UTENTE_IA\r\nmario.rossi@scuola.example.org\r\n', EMAIL);
      expectBad('NOME_UTENTE_IA\r\nlab-mario.rossi@scuola.example.org\r\n', EMAIL);
      expectBad(`NOME_UTENTE_IA\r\n${ID_B32_1}@scuola.example.org\r\n`, EMAIL); // prefix missing
    });

    it('rejects a suffix when none is expected', () => {
      expectBad(`NOME_UTENTE_IA\r\n${ID_HEX_1}@scuola.example.org\r\n`, HEX);
      expectBad(`NOME_UTENTE_IA\r\n${ID_HEX_1}_x\r\n`, HEX);
    });

    it('rejects an empty username', () => {
      expectBad(`NOME_UTENTE_IA,PASSWORD_INIZIALE\r\n,${PW_1}\r\n`, HEX_PW);
    });
  });

  describe('passwords', () => {
    it('rejects symbols outside PASSWORD_ALPHABET', () => {
      for (const bad of [
        'Ab3dEf7hJm0n',
        'Ab3dEf7hJmOn',
        'Ab3dEf7hJm1n',
        'Ab3dEf7hJmln',
        'Ab3dEf7hJmIn',
        'Ab3dEf7hJmcn',
        'Ab3d Ef7hJm9',
        'Ab3d-Ef7h-Jm',
      ]) {
        expectBad(`NOME_UTENTE_IA,PASSWORD_INIZIALE\r\n${ID_HEX_1},${bad}\r\n`, HEX_PW);
      }
    });

    it('rejects a wrong length', () => {
      expectBad(`NOME_UTENTE_IA,PASSWORD_INIZIALE\r\n${ID_HEX_1},Ab3dEf7hJm9\r\n`, HEX_PW);
      expectBad(`NOME_UTENTE_IA,PASSWORD_INIZIALE\r\n${ID_HEX_1},Ab3dEf7hJm9nn\r\n`, HEX_PW);
      expectBad(`NOME_UTENTE_IA,PASSWORD_INIZIALE\r\n${ID_HEX_1},\r\n`, HEX_PW);
    });
  });

  describe('lines', () => {
    it('rejects an empty line in the middle', () => {
      expectBad(`NOME_UTENTE_IA\r\n${ID_HEX_1}\r\n\r\n${ID_HEX_2}\r\n`, HEX);
      expectBad(`NOME_UTENTE_IA\r\n\r\n${ID_HEX_1}\r\n`, HEX);
    });

    it('rejects more than one empty line at the end', () => {
      expectBad(`NOME_UTENTE_IA\r\n${ID_HEX_1}\r\n\r\n`, HEX);
    });
  });
});

describe('exportFilename', () => {
  const TODAY = '2026-12-21';

  it('builds "utenze-<slug>-<today>.csv"', () => {
    expect(exportFilename('Laboratorio', TODAY)).toBe('utenze-laboratorio-2026-12-21.csv');
  });

  it('lowercases and turns spaces into dashes', () => {
    expect(exportFilename('Scrittura Creativa 3A', TODAY)).toBe(
      'utenze-scrittura-creativa-3a-2026-12-21.csv',
    );
  });

  it('removes accents', () => {
    expect(exportFilename('Città è più', TODAY)).toBe('utenze-citta-e-piu-2026-12-21.csv');
    expect(exportFilename('Perché NO', TODAY)).toBe('utenze-perche-no-2026-12-21.csv');
    // Decomposed accents too.
    expect(exportFilename('Citta\u0300', TODAY)).toBe('utenze-citta-2026-12-21.csv');
  });

  it('collapses runs of symbols into one dash and trims them', () => {
    expect(exportFilename('  ##Progetto: IA!!  ', TODAY)).toBe('utenze-progetto-ia-2026-12-21.csv');
    expect(exportFilename('Laboratorio di scrittura con l’IA', TODAY)).toBe(
      'utenze-laboratorio-di-scrittura-con-l-ia-2026-12-21.csv',
    );
    expect(exportFilename('a / b _ c', TODAY)).toBe('utenze-a-b-c-2026-12-21.csv');
  });

  it('cuts the slug to 40 characters', () => {
    const name = 'abcdefghij'.repeat(6); // 60 letters
    expect(exportFilename(name, TODAY)).toBe(`utenze-${'abcdefghij'.repeat(4)}-2026-12-21.csv`);
  });

  it('never exceeds 40 characters of slug, and never starts or ends the slug with a dash', () => {
    for (const name of [
      'Un nome davvero molto lungo per una iniziativa IA di prova',
      '--x--',
      'Ω ab Ω',
      '-'.repeat(50) + 'abc',
    ]) {
      const m = /^utenze-(.+)-2026-12-21\.csv$/.exec(exportFilename(name, TODAY));
      expect(m).not.toBeNull();
      const slug = m![1];
      expect(slug.length).toBeLessThanOrEqual(40);
      expect(slug).toMatch(/^[a-z0-9]+(-[a-z0-9]+)*$/);
    }
  });

  it('uses "iniziativa" when nothing is left', () => {
    expect(exportFilename('', TODAY)).toBe('utenze-iniziativa-2026-12-21.csv');
    expect(exportFilename('   ', TODAY)).toBe('utenze-iniziativa-2026-12-21.csv');
    expect(exportFilename('!!!', TODAY)).toBe('utenze-iniziativa-2026-12-21.csv');
    expect(exportFilename('Ελληνικά', TODAY)).toBe('utenze-iniziativa-2026-12-21.csv');
  });
});
