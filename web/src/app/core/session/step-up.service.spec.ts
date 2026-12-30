// Spec: docs/specs/fetta-2.md §4.2 and §5.4 (step-up); fetta-1.md §3.4 (login via fetch, steps 1–6).
//
// ASSUMED SEAM (the spec fixes the dialog's texts, not how it is opened): StepUpService has a
// public method
//     askCredentials(error?: string): Promise<{ password: string; totpCode: string } | null>
// that opens the «Conferma la tua identità» dialog and resolves with the typed values, or with
// null when the user presses «Annulla». `error` is the message to show in the dialog
// («Credenziali non valide») when it is asked again. The tests replace it with vi.spyOn and
// drive everything else through HTTP. `StepUpCancelled` is an Error subclass exported by
// `./step-up.service`.
//
// The current user's username: the SessionService stub answers every accessor/method with the
// Session object of /auth/session, and GET /auth/session is also served, so the test does not
// depend on how the service reads it.
import {
  HttpClient,
  HttpErrorResponse,
  provideHttpClient,
  withInterceptors,
} from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
  TestRequest,
} from '@angular/common/http/testing';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { firstValueFrom } from 'rxjs';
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
const USERNAME = 'ds.prova';
const PASSWORD = 'cavallo batteria graffetta corretta';
const TOTP = '123456';
const BAD_TOTP = '000000';
const API = '/api/v1/initiatives/11111111-1111-4111-8111-111111111111/export';
const AUTH_REQ = 'ar-test-1';
const AUTHORIZE_URL = '/oidc/authorize?client_id=scrinium&state=st-1&max_age=900';
const REDIRECT_TO = `/oidc/authorize/callback?id=${AUTH_REQ}`;

const PARAMS: Argon2Params = {
  salt: toBase64Url(Uint8Array.from({ length: 16 }, (_, i) => i + 1)),
  memory_kib: 8192,
  iterations: 1,
  parallelism: 1,
};

const SESSION = {
  user: {
    id: '22222222-2222-4222-8222-222222222222',
    username: USERNAME,
    first_name: 'Prova',
    last_name: 'Dirigente',
    role: 'principal',
  },
  school: {
    id: '33333333-3333-4333-8333-333333333333',
    code: 'XXIS000000',
    name: 'Istituto di prova',
  },
  auth_time: '2026-12-21T08:00:00Z',
  expires_at: '2026-12-21T08:30:00Z',
};

const stepUpBody = { error: { code: 'step_up_required', message: 'x' } };
const s401 = { status: 401, statusText: 'Unauthorized' };

/** An object whose every method is a vi.fn() (resolving to undefined), so unknown calls do not throw. */
function stub<T extends object>(
  extra: Record<string, unknown> = {},
): T & Record<string, ReturnType<typeof vi.fn>> {
  const fns: Record<string | symbol, unknown> = { ...extra };
  return new Proxy(fns, {
    get: (target, prop) => {
      if (prop === 'then') return undefined;
      if (!(prop in target)) target[prop] = vi.fn(async () => undefined);
      return target[prop];
    },
  }) as T & Record<string, ReturnType<typeof vi.fn>>;
}

/** SessionService stub: every property is a function returning SESSION that also carries SESSION's fields. */
function sessionStub(): Record<string, ReturnType<typeof vi.fn>> {
  const fns: Record<string | symbol, unknown> = {};
  return new Proxy(fns, {
    get: (target, prop) => {
      if (prop === 'then') return undefined;
      if (!(prop in target))
        target[prop] = Object.assign(
          vi.fn(() => SESSION),
          SESSION,
        );
      return target[prop];
    },
  }) as Record<string, ReturnType<typeof vi.fn>>;
}

interface Logged {
  method: string;
  url: string;
  body: unknown;
  auth: string | null;
  accept: string | null;
}

