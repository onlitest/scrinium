import { inject } from '@angular/core';
import { CanActivateChildFn, CanActivateFn, Router } from '@angular/router';
import { KeyringService } from './keyring.service';
import { safeReturnPath } from './browser-location';
import { SessionService } from './session.service';
import { CurrentYearService } from '../years/current-year.service';
import { isSetupComplete, SetupStatusService } from './setup-status.service';

/**
 * Guard of the application pages (spec §6 «Instradamento»):
 * setup not complete → `/primo-avvio`; no session → OIDC login;
 * keys locked → `/sblocca?return_to=…`; otherwise the page.
 */
export const appGuard: CanActivateChildFn = async (_route, state) => {
  // Every inject() must run before the first await (injection context).
  const router = inject(Router);
  const session = inject(SessionService);
  const keyring = inject(KeyringService);
  const setupStatus = inject(SetupStatusService);

  if (!(await setupStatus.isComplete())) {
    return router.parseUrl('/primo-avvio');
  }
  if (!(await session.ensure())) {
    void session.startLogin(state.url);
    return false;
  }
  if (!keyring.unlocked()) {
    return router.createUrlTree(['/sblocca'], { queryParams: { return_to: state.url } });
  }
  return true;
};

/**
 * What the user can work with: `ready`, with the keys of the current year;
 * `waiting` for the registry key or for the key of that year; `no-year`, when
 * no school year is open.
 */
export type DataAccess = 'ready' | 'waiting' | 'no-year';

export async function dataAccess(
  keyring: KeyringService,
  currentYear: CurrentYearService,
): Promise<DataAccess> {
  const year = await currentYear.ensure();
  if (!year) return 'no-year';
  return keyring.hasRegistryKey() && keyring.hasYearKey(year.id) ? 'ready' : 'waiting';
}

/** Route data of the pages that a principal can open in every state of {@link DataAccess}. */
export const WITHOUT_YEAR_KEY = { withoutYearKey: true };

/** Route data of the pages that every user can open without any data key. */
export const WITHOUT_KEYS = { withoutKeys: true };

/**
 * Guard of the application pages, after {@link appGuard}: a user who is still
 * missing the registry key or the current year's key goes to `/attesa-chiavi`
 * (spec fetta-3 §6); with no open year a principal goes to `/anno`, a teacher
 * to `/attesa-chiavi` (spec fetta-5 §7). Angular runs the guards of a route
 * together, so without session or keys it leaves the decision to `appGuard`.
 */
export const accessKeysGuard: CanActivateChildFn = async (route) => {
  const router = inject(Router);
  const session = inject(SessionService);
  const keyring = inject(KeyringService);
  const currentYear = inject(CurrentYearService);
  if (!keyring.unlocked() || route.data['withoutKeys']) return true;
  const current = await session.ensure();
  if (!current) return true;
  const principal = current.user.role === 'principal';
  if (principal && route.data['withoutYearKey']) return true;
  try {
    const access = await dataAccess(keyring, currentYear);
    if (access === 'ready') return true;
    return router.parseUrl(access === 'no-year' && principal ? '/anno' : '/attesa-chiavi');
  } catch {
    return true; // Year unknown (server unreachable): the page itself reports it.
  }
};

/**
 * Guard of `/attesa-chiavi`, after {@link appGuard}: with the keys it goes to
 * the dashboard, a principal without an open year to `/anno`.
 */
export const waitingGuard: CanActivateFn = async () => {
  const router = inject(Router);
  const session = inject(SessionService);
  const keyring = inject(KeyringService);
  const currentYear = inject(CurrentYearService);
  if (!keyring.unlocked()) return true;
  const current = await session.ensure();
  if (!current) return true;
  try {
    const access = await dataAccess(keyring, currentYear);
    if (access === 'ready') return router.parseUrl('/dashboard');
    const toOpen = access === 'no-year' && current.user.role === 'principal';
    return toOpen ? router.parseUrl('/anno') : true;
  } catch {
    return true;
  }
};

/** Guard of the pages reserved to the principal: a teacher goes to `redirectTo`. */
export function principalGuard(redirectTo: string): CanActivateFn {
  return async () => {
    const router = inject(Router);
    const session = await inject(SessionService).ensure();
    return session?.user.role === 'principal' || router.parseUrl(redirectTo);
  };
}

/**
 * Guard of the first-run wizard: once the setup is complete the wizard is no
 * longer reachable. With a session but locked keys (e.g. after a reload during
 * step 5) the user unlocks first.
 */
export const setupGuard: CanActivateFn = async (_route, state) => {
  const router = inject(Router);
  const sessionService = inject(SessionService);
  const keyring = inject(KeyringService);
  const status = await inject(SetupStatusService).load();
  if (isSetupComplete(status)) return router.parseUrl('/dashboard');
  if (status.configured && status.principal_active) {
    const session = await sessionService.refresh();
    if (session && !keyring.unlocked()) {
      return router.createUrlTree(['/sblocca'], { queryParams: { return_to: state.url } });
    }
  }
  return true;
};

/** Guard of `/ripristino`: a backup is restored only while no school exists. */
export const restoreGuard: CanActivateFn = async () => {
  const router = inject(Router);
  const status = await inject(SetupStatusService).load();
  return !status.configured || router.parseUrl('/dashboard');
};

/**
 * Guard of `/sblocca`: needs a session (else OIDC login); if the keys are
 * already unlocked it goes straight to the requested page.
 */
export const unlockGuard: CanActivateFn = async (route) => {
  const router = inject(Router);
  const session = inject(SessionService);
  const keyring = inject(KeyringService);
  const returnTo = safeReturnPath(route.queryParamMap.get('return_to'));
  if (!(await session.refresh())) {
    void session.startLogin(returnTo);
    return false;
  }
  if (keyring.unlocked()) return router.parseUrl(returnTo);
  return true;
};
