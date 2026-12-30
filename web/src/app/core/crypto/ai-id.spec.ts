// Spec: docs/specs/fetta-2.md §5.1 (pseudonyms); docs/adr/0004-formato-pseudonimo.md.
// Known vectors were computed independently (BigInt → Crockford base32, Buffer → hex, Python → syllables).
import { aiIdIndex, CryptoError, formatAiId, generateAiId, generateDataKey } from './index';

const enc = new TextEncoder();
const bs = (b: Uint8Array) => new Uint8Array(b) as Uint8Array<ArrayBuffer>;
const arr = (b: Uint8Array) => Array.from(b);
const CROCKFORD = '0123456789ABCDEFGHJKMNPQRSTVWXYZ';

const ZERO = new Uint8Array(16);
const FF = new Uint8Array(16).fill(0xff);
const SEQ = Uint8Array.from({ length: 16 }, (_, i) => i);
const MIXED = Uint8Array.from([
  0xde, 0xad, 0xbe, 0xef, 0x00, 0x01, 0x02, 0x03, 0xfe, 0xdc, 0xba, 0x98, 0x76, 0x54, 0x32, 0x10,
]);
const ONE = Uint8Array.from({ length: 16 }, (_, i) => (i === 15 ? 1 : 0));
const TOP = Uint8Array.from({ length: 16 }, (_, i) => (i === 0 ? 0x80 : 0));

/** Independent base32: 128-bit big-endian integer, 26 Crockford digits, grouped 5-5-5-5-6. */
function oracleBase32(raw: Uint8Array): string {
  let n = 0n;
  for (const b of raw) n = (n << 8n) | BigInt(b);
  let s = '';
  for (let i = 25; i >= 0; i--) s += CROCKFORD[Number((n >> BigInt(i * 5)) & 31n)];
  return [s.slice(0, 5), s.slice(5, 10), s.slice(10, 15), s.slice(15, 20), s.slice(20)].join('-');
}

function oracleHex(raw: Uint8Array): string {
  const h = Array.from(raw, (b) => b.toString(16).padStart(2, '0')).join('');
  return [h.slice(0, 8), h.slice(8, 12), h.slice(12, 16), h.slice(16, 20), h.slice(20)].join('-');
}

/** Independent Proquint: the bits as text, cut 4-2-4-2-4 in each 16-bit word. */
function oracleSyllables(raw: Uint8Array): string {
  const bits = Array.from(raw, (b) => b.toString(2).padStart(8, '0')).join('');
  return bits
    .match(/.{16}/g)!
    .map((word) =>
      /^(....)(..)(....)(..)(....)$/
        .exec(word)!
        .slice(1)
        .map((part) => (part.length === 4 ? 'bdfghjklmnprstvz' : 'aiou')[Number.parseInt(part, 2)])
        .join(''),
    )
    .join('-');
}

async function oracleIndex(key: Uint8Array, raw: Uint8Array): Promise<Uint8Array> {
  const ikm = await crypto.subtle.importKey('raw', bs(key), 'HKDF', false, ['deriveBits']);
  const sub = await crypto.subtle.deriveBits(
    { name: 'HKDF', hash: 'SHA-256', salt: new Uint8Array(0), info: bs(enc.encode('scrinium/ai-id')) },
    ikm,
    256,
  );
  const hk = await crypto.subtle.importKey('raw', sub, { name: 'HMAC', hash: 'SHA-256' }, false, ['sign']);
  return new Uint8Array(await crypto.subtle.sign('HMAC', hk, bs(raw)));
}

function catchSync(fn: () => unknown): unknown {
  try {
    fn();
  } catch (e) {
    return e;
  }
  return undefined;
}

describe('generateAiId', () => {
  it('returns 16 bytes', () => {
    const id = generateAiId();
    expect(id).toBeInstanceOf(Uint8Array);
    expect(id.length).toBe(16);
  });

  it('is random (no two of many calls are equal, not all zero)', () => {
    const seen = new Set<string>();
    for (let i = 0; i < 200; i++) seen.add(oracleHex(generateAiId()));
    expect(seen.size).toBe(200);
    expect(seen.has(oracleHex(ZERO))).toBe(false);
  });

  it('draws from the CSPRNG', () => {
    const spy = vi.spyOn(crypto, 'getRandomValues');
    generateAiId();
    expect(spy).toHaveBeenCalled();
    spy.mockRestore();
  });
});

