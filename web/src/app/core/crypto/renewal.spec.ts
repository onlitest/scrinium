// Spec: docs/specs/fetta-5.md §7 (renewal of an initiative in the next school year).
import {
  aiIdIndex,
  type Bytes,
  CryptoError,
  generateAiId,
  generateDataKey,
  keyIdOf,
  open,
  PASSWORD_ALPHABET,
  seal,
} from '.';
import { extendCredential, replaceCredential } from './renewal';
import { type CredentialRecord } from './rotation';

const enc = new TextEncoder();
const dec = new TextDecoder();
const arr = (b: Uint8Array) => Array.from(b);

/** A copy of the envelope with its last byte (GCM tag) changed. */
function tampered(envelope: Bytes): Bytes {
  const copy = Uint8Array.from(envelope);
  copy[copy.length - 1] ^= 0x01;
  return copy;
}

async function expectCryptoError(p: Promise<unknown>, code: string): Promise<void> {
  await expect(p).rejects.toBeInstanceOf(CryptoError);
  await expect(p).rejects.toMatchObject({ code });
}

/** The envelope carries the id of `key` in its header (fetta-1.md §4). */
async function expectSealedWith(envelope: Bytes, key: Bytes): Promise<void> {
  expect(envelope[0]).toBe(0x01);
  expect(arr(envelope.slice(1, 17))).toEqual(arr(await keyIdOf(key)));
}

describe('extendCredential', () => {
  const oldKey = generateDataKey();
  const newKey = generateDataKey();
  const raw = generateAiId();
  const password = enc.encode('Ab3dEf4gHj5k');
  const record = async (over: Partial<CredentialRecord> = {}): Promise<CredentialRecord> => ({
    id: 'credential-1',
    aiIdEnc: await seal(oldKey, raw),
    initialPasswordEnc: await seal(oldKey, password),
    ...over,
  });

  it('keeps the pseudonym and the password, sealed with the new key', async () => {
    const renewed = await extendCredential(await record(), oldKey, newKey);
    expect(renewed.sourceId).toBe('credential-1');
    await expectSealedWith(renewed.aiIdEnc, newKey);
    expect(arr(await open(newKey, renewed.aiIdEnc))).toEqual(arr(raw));
    expect(renewed.initialPasswordEnc).not.toBeNull();
    await expectSealedWith(renewed.initialPasswordEnc!, newKey);
    expect(arr(await open(newKey, renewed.initialPasswordEnc!))).toEqual(arr(password));
  });

  it('the old key no longer opens the new envelopes', async () => {
    const renewed = await extendCredential(await record(), oldKey, newKey);
    await expectCryptoError(open(oldKey, renewed.aiIdEnc), 'key_mismatch');
    await expectCryptoError(open(oldKey, renewed.initialPasswordEnc!), 'key_mismatch');
  });

  it('computes the index of the pseudonym with the new key', async () => {
    const { aiIdIndex: index } = await extendCredential(await record(), oldKey, newKey);
    expect(arr(index)).toEqual(arr(await aiIdIndex(newKey, raw)));
    expect(arr(index)).not.toEqual(arr(await aiIdIndex(oldKey, raw)));
  });

  it('keeps a missing password as null', async () => {
    const renewed = await extendCredential(
      await record({ initialPasswordEnc: null }),
      oldKey,
      newKey,
    );
    expect(renewed.initialPasswordEnc).toBeNull();
    expect(arr(await open(newKey, renewed.aiIdEnc))).toEqual(arr(raw));
  });

  it('rejects a pseudonym or a password that does not open', async () => {
    const other = generateDataKey();
    const good = await record();
    const cases: [Partial<CredentialRecord>, string][] = [
      [{ aiIdEnc: await seal(other, raw) }, 'key_mismatch'],
      [{ aiIdEnc: tampered(good.aiIdEnc) }, 'auth_failed'],
      [{ initialPasswordEnc: await seal(other, password) }, 'key_mismatch'],
      [{ initialPasswordEnc: tampered(good.initialPasswordEnc!) }, 'auth_failed'],
    ];
    for (const [over, code] of cases) {
      await expectCryptoError(extendCredential({ ...good, ...over }, oldKey, newKey), code);
    }
  });

  it('does not modify the record or the keys', async () => {
    const r = await record();
    const before = [r.aiIdEnc, r.initialPasswordEnc!, oldKey, newKey].map(arr);
    await extendCredential(r, oldKey, newKey);
    expect([r.aiIdEnc, r.initialPasswordEnc!, oldKey, newKey].map(arr)).toEqual(before);
  });
});

describe('replaceCredential', () => {
  const newKey = generateDataKey();

  it('creates a pseudonym of 16 bytes with its index, for the given credential', async () => {
    const renewed = await replaceCredential('credential-1', newKey, true);
    expect(renewed.sourceId).toBe('credential-1');
    await expectSealedWith(renewed.aiIdEnc, newKey);
    const raw = await open(newKey, renewed.aiIdEnc);
    expect(raw).toHaveLength(16);
    expect(arr(renewed.aiIdIndex)).toEqual(arr(await aiIdIndex(newKey, raw)));
  });

  it('creates an initial password that follows the rules of fetta-2.md §5.2', async () => {
    const renewed = await replaceCredential('credential-1', newKey, true);
    expect(renewed.initialPasswordEnc).not.toBeNull();
    await expectSealedWith(renewed.initialPasswordEnc!, newKey);
    const password = dec.decode(await open(newKey, renewed.initialPasswordEnc!));
    expect(password).toHaveLength(12);
    for (const symbol of password) expect(PASSWORD_ALPHABET).toContain(symbol);
    for (const kind of [/[A-Z]/, /[a-z]/, /[0-9]/]) expect(password).toMatch(kind);
  });

  it('has no password when the initiative does not use them', async () => {
    const renewed = await replaceCredential('credential-1', newKey, false);
    expect(renewed.initialPasswordEnc).toBeNull();
    expect(await open(newKey, renewed.aiIdEnc)).toHaveLength(16);
  });

  it('never repeats a pseudonym or a password, even for the same credential', async () => {
    const renewed = await Promise.all(
      Array.from({ length: 50 }, () => replaceCredential('credential-1', newKey, true)),
    );
    const opened = (envelopes: Bytes[]) =>
      Promise.all(envelopes.map(async (e) => arr(await open(newKey, e)).join()));
    expect(new Set(await opened(renewed.map((r) => r.aiIdEnc))).size).toBe(50);
    expect(new Set(await opened(renewed.map((r) => r.initialPasswordEnc!))).size).toBe(50);
  });

  it('does not modify the key', async () => {
    const before = arr(newKey);
    await replaceCredential('credential-1', newKey, true);
    expect(arr(newKey)).toEqual(before);
  });
});
