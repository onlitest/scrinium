// Spec: docs/specs/fetta-3.md §5.3 (StepUpService.ensureFresh); fetta-2.md §5.4 (dialog hook
// askCredentials, StepUpCancelled); fetta-1.md §3.4 (login via fetch, steps 1–6).
//
// Same seams as step-up.service.spec.ts: askCredentials is replaced with vi.spyOn, everything
// else goes through HTTP. The SessionService stub answers every accessor with the current
// Session, also served by GET /auth/session, so most tests do not depend on how the service
// reads auth_time. Only Date is faked: the ages below are exact.
import { provideHttpClient, withInterceptors } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
  type TestRequest,
} from '@angular/common/http/testing';
import { type Provider, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { type Argon2Params, derivePasswordSecrets, toBase64Url } from '../crypto';
import { bearerInterceptor } from './bearer.interceptor';
import { KeyringService } from './keyring.service';
import { SessionTokenStore } from './session-token.store';
import { SessionService } from './session.service';
import { StepUpCancelled, StepUpService } from './step-up.service';
import { unauthenticatedInterceptor } from './unauthenticated.interceptor';

const KEY = 'scrinium.session';
const OLD_TOKEN = 'b2xkLXRva2VuLTI1Ni1iaXRzLWJhc2U2NHVybC1hYmNkZWZn';
const NEW_TOKEN = 'bmV3LXRva2VuLTI1Ni1iaXRzLWJhc2U2NHVybC1hYmNkZWZn';
const USERNAME = 'docente.prova';
const PASSWORD = 'cavallo batteria graffetta corretta';
const TOTP = '123456';
const BAD_TOTP = '000000';
const AUTH_REQ = 'ar-test-1';
const AUTHORIZE_URL = '/oidc/authorize?client_id=scrinium&state=st-1&max_age=900';
const REDIRECT_TO = `/oidc/authorize/callback?id=${AUTH_REQ}`;
const NOW = Date.parse('2026-12-21T10:00:00Z');
const MINUTE = 60_000;
const LIMIT = 14 * MINUTE;

const PARAMS: Argon2Params = {
  salt: toBase64Url(Uint8Array.from({ length: 16 }, (_, i) => i + 1)),
  memory_kib: 8192,
  iterations: 1,
  parallelism: 1,
};

const sessionAt = (authTime: number) => ({
  user: {
    id: '22222222-2222-4222-8222-222222222222',
    username: USERNAME,
    first_name: 'Prova',
    last_name: 'Docente',
    role: 'teacher',
  },
  school: {
    id: '33333333-3333-4333-8333-333333333333',
    code: 'XXIS000000',
    name: 'Istituto di prova',
  },
  auth_time: new Date(authTime).toISOString(),
  expires_at: new Date(authTime + 60 * MINUTE).toISOString(),
});

type Mocks = Record<string, ReturnType<typeof vi.fn>>;
type Answer = { password: string; totpCode: string } | null;

const GOOD: Answer = { password: PASSWORD, totpCode: TOTP };
const BAD: Answer = { password: PASSWORD, totpCode: BAD_TOTP };

describe('StepUpService.ensureFresh', () => {
  let current: ReturnType<typeof sessionAt>;
  let ctl: HttpTestingController;
  let service: StepUpService;
  let session: Mocks;
  let keyring: Mocks;
  let log: { method: string; path: string; body: unknown }[];
  let unexpected: string[];
  let expectedAuthSecret: string;

  /** Every property is a function returning the current Session that also carries its fields. */
  const sessionStub = (): Mocks => {
    const fns: Record<string | symbol, unknown> = {};
    return new Proxy(fns, {
      get: (target, prop) => {
        if (prop === 'then') return undefined;
        const fn = (target[prop] ??= vi.fn(() => current)) as object;
        return Object.assign(fn, current);
      },
    }) as Mocks;
  };

  /** Every unknown property is a vi.fn() resolving to undefined. */
  const keyringStub = (): Mocks => {
    const fns: Record<string | symbol, unknown> = { unlocked: signal(true) };
    return new Proxy(fns, {
      get: (target, prop) => {
        if (prop === 'then') return undefined;
        return (target[prop] ??= vi.fn(async () => undefined));
      },
    }) as Mocks;
  };

  const configure = (extra: Provider[]): void => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        provideHttpClient(withInterceptors([bearerInterceptor, unauthenticatedInterceptor])),
        provideHttpClientTesting(),
        { provide: KeyringService, useValue: keyring },
        ...extra,
      ],
    });
    ctl = TestBed.inject(HttpTestingController);
    service = TestBed.inject(StepUpService);
  };
  const withSessionStub = () => configure([{ provide: SessionService, useValue: session }]);

  beforeAll(async () => {
    expectedAuthSecret = toBase64Url((await derivePasswordSecrets(PASSWORD, PARAMS)).authSecret);
  });

  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['Date'], now: NOW });
    sessionStorage.clear();
    localStorage.clear();
    sessionStorage.setItem(KEY, OLD_TOKEN);
    current = sessionAt(NOW);
    session = sessionStub();
    keyring = keyringStub();
    log = [];
    unexpected = [];
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
    sessionStorage.clear();
  });

  /** Fake embedded OP (fetta-1 §3.4): a completed login renews auth_time. */
  const respond = (req: TestRequest): void => {
    const { method, urlWithParams, body } = req.request;
    const path = urlWithParams.split('?')[0];
    log.push({ method, path, body });
    switch (`${method} ${path}`) {
      case 'GET /auth/session':
        return req.flush(current);
      case 'POST /auth/login':
        return req.flush({ authorize_url: AUTHORIZE_URL });
      case 'GET /oidc/authorize':
        return req.flush({
          auth_request_id: AUTH_REQ,
          login_url: `/login?auth_request=${AUTH_REQ}`,
        });
      case `POST /oidc/login/${AUTH_REQ}/challenge`:
        return req.flush({ argon2: PARAMS });
      case `POST /oidc/login/${AUTH_REQ}`: {
        const b = body as { username?: string; auth_secret?: string; totp_code?: string };
        const ok =
          b.username === USERNAME && b.auth_secret === expectedAuthSecret && b.totp_code === TOTP;
        return ok
          ? req.flush({ redirect_to: REDIRECT_TO })
          : req.flush(
              { error: { code: 'invalid_credentials', message: 'x' } },
              { status: 401, statusText: 'Unauthorized' },
            );
      }
      case 'GET /oidc/authorize/callback':
        return req.flush({ code: 'code-1', state: 'st-1' });
      case 'POST /auth/callback':
        current = sessionAt(Date.now());
        return req.flush({
          session_token: NEW_TOKEN,
          expires_at: current.expires_at,
          return_to: '/',
        });
      default:
        unexpected.push(`${method} ${path}`);
        return req.flush(
          { error: { code: 'not_found', message: 'x' } },
          { status: 404, statusText: 'Not Found' },
        );
    }
  };

  /** Serves requests until p settles, then returns its outcome. */
  const drive = async <T>(p: Promise<T>): Promise<PromiseSettledResult<T>> => {
    let settled = false;
    const outcome = Promise.allSettled([p]).then(([result]) => {
      settled = true;
      return result;
    });
    const deadline = performance.now() + 15_000;
    while (!settled) {
      if (performance.now() > deadline) throw new Error('the promise did not settle');
      for (const req of ctl.match(() => true)) respond(req);
      await new Promise((r) => setTimeout(r, 2));
    }
    return outcome;
  };

  const askWith = (...answers: Answer[]) => {
    const spy = vi.spyOn(service, 'askCredentials');
    for (const a of answers) spy.mockResolvedValueOnce(a);
    return spy.mockResolvedValue(null);
  };
  const calls = (method: string, path: string) =>
    log.filter((l) => l.method === method && l.path === path);
  const token = () => TestBed.inject(SessionTokenStore).get();

  function expectSessionKept(): void {
    expect(keyring['lock']).not.toHaveBeenCalled();
    expect(session['startLogin']).not.toHaveBeenCalled();
    expect(unexpected).toEqual([]);
  }

  for (const [name, age] of [
    ['just authenticated', 0],
    ['1 second under 14 minutes', LIMIT - 1000],
    ['exactly 14 minutes', LIMIT],
  ] as const) {
    it(`${name}: does nothing`, async () => {
      current = sessionAt(NOW - age);
      withSessionStub();
      const ask = askWith(GOOD);
      expect(await drive(service.ensureFresh())).toEqual({ status: 'fulfilled', value: undefined });
      expect(ask).not.toHaveBeenCalled();
      expect(calls('POST', '/auth/login')).toHaveLength(0);
      expect(token()).toBe(OLD_TOKEN);
      expectSessionKept();
    });
  }

  for (const [name, age] of [
    ['1 second over 14 minutes', LIMIT + 1000],
    ['25 minutes', 25 * MINUTE],
  ] as const) {
    it(`${name}: asks for the credentials and re-authenticates`, { timeout: 20_000 }, async () => {
      current = sessionAt(NOW - age);
      withSessionStub();
      const ask = askWith(GOOD);
      expect(await drive(service.ensureFresh())).toEqual({ status: 'fulfilled', value: undefined });

      expect(ask).toHaveBeenCalledTimes(1);
      expect(ask.mock.calls[0][0]).toBeUndefined();
      const login = calls('POST', '/auth/login');
      expect(login).toHaveLength(1);
      expect(login[0].body).toMatchObject({ step_up: true });
      expect(calls('POST', `/oidc/login/${AUTH_REQ}`).map((l) => l.body)).toEqual([
        { username: USERNAME, auth_secret: expectedAuthSecret, totp_code: TOTP },
      ]);
      expect(calls('POST', '/auth/callback')).toHaveLength(1);
      expect(token()).toBe(NEW_TOKEN);
      expect(sessionStorage.getItem(KEY)).toBe(NEW_TOKEN);
      expectSessionKept();
    });
  }

  it('«Annulla» rejects with StepUpCancelled and keeps the session', async () => {
    current = sessionAt(NOW - LIMIT - 1000);
    withSessionStub();
    const ask = askWith(null);
    const outcome = await drive(service.ensureFresh());
    expect(outcome.status).toBe('rejected');
    expect((outcome as PromiseRejectedResult).reason).toBeInstanceOf(StepUpCancelled);
    expect(ask).toHaveBeenCalledTimes(1);
    expect(calls('POST', `/oidc/login/${AUTH_REQ}`)).toHaveLength(0);
    expect(calls('POST', '/auth/callback')).toHaveLength(0);
    expect(token()).toBe(OLD_TOKEN);
    expectSessionKept();
  });

  it('wrong credentials ask again with the error, then complete', { timeout: 20_000 }, async () => {
    current = sessionAt(NOW - LIMIT - 1000);
    withSessionStub();
    const ask = askWith(BAD, GOOD);
    expect(await drive(service.ensureFresh())).toEqual({ status: 'fulfilled', value: undefined });
    expect(ask).toHaveBeenCalledTimes(2);
    expect(ask.mock.calls[1][0]).toBe(
      'Credenziali non valide. Se hai già usato questo codice, aspetta 30 secondi e inserisci quello nuovo.',
    );
    const tries = calls('POST', `/oidc/login/${AUTH_REQ}`);
    expect(tries.map((t) => (t.body as { totp_code: string }).totp_code)).toEqual([BAD_TOTP, TOTP]);
    expect(calls('POST', '/auth/callback')).toHaveLength(1);
    expect(token()).toBe(NEW_TOKEN);
    expectSessionKept();
  });

  it(
    'wrong credentials, then «Annulla», rejects with StepUpCancelled',
    { timeout: 20_000 },
    async () => {
      current = sessionAt(NOW - LIMIT - 1000);
      withSessionStub();
      const ask = askWith(BAD, null);
      const outcome = await drive(service.ensureFresh());
      expect(outcome.status).toBe('rejected');
      expect((outcome as PromiseRejectedResult).reason).toBeInstanceOf(StepUpCancelled);
      expect(ask).toHaveBeenCalledTimes(2);
      expect(calls('POST', '/auth/callback')).toHaveLength(0);
      expect(token()).toBe(OLD_TOKEN);
      expectSessionKept();
    },
  );

  it(
    'with the real SessionService: follows the clock and sees the renewed auth_time',
    { timeout: 20_000 },
    async () => {
      configure([]);
      await drive(TestBed.inject(SessionService).ensure());
      const ask = askWith(GOOD, GOOD);

      expect((await drive(service.ensureFresh())).status).toBe('fulfilled');
      expect(ask).not.toHaveBeenCalled();

      vi.setSystemTime(NOW + LIMIT + 1000);
      expect((await drive(service.ensureFresh())).status).toBe('fulfilled');
      expect(ask).toHaveBeenCalledTimes(1);

      // Just re-authenticated: a second call must not ask again.
      expect((await drive(service.ensureFresh())).status).toBe('fulfilled');
      expect(ask).toHaveBeenCalledTimes(1);
      expect(calls('POST', '/auth/callback')).toHaveLength(1);
      expect(unexpected).toEqual([]);
    },
  );
});
