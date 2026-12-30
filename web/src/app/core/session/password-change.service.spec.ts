// Spec: docs/specs/fetta-6.md §3 «Client» (US-37); api/openapi.yaml (/me/keys, /me/password/start, /me/password).
// The fixture is built with the crypto module (its own behaviour is covered in core/crypto/*.spec.ts).
import { HttpErrorResponse, provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
  type TestRequest,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import {
  type Argon2Params,
  type Bytes,
  CryptoError,
  decryptPrivateKey,
  derivePasswordSecrets,
  encryptPrivateKey,
  fromBase64Url,
  generateDataKey,
  generateKeyPair,
  type PasswordSecrets,
  toBase64Url,
  wrapKey,
} from '../crypto';
import { KeyringService } from './keyring.service';
import { PasswordChangeService } from './password-change.service';

const KEYS_URL = '/api/v1/me/keys';
const START_URL = '/api/v1/me/password/start';
const CHANGE_URL = '/api/v1/me/password';
const CURRENT = 'casa mare sole vento';
const NEXT = 'Perché 7 gatti dormono sul divano';
const CODE = '123456';
const INPUT = { current: CURRENT, next: NEXT, totpCode: CODE };

/** Different costs, so that mixing up the two sets of parameters shows. */
const argon2 = (iterations: number): Argon2Params => ({
  salt: toBase64Url(crypto.getRandomValues(new Uint8Array(16))),
  memory_kib: 8192,
  iterations,
  parallelism: 1,
});
const OLD_PARAMS = argon2(1);
const NEW_PARAMS = argon2(2);

const arr = (b: Uint8Array) => Array.from(b);

let privateKey: Bytes;
let registryKey: Bytes;
let old: PasswordSecrets;
let myKeys: Record<string, unknown>;

beforeAll(async () => {
  const pair = await generateKeyPair();
  privateKey = pair.privateKey;
  registryKey = generateDataKey();
  old = await derivePasswordSecrets(CURRENT, OLD_PARAMS);
  myKeys = {
    public_key: toBase64Url(pair.publicKey),
    encrypted_private_key: toBase64Url(await encryptPrivateKey(privateKey, old.unlockKey)),
    argon2: OLD_PARAMS,
    registry_key: toBase64Url(await wrapKey(registryKey, pair.publicKey)),
    school_years: [],
    initiatives: [],
  };
});

describe('PasswordChangeService', () => {
  let service: PasswordChangeService;
  let keyring: KeyringService;
  let http: HttpTestingController;
  /** Every request of the test, in order. */
  let seen: TestRequest[];

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    service = TestBed.inject(PasswordChangeService);
    keyring = TestBed.inject(KeyringService);
    http = TestBed.inject(HttpTestingController);
    seen = [];
  });

  afterEach(() => {
    keyring.lock();
    http.verify();
  });

  /** The next request, which must be the only one pending; the key derivation comes in between. */
  async function nextRequest(method: string, url: string): Promise<TestRequest> {
    const deadline = Date.now() + 4000;
    while (Date.now() < deadline) {
      const pending = http.match(() => true);
      if (pending.length > 0) {
        expect(pending.map((r) => `${r.request.method} ${r.request.url}`)).toEqual([
          `${method} ${url}`,
        ]);
        seen.push(pending[0]);
        return pending[0];
      }
      await new Promise((r) => setTimeout(r, 5));
    }
    throw new Error(`no request to ${method} ${url}`);
  }

  const answerKeys = async () => (await nextRequest('GET', KEYS_URL)).flush(myKeys);
  const answerStart = async () =>
    (await nextRequest('POST', START_URL)).flush({ argon2: NEW_PARAMS });
  const noContent = (req: TestRequest) =>
    req.flush(null, { status: 204, statusText: 'No Content' });
  const refuse = (req: TestRequest, status: number, code: string) =>
    req.flush({ error: { code, message: code } }, { status, statusText: code });

  /** Starts a change; the outcome is `undefined` or the error, never an unhandled rejection. */
  const start = (input = INPUT): Promise<unknown> =>
    service.change(input).then(
      () => undefined,
      (e: unknown) => e,
    );

  /** A whole successful change; returns the body of the last request. */
  async function change(input = INPUT): Promise<Record<string, string>> {
    const outcome = start(input);
    await answerKeys();
    await answerStart();
    const last = await nextRequest('POST', CHANGE_URL);
    noContent(last);
    expect(await outcome).toBeUndefined();
    return last.request.body as Record<string, string>;
  }

  async function unlockKeyring(): Promise<void> {
    const unlocked = keyring.unlockWith({ unlockKey: new Uint8Array(old.unlockKey) });
    (await nextRequest('GET', KEYS_URL)).flush(myKeys);
    await unlocked;
  }

  function expectKeyringUntouched(): void {
    expect(keyring.unlocked()).toBe(true);
    expect(arr(keyring.privateKey())).toEqual(arr(privateKey));
    expect(arr(keyring.registryKey())).toEqual(arr(registryKey));
  }

  it('reads the keys, starts the change and sends exactly the fields of the contract', async () => {
    const body = await change();
    expect(seen.map((r) => `${r.request.method} ${r.request.url}`)).toEqual([
      `GET ${KEYS_URL}`,
      `POST ${START_URL}`,
      `POST ${CHANGE_URL}`,
    ]);
    expect(seen[1].request.body).toBeNull();
    expect(Object.keys(body).sort()).toEqual([
      'auth_secret',
      'current_auth_secret',
      'encrypted_private_key',
      'totp_code',
    ]);
    expect(body['totp_code']).toBe(CODE);
  });

  it('derives the current secret from the old parameters and the new one from the returned ones', async () => {
    const body = await change();
    const next = await derivePasswordSecrets(NEXT, NEW_PARAMS);
    expect(body['current_auth_secret']).toBe(toBase64Url(old.authSecret));
    expect(body['auth_secret']).toBe(toBase64Url(next.authSecret));
  });

  it('encrypts the same private key again: only the new password opens it', async () => {
    const body = await change();
    const envelope = fromBase64Url(body['encrypted_private_key']);
    const next = await derivePasswordSecrets(NEXT, NEW_PARAMS);
    expect(arr(await decryptPrivateKey(envelope, next.unlockKey))).toEqual(arr(privateKey));
    await expect(decryptPrivateKey(envelope, old.unlockKey)).rejects.toMatchObject({
      code: 'key_mismatch',
    });
  });

  it('never sends a password, an unlock key or the private key', async () => {
    await change();
    const next = await derivePasswordSecrets(NEXT, NEW_PARAMS);
    const sent = seen
      .map(({ request: r }) =>
        [
          r.urlWithParams,
          ...r.headers.keys().map((name) => r.headers.get(name)),
          JSON.stringify(r.body),
        ].join('\n'),
      )
      .join('\n');
    for (const secret of [
      CURRENT,
      NEXT,
      NEXT.normalize('NFD'),
      toBase64Url(old.unlockKey),
      toBase64Url(next.unlockKey),
      toBase64Url(privateKey),
    ]) {
      expect(sent).not.toContain(secret);
    }
  });

  it('trims the TOTP code', async () => {
    const body = await change({ ...INPUT, totpCode: `  ${CODE} ` });
    expect(body['totp_code']).toBe(CODE);
  });

  it('rejects a wrong current password with key_mismatch and sends nothing else', async () => {
    const outcome = start({ ...INPUT, current: 'una password sbagliata' });
    await answerKeys();
    const err = await outcome;
    expect(err).toBeInstanceOf(CryptoError);
    expect((err as CryptoError).code).toBe('key_mismatch');
    http.expectNone(START_URL);
    http.expectNone(CHANGE_URL);
  });

  describe('HTTP errors are rethrown and stop the change', () => {
    const expectHttpError = (err: unknown, status: number, code: string): void => {
      expect(err).toBeInstanceOf(HttpErrorResponse);
      expect((err as HttpErrorResponse).status).toBe(status);
      expect((err as HttpErrorResponse).error).toMatchObject({ error: { code } });
    };

    it('from GET /me/keys', async () => {
      const outcome = start();
      refuse(await nextRequest('GET', KEYS_URL), 500, 'internal');
      expectHttpError(await outcome, 500, 'internal');
    });

    it('from the start of the change', async () => {
      const outcome = start();
      await answerKeys();
      refuse(await nextRequest('POST', START_URL), 401, 'unauthenticated');
      expectHttpError(await outcome, 401, 'unauthenticated');
    });

    for (const [status, code] of [
      [403, 'invalid_credentials'],
      [409, 'password_change_not_started'],
      [423, 'account_locked'],
    ] as const) {
      it(`from the change itself: ${status} ${code}`, async () => {
        const outcome = start();
        await answerKeys();
        await answerStart();
        refuse(await nextRequest('POST', CHANGE_URL), status, code);
        expectHttpError(await outcome, status, code);
      });
    }
  });

  describe('the keyring', () => {
    it('stays unlocked with the same keys after a change', async () => {
      await unlockKeyring();
      await change();
      expectKeyringUntouched();
    });

    it('stays unlocked after a wrong password and after a refused change', async () => {
      await unlockKeyring();
      const wrong = start({ ...INPUT, current: 'una password sbagliata' });
      await answerKeys();
      expect(await wrong).toBeInstanceOf(CryptoError);
      expectKeyringUntouched();

      const refused = start();
      await answerKeys();
      await answerStart();
      refuse(await nextRequest('POST', CHANGE_URL), 403, 'invalid_credentials');
      expect(await refused).toBeInstanceOf(HttpErrorResponse);
      expectKeyringUntouched();
    });

    it('is not unlocked by a change', async () => {
      await change();
      expect(keyring.unlocked()).toBe(false);
    });
  });
});
