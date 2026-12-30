// Spec: docs/specs/fetta-3.md §5.3 (KeyringService additions); api/openapi.yaml (MyKeys).
// The fixture is built with the crypto module (its own behaviour is covered in core/crypto/*.spec.ts).
import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
  type TestRequest,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import {
  type Argon2Params,
  type Bytes,
  encryptPrivateKey,
  generateDataKey,
  generateKeyPair,
  toBase64Url,
  wrapKey,
} from '../crypto';
import { KeyringService } from './keyring.service';

const KEYS_URL = '/api/v1/me/keys';
const YEAR_1 = '0f8e2a3c-1b2d-4e5f-8a9b-0c1d2e3f4a5b';
const YEAR_2 = '7d6c5b4a-3e2f-4a1b-9c8d-7e6f5a4b3c2d';
const INITIATIVE_1 = '11111111-1111-4111-8111-111111111111';
const INITIATIVE_2 = '22222222-2222-4222-8222-222222222222';

/** Plain keys a user holds; `body` turns them into the response of GET /me/keys. */
interface KeySet {
  registry: Bytes | null;
  years: Record<string, Bytes>;
  initiatives: Record<string, Bytes>;
}

const arr = (b: Uint8Array) => Array.from(b);

describe('KeyringService: hasRegistryKey, hasYearKey, refresh', () => {
  let service: KeyringService;
  let http: HttpTestingController;
  let privateKey: Bytes;
  let publicKey: Bytes;
  let unlockKey: Bytes;
  let encryptedPrivateKey: string;

  const argon2: Argon2Params = {
    salt: toBase64Url(new Uint8Array(16).fill(7)),
    memory_kib: 8192,
    iterations: 1,
    parallelism: 1,
  };

  beforeAll(async () => {
    ({ privateKey, publicKey } = await generateKeyPair());
    unlockKey = generateDataKey();
    encryptedPrivateKey = toBase64Url(await encryptPrivateKey(privateKey, unlockKey));
  });

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    service = TestBed.inject(KeyringService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    service.lock();
    http.verify();
  });

  const wrap = async (key: Bytes) => toBase64Url(await wrapKey(key, publicKey));

  async function body(keys: KeySet) {
    return {
      public_key: toBase64Url(publicKey),
      encrypted_private_key: encryptedPrivateKey,
      argon2,
      registry_key: keys.registry && (await wrap(keys.registry)),
      school_years: await Promise.all(
        Object.entries(keys.years).map(async ([id, key]) => ({
          school_year_id: id,
          wrapped_year_key: await wrap(key),
        })),
      ),
      initiatives: await Promise.all(
        Object.entries(keys.initiatives).map(async ([id, key]) => ({
          initiative_id: id,
          wrapped_key: await wrap(key),
        })),
      ),
    };
  }

  async function keysRequest(): Promise<TestRequest> {
    for (let i = 0; i < 200; i++) {
      const reqs = http.match((r) => r.url === KEYS_URL);
      if (reqs.length > 0) {
        expect(reqs.length).toBe(1);
        expect(reqs[0].request.method).toBe('GET');
        return reqs[0];
      }
      await new Promise((r) => setTimeout(r, 0));
    }
    throw new Error(`no request to ${KEYS_URL}`);
  }

  async function unlock(keys: KeySet): Promise<void> {
    const response = await body(keys);
    const p = service.unlockWith({ unlockKey });
    (await keysRequest()).flush(response);
    await p;
  }

  async function refresh(keys: KeySet): Promise<void> {
    const response = await body(keys);
    const p = service.refresh();
    (await keysRequest()).flush(response);
    await p;
  }

  const fullSet = (): KeySet => ({
    registry: generateDataKey(),
    years: { [YEAR_1]: generateDataKey() },
    initiatives: { [INITIATIVE_1]: generateDataKey() },
  });
  const emptySet: KeySet = { registry: null, years: {}, initiatives: {} };

  function expectKeys(keys: KeySet): void {
    expect(service.unlocked()).toBe(true);
    expect(arr(service.privateKey())).toEqual(arr(privateKey));
    expect(service.hasRegistryKey()).toBe(keys.registry !== null);
    if (keys.registry) expect(arr(service.registryKey())).toEqual(arr(keys.registry));
    else expect(() => service.registryKey()).toThrow();
    for (const id of [YEAR_1, YEAR_2]) {
      const key = keys.years[id];
      expect(service.hasYearKey(id)).toBe(key !== undefined);
      if (key) expect(arr(service.yearKey(id))).toEqual(arr(key));
      else expect(() => service.yearKey(id)).toThrow();
    }
    for (const id of [INITIATIVE_1, INITIATIVE_2]) {
      const key = keys.initiatives[id];
      if (key) expect(arr(service.initiativeKey(id))).toEqual(arr(key));
      else expect(() => service.initiativeKey(id)).toThrow();
    }
  }

  function expectLocked(): void {
    expect(service.unlocked()).toBe(false);
    expect(service.hasRegistryKey()).toBe(false);
    expect(service.hasYearKey(YEAR_1)).toBe(false);
    expect(service.hasYearKey(YEAR_2)).toBe(false);
    expect(() => service.privateKey()).toThrow();
    expect(() => service.registryKey()).toThrow();
    expect(() => service.yearKey(YEAR_1)).toThrow();
    expect(() => service.initiativeKey(INITIATIVE_1)).toThrow();
  }

  describe('hasRegistryKey and hasYearKey', () => {
    it('are false before unlocking', () => {
      expectLocked();
    });

    it('are true for the keys received', async () => {
      await unlock(fullSet());
      expect(service.hasRegistryKey()).toBe(true);
      expect(service.hasYearKey(YEAR_1)).toBe(true);
      expect(service.hasYearKey(YEAR_2)).toBe(false);
    });

    it('are false for a user who has no keys yet, although unlocked', async () => {
      await unlock(emptySet);
      expect(service.unlocked()).toBe(true);
      expect(service.hasRegistryKey()).toBe(false);
      expect(service.hasYearKey(YEAR_1)).toBe(false);
    });

    it('are independent of each other', async () => {
      await unlock({ ...emptySet, years: { [YEAR_1]: generateDataKey() } });
      expect(service.hasRegistryKey()).toBe(false);
      expect(service.hasYearKey(YEAR_1)).toBe(true);
    });

    it('are false again after lock()', async () => {
      await unlock(fullSet());
      service.lock();
      expectLocked();
    });
  });

  describe('refresh', () => {
    it('makes newly delivered keys available', async () => {
      await unlock(emptySet);
      const delivered = fullSet();
      await refresh(delivered);
      expectKeys(delivered);
    });

    it('adds new keys next to the ones already held', async () => {
      const before = fullSet();
      await unlock(before);
      const after: KeySet = {
        registry: before.registry,
        years: { ...before.years, [YEAR_2]: generateDataKey() },
        initiatives: { ...before.initiatives, [INITIATIVE_2]: generateDataKey() },
      };
      await refresh(after);
      expectKeys(after);
    });

    it('drops the keys that are no longer returned', async () => {
      const before = fullSet();
      await unlock(before);
      const after: KeySet = {
        registry: before.registry,
        years: { [YEAR_2]: generateDataKey() },
        initiatives: {},
      };
      await refresh(after);
      expectKeys(after);
      await refresh(emptySet);
      expectKeys(emptySet);
    });

    it('replaces the keys whose value changed', async () => {
      await unlock(fullSet());
      const after = fullSet();
      await refresh(after);
      expectKeys(after);
    });

    it('uses the private key in memory, not the one in the response', async () => {
      await unlock(emptySet);
      const delivered = fullSet();
      const otherUnlockKey = generateDataKey();
      const response = {
        ...(await body(delivered)),
        encrypted_private_key: toBase64Url(await encryptPrivateKey(privateKey, otherUnlockKey)),
      };
      const p = service.refresh();
      (await keysRequest()).flush(response);
      await p;
      expectKeys(delivered);
    });

    it('rejects when locked, without any request', async () => {
      await expect(service.refresh()).rejects.toThrow();
      expectLocked();
      http.expectNone(KEYS_URL);
    });

    it('rejects after lock(), without any request', async () => {
      await unlock(fullSet());
      service.lock();
      await expect(service.refresh()).rejects.toThrow();
      expectLocked();
      http.expectNone(KEYS_URL);
    });
  });

  describe('refresh: errors keep the previous keys', () => {
    it('server error', async () => {
      const before = fullSet();
      await unlock(before);
      const outcome = expect(service.refresh()).rejects.toBeDefined();
      (await keysRequest()).flush(
        { error: { code: 'internal', message: 'x' } },
        { status: 500, statusText: 'Internal Server Error' },
      );
      await outcome;
      expectKeys(before);
    });

    it('network error', async () => {
      const before = fullSet();
      await unlock(before);
      const outcome = expect(service.refresh()).rejects.toBeDefined();
      (await keysRequest()).error(new ProgressEvent('error'));
      await outcome;
      expectKeys(before);
    });

    it('one key that cannot be unwrapped: none of the new ones is taken', async () => {
      const before = fullSet();
      await unlock(before);
      const response = await body({
        ...fullSet(),
        years: { [YEAR_1]: generateDataKey(), [YEAR_2]: generateDataKey() },
      });
      const stranger = await generateKeyPair();
      response.initiatives.push({
        initiative_id: INITIATIVE_2,
        wrapped_key: toBase64Url(await wrapKey(generateDataKey(), stranger.publicKey)),
      });
      const outcome = expect(service.refresh()).rejects.toBeDefined();
      (await keysRequest()).flush(response);
      await outcome;
      expectKeys(before);
    });

    it('a later refresh works again', async () => {
      await unlock(fullSet());
      const outcome = expect(service.refresh()).rejects.toBeDefined();
      (await keysRequest()).error(new ProgressEvent('error'));
      await outcome;
      const after = fullSet();
      await refresh(after);
      expectKeys(after);
    });
  });

  describe('refresh: a lock() meanwhile wins', () => {
    // The spec does not say whether the pending refresh resolves or rejects: both are accepted.
    const settled = (p: Promise<void>) =>
      p.then(
        () => undefined,
        () => undefined,
      );

    it('before the response arrives', async () => {
      await unlock(fullSet());
      const response = await body(fullSet());
      const p = settled(service.refresh());
      const req = await keysRequest();
      service.lock();
      if (!req.cancelled) req.flush(response);
      await p;
      expectLocked();
    });

    it('while the new keys are being unwrapped', async () => {
      await unlock(fullSet());
      const response = await body(fullSet());
      const p = settled(service.refresh());
      (await keysRequest()).flush(response);
      service.lock();
      await p;
      expectLocked();
    });
  });
});
