// Spec: docs/specs/fetta-1.md §5 «Servizi con stato» (HttpInterceptor for the bearer token) and §3.2.
// Assumed module layout (the spec names no file): `./bearer.interceptor` exports
// `bearerInterceptor` (HttpInterceptorFn), the existing `./unauthenticated.interceptor` exports
// `unauthenticatedInterceptor`. The two are chained as in the app, so the 401 behaviour is
// checked whichever of them implements it. Restarting the login is observed as a call to
// SessionService.startLogin (as in guards.spec.ts); locking as KeyringService.lock().
import { HttpClient, provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { bearerInterceptor } from './bearer.interceptor';
import { KeyringService } from './keyring.service';
import { SessionTokenStore } from './session-token.store';
import { SessionService } from './session.service';
import { unauthenticatedInterceptor } from './unauthenticated.interceptor';

const KEY = 'scrinium.session';
const TOKEN = 'dGVzdC10b2tlbi0yNTYtYml0cy1iYXNlNjR1cmwtYWJjZGVm';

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

describe('bearer interceptor', () => {
  let http: HttpClient;
  let ctl: HttpTestingController;
  let session: ReturnType<typeof stub>;
  let keyring: ReturnType<typeof stub>;

  const setup = (token: string | null) => {
    sessionStorage.clear();
    localStorage.clear();
    if (token) sessionStorage.setItem(KEY, token);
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
  };

  afterEach(() => {
    ctl.verify();
    sessionStorage.clear();
    vi.restoreAllMocks();
  });

  const authHeader = (url: string, method: 'GET' | 'POST' = 'GET') => {
    const p = method === 'GET' ? firstValueFrom(http.get(url)) : firstValueFrom(http.post(url, {}));
    p.catch(() => undefined);
    const req = ctl.expectOne(url);
    const h = req.request.headers.get('Authorization');
    req.flush({});
    return h;
  };

  describe('with a token', () => {
    beforeEach(() => setup(TOKEN));

    it('adds Authorization: Bearer to relative API URLs', () => {
      expect(authHeader('/api/v1/me/keys')).toBe(`Bearer ${TOKEN}`);
      expect(authHeader('/api/v1/students', 'POST')).toBe(`Bearer ${TOKEN}`);
      expect(authHeader('/auth/session')).toBe(`Bearer ${TOKEN}`);
      expect(authHeader('/auth/logout', 'POST')).toBe(`Bearer ${TOKEN}`);
    });

    it('never sends the token to other origins', () => {
      expect(authHeader('https://evil.example/api/v1/me/keys')).toBeNull();
      expect(authHeader('http://evil.example/auth/session')).toBeNull();
      expect(authHeader('//evil.example/api/v1/me/keys')).toBeNull();
    });

    it('does not add CSRF headers', () => {
      const p = firstValueFrom(http.post('/api/v1/students', {}));
      const req = ctl.expectOne('/api/v1/students');
      expect(req.request.headers.has('X-CSRF-Token')).toBe(false);
      expect(req.request.withCredentials).toBe(false);
      req.flush({});
      return p;
    });

    it('uses the token current at request time', () => {
      expect(authHeader('/api/v1/me/keys')).toBe(`Bearer ${TOKEN}`);
      TestBed.inject(SessionTokenStore).clear();
      expect(authHeader('/api/v1/me/keys')).toBeNull();
    });

    for (const url of ['/api/v1/me/keys', '/api/v1/students?school_year_id=x', '/auth/session']) {
      it(`401 from ${url} clears the token, locks the keyring and restarts the login`, async () => {
        const p = firstValueFrom(http.get(url));
        ctl
          .expectOne(url)
          .flush(
            { error: { code: 'unauthenticated', message: 'x' } },
            { status: 401, statusText: 'Unauthorized' },
          );
        await expect(p).rejects.toBeTruthy();
        await new Promise((r) => setTimeout(r, 0));
        expect(sessionStorage.getItem(KEY)).toBeNull();
        expect(TestBed.inject(SessionTokenStore).get()).toBeNull();
        expect(keyring['lock']).toHaveBeenCalled();
        expect(session['startLogin']).toHaveBeenCalled();
        // Next request goes out without the stale token.
        expect(authHeader('/api/v1/me/keys')).toBeNull();
      });
    }

    it('a 401 of the login form (invalid credentials) keeps everything as is', async () => {
      const url = '/oidc/login/abc';
      const p = firstValueFrom(http.post(url, {}));
      ctl
        .expectOne(url)
        .flush(
          { error: { code: 'invalid_credentials', message: 'x' } },
          { status: 401, statusText: 'Unauthorized' },
        );
      await expect(p).rejects.toBeTruthy();
      await new Promise((r) => setTimeout(r, 0));
      expect(sessionStorage.getItem(KEY)).toBe(TOKEN);
      expect(keyring['lock']).not.toHaveBeenCalled();
      expect(session['startLogin']).not.toHaveBeenCalled();
    });

    it('other errors do not touch the session', async () => {
      const url = '/api/v1/students';
      const p = firstValueFrom(http.post(url, {}));
      ctl
        .expectOne(url)
        .flush(
          { error: { code: 'forbidden', message: 'x' } },
          { status: 403, statusText: 'Forbidden' },
        );
      await expect(p).rejects.toBeTruthy();
      expect(sessionStorage.getItem(KEY)).toBe(TOKEN);
      expect(session['startLogin']).not.toHaveBeenCalled();
    });
  });

  describe('without a token', () => {
    beforeEach(() => setup(null));

    it('sends no Authorization header', () => {
      expect(authHeader('/api/v1/setup/status')).toBeNull();
      expect(authHeader('/auth/login', 'POST')).toBeNull();
    });
  });
});