describe('StepUpService', () => {
  let http: HttpClient;
  let ctl: HttpTestingController;
  let service: StepUpService;
  let session: ReturnType<typeof sessionStub>;
  let keyring: ReturnType<typeof stub>;
  let log: Logged[];
  let unexpected: string[];
  /** Responses for successive calls to API; the last one repeats. */
  let apiReplies: { body: object | null; opts?: { status: number; statusText: string } }[];
  let apiCalls: number;
  let expectedAuthSecret: string;

  beforeAll(async () => {
    expectedAuthSecret = toBase64Url((await derivePasswordSecrets(PASSWORD, PARAMS)).authSecret);
  });

  beforeEach(() => {
    sessionStorage.clear();
    localStorage.clear();
    sessionStorage.setItem(KEY, OLD_TOKEN);
    session = sessionStub();
    keyring = stub({ unlocked: signal(true) });
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        provideHttpClient(withInterceptors([bearerInterceptor, unauthenticatedInterceptor])),
        provideHttpClientTesting(),
        { provide: SessionService, useValue: session },
        { provide: KeyringService, useValue: keyring },
      ],
    });
    http = TestBed.inject(HttpClient);
    ctl = TestBed.inject(HttpTestingController);
    service = TestBed.inject(StepUpService);
    log = [];
    unexpected = [];
    apiReplies = [{ body: { ok: true } }];
    apiCalls = 0;
  });

  afterEach(() => {
    sessionStorage.clear();
    vi.restoreAllMocks();
  });

  /** Fake server for the API call and the embedded OP (fetta-1 §3.4). */
  const respond = (req: TestRequest) => {
    const r = req.request;
    const url = r.urlWithParams;
    log.push({
      method: r.method,
      url,
      body: r.body,
      auth: r.headers.get('Authorization'),
      accept: r.headers.get('Accept'),
    });
    const path = url.split('?')[0];
    if (path === API) {
      const reply = apiReplies[Math.min(apiCalls, apiReplies.length - 1)];
      apiCalls++;
      req.flush(reply.body, reply.opts);
    } else if (r.method === 'POST' && path === '/auth/login') {
      req.flush({ authorize_url: AUTHORIZE_URL });
    } else if (r.method === 'GET' && path === '/oidc/authorize') {
      req.flush({ auth_request_id: AUTH_REQ, login_url: `/login?auth_request=${AUTH_REQ}` });
    } else if (r.method === 'POST' && path === `/oidc/login/${AUTH_REQ}/challenge`) {
      req.flush({ argon2: PARAMS });
    } else if (r.method === 'POST' && path === `/oidc/login/${AUTH_REQ}`) {
      const b = r.body as { username?: string; auth_secret?: string; totp_code?: string };
      if (b.username === USERNAME && b.auth_secret === expectedAuthSecret && b.totp_code === TOTP) {
        req.flush({ redirect_to: REDIRECT_TO });
      } else {
        req.flush({ error: { code: 'invalid_credentials', message: 'x' } }, s401);
      }
    } else if (r.method === 'GET' && path === '/oidc/authorize/callback') {
      req.flush({ code: 'code-1', state: 'st-1' });
    } else if (r.method === 'POST' && path === '/auth/callback') {
      req.flush({ session_token: NEW_TOKEN, expires_at: '2026-12-21T08:45:00Z', return_to: '/' });
    } else if (r.method === 'GET' && path === '/auth/session') {
      req.flush(SESSION);
    } else {
      unexpected.push(`${r.method} ${url}`);
      req.flush(
        { error: { code: 'not_found', message: 'x' } },
        { status: 404, statusText: 'Not Found' },
      );
    }
  };

  /** Serves requests until p settles. */
  const drive = async <T>(p: Promise<T>): Promise<void> => {
    let settled = false;
    p.then(
      () => (settled = true),
      () => (settled = true),
    );
    const deadline = Date.now() + 15_000;
    while (!settled && Date.now() < deadline) {
      for (const req of ctl.match(() => true)) respond(req);
      await new Promise((r) => setTimeout(r, 2));
    }
  };

  const apiRequest = () =>
    vi.fn(() => firstValueFrom(http.post<{ ok: boolean }>(API, { reason: 'audit' })));
  const askWith = (...answers: ({ password: string; totpCode: string } | null)[]) => {
    const spy = vi.spyOn(service, 'askCredentials');
    for (const a of answers) spy.mockResolvedValueOnce(a);
    spy.mockResolvedValue(null);
    return spy;
  };
  const calls = (method: string, path: string) =>
    log.filter((l) => l.method === method && l.url.split('?')[0] === path);

  it('passes a successful result through without asking anything', async () => {
    const ask = askWith();
    const request = apiRequest();
    const p = service.run(request);
    await drive(p);
    await expect(p).resolves.toEqual({ ok: true });
    expect(request).toHaveBeenCalledTimes(1);
    expect(ask).not.toHaveBeenCalled();
    expect(calls('POST', '/auth/login')).toHaveLength(0);
    expect(unexpected).toEqual([]);
  });

  it('passes any value of a non-HTTP request through', async () => {
    const ask = askWith();
    await expect(service.run(async () => 42)).resolves.toBe(42);
    expect(ask).not.toHaveBeenCalled();
  });

  it('rethrows a non-HTTP error unchanged, without asking', async () => {
    const ask = askWith();
    const err = new Error('boom');
    await expect(service.run(() => Promise.reject(err))).rejects.toBe(err);
    expect(ask).not.toHaveBeenCalled();
  });

  for (const [status, code] of [
    [403, 'forbidden'],
    [409, 'initiative_not_active'],
    [400, 'invalid_request'],
    [500, 'internal'],
  ] as const) {
    it(`rethrows ${status} ${code} unchanged, without asking or retrying`, async () => {
      const ask = askWith();
      apiReplies = [
        { body: { error: { code, message: 'x' } }, opts: { status, statusText: 'Err' } },
      ];
      const request = apiRequest();
      const p = service.run(request);
      await drive(p);
      const err = await p.catch((e: unknown) => e);
      expect(err).toBeInstanceOf(HttpErrorResponse);
      expect((err as HttpErrorResponse).status).toBe(status);
      expect(request).toHaveBeenCalledTimes(1);
      expect(ask).not.toHaveBeenCalled();
      expect(calls('POST', '/auth/login')).toHaveLength(0);
    });
  }

  it('rethrows 401 unauthenticated without asking (session lost is not a step-up)', async () => {
    const ask = askWith();
    apiReplies = [{ body: { error: { code: 'unauthenticated', message: 'x' } }, opts: s401 }];
    const request = apiRequest();
    const p = service.run(request);
    await drive(p);
    const err = await p.catch((e: unknown) => e);
    expect((err as HttpErrorResponse).status).toBe(401);
    expect(request).toHaveBeenCalledTimes(1);
    expect(ask).not.toHaveBeenCalled();
    expect(calls('POST', '/auth/login')).toHaveLength(0);
  });

  it(
    'on 401 step_up_required re-authenticates (steps 1–6 with step_up) and retries once',
    { timeout: 20_000 },
    async () => {
      const ask = askWith({ password: PASSWORD, totpCode: TOTP });
      apiReplies = [{ body: stepUpBody, opts: s401 }, { body: { ok: true } }];
      const request = apiRequest();
      const p = service.run(request);
      await drive(p);

      await expect(p).resolves.toEqual({ ok: true });
      expect(ask).toHaveBeenCalledTimes(1);
      expect(request).toHaveBeenCalledTimes(2);
      expect(unexpected).toEqual([]);

      // Step 1: POST /auth/login with step_up: true.
      const login = calls('POST', '/auth/login');
      expect(login).toHaveLength(1);
      expect((login[0].body as { step_up?: boolean }).step_up).toBe(true);
      // Step 2: GET authorize_url as JSON.
      const authorize = calls('GET', '/oidc/authorize');
      expect(authorize).toHaveLength(1);
      expect(authorize[0].url).toBe(AUTHORIZE_URL);
      expect(authorize[0].accept).toContain('application/json');
      // Step 3: challenge with the current user's username.
      const challenge = calls('POST', `/oidc/login/${AUTH_REQ}/challenge`);
      expect(challenge).toHaveLength(1);
      expect(challenge[0].body).toEqual({ username: USERNAME });
      // Step 4: login with auth_secret derived from the password and the TOTP code.
      const oidcLogin = calls('POST', `/oidc/login/${AUTH_REQ}`);
      expect(oidcLogin).toHaveLength(1);
      expect(oidcLogin[0].body).toEqual({
        username: USERNAME,
        auth_secret: expectedAuthSecret,
        totp_code: TOTP,
      });
      // Step 5: GET redirect_to as JSON.
      const cb = calls('GET', '/oidc/authorize/callback');
      expect(cb).toHaveLength(1);
      expect(cb[0].url).toBe(REDIRECT_TO);
      expect(cb[0].accept).toContain('application/json');
      // Step 6: POST /auth/callback with code and state (the old bearer lets the server close the old session).
      const callback = calls('POST', '/auth/callback');
      expect(callback).toHaveLength(1);
      expect(callback[0].body).toMatchObject({ code: 'code-1', state: 'st-1' });
      expect(callback[0].auth).toBe(`Bearer ${OLD_TOKEN}`);

      // New token saved and used for the retry.
      expect(TestBed.inject(SessionTokenStore).get()).toBe(NEW_TOKEN);
      expect(sessionStorage.getItem(KEY)).toBe(NEW_TOKEN);
      const apiLog = log.filter((l) => l.url === API);
      expect(apiLog.map((l) => l.auth)).toEqual([`Bearer ${OLD_TOKEN}`, `Bearer ${NEW_TOKEN}`]);

      // The step-up 401 did not look like a lost session.
      expect(keyring['lock']).not.toHaveBeenCalled();
      expect(session['startLogin']).not.toHaveBeenCalled();
      // The password never travels.
      expect(JSON.stringify(log)).not.toContain(PASSWORD);
    },
  );

  it('retries only once: a second step_up_required is rethrown', { timeout: 20_000 }, async () => {
    const ask = askWith(
      { password: PASSWORD, totpCode: TOTP },
      { password: PASSWORD, totpCode: TOTP },
    );
    apiReplies = [{ body: stepUpBody, opts: s401 }];
    const request = apiRequest();
    const p = service.run(request);
    await drive(p);

    const err = await p.catch((e: unknown) => e);
    expect(err).toBeInstanceOf(HttpErrorResponse);
    expect((err as HttpErrorResponse).status).toBe(401);
    expect(request).toHaveBeenCalledTimes(2);
    expect(ask).toHaveBeenCalledTimes(1);
    expect(calls('POST', '/auth/callback')).toHaveLength(1);
  });

  it(
    '«Annulla» rejects with StepUpCancelled, without retrying or touching the session',
    { timeout: 20_000 },
    async () => {
      const ask = askWith(null);
      apiReplies = [{ body: stepUpBody, opts: s401 }, { body: { ok: true } }];
      const request = apiRequest();
      const p = service.run(request);
      await drive(p);

      const err = await p.catch((e: unknown) => e);
      expect(err).toBeInstanceOf(StepUpCancelled);
      expect(err).toBeInstanceOf(Error);
      expect(ask).toHaveBeenCalledTimes(1);
      expect(request).toHaveBeenCalledTimes(1);
      expect(calls('POST', `/oidc/login/${AUTH_REQ}`)).toHaveLength(0);
      expect(calls('POST', '/auth/callback')).toHaveLength(0);
      expect(TestBed.inject(SessionTokenStore).get()).toBe(OLD_TOKEN);
      expect(keyring['lock']).not.toHaveBeenCalled();
      expect(session['startLogin']).not.toHaveBeenCalled();
    },
  );

  it(
    'wrong credentials ask again; a correct second attempt completes and retries once',
    { timeout: 20_000 },
    async () => {
      const ask = askWith(
        { password: PASSWORD, totpCode: BAD_TOTP },
        { password: PASSWORD, totpCode: TOTP },
      );
      apiReplies = [{ body: stepUpBody, opts: s401 }, { body: { ok: true } }];
      const request = apiRequest();
      const p = service.run(request);
      await drive(p);

      await expect(p).resolves.toEqual({ ok: true });
      expect(ask).toHaveBeenCalledTimes(2);
      expect(ask.mock.calls[1][0]).toBe(
        'Credenziali non valide. Se hai già usato questo codice, aspetta 30 secondi e inserisci quello nuovo.',
      );
      expect(request).toHaveBeenCalledTimes(2);
      const tries = calls('POST', `/oidc/login/${AUTH_REQ}`);
      expect(tries.map((t) => (t.body as { totp_code: string }).totp_code)).toEqual([
        BAD_TOTP,
        TOTP,
      ]);
      expect(calls('POST', '/auth/callback')).toHaveLength(1);
      expect(TestBed.inject(SessionTokenStore).get()).toBe(NEW_TOKEN);
      // A 401 of the login form is not a lost session either.
      expect(keyring['lock']).not.toHaveBeenCalled();
      expect(session['startLogin']).not.toHaveBeenCalled();
    },
  );

  it(
    'wrong credentials then «Annulla» rejects with StepUpCancelled',
    { timeout: 20_000 },
    async () => {
      const ask = askWith({ password: PASSWORD, totpCode: BAD_TOTP }, null);
      apiReplies = [{ body: stepUpBody, opts: s401 }, { body: { ok: true } }];
      const request = apiRequest();
      const p = service.run(request);
      await drive(p);

      await expect(p).rejects.toBeInstanceOf(StepUpCancelled);
      expect(ask).toHaveBeenCalledTimes(2);
      expect(request).toHaveBeenCalledTimes(1);
      expect(calls('POST', '/auth/callback')).toHaveLength(0);
      expect(TestBed.inject(SessionTokenStore).get()).toBe(OLD_TOKEN);
    },
  );
});

