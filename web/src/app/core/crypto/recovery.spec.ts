// Spec: docs/specs/fetta-1.md §3.5 (check code canonical form) and §5 (recovery sheet).
// @scure/bip39 with the Italian word list is used as an independent BIP-39 oracle.
import { entropyToMnemonic, mnemonicToEntropy, validateMnemonic } from '@scure/bip39';
import { wordlist as italian } from '@scure/bip39/wordlists/italian.js';
import {
  bytesToWords,
  checkCodeHash,
  computeCheckCode,
  CryptoError,
  generateRecoveryKit,
  normalizeCheckCode,
  publicKeyFromPrivate,
  wordsToBytes,
} from './index';

const enc = new TextEncoder();
const bs = (b: Uint8Array) => new Uint8Array(b) as Uint8Array<ArrayBuffer>;
const arr = (b: Uint8Array) => Array.from(b);
const CROCKFORD = '0123456789ABCDEFGHJKMNPQRSTVWXYZ';

function concat(...parts: Uint8Array[]): Uint8Array {
  const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
  let off = 0;
  for (const p of parts) {
    out.set(p, off);
    off += p.length;
  }
  return out;
}

async function sha256(data: Uint8Array): Promise<Uint8Array> {
  return new Uint8Array(await crypto.subtle.digest('SHA-256', bs(data)));
}

/** Independent check code: Crockford base32 of the first 40 bits, big-endian, 5 bits per char. */
async function oracleCheckCode(priv: Uint8Array, epoch: Uint8Array): Promise<string> {
  const h = await sha256(concat(enc.encode('scrinium/check'), priv, epoch));
  let bits = 0n;
  for (let i = 0; i < 5; i++) bits = (bits << 8n) | BigInt(h[i]);
  let out = '';
  for (let i = 7; i >= 0; i--) out += CROCKFORD[Number((bits >> BigInt(i * 5)) & 31n)];
  return out;
}

function catchSync(fn: () => unknown): unknown {
  try {
    fn();
  } catch (e) {
    return e;
  }
  return undefined;
}

function expectCryptoErrorSync(fn: () => unknown, code?: string): void {
  const err = catchSync(fn);
  expect(err).toBeInstanceOf(CryptoError);
  if (code) expect((err as CryptoError).code).toBe(code);
}

const fixedBytes = Uint8Array.from({ length: 32 }, (_, i) => (i * 37 + 11) & 0xff);

describe('bytesToWords / wordsToBytes', () => {
  it('turns 32 bytes into 24 words from the Italian BIP-39 list', () => {
    const words = bytesToWords(crypto.getRandomValues(new Uint8Array(32)));
    expect(words.length).toBe(24);
    for (const w of words) expect(italian).toContain(w);
  });

  it('matches @scure/bip39 entropyToMnemonic with the Italian list', () => {
    const bytes = crypto.getRandomValues(new Uint8Array(32));
    expect(bytesToWords(bytes)).toEqual(entropyToMnemonic(bytes, italian).split(' '));
    expect(bytesToWords(fixedBytes)).toEqual(entropyToMnemonic(fixedBytes, italian).split(' '));
  });

  it('round-trips: wordsToBytes(bytesToWords(x)) == x', () => {
    for (let i = 0; i < 10; i++) {
      const bytes = crypto.getRandomValues(new Uint8Array(32));
      expect(arr(wordsToBytes(bytesToWords(bytes)))).toEqual(arr(bytes));
    }
  });

  it('decodes a mnemonic produced by @scure/bip39', () => {
    const bytes = crypto.getRandomValues(new Uint8Array(32));
    const words = entropyToMnemonic(bytes, italian).split(' ');
    expect(arr(wordsToBytes(words))).toEqual(arr(bytes));
    expect(arr(mnemonicToEntropy(bytesToWords(bytes).join(' '), italian))).toEqual(arr(bytes));
  });

  it('rejects a word outside the list with invalid_word', () => {
    const words = bytesToWords(fixedBytes);
    const bad = [...words];
    bad[7] = 'xyzzy';
    expect(italian).not.toContain('xyzzy');
    expectCryptoErrorSync(() => wordsToBytes(bad), 'invalid_word');
  });

  it('rejects swapped words with invalid_checksum', () => {
    const words = bytesToWords(fixedBytes);
    // Find a deterministic swap of two distinct words that breaks the BIP-39 checksum.
    let swapped: string[] | undefined;
    for (let i = 0; i < 23 && !swapped; i++) {
      for (let j = i + 1; j < 24 && !swapped; j++) {
        if (words[i] === words[j]) continue;
        const s = [...words];
        [s[i], s[j]] = [s[j], s[i]];
        if (!validateMnemonic(s.join(' '), italian)) swapped = s;
      }
    }
    expect(swapped).toBeDefined();
    expectCryptoErrorSync(() => wordsToBytes(swapped!), 'invalid_checksum');
  });

  it('rejects a wrong number of words with a CryptoError', () => {
    const words = bytesToWords(fixedBytes);
    expectCryptoErrorSync(() => wordsToBytes(words.slice(0, 23)));
    expectCryptoErrorSync(() => wordsToBytes([]));
  });
});

