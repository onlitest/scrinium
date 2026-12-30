// Spec: docs/specs/fetta-1.md §4 (public key) and §5 (key pairs).
// @noble/curves is used here only as an independent P-256 oracle.
import { p256 } from '@noble/curves/nist.js';
import {
  CryptoError,
  decryptPrivateKey,
  encryptPrivateKey,
  generateDataKey,
  generateKeyPair,
  keyIdOf,
  open,
  publicKeyFromPrivate,
} from './index';

const arr = (b: Uint8Array) => Array.from(b);

async function expectCryptoError(fn: () => Promise<unknown>, code: string): Promise<void> {
  const p = Promise.resolve().then(fn);
  await expect(p).rejects.toBeInstanceOf(CryptoError);
  await expect(p).rejects.toMatchObject({ code });
}

describe('generateKeyPair', () => {
  it('returns a 32-byte private scalar and a 65-byte uncompressed public point', async () => {
    const { privateKey, publicKey } = await generateKeyPair();
    expect(privateKey.length).toBe(32);
    expect(publicKey.length).toBe(65);
    expect(publicKey[0]).toBe(0x04);
    expect(() => p256.Point.fromBytes(publicKey)).not.toThrow();
  });

  it('public key is the P-256 point of the private scalar', async () => {
    const { privateKey, publicKey } = await generateKeyPair();
    expect(arr(publicKey)).toEqual(arr(p256.getPublicKey(privateKey, false)));
  });

  it('generates different pairs each time', async () => {
    const a = await generateKeyPair();
    const b = await generateKeyPair();
    expect(arr(a.privateKey)).not.toEqual(arr(b.privateKey));
    expect(arr(a.publicKey)).not.toEqual(arr(b.publicKey));
  });
});

describe('publicKeyFromPrivate', () => {
  it('matches the public key returned by generateKeyPair', async () => {
    const { privateKey, publicKey } = await generateKeyPair();
    expect(arr(publicKeyFromPrivate(privateKey))).toEqual(arr(publicKey));
  });

  it('matches an independent P-256 implementation', () => {
    const priv = p256.utils.randomSecretKey();
    const pub = publicKeyFromPrivate(priv);
    expect(pub.length).toBe(65);
    expect(arr(pub)).toEqual(arr(p256.getPublicKey(priv, false)));
  });
});

describe('encryptPrivateKey / decryptPrivateKey', () => {
  it('round-trips the private key', async () => {
    const { privateKey } = await generateKeyPair();
    const unlockKey = generateDataKey();
    const env = await encryptPrivateKey(privateKey, unlockKey);
    expect(arr(await decryptPrivateKey(env, unlockKey))).toEqual(arr(privateKey));
  });

  it('is a regular envelope sealed with the unlock key', async () => {
    const { privateKey } = await generateKeyPair();
    const unlockKey = generateDataKey();
    const env = await encryptPrivateKey(privateKey, unlockKey);
    expect(env[0]).toBe(0x01);
    expect(env.length).toBe(1 + 16 + 12 + 32 + 16);
    expect(arr(env.slice(1, 17))).toEqual(arr(await keyIdOf(unlockKey)));
    expect(arr(await open(unlockKey, env))).toEqual(arr(privateKey));
  });

  it('rejects a wrong unlock key (wrong password) with key_mismatch', async () => {
    const { privateKey } = await generateKeyPair();
    const env = await encryptPrivateKey(privateKey, generateDataKey());
    await expectCryptoError(() => decryptPrivateKey(env, generateDataKey()), 'key_mismatch');
  });
});
