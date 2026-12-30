// Spec: docs/specs/fetta-4.md §7 (key rotation) and docs/03-modello-crittografico.md (blind indexes).
import {
  aiIdIndex,
  type Bytes,
  CryptoError,
  generateAiId,
  generateDataKey,
  keyIdOf,
  lookupHmac,
  open,
  openJson,
  seal,
  sealJson,
} from '.';
import {
  type CredentialRecord,
  type RegistryRecord,
  rotateCredential,
  rotateRegistryRecord,
} from './rotation';

const enc = new TextEncoder();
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

describe('rotateRegistryRecord', () => {
  const oldKey = generateDataKey();
  const newKey = generateDataKey();
  const record = async (profile: unknown): Promise<RegistryRecord> => ({
    id: 'student-1',
    encryptedProfile: await sealJson(oldKey, profile),
  });

  it('seals the same profile with the new key and keeps the id', async () => {
    const profile = {
      first_name: 'Niccolò',
      last_name: "D'Àngelo",
      email: 'n.dangelo@example.org',
    };
    const rotated = await rotateRegistryRecord(await record(profile), oldKey, newKey);
    expect(rotated.id).toBe('student-1');
    await expectSealedWith(rotated.encryptedProfile, newKey);
    expect(await openJson(newKey, rotated.encryptedProfile)).toEqual(profile);
  });

  it('the old key no longer opens the rotated profile', async () => {
    const rotated = await rotateRegistryRecord(
      await record({ last_name: 'Prova' }),
      oldKey,
      newKey,
    );
    await expectCryptoError(open(oldKey, rotated.encryptedProfile), 'key_mismatch');
  });

  it('keeps the JSON text byte for byte: key order, spacing and unknown fields', async () => {
    const json = enc.encode(
      '{ "note" : "campo futuro",\n "last_name":"Prova", "extra": [1, null] }',
    );
    const rotated = await rotateRegistryRecord(
      { id: 's', encryptedProfile: await seal(oldKey, json) },
      oldKey,
      newKey,
    );
    expect(arr(await open(newKey, rotated.encryptedProfile))).toEqual(arr(json));
  });

  it('computes lookupHmac with the new key from external_id, even with an email', async () => {
    const r = await record({ external_id: 'R0001', email: 'prova@example.org' });
    const { lookupHmac: hmac } = await rotateRegistryRecord(r, oldKey, newKey);
    expect(hmac).not.toBeNull();
    expect(arr(hmac!)).toEqual(arr(await lookupHmac(newKey, 'ext:R0001')));
    expect(arr(hmac!)).not.toEqual(arr(await lookupHmac(oldKey, 'ext:R0001')));
  });

  it('falls back to the email, also when external_id is empty', async () => {
    const expected = arr(await lookupHmac(newKey, 'email:prova@example.org'));
    for (const profile of [
      { email: 'prova@example.org' },
      { external_id: '', email: 'prova@example.org' },
    ]) {
      const rotated = await rotateRegistryRecord(await record(profile), oldKey, newKey);
      expect(rotated.lookupHmac).not.toBeNull();
      expect(arr(rotated.lookupHmac!)).toEqual(expected);
    }
  });

  it('has a null lookupHmac without external_id and email', async () => {
    const r = await record({ first_name: 'Alunno', last_name: 'Prova' });
    expect((await rotateRegistryRecord(r, oldKey, newKey)).lookupHmac).toBeNull();
  });

  it('rejects a profile sealed with another key', async () => {
    const r = { id: 's', encryptedProfile: await sealJson(generateDataKey(), { last_name: 'X' }) };
    await expectCryptoError(rotateRegistryRecord(r, oldKey, newKey), 'key_mismatch');
  });

  it('rejects a tampered profile', async () => {
    const r = await record({ last_name: 'Prova' });
    const bad = { ...r, encryptedProfile: tampered(r.encryptedProfile) };
    await expectCryptoError(rotateRegistryRecord(bad, oldKey, newKey), 'auth_failed');
  });

  it('does not modify the record or the keys', async () => {
    const r = await record({ last_name: 'Prova' });
    const before = [r.encryptedProfile, oldKey, newKey].map(arr);
    await rotateRegistryRecord(r, oldKey, newKey);
    expect([r.encryptedProfile, oldKey, newKey].map(arr)).toEqual(before);
  });
});

describe('rotateCredential', () => {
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

  it('keeps the id, the pseudonym and the password, sealed with the new key', async () => {
    const rotated = await rotateCredential(await record(), oldKey, newKey);
    expect(rotated.id).toBe('credential-1');
    await expectSealedWith(rotated.aiIdEnc, newKey);
    expect(arr(await open(newKey, rotated.aiIdEnc))).toEqual(arr(raw));
    expect(rotated.initialPasswordEnc).not.toBeNull();
    await expectSealedWith(rotated.initialPasswordEnc!, newKey);
    expect(arr(await open(newKey, rotated.initialPasswordEnc!))).toEqual(arr(password));
  });

  it('the old key no longer opens the rotated envelopes', async () => {
    const rotated = await rotateCredential(await record(), oldKey, newKey);
    await expectCryptoError(open(oldKey, rotated.aiIdEnc), 'key_mismatch');
    await expectCryptoError(open(oldKey, rotated.initialPasswordEnc!), 'key_mismatch');
  });

  it('recomputes the index of the pseudonym with the new key', async () => {
    const { aiIdIndex: index } = await rotateCredential(await record(), oldKey, newKey);
    expect(arr(index)).toEqual(arr(await aiIdIndex(newKey, raw)));
    expect(arr(index)).not.toEqual(arr(await aiIdIndex(oldKey, raw)));
  });

  it('keeps a missing password as null', async () => {
    const r = await record({ initialPasswordEnc: null });
    const rotated = await rotateCredential(r, oldKey, newKey);
    expect(rotated.initialPasswordEnc).toBeNull();
    expect(arr(await open(newKey, rotated.aiIdEnc))).toEqual(arr(raw));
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
      await expectCryptoError(rotateCredential({ ...good, ...over }, oldKey, newKey), code);
    }
  });

  it('does not modify the record', async () => {
    const r = await record();
    const before = [r.aiIdEnc, r.initialPasswordEnc!].map(arr);
    await rotateCredential(r, oldKey, newKey);
    expect([r.aiIdEnc, r.initialPasswordEnc!].map(arr)).toEqual(before);
  });
});
