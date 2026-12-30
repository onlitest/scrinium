// Spec: docs/specs/fetta-1.md §5 (KeyringService) and api/openapi.yaml (GET /api/v1/me/keys, MyKeys).
// The fixture is built with the crypto module (its own behaviour is covered in core/crypto/*.spec.ts).
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import {
  Argon2Params,
  Bytes,
  CryptoError,
  derivePasswordSecrets,
  encryptPrivateKey,
  generateDataKey,
  generateKeyPair,
  toBase64Url,
  wrapKey,
} from '../crypto';
import { KeyringService } from './keyring.service';

const KEYS_URL = '/api/v1/me/keys';
const PASSWORD = 'casa mare sole vento';
const YEAR_1 = '0f8e2a3c-1b2d-4e5f-8a9b-0c1d2e3f4a5b';
const YEAR_2 = '7d6c5b4a-3e2f-4a1b-9c8d-7e6f5a4b3c2d';
const IDLE_MS = 15 * 60 * 1000;

interface Fixture {
  body: Record<string, unknown>;
  bodyWithoutRegistry: Record<string, unknown>;
  privateKey: Bytes;
  unlockKey: Bytes;
  registryKey: Bytes;
  yearKeys: Record<string, Bytes>;
}

let fx: Fixture;

beforeAll(async () => {
  const { privateKey, publicKey } = await generateKeyPair();
  const argon2: Argon2Params = {
    salt: toBase64Url(crypto.getRandomValues(new Uint8Array(16))),
    memory_kib: 8192,
    iterations: 1,
    parallelism: 1,
  };
  const { unlockKey } = await derivePasswordSecrets(PASSWORD, argon2);
  const registryKey = generateDataKey();
  const yearKeys = { [YEAR_1]: generateDataKey(), [YEAR_2]: generateDataKey() };
  const common = {
    public_key: toBase64Url(publicKey),
    encrypted_private_key: toBase64Url(await encryptPrivateKey(privateKey, unlockKey)),
    argon2,
    school_years: [
      {
        school_year_id: YEAR_1,
        wrapped_year_key: toBase64Url(await wrapKey(yearKeys[YEAR_1], publicKey)),
      },
      {
        school_year_id: YEAR_2,
        wrapped_year_key: toBase64Url(await wrapKey(yearKeys[YEAR_2], publicKey)),
      },
    ],
  };
  fx = {
    body: { ...common, registry_key: toBase64Url(await wrapKey(registryKey, publicKey)) },
    bodyWithoutRegistry: { ...common, registry_key: null },
    privateKey,
    unlockKey,
    registryKey,
    yearKeys,
  };
});

const arr = (b: Uint8Array) => Array.from(b);

