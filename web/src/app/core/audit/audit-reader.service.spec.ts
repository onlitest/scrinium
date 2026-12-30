// Spec: docs/specs/fetta-7.md §3.2 (content of the audit rows), §3.3 (audit key, kept in the
// browser of the principal) and §6; fetta-1.md §4 (envelopes); fetta-2.md §5.4 (step-up).
//
// CONTRACT (agreed with the implementer): AuditReaderService, provided in root, has
//     openNote(schoolYearId: string, noteEnc: string): Promise<string>
//     openEntry(entry: { school_year_id; content; before_data; after_data }):
//       Promise<{ before: unknown; after: unknown }>
//     forget(): void
// Same seams as step-up.service.spec.ts: StepUpService is the real one, only askCredentials
// (the dialog) is replaced; everything else goes through HTTP.
// That forget() also overwrites the bytes of the keys cannot be seen from outside: the tests
// check that the keys are not used again.
import { HttpErrorResponse, provideHttpClient, withInterceptors } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
  type TestRequest,
} from '@angular/common/http/testing';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import {
  type Argon2Params,
  derivePasswordSecrets,
  generateDataKey,
  seal,
  toBase64Url,
  utf8,
} from '../crypto';
import { bearerInterceptor } from '../session/bearer.interceptor';
import { KeyringService } from '../session/keyring.service';
import { SessionService } from '../session/session.service';
import { StepUpCancelled, StepUpService } from '../session/step-up.service';
import { unauthenticatedInterceptor } from '../session/unauthenticated.interceptor';
import { AuditReaderService } from './audit-reader.service';

const TOKEN = 'b2xkLXRva2VuLTI1Ni1iaXRzLWJhc2U2NHVybC1hYmNkZWZn';
const NEW_TOKEN = 'bmV3LXRva2VuLTI1Ni1iaXRzLWJhc2U2NHVybC1hYmNkZWZn';
const USERNAME = 'ds.prova';
const PASSWORD = 'cavallo batteria graffetta corretta';
const TOTP = '123456';
const AUTH_REQ = 'ar-test-1';
const REDIRECT_TO = `/oidc/authorize/callback?id=${AUTH_REQ}`;
const YEAR_1 = '11111111-1111-4111-8111-111111111111';
const YEAR_2 = '22222222-2222-4222-8222-222222222222';
const keyPath = (year: string) => `/api/v1/school-years/${year}/audit-key`;

const PARAMS: Argon2Params = {
  salt: toBase64Url(Uint8Array.from({ length: 16 }, (_, i) => i + 1)),
  memory_kib: 8192,
  iterations: 1,
  parallelism: 1,
};

const SESSION = {
  user: {
    id: '33333333-3333-4333-8333-333333333333',
    username: USERNAME,
    first_name: 'Prova',
    last_name: 'Dirigente',
    role: 'principal',
  },
  school: {
    id: '44444444-4444-4444-8444-444444444444',
    code: 'XXIS000000',
    name: 'Istituto di prova',
  },
  // The browser believes that the session is recent: only the server can ask for the step-up.
  auth_time: new Date().toISOString(),
  expires_at: new Date(Date.now() + 30 * 60_000).toISOString(),
};

const NOTE = 'Ristampa per Verdi Anna: «tagliando» perso, 2ª copia è così 🙂';

type Mocks = Record<string, ReturnType<typeof vi.fn>>;

/** Every unknown property is a vi.fn() made by `make`, so unknown calls do not throw. */
function stub(make: () => ReturnType<typeof vi.fn>, extra: Record<string, unknown> = {}): Mocks {
  const fns: Record<string | symbol, unknown> = { ...extra };
  return new Proxy(fns, {
    get: (target, prop) => (prop === 'then' ? undefined : (target[prop] ??= make())),
  }) as Mocks;
}

