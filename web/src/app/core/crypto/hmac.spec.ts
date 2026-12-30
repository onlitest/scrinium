// Spec: docs/specs/fetta-1.md §5 (blind index for deduplication).
// Assumption: the HKDF step uses an empty salt and 32 bytes of output, like
// every other HKDF in §5 (the spec does not state the salt for "scrinium/lookup").
import { generateDataKey, lookupHmac } from './index';

const enc = new TextEncoder();
const bs = (b: Uint8Array) => new Uint8Array(b) as Uint8Array<ArrayBuffer>;
const arr = (b: Uint8Array) => Array.from(b);

async function oracleLookup(registryKey: Uint8Array, normalized: string): Promise<Uint8Array> {
  const ikm = await crypto.subtle.importKey('raw', bs(registryKey), 'HKDF', false, ['deriveBits']);
  const derived = await crypto.subtle.deriveBits(
    { name: 'HKDF', hash: 'SHA-256', salt: new Uint8Array(0), info: bs(enc.encode('scrinium/lookup')) },
    ikm,
    256,
  );
  const hk = await crypto.subtle.importKey('raw', derived, { name: 'HMAC', hash: 'SHA-256' }, false, ['sign']);
  return new Uint8Array(await crypto.subtle.sign('HMAC', hk, bs(enc.encode(normalized))));
}

describe('lookupHmac', () => {
  const key = generateDataKey();

  it('returns 32 bytes and is deterministic', async () => {
    const a = await lookupHmac(key, 'ext:R12345');
    const b = await lookupHmac(key, 'ext:R12345');
    expect(a.length).toBe(32);
    expect(arr(a)).toEqual(arr(b));
  });

  it('matches HMAC-SHA-256(HKDF(registryKey, "scrinium/lookup"), value) computed independently', async () => {
    const value = 'email:mario.rossi@example.it';
    expect(arr(await lookupHmac(key, value))).toEqual(arr(await oracleLookup(key, value)));
  });

  it('applies the normalization before the HMAC', async () => {
    expect(arr(await lookupHmac(key, '  Mario.Rossi@Example.IT '))).toEqual(
      arr(await oracleLookup(key, 'mario.rossi@example.it')),
    );
  });

  it('trims and lowercases', async () => {
    const a = await lookupHmac(key, '  Mario.Rossi@Example.IT ');
    const b = await lookupHmac(key, 'mario.rossi@example.it');
    expect(arr(a)).toEqual(arr(b));
  });

  it('collapses inner whitespace to one space', async () => {
    const ref = await lookupHmac(key, 'mario rossi');
    expect(arr(await lookupHmac(key, 'mario    rossi'))).toEqual(arr(ref));
    expect(arr(await lookupHmac(key, 'mario\t\n rossi'))).toEqual(arr(ref));
    expect(arr(await lookupHmac(key, 'mariorossi'))).not.toEqual(arr(ref));
  });

  it('normalizes to NFC (composed and decomposed accents match)', async () => {
    const a = await lookupHmac(key, 'Nicol\u00f2 D\u00e8');
    const b = await lookupHmac(key, 'Nicolo\u0300 De\u0300');
    expect(arr(a)).toEqual(arr(b));
    expect(arr(a)).toEqual(arr(await oracleLookup(key, 'nicol\u00f2 d\u00e8')));
  });

  it('lowercases accented capitals', async () => {
    expect(arr(await lookupHmac(key, '\u00c8RCOLE'))).toEqual(arr(await lookupHmac(key, '\u00e8rcole')));
  });

  it('gives different outputs for different values', async () => {
    expect(arr(await lookupHmac(key, 'ext:1'))).not.toEqual(arr(await lookupHmac(key, 'ext:2')));
  });

  it('gives different outputs with different registry keys', async () => {
    const other = generateDataKey();
    expect(arr(await lookupHmac(key, 'ext:R1'))).not.toEqual(arr(await lookupHmac(other, 'ext:R1')));
  });
});