describe('KeyringService', () => {
  let service: KeyringService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    service = TestBed.inject(KeyringService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    service.lock();
    vi.useRealTimers();
    http.verify();
  });

  /** Waits (on microtasks only, so it also works with fake timers) for GET /me/keys and answers it. */
  async function answerKeys(body: Record<string, unknown> = fx.body): Promise<void> {
    for (let i = 0; i < 200; i++) {
      const reqs = http.match((r) => r.url === KEYS_URL);
      if (reqs.length > 0) {
        expect(reqs.length).toBe(1);
        expect(reqs[0].request.method).toBe('GET');
        reqs[0].flush(body);
        return;
      }
      await Promise.resolve();
    }
    throw new Error(`no request to ${KEYS_URL}`);
  }

  async function unlockWithPassword(password = PASSWORD, body = fx.body): Promise<void> {
    const p = service.unlock(password);
    await answerKeys(body);
    await p;
  }

  async function unlockWithKey(unlockKey: Bytes = fx.unlockKey): Promise<void> {
    const p = service.unlockWith({ unlockKey });
    await answerKeys();
    await p;
  }

  function expectLocked(): void {
    expect(service.unlocked()).toBe(false);
    expect(() => service.registryKey()).toThrow();
    expect(() => service.yearKey(YEAR_1)).toThrow();
    expect(() => service.privateKey()).toThrow();
  }

  it('starts locked', () => {
    expectLocked();
  });

  describe('unlock(password)', () => {
    it('fetches GET /api/v1/me/keys and exposes the decrypted keys', async () => {
      await unlockWithPassword();
      expect(service.unlocked()).toBe(true);
      expect(arr(service.privateKey())).toEqual(arr(fx.privateKey));
      expect(arr(service.registryKey())).toEqual(arr(fx.registryKey));
      expect(arr(service.yearKey(YEAR_1))).toEqual(arr(fx.yearKeys[YEAR_1]));
      expect(arr(service.yearKey(YEAR_2))).toEqual(arr(fx.yearKeys[YEAR_2]));
    });

    it('normalizes the password like the derivation (NFC)', async () => {
      await unlockWithPassword(PASSWORD.normalize('NFD'));
      expect(service.unlocked()).toBe(true);
    });

    it('throws for an unknown school year', async () => {
      await unlockWithPassword();
      expect(() => service.yearKey('00000000-0000-0000-0000-000000000000')).toThrow();
    });

    it('throws from registryKey() when the school has no registry key yet', async () => {
      await unlockWithPassword(PASSWORD, fx.bodyWithoutRegistry);
      expect(service.unlocked()).toBe(true);
      expect(() => service.registryKey()).toThrow();
      expect(arr(service.yearKey(YEAR_1))).toEqual(arr(fx.yearKeys[YEAR_1]));
    });

    it('rejects a wrong password with CryptoError key_mismatch and stays locked', async () => {
      const p = service.unlock('una password sbagliata');
      const outcome = p.then(
        () => undefined,
        (e: unknown) => e,
      );
      await answerKeys();
      const err = await outcome;
      expect(err).toBeInstanceOf(CryptoError);
      expect((err as CryptoError).code).toBe('key_mismatch');
      expectLocked();
    });
  });

  describe('unlockWith({ unlockKey })', () => {
    it('unlocks with the unlock key, without the password', async () => {
      await unlockWithKey();
      expect(service.unlocked()).toBe(true);
      expect(arr(service.privateKey())).toEqual(arr(fx.privateKey));
      expect(arr(service.registryKey())).toEqual(arr(fx.registryKey));
      expect(arr(service.yearKey(YEAR_2))).toEqual(arr(fx.yearKeys[YEAR_2]));
    });

    it('rejects a wrong unlock key with key_mismatch and stays locked', async () => {
      const outcome = service.unlockWith({ unlockKey: generateDataKey() }).then(
        () => undefined,
        (e: unknown) => e,
      );
      await answerKeys();
      const err = await outcome;
      expect(err).toBeInstanceOf(CryptoError);
      expect((err as CryptoError).code).toBe('key_mismatch');
      expectLocked();
    });
  });

  describe('lock()', () => {
    it('wipes every key', async () => {
      await unlockWithPassword();
      service.lock();
      expectLocked();
    });

    it('can unlock again after locking', async () => {
      await unlockWithKey();
      service.lock();
      await unlockWithKey();
      expect(service.unlocked()).toBe(true);
    });
  });

  describe('auto-lock after 15 minutes without activity', () => {
    beforeEach(() => {
      vi.useFakeTimers({
        toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval', 'Date'],
      });
    });

    it('locks after 15 minutes of inactivity', async () => {
      await unlockWithKey();
      vi.advanceTimersByTime(IDLE_MS - 1000);
      expect(service.unlocked()).toBe(true);
      vi.advanceTimersByTime(2000);
      expectLocked();
    });

    it('keyboard and pointer activity reset the timer', async () => {
      await unlockWithKey();
      vi.advanceTimersByTime(14 * 60 * 1000);
      document.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, key: 'a' }));
      vi.advanceTimersByTime(14 * 60 * 1000); // 28 min since unlock, 14 since activity
      expect(service.unlocked()).toBe(true);
      document.dispatchEvent(new Event('pointerdown', { bubbles: true }));
      vi.advanceTimersByTime(14 * 60 * 1000); // 42 min since unlock, 14 since activity
      expect(service.unlocked()).toBe(true);
      vi.advanceTimersByTime(60 * 1000 + 1000); // 15 min + 1 s since last activity
      expectLocked();
    });
  });

  describe('lockedByInactivity', () => {
    beforeEach(() => {
      vi.useFakeTimers({
        toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval', 'Date'],
      });
    });

    async function lockByInactivity(): Promise<void> {
      await unlockWithKey();
      vi.advanceTimersByTime(IDLE_MS + 1000);
      expectLocked();
      expect(service.lockedByInactivity()).toBe(true);
    }

    it('is false at the start, although the keys are locked', () => {
      expectLocked();
      expect(service.lockedByInactivity()).toBe(false);
    });

    it('is false after an unlock and true only after 15 minutes without activity', async () => {
      await unlockWithKey();
      expect(service.lockedByInactivity()).toBe(false);
      vi.advanceTimersByTime(IDLE_MS - 1000);
      expect(service.lockedByInactivity()).toBe(false);
      vi.advanceTimersByTime(2000);
      expectLocked();
      expect(service.lockedByInactivity()).toBe(true);
    });

    it('stays false after lock(), also when 15 minutes pass', async () => {
      await unlockWithKey();
      service.lock();
      expect(service.lockedByInactivity()).toBe(false);
      vi.advanceTimersByTime(IDLE_MS + 1000);
      expect(service.lockedByInactivity()).toBe(false);
    });

    it('goes back to false when lock() follows the automatic lock', async () => {
      await lockByInactivity();
      service.lock();
      expectLocked();
      expect(service.lockedByInactivity()).toBe(false);
    });

    it('stays true after an unlock with a wrong password', async () => {
      await lockByInactivity();
      const outcome = service.unlock('una password sbagliata').then(
        () => undefined,
        (e: unknown) => e,
      );
      await answerKeys();
      expect(((await outcome) as CryptoError).code).toBe('key_mismatch');
      expectLocked();
      expect(service.lockedByInactivity()).toBe(true);
    });

    it('goes back to false after a successful unlock, and works again', async () => {
      await lockByInactivity();
      await unlockWithPassword();
      expect(service.unlocked()).toBe(true);
      expect(service.lockedByInactivity()).toBe(false);
      vi.advanceTimersByTime(IDLE_MS + 1000);
      expect(service.lockedByInactivity()).toBe(true);
    });
  });
});