describe('formatAiId', () => {
  describe('hex', () => {
    const cases: [string, Uint8Array, string][] = [
      ['all zero', ZERO, '00000000-0000-0000-0000-000000000000'],
      ['all 0xff', FF, 'ffffffff-ffff-ffff-ffff-ffffffffffff'],
      ['0x00..0x0f', SEQ, '00010203-0405-0607-0809-0a0b0c0d0e0f'],
      ['mixed', MIXED, 'deadbeef-0001-0203-fedc-ba9876543210'],
    ];
    for (const [name, raw, expected] of cases) {
      it(`${name} → ${expected}`, () => {
        expect(formatAiId(raw, 'hex', '')).toBe(expected);
      });
    }

    it('uses 32 lowercase hex digits grouped 8-4-4-4-12', () => {
      for (let i = 0; i < 50; i++) {
        const raw = generateAiId();
        const s = formatAiId(raw, 'hex', '');
        expect(s).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/);
        expect(s).toBe(oracleHex(raw));
      }
    });
  });

  describe('base32 (Crockford)', () => {
    const cases: [string, Uint8Array, string][] = [
      ['all zero', ZERO, '00000-00000-00000-00000-000000'],
      ['all 0xff', FF, '7ZZZZ-ZZZZZ-ZZZZZ-ZZZZZ-ZZZZZZ'],
      ['0x00..0x0f', SEQ, '00041-06105-0R3GG-28A1C-60T3GF'],
      ['mixed', MIXED, '6YNPZ-EY001-081ZX-Q5TK1-V58CGG'],
      ['value 1 (left padding)', ONE, '00000-00000-00000-00000-000001'],
      ['top bit only', TOP, '40000-00000-00000-00000-000000'],
    ];
    for (const [name, raw, expected] of cases) {
      it(`${name} → ${expected}`, () => {
        expect(formatAiId(raw, 'base32', '')).toBe(expected);
      });
    }

    it('matches an independent encoding on random values, 26 chars grouped 5-5-5-5-6', () => {
      for (let i = 0; i < 50; i++) {
        const raw = generateAiId();
        const s = formatAiId(raw, 'base32', '');
        expect(s).toMatch(/^[0-7][0-9A-HJKMNP-TV-Z]{4}(-[0-9A-HJKMNP-TV-Z]{5}){3}-[0-9A-HJKMNP-TV-Z]{6}$/);
        expect(s).toBe(oracleBase32(raw));
      }
    });

    it('never uses I, L, O or U', () => {
      for (let i = 0; i < 50; i++) expect(formatAiId(generateAiId(), 'base32', '')).not.toMatch(/[ILOU]/);
    });
  });

  describe('syllables (Proquint)', () => {
    const cases: [string, Uint8Array, string][] = [
      ['all zero', ZERO, 'babab-babab-babab-babab-babab-babab-babab-babab'],
      ['all 0xff', FF, 'zuzuz-zuzuz-zuzuz-zuzuz-zuzuz-zuzuz-zuzuz-zuzuz'],
      ['0x00..0x0f', SEQ, 'babad-bamag-bibaj-bimal-boban-bomar-bubat-bumaz'],
      ['mixed', MIXED, 'tupot-ruroz-babad-bamag-zuris-ropim-linih-gamib'],
      ['value 1 (last group)', ONE, 'babab-babab-babab-babab-babab-babab-babab-babad'],
      ['top bit only (first group)', TOP, 'mabab-babab-babab-babab-babab-babab-babab-babab'],
    ];
    for (const [name, raw, expected] of cases) {
      it(`${name} → ${expected}`, () => {
        expect(formatAiId(raw, 'syllables', '')).toBe(expected);
      });
    }

    it('writes the words 0x7F00 and 0x0001 as "lusab" and "babad"', () => {
      const raw = Uint8Array.from({ length: 16 }, (_, i) => [0x7f, 0x00, 0x00, 0x01][i % 4]);
      expect(formatAiId(raw, 'syllables', '')).toBe(
        'lusab-babad-lusab-babad-lusab-babad-lusab-babad',
      );
    });

    it('takes the bits of each word from the most significant, 4-2-4-2-4', () => {
      // One group per single bit, from 0x8000 down to 0x0001.
      const groups = [
        ...['mabab', 'habab', 'fabab', 'dabab', 'bobab', 'bibab', 'bamab', 'bahab'],
        ...['bafab', 'badab', 'babob', 'babib', 'babam', 'babah', 'babaf', 'babad'],
      ];
      groups.forEach((group, i) => {
        const word = 0x8000 >> i;
        for (let position = 0; position < 8; position++) {
          const raw = new Uint8Array(16);
          raw[position * 2] = word >> 8;
          raw[position * 2 + 1] = word & 0xff;
          const expected = Array.from({ length: 8 }, (_, g) => (g === position ? group : 'babab'));
          expect(formatAiId(raw, 'syllables', '')).toBe(expected.join('-'));
        }
      });
    });

    it('matches an independent encoding on random values, 47 characters in 8 groups', () => {
      for (let i = 0; i < 200; i++) {
        const raw = generateAiId();
        const s = formatAiId(raw, 'syllables', '');
        expect(s).toHaveLength(47);
        expect(s).toMatch(
          /^([bdfghjklmnprstvz][aiou]){2}[bdfghjklmnprstvz](-([bdfghjklmnprstvz][aiou]){2}[bdfghjklmnprstvz]){7}$/,
        );
        expect(s).toBe(oracleSyllables(raw));
      }
    });
  });

  describe('prefix', () => {
    it('is prepended verbatim (hex)', () => {
      expect(formatAiId(MIXED, 'hex', 'lab3_')).toBe('lab3_deadbeef-0001-0203-fedc-ba9876543210');
    });

    it('is prepended verbatim (base32), case and punctuation kept', () => {
      expect(formatAiId(MIXED, 'base32', 'Ai.Lab-')).toBe('Ai.Lab-6YNPZ-EY001-081ZX-Q5TK1-V58CGG');
    });

    it('is prepended verbatim (syllables), case kept', () => {
      expect(formatAiId(MIXED, 'syllables', 'Ai.Lab-')).toBe(
        'Ai.Lab-tupot-ruroz-babad-bamag-zuris-ropim-linih-gamib',
      );
    });

    it('may be empty: no fixed prefix is added', () => {
      expect(formatAiId(ZERO, 'hex', '')).toBe('00000000-0000-0000-0000-000000000000');
      expect(formatAiId(ZERO, 'base32', '')).toBe('00000-00000-00000-00000-000000');
      expect(formatAiId(generateAiId(), 'hex', '')).not.toMatch(/^AI_/);
    });
  });

  describe('suffix', () => {
    it('follows the digits verbatim, with no separator of its own', () => {
      expect(formatAiId(MIXED, 'hex', '', '@scuola.example.org')).toBe(
        'deadbeef-0001-0203-fedc-ba9876543210@scuola.example.org',
      );
      expect(formatAiId(MIXED, 'base32', '', '_3A')).toBe('6YNPZ-EY001-081ZX-Q5TK1-V58CGG_3A');
    });

    it('goes together with the prefix, case and punctuation kept', () => {
      expect(formatAiId(MIXED, 'hex', 'lab3_', '-X.y@Scuola-1.example.org')).toBe(
        'lab3_deadbeef-0001-0203-fedc-ba9876543210-X.y@Scuola-1.example.org',
      );
      expect(formatAiId(MIXED, 'base32', 'Ai.Lab-', '@scuola.example.org')).toBe(
        'Ai.Lab-6YNPZ-EY001-081ZX-Q5TK1-V58CGG@scuola.example.org',
      );
    });

    it('works with syllables, with and without a prefix', () => {
      expect(formatAiId(MIXED, 'syllables', '', '_3A')).toBe(
        'tupot-ruroz-babad-bamag-zuris-ropim-linih-gamib_3A',
      );
      expect(formatAiId(MIXED, 'syllables', 'lab3_', '@Scuola.example.org')).toBe(
        'lab3_tupot-ruroz-babad-bamag-zuris-ropim-linih-gamib@Scuola.example.org',
      );
    });

    it("defaults to ''", () => {
      for (const format of ['hex', 'base32', 'syllables'] as const) {
        for (const prefix of ['', 'lab3_']) {
          expect(formatAiId(MIXED, format, prefix)).toBe(formatAiId(MIXED, format, prefix, ''));
        }
      }
      expect(formatAiId(MIXED, 'hex', '', '')).toBe('deadbeef-0001-0203-fedc-ba9876543210');
    });
  });

  describe('malformed input', () => {
    for (const len of [0, 15, 17, 32]) {
      for (const format of ['hex', 'base32', 'syllables'] as const) {
        it(`${len} bytes (${format}) → CryptoError 'malformed'`, () => {
          const err = catchSync(() => formatAiId(new Uint8Array(len), format, ''));
          expect(err).toBeInstanceOf(CryptoError);
          expect((err as CryptoError).code).toBe('malformed');
        });
      }
    }
  });
});

