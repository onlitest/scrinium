// Spec: docs/specs/fetta-1.md §5 (password) and «Regole della password»; docs/03-modello-crittografico.md.
// hash-wasm is used here only as an independent Argon2id oracle.
import { argon2id } from 'hash-wasm';
import {
  Argon2Params,
  derivePasswordSecrets,
  fromBase64Url,
  isAcceptablePassword,
  type MissingCharacter,
  missingCharacters,
  passwordStrength,
  toBase64Url,
} from './index';

const enc = new TextEncoder();
const bs = (b: Uint8Array) => new Uint8Array(b) as Uint8Array<ArrayBuffer>;
const arr = (b: Uint8Array) => Array.from(b);

/** Small Argon2 parameters to keep the tests fast (8 MiB is the API minimum). */
function smallParams(salt?: Uint8Array): Argon2Params {
  return {
    salt: toBase64Url(salt ?? crypto.getRandomValues(new Uint8Array(16))),
    memory_kib: 8192,
    iterations: 1,
    parallelism: 1,
  };
}

async function hkdf(ikm: Uint8Array, info: string, length = 32): Promise<Uint8Array> {
  const k = await crypto.subtle.importKey('raw', bs(ikm), 'HKDF', false, ['deriveBits']);
  const bits = await crypto.subtle.deriveBits(
    { name: 'HKDF', hash: 'SHA-256', salt: new Uint8Array(0), info: bs(enc.encode(info)) },
    k,
    length * 8,
  );
  return new Uint8Array(bits);
}

describe('derivePasswordSecrets', () => {
  const password = 'casa mare sole vento';
  const params = smallParams();

  it('returns a 32-byte authSecret and a 32-byte unlockKey that differ', async () => {
    const { authSecret, unlockKey } = await derivePasswordSecrets(password, params);
    expect(authSecret.length).toBe(32);
    expect(unlockKey.length).toBe(32);
    expect(arr(authSecret)).not.toEqual(arr(unlockKey));
  });

  it('is deterministic for the same password and parameters', async () => {
    const a = await derivePasswordSecrets(password, params);
    const b = await derivePasswordSecrets(password, { ...params });
    expect(arr(a.authSecret)).toEqual(arr(b.authSecret));
    expect(arr(a.unlockKey)).toEqual(arr(b.unlockKey));
  });

  it('changes with another salt', async () => {
    const a = await derivePasswordSecrets(password, params);
    const b = await derivePasswordSecrets(password, smallParams());
    expect(arr(a.authSecret)).not.toEqual(arr(b.authSecret));
    expect(arr(a.unlockKey)).not.toEqual(arr(b.unlockKey));
  });

  it('changes with another password', async () => {
    const a = await derivePasswordSecrets(password, params);
    const b = await derivePasswordSecrets(password + '!', params);
    expect(arr(a.authSecret)).not.toEqual(arr(b.authSecret));
    expect(arr(a.unlockKey)).not.toEqual(arr(b.unlockKey));
  });

  it('changes with other Argon2 cost parameters', async () => {
    const a = await derivePasswordSecrets(password, params);
    const b = await derivePasswordSecrets(password, { ...params, iterations: 2 });
    expect(arr(a.unlockKey)).not.toEqual(arr(b.unlockKey));
  });

  it('normalizes the password to NFC (composed and decomposed "è" match)', async () => {
    const composed = 'perch\u00e9 \u00e8 cos\u00ec bello';
    const decomposed = 'perche\u0301 e\u0300 cosi\u0300 bello';
    expect(composed).not.toBe(decomposed);
    expect(composed).toBe(decomposed.normalize('NFC'));
    const a = await derivePasswordSecrets(composed, params);
    const b = await derivePasswordSecrets(decomposed, params);
    expect(arr(a.authSecret)).toEqual(arr(b.authSecret));
    expect(arr(a.unlockKey)).toEqual(arr(b.unlockKey));
  });

  it('matches Argon2id + HKDF-SHA-256 computed independently', async () => {
    const pass = 'Scrinium \u00e8 una password di prova';
    const salt = crypto.getRandomValues(new Uint8Array(16));
    const p = smallParams(salt);
    const master = await argon2id({
      password: enc.encode(pass.normalize('NFC')),
      salt: fromBase64Url(p.salt),
      parallelism: p.parallelism,
      iterations: p.iterations,
      memorySize: p.memory_kib,
      hashLength: 32,
      outputType: 'binary',
    });
    expect(arr(fromBase64Url(p.salt))).toEqual(arr(salt));
    const expectedAuth = await hkdf(master, 'scrinium/auth');
    const expectedUnlock = await hkdf(master, 'scrinium/unlock');
    const { authSecret, unlockKey } = await derivePasswordSecrets(pass, p);
    expect(arr(authSecret)).toEqual(arr(expectedAuth));
    expect(arr(unlockKey)).toEqual(arr(expectedUnlock));
  });
});

/** 14 code points with everything required. */
const MINIMAL = 'Abcdefghijklm1';