describe('AuditReaderService', () => {
  let ctl: HttpTestingController;
  let service: AuditReaderService;
  let ask: ReturnType<typeof vi.spyOn>;
  /** Audit key of each year, as the server gives it. */
  let keys: Record<string, Uint8Array>;
  /** Errors for the next requests of an audit key, before the keys. */
  let failures: { status: number; code: string }[];
  let log: { method: string; url: string; body: unknown }[];
  let authSecret: string;

  beforeAll(async () => {
    authSecret = toBase64Url((await derivePasswordSecrets(PASSWORD, PARAMS)).authSecret);
  });

  beforeEach(() => {
    sessionStorage.clear();
    localStorage.clear();
    sessionStorage.setItem('scrinium.session', TOKEN);
    keys = { [YEAR_1]: generateDataKey(), [YEAR_2]: generateDataKey() };
    failures = [];
    log = [];
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        provideHttpClient(withInterceptors([bearerInterceptor, unauthenticatedInterceptor])),
        provideHttpClientTesting(),
        {
          provide: SessionService,
          useValue: stub(() =>
            Object.assign(
              vi.fn(() => SESSION),
              SESSION,
            ),
          ),
        },
        {
          provide: KeyringService,
          useValue: stub(() => vi.fn(async () => undefined), { unlocked: signal(true) }),
        },
      ],
    });
    ctl = TestBed.inject(HttpTestingController);
    ask = vi.spyOn(TestBed.inject(StepUpService), 'askCredentials').mockResolvedValue(null);
    service = TestBed.inject(AuditReaderService);
  });

  afterEach(() => {
    // Nothing is written in the storage of the browser: neither keys nor values.
    const stored = JSON.stringify([{ ...sessionStorage }, { ...localStorage }]);
    for (const key of Object.values(keys)) expect(stored).not.toContain(toBase64Url(key));
    expect(stored).not.toContain('Verdi');
    sessionStorage.clear();
    vi.restoreAllMocks();
  });

  /** Fake server: the audit keys and the embedded OP (fetta-1 §3.4). */
  const respond = (req: TestRequest): void => {
    const { method, urlWithParams: url, body } = req.request;
    log.push({ method, url, body });
    const path = url.split('?')[0]!;
    const year = Object.keys(keys).find((id) => path === keyPath(id));
    const fail = (status: number, code: string) =>
      req.flush({ error: { code, message: 'x' } }, { status, statusText: 'Error' });

    if (method === 'GET' && year) {
      const failure = failures.shift();
      if (failure) fail(failure.status, failure.code);
      else req.flush({ key: toBase64Url(keys[year]!) });
    } else if (method === 'POST' && path === '/auth/login') {
      req.flush({ authorize_url: '/oidc/authorize?client_id=scrinium&state=st-1&max_age=900' });
    } else if (method === 'GET' && path === '/oidc/authorize') {
      req.flush({ auth_request_id: AUTH_REQ, login_url: `/login?auth_request=${AUTH_REQ}` });
    } else if (method === 'POST' && path === `/oidc/login/${AUTH_REQ}/challenge`) {
      req.flush({ argon2: PARAMS });
    } else if (method === 'POST' && path === `/oidc/login/${AUTH_REQ}`) {
      const sent = body as { auth_secret?: string; totp_code?: string };
      if (sent.auth_secret === authSecret && sent.totp_code === TOTP) {
        req.flush({ redirect_to: REDIRECT_TO });
      } else {
        fail(401, 'invalid_credentials');
      }
    } else if (method === 'GET' && path === '/oidc/authorize/callback') {
      req.flush({ code: 'code-1', state: 'st-1' });
    } else if (method === 'POST' && path === '/auth/callback') {
      req.flush({ session_token: NEW_TOKEN, expires_at: SESSION.expires_at, return_to: '/' });
    } else if (method === 'GET' && path === '/auth/session') {
      req.flush(SESSION);
    } else {
      fail(404, 'not_found');
    }
  };

  /** Serves requests until the promise settles; gives its result. */
  const drive = async <T>(p: Promise<T>): Promise<T> => {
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
    if (!settled) throw new Error('the promise did not settle');
    return p;
  };

  const keyRequests = (year: string) => log.filter((l) => l.url === keyPath(year));
  const sealed = async (key: Uint8Array, text: string) => toBase64Url(await seal(key, utf8(text)));
  const sealedJson = (key: Uint8Array, value: unknown) => sealed(key, JSON.stringify(value));
  const clear = (value: unknown) => toBase64Url(utf8(JSON.stringify(value)));

  describe('openNote', () => {
    it('opens a note with the audit key of its year', async () => {
      const note = await sealed(keys[YEAR_1]!, NOTE);
      await expect(drive(service.openNote(YEAR_1, note))).resolves.toBe(NOTE);
      expect(log).toEqual([{ method: 'GET', url: keyPath(YEAR_1), body: null }]);
      expect(ask).not.toHaveBeenCalled();
    });

    it('asks for the key of a year only once', async () => {
      const first = await sealed(keys[YEAR_1]!, NOTE);
      const second = await sealed(keys[YEAR_1]!, 'Seconda nota');
      await drive(service.openNote(YEAR_1, first));
      await expect(drive(service.openNote(YEAR_1, second))).resolves.toBe('Seconda nota');
      await drive(
        service.openEntry({
          school_year_id: YEAR_1,
          content: 'sealed',
          before_data: null,
          after_data: await sealedJson(keys[YEAR_1]!, { rows: 1 }),
        }),
      );
      expect(log).toHaveLength(1);
    });

    it('keeps the keys of different years apart', async () => {
      const first = await sealed(keys[YEAR_1]!, 'Primo anno');
      const second = await sealed(keys[YEAR_2]!, 'Secondo anno');
      await expect(drive(service.openNote(YEAR_1, first))).resolves.toBe('Primo anno');
      await expect(drive(service.openNote(YEAR_2, second))).resolves.toBe('Secondo anno');
      await expect(drive(service.openNote(YEAR_1, first))).resolves.toBe('Primo anno');
      expect(keyRequests(YEAR_1)).toHaveLength(1);
      expect(keyRequests(YEAR_2)).toHaveLength(1);
    });

    it('rejects a note sealed with another key', async () => {
      const note = await sealed(generateDataKey(), NOTE);
      await expect(drive(service.openNote(YEAR_1, note))).rejects.toThrow();
    });

    it('rejects an altered or malformed note', async () => {
      const envelope = await seal(keys[YEAR_1]!, utf8(NOTE));
      envelope[envelope.length - 1]! ^= 1;
      await expect(drive(service.openNote(YEAR_1, toBase64Url(envelope)))).rejects.toThrow();
      await expect(drive(service.openNote(YEAR_1, 'AQ'))).rejects.toThrow();
    });

    it('never sends the text of a note', async () => {
      await drive(service.openNote(YEAR_1, await sealed(keys[YEAR_1]!, NOTE)));
      expect(JSON.stringify(log)).not.toContain('Verdi');
    });
  });

  describe('step-up', () => {
    it('asks to confirm the identity, then gets the key', { timeout: 20_000 }, async () => {
      failures = [{ status: 401, code: 'step_up_required' }];
      ask.mockResolvedValueOnce({ password: PASSWORD, totpCode: TOTP });
      const note = await sealed(keys[YEAR_1]!, NOTE);
      await expect(drive(service.openNote(YEAR_1, note))).resolves.toBe(NOTE);
      expect(ask).toHaveBeenCalledTimes(1);
      expect(keyRequests(YEAR_1)).toHaveLength(2);
      expect(log.filter((l) => l.url === '/auth/callback')).toHaveLength(1);
      // The key stays for the next call.
      await drive(service.openNote(YEAR_1, note));
      expect(ask).toHaveBeenCalledTimes(1);
      expect(keyRequests(YEAR_1)).toHaveLength(2);
    });

    it('«Annulla» rejects with StepUpCancelled and the next call asks again', async () => {
      failures = [{ status: 401, code: 'step_up_required' }];
      const note = await sealed(keys[YEAR_1]!, NOTE);
      await expect(drive(service.openNote(YEAR_1, note))).rejects.toBeInstanceOf(StepUpCancelled);
      expect(keyRequests(YEAR_1)).toHaveLength(1);
      await expect(drive(service.openNote(YEAR_1, note))).resolves.toBe(NOTE);
      expect(keyRequests(YEAR_1)).toHaveLength(2);
    });

    it('passes the other errors on without asking, and does not remember them', async () => {
      failures = [{ status: 409, code: 'year_not_open' }];
      const note = await sealed(keys[YEAR_1]!, NOTE);
      const err = await drive(service.openNote(YEAR_1, note)).catch((e: unknown) => e);
      expect(err).toBeInstanceOf(HttpErrorResponse);
      expect((err as HttpErrorResponse).status).toBe(409);
      expect(ask).not.toHaveBeenCalled();
      await expect(drive(service.openNote(YEAR_1, note))).resolves.toBe(NOTE);
    });
  });

  describe('openEntry', () => {
    const before = { status: 'active', expires_on: '2027-08-31' };
    const after = { status: 'suspended', ids: ['a', 'b'], count: 2, cause: null, note: 'è così' };

    it('opens both values of a sealed row', async () => {
      const key = keys[YEAR_1]!;
      const entry = {
        school_year_id: YEAR_1,
        content: 'sealed' as const,
        before_data: await sealedJson(key, before),
        after_data: await sealedJson(key, after),
      };
      await expect(drive(service.openEntry(entry))).resolves.toEqual({ before, after });
      expect(keyRequests(YEAR_1)).toHaveLength(1);
      expect(log).toHaveLength(1);
    });

    it('gives null for a value that is not there', async () => {
      const data = await sealedJson(keys[YEAR_1]!, after);
      const row = { school_year_id: YEAR_1, content: 'sealed' as const };
      await expect(
        drive(service.openEntry({ ...row, before_data: null, after_data: data })),
      ).resolves.toEqual({ before: null, after });
      await expect(
        drive(service.openEntry({ ...row, before_data: data, after_data: null })),
      ).resolves.toEqual({ before: after, after: null });
    });

    it('rejects a row sealed with another key', async () => {
      const entry = {
        school_year_id: YEAR_1,
        content: 'sealed' as const,
        before_data: null,
        after_data: await sealedJson(keys[YEAR_2]!, after),
      };
      await expect(drive(service.openEntry(entry))).rejects.toThrow();
    });

    it('reads the rows written before the first year without a key', async () => {
      for (const school_year_id of [null, YEAR_1]) {
        const row = { school_year_id, content: 'clear' as const };
        await expect(
          drive(
            service.openEntry({ ...row, before_data: clear(before), after_data: clear(after) }),
          ),
        ).resolves.toEqual({ before, after });
        await expect(
          drive(service.openEntry({ ...row, before_data: null, after_data: clear(after) })),
        ).resolves.toEqual({ before: null, after });
      }
      expect(log).toEqual([]);
    });

    it('gives nothing for the rows without data or no longer readable', async () => {
      for (const content of ['none', 'destroyed'] as const) {
        await expect(
          drive(
            service.openEntry({
              school_year_id: YEAR_1,
              content,
              before_data: null,
              after_data: null,
            }),
          ),
        ).resolves.toEqual({ before: null, after: null });
      }
      expect(log).toEqual([]);
      expect(ask).not.toHaveBeenCalled();
    });
  });

  describe('forget', () => {
    it('drops the keys of every year: the next calls ask for them again', async () => {
      const first = await sealed(keys[YEAR_1]!, NOTE);
      const second = await sealed(keys[YEAR_2]!, NOTE);
      await drive(service.openNote(YEAR_1, first));
      await drive(service.openNote(YEAR_2, second));
      service.forget();
      expect(log).toHaveLength(2);
      await expect(drive(service.openNote(YEAR_1, first))).resolves.toBe(NOTE);
      await expect(drive(service.openNote(YEAR_2, second))).resolves.toBe(NOTE);
      expect(keyRequests(YEAR_1)).toHaveLength(2);
      expect(keyRequests(YEAR_2)).toHaveLength(2);
    });

    it('may be called without keys, and twice', async () => {
      service.forget();
      service.forget();
      const note = await sealed(keys[YEAR_1]!, NOTE);
      await expect(drive(service.openNote(YEAR_1, note))).resolves.toBe(NOTE);
    });
  });
});