describe('bearer interceptor and step-up (fetta-2 §5.4)', () => {
  let http: HttpClient;
  let ctl: HttpTestingController;
  let session: ReturnType<typeof stub>;
  let keyring: ReturnType<typeof stub>;

  beforeEach(() => {
    sessionStorage.clear();
    localStorage.clear();
    sessionStorage.setItem(KEY, OLD_TOKEN);
    session = stub();
    keyring = stub({ unlocked: signal(true) });
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        provideHttpClient(withInterceptors([bearerInterceptor, unauthenticatedInterceptor])),
        provideHttpClientTesting(),
        { provide: SessionService, useValue: session },
        { provide: KeyringService, useValue: keyring },
      ],
    });
    http = TestBed.inject(HttpClient);
    ctl = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    ctl.verify();
    sessionStorage.clear();
    vi.restoreAllMocks();
  });

  for (const url of [API, '/api/v1/credentials/44444444-4444-4444-8444-444444444444/revoke']) {
    it(`401 step_up_required from ${url} keeps the token, the keys and the page`, async () => {
      const p = firstValueFrom(http.post(url, {}));
      ctl.expectOne(url).flush(stepUpBody, s401);
      const err = await p.catch((e: unknown) => e);
      // The error reaches the caller as is.
      expect(err).toBeInstanceOf(HttpErrorResponse);
      expect((err as HttpErrorResponse).status).toBe(401);
      expect((err as HttpErrorResponse).error).toEqual(stepUpBody);
      await new Promise((r) => setTimeout(r, 0));
      expect(sessionStorage.getItem(KEY)).toBe(OLD_TOKEN);
      expect(TestBed.inject(SessionTokenStore).get()).toBe(OLD_TOKEN);
      expect(keyring['lock']).not.toHaveBeenCalled();
      expect(session['startLogin']).not.toHaveBeenCalled();
      // The next request still carries the token.
      const q = firstValueFrom(http.get('/api/v1/me/keys'));
      const req = ctl.expectOne('/api/v1/me/keys');
      expect(req.request.headers.get('Authorization')).toBe(`Bearer ${OLD_TOKEN}`);
      req.flush({});
      await q;
    });
  }

  it('a 401 unauthenticated still clears the session (unchanged behaviour)', async () => {
    const p = firstValueFrom(http.post(API, {}));
    ctl.expectOne(API).flush({ error: { code: 'unauthenticated', message: 'x' } }, s401);
    await p.catch(() => undefined);
    await new Promise((r) => setTimeout(r, 0));
    expect(sessionStorage.getItem(KEY)).toBeNull();
    expect(keyring['lock']).toHaveBeenCalled();
    expect(session['startLogin']).toHaveBeenCalled();
  });
});
