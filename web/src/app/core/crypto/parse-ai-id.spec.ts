// Spec: docs/specs/fetta-3.md §5.2 (reading a pseudonym); fetta-2.md §5.1 (its format).
import { type AiIdFormat, formatAiId, generateAiId, parseAiId } from './index';

const arr = (b: Uint8Array | null) => (b === null ? null : Array.from(b));

const ZERO = new Uint8Array(16);
const FF = new Uint8Array(16).fill(0xff);
const MIXED = Uint8Array.from([
  0xde, 0xad, 0xbe, 0xef, 0x00, 0x01, 0x02, 0x03, 0xfe, 0xdc, 0xba, 0x98, 0x76, 0x54, 0x32, 0x10,
]);
const MIXED_HEX = 'deadbeef-0001-0203-fedc-ba9876543210';
const MIXED_B32 = '6YNPZ-EY001-081ZX-Q5TK1-V58CGG';
const MIXED_SYL = 'tupot-ruroz-babad-bamag-zuris-ropim-linih-gamib';
const ONE = Uint8Array.from({ length: 16 }, (_, i) => (i === 15 ? 1 : 0));

const FORMATS: AiIdFormat[] = ['hex', 'base32', 'syllables'];
const TEXT: Record<AiIdFormat, string> = {
  hex: MIXED_HEX,
  base32: MIXED_B32,
  syllables: MIXED_SYL,
};

function expectParsed(
  text: string,
  format: AiIdFormat,
  prefix: string,
  raw: Uint8Array,
  suffix?: string,
): void {
  const parsed = parseAiId(text, format, prefix, suffix);
  expect(parsed, JSON.stringify(text)).toBeInstanceOf(Uint8Array);
  expect(arr(parsed), JSON.stringify(text)).toEqual(arr(raw));
}

function expectNull(text: string, format: AiIdFormat, prefix = '', suffix?: string): void {
  expect(parseAiId(text, format, prefix, suffix), JSON.stringify(text)).toBeNull();
}

