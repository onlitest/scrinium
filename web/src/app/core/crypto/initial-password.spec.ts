// Spec: docs/specs/fetta-2.md §5.2 (initial passwords).
import { generateInitialPassword, PASSWORD_ALPHABET, passwordGroups } from './index';

const DIGITS = '23456789';
const UPPER = 'ABCDEFGHJKLMNPQRSTUVWXYZ';
const LOWER = 'abdefghjmnqrty';
const sorted = (s: string) => [...s].sort().join('');

describe('PASSWORD_ALPHABET', () => {
  it('has exactly the 46 symbols of the spec, no duplicates', () => {
    expect(PASSWORD_ALPHABET.length).toBe(46);
    expect(new Set(PASSWORD_ALPHABET).size).toBe(46);
    expect(sorted(PASSWORD_ALPHABET)).toBe(sorted(DIGITS + UPPER + LOWER));
  });

  it('has 8 digits, 24 uppercase and 14 lowercase letters', () => {
    expect([...PASSWORD_ALPHABET].filter((c) => /[0-9]/.test(c))).toHaveLength(8);
    expect([...PASSWORD_ALPHABET].filter((c) => /[A-Z]/.test(c))).toHaveLength(24);
    expect([...PASSWORD_ALPHABET].filter((c) => /[a-z]/.test(c))).toHaveLength(14);
  });

  it('excludes ambiguous symbols', () => {
    for (const c of ['0', 'O', '1', 'I', 'l', 'i', 'c', 'k', 'o', 'p', 's', 'u', 'v', 'w', 'x', 'z']) {
      expect(PASSWORD_ALPHABET).not.toContain(c);
    }
  });

  it('contains no separators or whitespace', () => {
    expect(PASSWORD_ALPHABET).toMatch(/^[0-9A-Za-z]+$/);
  });
});

describe('generateInitialPassword', () => {
  const N = 2000;
  const samples = Array.from({ length: N }, () => generateInitialPassword());

  it('is 12 symbols of PASSWORD_ALPHABET', () => {
    for (const p of samples) {
      expect(p).toHaveLength(12);
      for (const c of p) expect(PASSWORD_ALPHABET).toContain(c);
    }
  });

  it('always has at least one uppercase letter, one lowercase letter and one digit', () => {
    for (const p of samples) {
      expect(p).toMatch(/[A-Z]/);
      expect(p).toMatch(/[a-z]/);
      expect(p).toMatch(/[0-9]/);
    }
  });

  it('does not repeat', () => {
    expect(new Set(samples).size).toBe(N);
  });

  it('uses every symbol with roughly the same frequency', () => {
    const counts = new Map<string, number>();
    for (const p of samples) for (const c of p) counts.set(c, (counts.get(c) ?? 0) + 1);
    expect(counts.size).toBe(46);
    const expected = (N * 12) / 46; // ≈ 522
    for (const [, n] of counts) {
      expect(n).toBeGreaterThan(expected * 0.6);
      expect(n).toBeLessThan(expected * 1.5);
    }
  });

  it('uses every position freely (first symbol takes digits and both cases)', () => {
    const first = new Set(samples.map((p) => p[0]));
    expect([...first].some((c) => DIGITS.includes(c))).toBe(true);
    expect([...first].some((c) => UPPER.includes(c))).toBe(true);
    expect([...first].some((c) => LOWER.includes(c))).toBe(true);
  });

  it('draws from the CSPRNG', () => {
    const spy = vi.spyOn(crypto, 'getRandomValues');
    generateInitialPassword();
    expect(spy).toHaveBeenCalled();
    spy.mockRestore();
  });
});

describe('passwordGroups', () => {
  it('splits a 12-symbol password into 3 groups of 4', () => {
    expect(passwordGroups('Ab3dEf7hJm9n')).toEqual(['Ab3d', 'Ef7h', 'Jm9n']);
  });

  it('joined back gives the password (no separators in the password)', () => {
    for (let i = 0; i < 20; i++) {
      const p = generateInitialPassword();
      const g = passwordGroups(p);
      expect(g).toHaveLength(3);
      for (const x of g) expect(x).toHaveLength(4);
      expect(g.join('')).toBe(p);
    }
  });

  // Assumption: a length not multiple of 4 leaves a shorter last group.
  it('leaves a shorter last group', () => {
    expect(passwordGroups('abcdef')).toEqual(['abcd', 'ef']);
  });
});
