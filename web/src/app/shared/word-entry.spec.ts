// Spec: docs/specs/fetta-4.md §8 «Inserimento delle parole».
// @scure/bip39 with the Italian word list is used as an independent BIP-39 oracle.
import { entropyToMnemonic } from '@scure/bip39';
import { wordlist as italian } from '@scure/bip39/wordlists/italian.js';
import { checkWords, fillWords, splitPastedWords } from './word-entry';

const blank = (): string[] => Array.from({ length: 24 }, () => '');
/** A valid mnemonic of 24 words from fixed entropy. */
const VALID = entropyToMnemonic(
  Uint8Array.from({ length: 32 }, (_, i) => (i * 37 + 11) & 0xff),
  italian,
).split(' ');

describe('splitPastedWords', () => {
  it.each([
    ['spaces', 'abaco abbaglio abbinato'],
    ['repeated spaces, tabs and new lines', '  abaco \t abbaglio\r\n\n abbinato \n'],
    ['commas', 'abaco,abbaglio, abbinato,'],
    ['numbers with a dot', '1. abaco\n2. abbaglio\n3. abbinato'],
    ['numbers with a bracket', '1) abaco 2) abbaglio 3) abbinato'],
    ['two-digit numbers', '22. abaco\n23. abbaglio\n24) abbinato'],
    ['capitals', 'Abaco ABBAGLIO abbinatO'],
  ])('splits on %s', (_name, text) => {
    expect(splitPastedWords(text)).toEqual(['abaco', 'abbaglio', 'abbinato']);
  });

  it('returns a single word as it is', () => {
    expect(splitPastedWords('abaco')).toEqual(['abaco']);
  });

  it('returns an empty list when there are no words', () => {
    for (const text of ['', '  \n\t ', ', ,', '1. 2)']) expect(splitPastedWords(text)).toEqual([]);
  });

  it('keeps words that are not in the list, so that the field can report them', () => {
    expect(splitPastedWords('abaco xyzzy')).toEqual(['abaco', 'xyzzy']);
  });

  it('reads a numbered sheet of 24 words', () => {
    const text = VALID.map((w, i) => `${i + 1}. ${w}`).join('\n');
    expect(splitPastedWords(text)).toEqual(VALID);
  });
});

describe('fillWords', () => {
  it('fills the 24 fields from the first one', () => {
    expect(fillWords(blank(), 0, VALID)).toEqual(VALID);
  });

  it('fills from the given field and keeps the others', () => {
    const current = blank();
    current[0] = 'prima';
    current[6] = 'dopo';
    const result = fillWords(current, 3, ['abaco', 'abbaglio']);
    const expected = blank();
    expected[0] = 'prima';
    expected[3] = 'abaco';
    expected[4] = 'abbaglio';
    expected[6] = 'dopo';
    expect(result).toEqual(expected);
  });

  it('replaces what the fields already contain', () => {
    const current = Array.from({ length: 24 }, () => 'zuppa');
    expect(fillWords(current, 0, VALID)).toEqual(VALID);
  });

  it('ignores the words beyond the 24th field', () => {
    const result = fillWords(blank(), 22, ['abaco', 'abbaglio', 'abbinato', 'zuppa']);
    expect(result).toHaveLength(24);
    expect(result.slice(21)).toEqual(['', 'abaco', 'abbaglio']);
    expect(fillWords(blank(), 0, [...VALID, 'zuppa'])).toEqual(VALID);
  });

  it('returns a new array and leaves the current one alone', () => {
    const current = blank();
    const result = fillWords(current, 0, ['abaco']);
    expect(result).not.toBe(current);
    expect(current).toEqual(blank());
    expect(fillWords(current, 0, [])).toEqual(blank());
  });
});

describe('checkWords', () => {
  it('accepts a valid mnemonic', () => {
    expect(checkWords(VALID)).toEqual({ invalid: [], complete: true, checksumOk: true });
  });

  it('empty fields are not invalid', () => {
    expect(checkWords(blank())).toEqual({ invalid: [], complete: false, checksumOk: false });
  });

  it('is not complete when one word is missing', () => {
    const words = [...VALID];
    words[11] = '';
    expect(checkWords(words)).toEqual({ invalid: [], complete: false, checksumOk: false });
  });

  it('lists the indexes of the words outside the list, in order', () => {
    const words = blank();
    words[0] = 'abaco';
    words[2] = 'xyzzy';
    words[23] = 'abandon'; // English list
    expect(italian).not.toContain('abandon');
    expect(checkWords(words)).toMatchObject({ invalid: [2, 23], checksumOk: false });
  });

  it('checksumOk is false when a word of a full sheet is not in the list', () => {
    const words = [...VALID];
    words[5] = 'xyzzy';
    expect(checkWords(words)).toMatchObject({ invalid: [5], checksumOk: false });
  });

  it('detects 24 words of the list with a wrong checksum', () => {
    // 256 zero bits have the checksum 0x66, so the last word cannot be the first of the list.
    const words = Array.from({ length: 24 }, () => 'abaco');
    expect(italian[0]).toBe('abaco');
    expect(checkWords(words)).toEqual({ invalid: [], complete: true, checksumOk: false });
  });
});