describe('missingCharacters', () => {
  it.each<[string, MissingCharacter[]]>([
    ['', ['uppercase', 'lowercase', 'digit']],
    ['!? -_', ['uppercase', 'lowercase', 'digit']],
    ['a', ['uppercase', 'digit']],
    ['A', ['lowercase', 'digit']],
    ['1', ['uppercase', 'lowercase']],
    ['1a', ['uppercase']],
    ['1A', ['lowercase']],
    ['aA', ['digit']],
    ['1aA', []],
  ])('of %j are %j, always in the same order', (password, missing) => {
    expect(missingCharacters(password)).toEqual(missing);
  });

  it('counts accented letters, composed or decomposed', () => {
    for (const form of ['NFC', 'NFD'] as const) {
      expect(missingCharacters('\u00c8'.normalize(form))).toEqual(['lowercase', 'digit']);
      expect(missingCharacters('\u00e8'.normalize(form))).toEqual(['uppercase', 'digit']);
      expect(missingCharacters('\u00c0\u00f91'.normalize(form))).toEqual([]);
    }
  });

  it('does not take emoji for letters or numbers', () => {
    expect(missingCharacters('\u{1F642}')).toEqual(['uppercase', 'lowercase', 'digit']);
  });
});

describe('passwordStrength', () => {
  it('is too_short below 14 code points, whatever the characters', () => {
    expect(passwordStrength('')).toBe('too_short');
    expect(passwordStrength('abcdefghijklm')).toBe('too_short'); // 13
    expect(passwordStrength('Abcdefghijkl1')).toBe('too_short'); // 13
    expect(passwordStrength('A b c d e f 1')).toBe('too_short'); // 13, many words
  });

  it('is fair at exactly 14 code points with everything required', () => {
    expect(passwordStrength(MINIMAL)).toBe('fair');
  });

  it.each([
    ['an uppercase letter', 'abcdefghijklm1'],
    ['a lowercase letter', 'ABCDEFGHIJKLM1'],
    ['a digit', 'Abcdefghijklmn'],
    ['an uppercase letter and a digit', 'abcdefghijklmn'],
    ['everything but the length', '!!!!!!!!!!!!!!'],
  ])('is incomplete without %s', (_missing, password) => {
    expect(passwordStrength(password)).toBe('incomplete');
  });

  it('is incomplete, not strong, for many words without the required characters', () => {
    expect(passwordStrength('casa mare sole vento')).toBe('incomplete');
    expect(passwordStrength('la casa sul mare blu al tramonto')).toBe('incomplete');
    expect(passwordStrength('La casa sul mare blu al tramonto')).toBe('incomplete');
  });

  it('is strong with at least 20 code points and at least 4 words', () => {
    expect(passwordStrength('Casa mare sole vent7')).toBe('strong'); // 20, 4 words
    expect(passwordStrength('La casa sul mare blu al tramonto 7')).toBe('strong');
  });

  it('is fair with 20 code points but a single word', () => {
    expect(passwordStrength('Abcdefghijklmnopqrs1')).toBe('fair');
  });

  it('is fair with 20+ code points but only 3 words', () => {
    expect(passwordStrength('Casamare solevento lunga7')).toBe('fair');
  });

  it('is fair with 4 words but fewer than 20 code points', () => {
    expect(passwordStrength('Casa mare sole ven7')).toBe('fair'); // 19
  });

  it('allows symbols and spaces without requiring them', () => {
    expect(passwordStrength('Abc def-ghi_1!')).toBe('fair');
    expect(passwordStrength(MINIMAL)).toBe('fair');
  });

  it('counts code points, not UTF-16 units (emoji)', () => {
    // 13 code points, 23 UTF-16 units
    expect(passwordStrength('\u{1F642}'.repeat(10) + 'Aa1')).toBe('too_short');
    expect(passwordStrength('\u{1F642}'.repeat(11) + 'Aa1')).toBe('fair');
    expect(passwordStrength('\u{1F642}'.repeat(14))).toBe('incomplete');
    // 4 words, 19 code points (27 UTF-16 units) → fair; 20 code points → strong
    const words = '\u{1F642}\u{1F642}\u{1F642} \u{1F642}\u{1F642}\u{1F642} \u{1F642}\u{1F642} ';
    expect(passwordStrength(words + 'Abcdefg1')).toBe('fair');
    expect(passwordStrength(words + 'Abcdefgh1')).toBe('strong');
  });

  it('counts accented letters as one code point each, composed or decomposed', () => {
    for (const form of ['NFC', 'NFD'] as const) {
      expect(passwordStrength(('\u00c81' + '\u00e8'.repeat(11)).normalize(form))).toBe('too_short');
      expect(passwordStrength(('\u00c81' + '\u00e8'.repeat(12)).normalize(form))).toBe('fair');
      // 20 code points, 4 words
      expect(passwordStrength('Perch\u00e9 \u00e8 cos\u00ec vero!7'.normalize(form))).toBe(
        'strong',
      );
    }
  });
});

describe('isAcceptablePassword', () => {
  it.each([
    ['', false],
    ['Abcdefghijkl1', false], // too_short
    ['casa mare sole vento', false], // incomplete
    [MINIMAL, true], // fair
    ['Casa mare sole vento 7', true], // strong
  ])('%j → %s', (password, acceptable) => {
    expect(isAcceptablePassword(password)).toBe(acceptable);
  });
});
