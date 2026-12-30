// Spec: docs/specs/fetta-3.md §5.1 (public key fingerprint and attestation).
// Expected values are computed independently with Web Crypto; the fixed vectors were computed
// outside the project (Python hashlib/hmac) on the P-256 base point.
import {
  attestPublicKey,
  CryptoError,
  generateDataKey,
  generateKeyPair,
  publicKeyFingerprint,
  verifyAttestation,
} from './index';

const enc = new TextEncoder();
const bs = (b: Uint8Array) => new Uint8Array(b) as Uint8Array<ArrayBuffer>;
const arr = (b: Uint8Array) => Array.from(b);
const hex = (b: Uint8Array) => Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('');
const unhex = (s: string) => Uint8Array.from(s.match(/../g) ?? [], (h) => parseInt(h, 16));
const CROCKFORD = '0123456789ABCDEFGHJKMNPQRSTVWXYZ';

const USER = '0f8e2a3c-1b2d-4e5f-8a9b-0c1d2e3f4a5b';
const OTHER_USER = '0f8e2a3c-1b2d-4e5f-8a9b-0c1d2e3f4a5c';
const SEQ_KEY = Uint8Array.from({ length: 32 }, (_, i) => i);
const BASE_POINT = unhex(
  '04' +
    '6b17d1f2e12c4247f8bce6e563a440f277037d812deb33a0f4a13945d898c296' +
    '4fe342e2fe1a7f9b8ee7eb4a7c0f9e162bce33576b315ececbb6406837bf51f5',
);

function concat(a: Uint8Array, b: Uint8Array): Uint8Array {
  const out = new Uint8Array(a.length + b.length);
  out.set(a);
  out.set(b, a.length);
  return out;
}

/** Copy of `b` with one bit of byte `at` flipped. */
function flip(b: Uint8Array, at: number, bit = 0): Uint8Array {
  const out = Uint8Array.from(b);
  out[at] ^= 1 << bit;
  return out;
}

/** The same bytes as a view into a larger buffer. */
function view(b: Uint8Array): Uint8Array {
  const buffer = new Uint8Array(b.length + 16).fill(0xaa);
  buffer.set(b, 8);
  return buffer.subarray(8, 8 + b.length);
}

async function oracleFingerprint(publicKey: Uint8Array): Promise<string> {
  const data = bs(concat(enc.encode('scrinium/public-key'), publicKey));
  const digest = new Uint8Array(await crypto.subtle.digest('SHA-256', data));
  const bits = Array.from(digest, (b) => b.toString(2).padStart(8, '0'))
    .join('')
    .slice(0, 100);
  const chars = (bits.match(/.{5}/g) ?? []).map((b) => CROCKFORD[parseInt(b, 2)]).join('');
  return (chars.match(/.{4}/g) ?? []).join('-');
}

async function oracleAttestation(
  registryKey: Uint8Array,
  userId: string,
  publicKey: Uint8Array,
): Promise<Uint8Array> {
  const ikm = await crypto.subtle.importKey('raw', bs(registryKey), 'HKDF', false, ['deriveBits']);
  const derived = await crypto.subtle.deriveBits(
    {
      name: 'HKDF',
      hash: 'SHA-256',
      salt: new Uint8Array(0),
      info: bs(enc.encode('scrinium/key-attestation')),
    },
    ikm,
    256,
  );
  const hk = await crypto.subtle.importKey(
    'raw',
    derived,
    { name: 'HMAC', hash: 'SHA-256' },
    false,
    ['sign'],
  );
  const message = bs(concat(enc.encode(userId), publicKey));
  return new Uint8Array(await crypto.subtle.sign('HMAC', hk, message));
}

