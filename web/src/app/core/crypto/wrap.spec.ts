// Spec: docs/specs/fetta-1.md §4 (WrappedKey) and §5 (key wrapping, ECIES).
// The interop tests re-implement the ECIES scheme with WebCrypto, using
// @noble/curves only to compute the public coordinates of the recipient key.
import { p256 } from '@noble/curves/nist.js';
import { CryptoError, generateDataKey, generateKeyPair, toBase64Url, unwrapKey, wrapKey } from './index';

const enc = new TextEncoder();
const bs = (b: Uint8Array) => new Uint8Array(b) as Uint8Array<ArrayBuffer>;
const arr = (b: Uint8Array) => Array.from(b);

function concat(...parts: Uint8Array[]): Uint8Array {
  const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
  let off = 0;
  for (const p of parts) {
    out.set(p, off);
    off += p.length;
  }
  return out;
}

async function expectCryptoError(fn: () => Promise<unknown>, code: string | string[]): Promise<void> {
  const codes = Array.isArray(code) ? code : [code];
  let err: unknown;
  try {
    await fn();
  } catch (e) {
    err = e;
  }
  expect(err).toBeInstanceOf(CryptoError);
  expect(codes).toContain((err as CryptoError).code);
}

async function importEcdhPrivate(priv: Uint8Array): Promise<CryptoKey> {
  const pub = p256.getPublicKey(priv, false);
  const jwk: JsonWebKey = {
    kty: 'EC',
    crv: 'P-256',
    d: toBase64Url(priv),
    x: toBase64Url(pub.slice(1, 33)),
    y: toBase64Url(pub.slice(33, 65)),
    ext: true,
  };
  return crypto.subtle.importKey('jwk', jwk, { name: 'ECDH', namedCurve: 'P-256' }, false, ['deriveBits']);
}

async function importEcdhPublic(pub: Uint8Array): Promise<CryptoKey> {
  return crypto.subtle.importKey('raw', bs(pub), { name: 'ECDH', namedCurve: 'P-256' }, false, []);
}

async function kek(shared: Uint8Array, ephPub: Uint8Array, recipientPub: Uint8Array): Promise<CryptoKey> {
  const ikm = await crypto.subtle.importKey('raw', bs(shared), 'HKDF', false, ['deriveBits']);
  const bits = await crypto.subtle.deriveBits(
    { name: 'HKDF', hash: 'SHA-256', salt: bs(concat(ephPub, recipientPub)), info: bs(enc.encode('scrinium/wrap')) },
    ikm,
    256,
  );
  return crypto.subtle.importKey('raw', bits, 'AES-GCM', false, ['encrypt', 'decrypt']);
}

/** Independent ECIES unwrap following §4/§5. */
async function oracleUnwrap(wrapped: Uint8Array, recipientPriv: Uint8Array): Promise<Uint8Array> {
  const recipientPub = p256.getPublicKey(recipientPriv, false);
  const ephPub = wrapped.slice(1, 66);
  const nonce = wrapped.slice(66, 78);
  const ct = wrapped.slice(78);
  const shared = new Uint8Array(
    await crypto.subtle.deriveBits(
      { name: 'ECDH', public: await importEcdhPublic(ephPub) },
      await importEcdhPrivate(recipientPriv),
      256,
    ),
  );
  const k = await kek(shared, ephPub, recipientPub);
  return new Uint8Array(
    await crypto.subtle.decrypt(
      { name: 'AES-GCM', iv: bs(nonce), additionalData: bs(concat(new Uint8Array([0x01]), ephPub)) },
      k,
      bs(ct),
    ),
  );
}

/** Independent ECIES wrap following §4/§5. */
async function oracleWrap(dataKey: Uint8Array, recipientPub: Uint8Array): Promise<Uint8Array> {
  const ephPriv = p256.utils.randomSecretKey();
  const ephPub = p256.getPublicKey(ephPriv, false);
  const shared = new Uint8Array(
    await crypto.subtle.deriveBits(
      { name: 'ECDH', public: await importEcdhPublic(recipientPub) },
      await importEcdhPrivate(ephPriv),
      256,
    ),
  );
  const k = await kek(shared, ephPub, recipientPub);
  const nonce = crypto.getRandomValues(new Uint8Array(12));
  const ct = new Uint8Array(
    await crypto.subtle.encrypt(
      { name: 'AES-GCM', iv: bs(nonce), additionalData: bs(concat(new Uint8Array([0x01]), ephPub)) },
      k,
      bs(dataKey),
    ),
  );
  return concat(new Uint8Array([0x01]), ephPub, nonce, ct);
}