describe('parseAiId', () => {
  describe('inverse of formatAiId', () => {
    for (const format of FORMATS) {
      for (const prefix of ['', 'lab3_', 'Ai.Lab-', 'a-b.c-']) {
        it(`${format}, prefix "${prefix}"`, () => {
          for (const raw of [ZERO, ONE, FF, MIXED, ...Array.from({ length: 20 }, generateAiId)]) {
            expectParsed(formatAiId(raw, format, prefix), format, prefix, raw);
          }
        });
      }
    }

    for (const format of FORMATS) {
      for (const prefix of ['', 'lab3_']) {
        for (const suffix of [
          '',
          '_3A',
          '-a.b-',
          '@scuola.example.org',
          'x.y@Scuola-1.example.org',
        ]) {
          it(`${format}, prefix "${prefix}", suffix "${suffix}"`, () => {
            for (const raw of [ZERO, ONE, FF, MIXED, ...Array.from({ length: 5 }, generateAiId)]) {
              expectParsed(formatAiId(raw, format, prefix, suffix), format, prefix, raw, suffix);
            }
          });
        }
      }
    }

    it('reads known vectors', () => {
      expectParsed(MIXED_HEX, 'hex', '', MIXED);
      expectParsed(MIXED_B32, 'base32', '', MIXED);
      expectParsed('00000-00000-00000-00000-000001', 'base32', '', ONE);
      expectParsed('7ZZZZ-ZZZZZ-ZZZZZ-ZZZZZ-ZZZZZZ', 'base32', '', FF);
      expectParsed(MIXED_SYL, 'syllables', '', MIXED);
      expectParsed('babab-babab-babab-babab-babab-babab-babab-babad', 'syllables', '', ONE);
      expectParsed('zuzuz-zuzuz-zuzuz-zuzuz-zuzuz-zuzuz-zuzuz-zuzuz', 'syllables', '', FF);
    });
  });

  for (const format of FORMATS) {
    const id = TEXT[format];

    describe(`tolerated input (${format})`, () => {
      it('ignores letter case', () => {
        expectParsed(id.toLowerCase(), format, '', MIXED);
        expectParsed(id.toUpperCase(), format, '', MIXED);
        const mixedCase = Array.from(id, (c, i) => (i % 2 ? c.toLowerCase() : c.toUpperCase()));
        expectParsed(mixedCase.join(''), format, '', MIXED);
      });

      it('ignores missing, repeated and misplaced hyphens', () => {
        const bare = id.replaceAll('-', '');
        expectParsed(bare, format, '', MIXED);
        expectParsed(id.replaceAll('-', '--'), format, '', MIXED);
        expectParsed(bare.split('').join('-'), format, '', MIXED);
        expectParsed(`-${id}-`, format, '', MIXED);
      });

      it('ignores whitespace of any kind, anywhere', () => {
        expectParsed(`  ${id}\n`, format, '', MIXED);
        expectParsed(id.replaceAll('-', ' '), format, '', MIXED);
        expectParsed(id.replaceAll('-', ' - '), format, '', MIXED);
        expectParsed(`${id.slice(0, 3)}\t${id.slice(3, 7)}\r\n${id.slice(7)}`, format, '', MIXED);
        expectParsed(`${id.slice(0, 3)}\u00a0${id.slice(3)}`, format, '', MIXED);
      });
    });

    describe(`prefix (${format})`, () => {
      it('is optional in the input', () => {
        expectParsed(id, format, 'lab3_', MIXED);
        expectParsed(` ${id} `, format, 'Ai.Lab-', MIXED);
      });

      it('is matched case-insensitively, after trimming the text', () => {
        expectParsed(`LAB3_${id}`, format, 'lab3_', MIXED);
        expectParsed(`lab3_${id}`, format, 'LAB3_', MIXED);
        expectParsed(` \t aI.lAB-${id}\n`, format, 'Ai.Lab-', MIXED);
      });

      it('may be followed by whitespace and hyphens', () => {
        expectParsed(`lab3_ ${id}`, format, 'lab3_', MIXED);
        expectParsed(`lab3_ - ${id}`, format, 'lab3_', MIXED);
      });

      it('may contain hyphens and dots, matched literally', () => {
        expectParsed(`x-y.z-${id}`, format, 'x-y.z-', MIXED);
        expectNull(`x-yuz-${id}`, format, 'x-y.z-'); // '.' is not a wildcard
        expectNull(`xy.z-${id}`, format, 'x-y.z-'); // hyphens inside the prefix count
        expectNull(`x-y.z${id}`, format, 'x-y.z-');
      });

      it('does not ignore whitespace inside the prefix', () => {
        expectNull(`lab 3_${id}`, format, 'lab3_');
      });

      it('is removed only once', () => {
        expectNull(`lab3_lab3_${id}`, format, 'lab3_');
      });

      it('rejects a different or an unexpected prefix', () => {
        expectNull(`lab4_${id}`, format, 'lab3_');
        expectNull(`lab3_${id}`, format, '');
      });

      it('rejects the prefix alone', () => {
        expectNull('lab3_', format, 'lab3_');
      });

      it('made only of a hyphen reads the same id with and without it', () => {
        expectParsed(`-${id}`, format, '-', MIXED);
        expectParsed(id, format, '-', MIXED);
      });
    });

    describe(`suffix (${format})`, () => {
      const EMAIL = '@scuola.example.org';

      it('is optional in the input, with and without the prefix', () => {
        expectParsed(id, format, '', MIXED, EMAIL);
        expectParsed(` ${id} `, format, 'lab3_', MIXED, EMAIL);
        expectParsed(`lab3_${id}`, format, 'lab3_', MIXED, EMAIL);
        expectParsed(`${id}${EMAIL}`, format, 'lab3_', MIXED, EMAIL);
        expectParsed(`lab3_${id}${EMAIL}`, format, 'lab3_', MIXED, EMAIL);
      });

      it('is matched case-insensitively, after trimming the text', () => {
        expectParsed(`${id}@SCUOLA.Example.ORG`, format, '', MIXED, EMAIL);
        expectParsed(`${id}${EMAIL}`, format, '', MIXED, '@Scuola.EXAMPLE.org');
        expectParsed(` \t LAB3_${id}@Scuola.Example.Org \n`, format, 'lab3_', MIXED, EMAIL);
      });

      it('may follow whitespace and hyphens, and digits typed in any way', () => {
        expectParsed(`${id} ${EMAIL}`, format, '', MIXED, EMAIL);
        expectParsed(`${id} - ${EMAIL}`, format, '', MIXED, EMAIL);
        const bare = id.replaceAll('-', '');
        expectParsed(`lab3_ ${bare.toLowerCase()}${EMAIL}`, format, 'lab3_', MIXED, EMAIL);
        expectParsed(`${bare.toUpperCase()}${EMAIL}`, format, '', MIXED, EMAIL);
        expectParsed(`${id.replaceAll('-', ' ')}${EMAIL}`, format, '', MIXED, EMAIL);
      });

      it('may start with a hyphen', () => {
        expectParsed(`${id}-x`, format, '', MIXED, '-x');
        expectParsed(id, format, '', MIXED, '-x');
      });

      it('is matched literally', () => {
        expectNull(`${id}@scuolaxexample.org`, format, '', EMAIL); // '.' is not a wildcard
        expectNull(`${id}@scuola .example.org`, format, '', EMAIL);
        expectNull(`${id}@scuo-la.example.org`, format, '', EMAIL);
        expectNull(`${id}_labl`, format, '', '_lab1'); // the base32 aliases do not apply
      });

      it('rejects a different, a partial or an unexpected suffix', () => {
        expectNull(`${id}@altra.example.org`, format, '', EMAIL);
        expectNull(`${id}@scuola.example`, format, '', EMAIL);
        expectNull(`${id}@`, format, '', EMAIL);
        expectNull(`${id}scuola.example.org`, format, '', EMAIL);
        expectNull(`${id}${EMAIL}.it`, format, '', EMAIL);
        expectNull(`${id}${EMAIL}`, format);
        expectNull(`${id}${EMAIL}`, format, '', '');
      });

      it('is removed only once, and only at the end', () => {
        expectNull(`${id}${EMAIL}${EMAIL}`, format, '', EMAIL);
        expectNull(`${EMAIL}${id}`, format, '', EMAIL);
      });

      it('does not replace the digits', () => {
        expectNull(EMAIL, format, '', EMAIL);
        expectNull(`lab3_${EMAIL}`, format, 'lab3_', EMAIL);
        expectNull(`${id.slice(0, -1)}${EMAIL}`, format, '', EMAIL);
        expectNull(`${id}0${EMAIL}`, format, '', EMAIL);
      });
    });

    describe(`rejected input (${format})`, () => {
      it('empty or blank text', () => {
        for (const text of ['', '   ', '---', ' - \n']) expectNull(text, format);
      });

      it('one character too few or too many', () => {
        expectNull(id.slice(0, -1), format);
        expectNull(id.slice(1), format);
        expectNull(`${id}0`, format);
        expectNull(`0${id}`, format);
      });

      it('two pseudonyms in a row', () => {
        expectNull(`${id} ${id}`, format);
      });

      it('characters outside the alphabet', () => {
        for (const c of ['U', 'u', '_', '.', '*', '\u00e8', '\uff10']) {
          expectNull(`${id.slice(0, -1)}${c}`, format);
        }
      });
    });
  }

  describe('a prefix that looks like part of the id', () => {
    it('hex: the id without prefix is still read whole', () => {
      expectParsed(MIXED_HEX, 'hex', 'dead', MIXED);
      expectParsed(MIXED_HEX, 'hex', 'deadbeef-', MIXED);
    });

    it('hex: with the prefix, only the prefix is removed', () => {
      expectParsed(`dead${MIXED_HEX}`, 'hex', 'dead', MIXED);
      expectParsed(`DEADBEEF-${MIXED_HEX}`, 'hex', 'deadbeef-', MIXED);
    });

    it('base32: with and without the prefix', () => {
      expectParsed(MIXED_B32, 'base32', '6yn', MIXED);
      expectParsed(`6yn${MIXED_B32}`, 'base32', '6yn', MIXED);
      expectParsed(MIXED_B32, 'base32', '6YNPZ-', MIXED);
      expectParsed(`6YNPZ-${MIXED_B32}`, 'base32', '6YNPZ-', MIXED);
    });

    it('syllables: with and without the prefix', () => {
      expectParsed(MIXED_SYL, 'syllables', 'tupot-', MIXED);
      expectParsed(`tupot-${MIXED_SYL}`, 'syllables', 'tupot-', MIXED);
      expectParsed(`TUPOT-${MIXED_SYL}`, 'syllables', 'tupot-', MIXED);
    });
  });

  describe('a suffix that looks like part of the id', () => {
    it('hex: the id without suffix is still read whole', () => {
      expectParsed(MIXED_HEX, 'hex', '', MIXED, '3210');
      expectParsed(MIXED_HEX, 'hex', '', MIXED, '-ba9876543210');
    });

    it('hex: with the suffix, only the suffix is removed', () => {
      expectParsed(`${MIXED_HEX}3210`, 'hex', '', MIXED, '3210');
      expectParsed(`${MIXED_HEX}BEEF`, 'hex', '', MIXED, 'beef');
      expectParsed(`${MIXED_HEX}-ba9876543210`, 'hex', '', MIXED, '-ba9876543210');
    });

    it('hex: together with a prefix of the same kind', () => {
      expectParsed(`dead${MIXED_HEX}3210`, 'hex', 'dead', MIXED, '3210');
      expectParsed(MIXED_HEX, 'hex', 'dead', MIXED, '3210');
    });

    it('base32: with and without the suffix', () => {
      expectParsed(MIXED_B32, 'base32', '', MIXED, '8cgg');
      expectParsed(`${MIXED_B32}8cgg`, 'base32', '', MIXED, '8cgg');
      expectParsed(`${MIXED_B32}8CGG`, 'base32', '', MIXED, '8cgg');
    });

    it('syllables: with and without the suffix', () => {
      expectParsed(MIXED_SYL, 'syllables', '', MIXED, '-gamib');
      expectParsed(`${MIXED_SYL}-gamib`, 'syllables', '', MIXED, '-gamib');
    });
  });

  describe('base32 aliases', () => {
    it('reads O as 0, I and L as 1, in both cases', () => {
      for (const [zero, one] of [
        ['O', 'I'],
        ['o', 'i'],
        ['O', 'L'],
        ['o', 'l'],
      ]) {
        const text = MIXED_B32.replaceAll('0', zero).replaceAll('1', one);
        expectParsed(text, 'base32', '', MIXED);
      }
    });

    it('accepts an alias as the first character', () => {
      expectParsed('O0000-00000-00000-00000-00000L', 'base32', '', ONE);
      const topOne = Uint8Array.from({ length: 16 }, (_, i) => (i === 0 ? 0x20 : 0));
      expectParsed('I0000-00000-00000-00000-000000', 'base32', '', topOne);
    });

    it('do not apply to hex', () => {
      expectNull(MIXED_HEX.replaceAll('0', 'o'), 'hex');
      expectNull(MIXED_HEX.replaceAll('1', 'l'), 'hex');
      expectNull(MIXED_HEX.replaceAll('1', 'i'), 'hex');
    });

    it('do not apply to the prefix', () => {
      expectNull(`1ab_${MIXED_B32}`, 'base32', 'lab_');
    });
  });

  describe('base32 overflow', () => {
    it('rejects 26 characters above 128 bits', () => {
      expectNull('80000-00000-00000-00000-000000', 'base32'); // 2^128
      for (const first of '89ABCDEFGHJKMNPQRSTVWXYZ') {
        expectNull(`${first}${MIXED_B32.slice(1)}`, 'base32');
        expectNull(`lab3_${first}${MIXED_B32.slice(1)}`, 'base32', 'lab3_');
      }
    });
  });

  describe('syllables: 40 letters in 8 groups', () => {
    const replaceAt = (i: number, c: string) => MIXED_SYL.slice(0, i) + c + MIXED_SYL.slice(i + 1);

    it('rejects a missing or an extra group', () => {
      expectNull(MIXED_SYL.slice(6), 'syllables');
      expectNull(MIXED_SYL.slice(0, -6), 'syllables');
      expectNull(`${MIXED_SYL}-babab`, 'syllables');
      expectNull(`babab-${MIXED_SYL}`, 'syllables');
    });

    it('rejects letters outside the alphabet, in every position of a group', () => {
      for (let i = 0; i < 5; i++) {
        for (const c of 'ceqwxyCEQWXY') expectNull(replaceAt(i, c), 'syllables');
      }
    });

    it('rejects a vowel in place of a consonant and the reverse', () => {
      for (const i of [0, 2, 4, 42, 44, 46]) {
        for (const c of 'aiou') expectNull(replaceAt(i, c), 'syllables');
      }
      for (const i of [1, 3, 43, 45]) {
        for (const c of 'bdfghjklmnprstvz') expectNull(replaceAt(i, c), 'syllables');
      }
      expectNull(`utpot${MIXED_SYL.slice(5)}`, 'syllables'); // two letters swapped
    });

    it('has no aliases: digits are never read as letters', () => {
      expectNull(MIXED_SYL.replaceAll('o', '0'), 'syllables');
      expectNull(MIXED_SYL.replaceAll('i', '1'), 'syllables');
      expectNull(MIXED_SYL.replaceAll('l', '1'), 'syllables');
      for (let i = 0; i < 5; i++) {
        for (const c of '0123456789') expectNull(replaceAt(i, c), 'syllables');
      }
    });
  });

  it('does not accept one format as the other', () => {
    for (const written of FORMATS) {
      for (const read of FORMATS) {
        if (written !== read) expectNull(TEXT[written], read);
      }
    }
  });
});