describe('publicKeyFingerprint', () => {
  it('matches a fixed vector', async () => {
    expect(await publicKeyFingerprint(BASE_POINT)).toBe('EMVH-KK2N-19P8-FSV8-9EJS');
  });

  it('equals the first 100 bits of the labelled SHA-256, computed independently', async () => {
    for (let i = 0; i < 20; i++) {
      const { publicKey } = await generateKeyPair();
      expect(await publicKeyFingerprint(publicKey)).toBe(await oracleFingerprint(publicKey));
    }
  });

  it('is 5 groups of 4 Crockford characters joined by "-"', async () => {
    const { publicKey } = await generateKeyPair();
    expect(await publicKeyFingerprint(publicKey)).toMatch(
      /^[0-9A-HJKMNP-TV-Z]{4}(-[0-9A-HJKMNP-TV-Z]{4}){4}$/,
    );
  });

  it('changes when one bit of the key changes', async () => {
    const reference = await publicKeyFingerprint(BASE_POINT);
    // Only the length and the first byte are checked, so an altered point is still accepted.
    expect(await publicKeyFingerprint(flip(BASE_POINT, 64))).not.toBe(reference);
    expect(await publicKeyFingerprint(flip(BASE_POINT, 1, 7))).not.toBe(reference);
  });

  it('reads only the bytes of a view into a larger buffer', async () => {
    expect(await publicKeyFingerprint(view(BASE_POINT))).toBe(await oracleFingerprint(BASE_POINT));
  });

  const malformed: [string, Uint8Array][] = [
    ['empty', new Uint8Array(0)],
    ['64 bytes', BASE_POINT.slice(0, 64)],
    ['66 bytes', concat(BASE_POINT, new Uint8Array(1))],
    ['64 bytes without the 0x04 marker', BASE_POINT.slice(1)],
    ['a compressed point (33 bytes)', concat(Uint8Array.of(3), BASE_POINT.slice(1, 33))],
    ['65 bytes starting with 0x00', concat(Uint8Array.of(0), BASE_POINT.slice(1))],
    ['65 bytes starting with 0x02', concat(Uint8Array.of(2), BASE_POINT.slice(1))],
  ];
  for (const [name, key] of malformed) {
    it(`${name} → CryptoError 'malformed'`, async () => {
      const err = await publicKeyFingerprint(key).catch((e: unknown) => e);
      expect(err).toBeInstanceOf(CryptoError);
      expect((err as CryptoError).code).toBe('malformed');
    });
  }
});

describe('attestPublicKey', () => {
  it('matches a fixed vector', async () => {
    expect(hex(await attestPublicKey(SEQ_KEY, USER, BASE_POINT))).toBe(
      'acbfc83e9c6be404c1b5ea39528630db69e04fd409ec0aed5f76a3e38d103044',
    );
  });

  it('equals HMAC(HKDF(registryKey), userId ‖ publicKey) computed independently', async () => {
    for (let i = 0; i < 5; i++) {
      const registryKey = generateDataKey();
      const { publicKey } = await generateKeyPair();
      const userId = crypto.randomUUID();
      const attestation = await attestPublicKey(registryKey, userId, publicKey);
      expect(attestation.length).toBe(32);
      expect(arr(attestation)).toEqual(
        arr(await oracleAttestation(registryKey, userId, publicKey)),
      );
    }
  });

  it('reads only the bytes of views into larger buffers', async () => {
    expect(arr(await attestPublicKey(view(SEQ_KEY), USER, view(BASE_POINT)))).toEqual(
      arr(await oracleAttestation(SEQ_KEY, USER, BASE_POINT)),
    );
  });

  it('does not modify its inputs', async () => {
    const registryKey = Uint8Array.from(SEQ_KEY);
    const publicKey = Uint8Array.from(BASE_POINT);
    await attestPublicKey(registryKey, USER, publicKey);
    expect(arr(registryKey)).toEqual(arr(SEQ_KEY));
    expect(arr(publicKey)).toEqual(arr(BASE_POINT));
  });
});

describe('verifyAttestation', () => {
  let attestation: Uint8Array;

  beforeAll(async () => {
    attestation = await oracleAttestation(SEQ_KEY, USER, BASE_POINT);
  });

  it('accepts an attestation computed independently', async () => {
    expect(await verifyAttestation(SEQ_KEY, USER, BASE_POINT, attestation)).toBe(true);
  });

  it('accepts the output of attestPublicKey', async () => {
    const registryKey = generateDataKey();
    const { publicKey } = await generateKeyPair();
    const own = await attestPublicKey(registryKey, USER, publicKey);
    expect(await verifyAttestation(registryKey, USER, publicKey, own)).toBe(true);
  });

  it('rejects another user id', async () => {
    expect(await verifyAttestation(SEQ_KEY, OTHER_USER, BASE_POINT, attestation)).toBe(false);
  });

  it('rejects another public key', async () => {
    const { publicKey } = await generateKeyPair();
    expect(await verifyAttestation(SEQ_KEY, USER, publicKey, attestation)).toBe(false);
    expect(await verifyAttestation(SEQ_KEY, USER, flip(BASE_POINT, 64), attestation)).toBe(false);
  });

  it('rejects another registry key', async () => {
    expect(await verifyAttestation(flip(SEQ_KEY, 0), USER, BASE_POINT, attestation)).toBe(false);
  });

  it('rejects an attestation with any single byte altered', async () => {
    for (let i = 0; i < 32; i++) {
      const tampered = flip(attestation, i, i % 8);
      expect(await verifyAttestation(SEQ_KEY, USER, BASE_POINT, tampered)).toBe(false);
    }
  });

  it('returns false for a wrong length, even when the common part matches', async () => {
    const wrong = [
      new Uint8Array(0),
      attestation.slice(0, 16),
      attestation.slice(0, 31),
      concat(attestation, new Uint8Array(1)),
      concat(attestation, attestation),
    ];
    for (const value of wrong) {
      expect(await verifyAttestation(SEQ_KEY, USER, BASE_POINT, value)).toBe(false);
    }
  });
});