describe('wrapKey / unwrapKey', () => {
  it('produces 126 bytes: 0x01 ‖ ephemeral_pub(65) ‖ nonce(12) ‖ ciphertext(32) ‖ tag(16)', async () => {
    const { publicKey } = await generateKeyPair();
    const wrapped = await wrapKey(generateDataKey(), publicKey);
    expect(wrapped.length).toBe(126);
    expect(wrapped[0]).toBe(0x01);
    const eph = wrapped.slice(1, 66);
    expect(eph[0]).toBe(0x04);
    expect(() => p256.Point.fromBytes(eph)).not.toThrow();
  });

  it('round-trips the data key', async () => {
    const { privateKey, publicKey } = await generateKeyPair();
    const dataKey = generateDataKey();
    const wrapped = await wrapKey(dataKey, publicKey);
    expect(arr(await unwrapKey(wrapped, privateKey))).toEqual(arr(dataKey));
  });

  it('uses a fresh ephemeral key and nonce each time', async () => {
    const { publicKey } = await generateKeyPair();
    const dataKey = generateDataKey();
    const a = await wrapKey(dataKey, publicKey);
    const b = await wrapKey(dataKey, publicKey);
    expect(arr(a.slice(1, 66))).not.toEqual(arr(b.slice(1, 66)));
    expect(arr(a)).not.toEqual(arr(b));
  });

  it('rejects the wrong private key with auth_failed', async () => {
    const recipient = await generateKeyPair();
    const other = await generateKeyPair();
    const wrapped = await wrapKey(generateDataKey(), recipient.publicKey);
    await expectCryptoError(() => unwrapKey(wrapped, other.privateKey), 'auth_failed');
  });

  it('rejects a tampered nonce, ciphertext or tag with auth_failed', async () => {
    const { privateKey, publicKey } = await generateKeyPair();
    const wrapped = await wrapKey(generateDataKey(), publicKey);
    for (const idx of [70, 80, 110, 125]) {
      const t = wrapped.slice();
      t[idx] ^= 0x01;
      await expectCryptoError(() => unwrapKey(t, privateKey), 'auth_failed');
    }
  });

  it('rejects a tampered ephemeral key (auth_failed, or malformed if no longer a valid point)', async () => {
    const { privateKey, publicKey } = await generateKeyPair();
    const wrapped = await wrapKey(generateDataKey(), publicKey);
    const t = wrapped.slice();
    t[40] ^= 0x01;
    await expectCryptoError(() => unwrapKey(t, privateKey), ['auth_failed', 'malformed']);
  });

  it('rejects a wrong length with malformed', async () => {
    const { privateKey, publicKey } = await generateKeyPair();
    const wrapped = await wrapKey(generateDataKey(), publicKey);
    await expectCryptoError(() => unwrapKey(wrapped.slice(0, 125), privateKey), 'malformed');
    await expectCryptoError(() => unwrapKey(concat(wrapped, new Uint8Array([0])), privateKey), 'malformed');
    await expectCryptoError(() => unwrapKey(new Uint8Array(0), privateKey), 'malformed');
  });

  it('rejects a wrong version byte with malformed', async () => {
    const { privateKey, publicKey } = await generateKeyPair();
    const wrapped = await wrapKey(generateDataKey(), publicKey);
    wrapped[0] = 0x02;
    await expectCryptoError(() => unwrapKey(wrapped, privateKey), 'malformed');
  });

  it('is unwrappable by an independent ECIES implementation', async () => {
    const { privateKey, publicKey } = await generateKeyPair();
    const dataKey = generateDataKey();
    const wrapped = await wrapKey(dataKey, publicKey);
    expect(arr(await oracleUnwrap(wrapped, privateKey))).toEqual(arr(dataKey));
  });

  it('unwraps keys wrapped by an independent ECIES implementation', async () => {
    const { privateKey, publicKey } = await generateKeyPair();
    const dataKey = generateDataKey();
    const wrapped = await oracleWrap(dataKey, publicKey);
    expect(wrapped.length).toBe(126);
    expect(arr(await unwrapKey(wrapped, privateKey))).toEqual(arr(dataKey));
  });
});