describe('aiIdIndex', () => {
  const key = generateDataKey();

  it('returns 32 bytes and is deterministic', async () => {
    const a = await aiIdIndex(key, MIXED);
    const b = await aiIdIndex(key, Uint8Array.from(MIXED));
    expect(a.length).toBe(32);
    expect(arr(a)).toEqual(arr(b));
  });

  it('equals HMAC-SHA-256(HKDF(key, "scrinium/ai-id"), raw) computed independently', async () => {
    for (const raw of [ZERO, FF, MIXED, generateAiId()]) {
      expect(arr(await aiIdIndex(key, raw))).toEqual(arr(await oracleIndex(key, raw)));
    }
  });

  it('differs per initiative key', async () => {
    const other = generateDataKey();
    expect(arr(await aiIdIndex(key, MIXED))).not.toEqual(arr(await aiIdIndex(other, MIXED)));
  });

  it('differs per pseudonym', async () => {
    expect(arr(await aiIdIndex(key, ZERO))).not.toEqual(arr(await aiIdIndex(key, ONE)));
  });

  it('is not the plain HMAC with the initiative key (the subkey is used)', async () => {
    const hk = await crypto.subtle.importKey('raw', bs(key), { name: 'HMAC', hash: 'SHA-256' }, false, ['sign']);
    const plain = new Uint8Array(await crypto.subtle.sign('HMAC', hk, bs(MIXED)));
    expect(arr(await aiIdIndex(key, MIXED))).not.toEqual(arr(plain));
  });

  it('does not reveal the raw bytes', async () => {
    const idx = await aiIdIndex(key, MIXED);
    expect(oracleHex(idx.slice(0, 16))).not.toBe(oracleHex(MIXED));
  });
});