describe('generateRecoveryKit', () => {
  it('has the sizes of §5', async () => {
    const kit = await generateRecoveryKit();
    expect(kit.recoveryPrivateKey.length).toBe(32);
    expect(kit.recoveryPublicKey.length).toBe(65);
    expect(kit.recoveryPublicKey[0]).toBe(0x04);
    expect(kit.recoveryWords.length).toBe(24);
    expect(kit.epochKey.length).toBe(32);
    expect(kit.epochWords.length).toBe(24);
    expect(kit.checkCode.length).toBe(8);
  });

  it('recoveryPublicKey is the public key of recoveryPrivateKey', async () => {
    const kit = await generateRecoveryKit();
    expect(arr(kit.recoveryPublicKey)).toEqual(arr(publicKeyFromPrivate(kit.recoveryPrivateKey)));
  });

  it('recoveryWords and epochWords encode the private key and the epoch key', async () => {
    const kit = await generateRecoveryKit();
    for (const w of [...kit.recoveryWords, ...kit.epochWords]) expect(italian).toContain(w);
    expect(arr(wordsToBytes(kit.recoveryWords))).toEqual(arr(kit.recoveryPrivateKey));
    expect(arr(wordsToBytes(kit.epochWords))).toEqual(arr(kit.epochKey));
    expect(kit.recoveryWords).toEqual(bytesToWords(kit.recoveryPrivateKey));
    expect(kit.epochWords).toEqual(bytesToWords(kit.epochKey));
  });

  it('checkCode equals computeCheckCode(recoveryPrivateKey, epochKey)', async () => {
    const kit = await generateRecoveryKit();
    expect(kit.checkCode).toBe(await computeCheckCode(kit.recoveryPrivateKey, kit.epochKey));
    expect(kit.checkCode).toMatch(/^[0-9A-HJKMNP-TV-Z]{8}$/);
  });

  it('generates a different kit each time', async () => {
    const a = await generateRecoveryKit();
    const b = await generateRecoveryKit();
    expect(arr(a.recoveryPrivateKey)).not.toEqual(arr(b.recoveryPrivateKey));
    expect(arr(a.epochKey)).not.toEqual(arr(b.epochKey));
    expect(arr(a.recoveryPrivateKey)).not.toEqual(arr(a.epochKey));
  });
});

describe('computeCheckCode', () => {
  it('is 8 characters of the Crockford alphabet', async () => {
    const kit = await generateRecoveryKit();
    const code = await computeCheckCode(kit.recoveryPrivateKey, kit.epochKey);
    expect(code.length).toBe(8);
    for (const c of code) expect(CROCKFORD).toContain(c);
  });

  it('is deterministic', async () => {
    const priv = crypto.getRandomValues(new Uint8Array(32));
    const epoch = crypto.getRandomValues(new Uint8Array(32));
    expect(await computeCheckCode(priv, epoch)).toBe(await computeCheckCode(priv, epoch));
  });

  it('matches an independent computation', async () => {
    for (let i = 0; i < 5; i++) {
      const priv = crypto.getRandomValues(new Uint8Array(32));
      const epoch = crypto.getRandomValues(new Uint8Array(32));
      expect(await computeCheckCode(priv, epoch)).toBe(await oracleCheckCode(priv, epoch));
    }
    const priv = new Uint8Array(32).fill(1);
    const epoch = new Uint8Array(32).fill(2);
    expect(await computeCheckCode(priv, epoch)).toBe(await oracleCheckCode(priv, epoch));
  });

  it('depends on both keys', async () => {
    const priv = crypto.getRandomValues(new Uint8Array(32));
    const epoch = crypto.getRandomValues(new Uint8Array(32));
    const base = await computeCheckCode(priv, epoch);
    expect(await computeCheckCode(priv, crypto.getRandomValues(new Uint8Array(32)))).not.toBe(base);
    expect(await computeCheckCode(crypto.getRandomValues(new Uint8Array(32)), epoch)).not.toBe(base);
  });
});

describe('normalizeCheckCode', () => {
  it('leaves a canonical code unchanged', () => {
    expect(normalizeCheckCode('7K3M9PQZ')).toBe('7K3M9PQZ');
  });

  it('uppercases', () => {
    expect(normalizeCheckCode('7k3m9pqz')).toBe('7K3M9PQZ');
  });

  it('removes spaces and hyphens', () => {
    expect(normalizeCheckCode('7K3M-9PQZ')).toBe('7K3M9PQZ');
    expect(normalizeCheckCode(' 7k3m 9pqz ')).toBe('7K3M9PQZ');
    expect(normalizeCheckCode('7K-3M 9P-QZ')).toBe('7K3M9PQZ');
  });

  it('maps O→0, I→1, L→1 (in either case)', () => {
    expect(normalizeCheckCode('OILoil23')).toBe('01101123');
    expect(normalizeCheckCode('ABCD EFGO')).toBe('ABCDEFG0');
  });

  it('rejects a code that is not 8 characters after normalization with malformed', () => {
    expectCryptoErrorSync(() => normalizeCheckCode('7K3M9PQ'), 'malformed');
    expectCryptoErrorSync(() => normalizeCheckCode('7K3M9PQZ1'), 'malformed');
    expectCryptoErrorSync(() => normalizeCheckCode(''), 'malformed');
    expectCryptoErrorSync(() => normalizeCheckCode(' - - - '), 'malformed');
  });

  it('keeps a generated check code unchanged and recovers it from a sloppy copy', async () => {
    const kit = await generateRecoveryKit();
    expect(normalizeCheckCode(kit.checkCode)).toBe(kit.checkCode);
    const sloppy = `${kit.checkCode.slice(0, 4).toLowerCase()} - ${kit.checkCode.slice(4)}`;
    expect(normalizeCheckCode(sloppy)).toBe(kit.checkCode);
  });
});

describe('checkCodeHash', () => {
  it('is SHA-256 of the UTF-8 canonical code', async () => {
    const code = '7K3M9PQZ';
    const h = await checkCodeHash(code);
    expect(h.length).toBe(32);
    expect(arr(h)).toEqual(arr(await sha256(enc.encode(code))));
  });

  it('matches for a generated kit', async () => {
    const kit = await generateRecoveryKit();
    expect(arr(await checkCodeHash(kit.checkCode))).toEqual(arr(await sha256(enc.encode(kit.checkCode))));
  });
});
