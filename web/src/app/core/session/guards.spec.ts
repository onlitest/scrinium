import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import {
  ActivatedRouteSnapshot,
  convertToParamMap,
  provideRouter,
  Router,
  RouterStateSnapshot,
  UrlTree,
} from '@angular/router';
import { appGuard, setupGuard, unlockGuard } from './guards';
import { KeyringService } from './keyring.service';
import { SessionService } from './session.service';
import { SetupStatusService } from './setup-status.service';

/** Implementer's own checks of the routing table of spec §6 (async guards keep their injection context). */
describe('guards', () => {
  const complete = {
    configured: true,
    principal_active: true,
    school_year_open: true,
    school_year_exists: true,
  };
  let status: typeof complete;
  let hasSession: boolean;
  const unlocked = signal(false);
  const startLogin = vi.fn();

  beforeEach(() => {
    status = complete;
    hasSession = true;
    unlocked.set(false);
    startLogin.mockReset();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        {
          provide: SetupStatusService,
          useValue: { load: async () => status, isComplete: async () => status.school_year_exists },
        },
        {
          provide: SessionService,
          useValue: {
            refresh: async () => (hasSession ? {} : null),
            ensure: async () => (hasSession ? {} : null),
            startLogin,
          },
        },
        { provide: KeyringService, useValue: { unlocked } },
      ],
    });
  });

  const state = (url: string) => ({ url }) as RouterStateSnapshot;
  const route = (query: Record<string, string> = {}) =>
    ({ queryParamMap: convertToParamMap(query) }) as ActivatedRouteSnapshot;
  const serialize = (r: unknown) => TestBed.inject(Router).serializeUrl(r as UrlTree);
  const run = <T>(fn: () => T) => TestBed.runInInjectionContext(fn);

  it('app: incomplete setup goes to the wizard', async () => {
    status = { ...complete, school_year_open: false, school_year_exists: false };
    expect(serialize(await run(() => appGuard(route(), state('/studenti'))))).toBe('/primo-avvio');
  });

  it('app: no session starts the login with return_to', async () => {
    hasSession = false;
    expect(await run(() => appGuard(route(), state('/studenti')))).toBe(false);
    expect(startLogin).toHaveBeenCalledWith('/studenti');
  });

  it('app: locked keys go to /sblocca', async () => {
    expect(serialize(await run(() => appGuard(route(), state('/studenti'))))).toBe(
      '/sblocca?return_to=%2Fstudenti',
    );
  });

  it('app: session and keys open the page', async () => {
    unlocked.set(true);
    expect(await run(() => appGuard(route(), state('/studenti')))).toBe(true);
  });

  it('setup: complete setup leaves the wizard', async () => {
    expect(serialize(await run(() => setupGuard(route(), state('/primo-avvio'))))).toBe(
      '/dashboard',
    );
  });

  it('setup: a closed year with none open does not start the wizard again', async () => {
    status = { ...complete, school_year_open: false };
    unlocked.set(true);
    const target = await run(() => setupGuard(route(), state('/primo-avvio')));
    expect(target).toBeInstanceOf(UrlTree);
    expect(serialize(target)).not.toBe('/primo-avvio');
  });

  it('setup: session with locked keys unlocks first', async () => {
    status = { ...complete, school_year_open: false, school_year_exists: false };
    expect(serialize(await run(() => setupGuard(route(), state('/primo-avvio'))))).toBe(
      '/sblocca?return_to=%2Fprimo-avvio',
    );
  });

  it('unlock: already unlocked goes back to the requested page', async () => {
    unlocked.set(true);
    expect(
      serialize(await run(() => unlockGuard(route({ return_to: '/studenti' }), state('/sblocca')))),
    ).toBe('/studenti');
  });

  it('unlock: ignores foreign return_to', async () => {
    hasSession = false;
    await run(() => unlockGuard(route({ return_to: '//evil.example' }), state('/sblocca')));
    expect(startLogin).toHaveBeenCalledWith('/dashboard');
  });
});
