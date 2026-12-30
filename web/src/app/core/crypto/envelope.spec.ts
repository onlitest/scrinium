// Spec: docs/specs/fetta-1.md §4 (Envelope) and §5 (data keys and envelopes).
import { CryptoError, generateDataKey, keyIdOf, open, openJson, seal, sealJson } from './index';

const enc = new TextEncoder();
const bs = (b: Uint8Array) => new Uint8Array(b) as Uint8Array<ArrayBuffer>;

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

async function expectCryptoError(fn: () => Promise<unknown>, code: string): Promise<void> {
  const p = Promise.resolve().then(fn);
  await expect(p).rejects.toBeInstanceOf(CryptoError);
  await expect(p).rejects.toMatchObject({ code });
}

/** Independent AES-256-GCM envelope builder following §4. */
async function oracleSeal(key: Uint8Array, plaintext: Uint8Array): Promise<Uint8Array> {
  const keyId = (await sha256(key)).slice(0, 16);
  const nonce = crypto.getRandomValues(new Uint8Array(12));
  const header = concat(new Uint8Array([0x01]), keyId);
  const k = await crypto.subtle.importKey('raw', bs(key), 'AES-GCM', false, ['encrypt']);
  const ct = new Uint8Array(
    await crypto.subtle.encrypt({ name: 'AES-GCM', iv: bs(nonce), additionalData: bs(header) }, k, bs(plaintext)),
  );
  return concat(header, nonce, ct);
}

/** Independent AES-256-GCM envelope opener following §4. */
async function oracleOpen(key: Uint8Array, envelope: Uint8Array): Promise<Uint8Array> {
  const header = envelope.slice(0, 17);
  const nonce = envelope.slice(17, 29);
  const k = await crypto.subtle.importKey('raw', bs(key), 'AES-GCM', false, ['decrypt']);
  return new Uint8Array(
    await crypto.subtle.decrypt(
      { name: 'AES-GCM', iv: bs(nonce), additionalData: bs(header) },
      k,
      bs(envelope.slice(29)),
    ),
  );
}

describe('generateDataKey', () => {
  it('returns 32 random bytes', () => {
    const a = generateDataKey();
    const b = generateDataKey();
    expect(a).toBeInstanceOf(Uint8Array);
    expect(a.length).toBe(32);
    expect(Array.from(a)).not.toEqual(Array.from(b));
  });
});

describe('keyIdOf', () => {
  it('is the first 16 bytes of SHA-256(key)', async () => {
    const key = generateDataKey();
    const expected = (await sha256(key)).slice(0, 16);
    const id = await keyIdOf(key);
    expect(id.length).toBe(16);
    expect(Array.from(id)).toEqual(Array.from(expected));
  });
});

describe('seal / open', () => {
  it('round-trips plaintexts of various sizes, including empty', async () => {
    const key = generateDataKey();
    for (const len of [0, 1, 15, 16, 17, 100, 4096]) {
      const pt = crypto.getRandomValues(new Uint8Array(len));
      const env = await seal(key, pt);
      expect(Array.from(await open(key, env))).toEqual(Array.from(pt));
    }
  });

  it('produces the §4 layout: 0x01 ‖ key_id(16) ‖ nonce(12) ‖ ciphertext ‖ tag(16)', async () => {
    const key = generateDataKey();
    const pt = enc.encode('Rossi Mario');
    const env = await seal(key, pt);
    expect(env.length).toBe(1 + 16 + 12 + pt.length + 16);
    expect(env[0]).toBe(0x01);
    expect(Array.from(env.slice(1, 17))).toEqual(Array.from(await keyIdOf(key)));
  });

  it('empty plaintext gives the minimum length of 45 bytes', async () => {
    const env = await seal(generateDataKey(), new Uint8Array(0));
    expect(env.length).toBe(45);
  });

  it('uses a fresh nonce each time', async () => {
    const key = generateDataKey();
    const pt = enc.encode('same plaintext');
    const a = await seal(key, pt);
    const b = await seal(key, pt);
    expect(Array.from(a.slice(17, 29))).not.toEqual(Array.from(b.slice(17, 29)));
    expect(Array.from(a)).not.toEqual(Array.from(b));
  });

  it('is interoperable with an independent AES-GCM implementation (AAD = 0x01 ‖ key_id)', async () => {
    const key = generateDataKey();
    const pt = enc.encode('interop check');
    // implementation → oracle
    const env = await seal(key, pt);
    expect(new TextDecoder().decode(await oracleOpen(key, env))).toBe('interop check');
    // oracle → implementation
    const env2 = await oracleSeal(key, pt);
    expect(new TextDecoder().decode(await open(key, env2))).toBe('interop check');
  });

  it('rejects another key with key_mismatch', async () => {
    const env = await seal(generateDataKey(), enc.encode('secret'));
    await expectCryptoError(() => open(generateDataKey(), env), 'key_mismatch');
  });

  it('rejects a flipped key_id byte with key_mismatch', async () => {
    const key = generateDataKey();
    const env = await seal(key, enc.encode('secret'));
    env[5] ^= 0x01;
    await expectCryptoError(() => open(key, env), 'key_mismatch');
  });

  it('rejects a flipped ciphertext byte with auth_failed', async () => {
    const key = generateDataKey();
    const env = await seal(key, enc.encode('secret'));
    env[29] ^= 0x01;
    await expectCryptoError(() => open(key, env), 'auth_failed');
  });

  it('rejects a flipped nonce byte with auth_failed', async () => {
    const key = generateDataKey();
    const env = await seal(key, enc.encode('secret'));
    env[20] ^= 0x80;
    await expectCryptoError(() => open(key, env), 'auth_failed');
  });

  it('rejects a flipped tag byte with auth_failed', async () => {
    const key = generateDataKey();
    const env = await seal(key, enc.encode('secret'));
    env[env.length - 1] ^= 0x01;
    await expectCryptoError(() => open(key, env), 'auth_failed');
  });

  it('rejects a wrong version byte with malformed', async () => {
    const key = generateDataKey();
    const env = await seal(key, enc.encode('secret'));
    env[0] = 0x02;
    await expectCryptoError(() => open(key, env), 'malformed');
    env[0] = 0x00;
    await expectCryptoError(() => open(key, env), 'malformed');
  });

  it('rejects envelopes shorter than 45 bytes with malformed', async () => {
    const key = generateDataKey();
    const env = await seal(key, new Uint8Array(0));
    await expectCryptoError(() => open(key, env.slice(0, 44)), 'malformed');
    await expectCryptoError(() => open(key, new Uint8Array(0)), 'malformed');
    await expectCryptoError(() => open(key, new Uint8Array([0x01])), 'malformed');
  });
});

describe('sealJson / openJson', () => {
  it('round-trips JSON values', async () => {
    const key = generateDataKey();
    const value = { first_name: 'Niccolò', last_name: "D'Àngelo", n: 3, list: [1, 'due', null], nested: { ok: true } };
    const env = await sealJson(key, value);
    expect(await openJson<typeof value>(key, env)).toEqual(value);
  });

  it('encrypts the UTF-8 JSON text in a regular envelope', async () => {
    const key = generateDataKey();
    const value = { email: 'mario.rossi@example.it' };
    const env = await sealJson(key, value);
    expect(env[0]).toBe(0x01);
    const pt = await open(key, env);
    expect(JSON.parse(new TextDecoder().decode(pt))).toEqual(value);
  });

  it('propagates key_mismatch from open', async () => {
    const env = await sealJson(generateDataKey(), { a: 1 });
    await expectCryptoError(() => openJson(generateDataKey(), env), 'key_mismatch');
  });
});
