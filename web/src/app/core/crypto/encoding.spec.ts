// Spec: docs/specs/fetta-1.md §5 (encoding).
import { CryptoError, fromBase64Url, toBase64Url } from './index';

/** Independent oracle: standard base64 via btoa, converted to the URL-safe alphabet without padding. */
function oracleBase64Url(bytes: Uint8Array): string {
  let bin = '';
  for (const b of bytes) bin += String.fromCharCode(b);
  return btoa(bin).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

function expectMalformed(fn: () => unknown): void {
  let err: unknown;
  try {
    fn();
  } catch (e) {
    err = e;
  }
  expect(err).toBeInstanceOf(CryptoError);
  expect((err as CryptoError).code).toBe('malformed');
}

describe('base64url encoding', () => {
  it('round-trips byte arrays of every length from 0 to 64', () => {
    for (let len = 0; len <= 64; len++) {
      const bytes = crypto.getRandomValues(new Uint8Array(len));
      const text = toBase64Url(bytes);
      expect(Array.from(fromBase64Url(text))).toEqual(Array.from(bytes));
    }
  });

  it('matches an independent base64url encoding', () => {
    for (let len = 0; len <= 40; len++) {
      const bytes = crypto.getRandomValues(new Uint8Array(len));
      expect(toBase64Url(bytes)).toBe(oracleBase64Url(bytes));
    }
  });

  it('encodes the empty array as the empty string', () => {
    expect(toBase64Url(new Uint8Array(0))).toBe('');
    expect(fromBase64Url('').length).toBe(0);
  });

  it('uses the URL-safe alphabet and no padding', () => {
    // 0xfb 0xff → standard "+/8=" → URL-safe "-_8"
    expect(toBase64Url(new Uint8Array([0xfb, 0xff]))).toBe('-_8');
    expect(toBase64Url(new Uint8Array([0xff, 0xfe, 0xfd, 0xfc]))).toBe('__79_A');
    for (let i = 0; i < 50; i++) {
      const bytes = crypto.getRandomValues(new Uint8Array(1 + (i % 20)));
      const text = toBase64Url(bytes);
      expect(text).toMatch(/^[A-Za-z0-9_-]*$/);
      expect(text).not.toContain('=');
    }
  });

  it('decodes a known value', () => {
    expect(Array.from(fromBase64Url('-_8'))).toEqual([0xfb, 0xff]);
    expect(new TextDecoder().decode(fromBase64Url('U2NyaW5pdW0'))).toBe('Scrinium');
  });

  it('rejects characters outside the base64url alphabet with malformed', () => {
    expectMalformed(() => fromBase64Url('ab+c'));
    expectMalformed(() => fromBase64Url('ab/c'));
    expectMalformed(() => fromBase64Url('abc$'));
    expectMalformed(() => fromBase64Url('ab c'));
    expectMalformed(() => fromBase64Url('àbcd'));
  });

  it('rejects an impossible length (1 mod 4) with malformed', () => {
    expectMalformed(() => fromBase64Url('A'));
    expectMalformed(() => fromBase64Url('AAAAA'));
  });
});
