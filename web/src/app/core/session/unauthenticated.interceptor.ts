import { HttpErrorResponse, HttpInterceptorFn } from '@angular/common/http';
import { inject } from '@angular/core';
import { Router } from '@angular/router';
import { catchError, throwError } from 'rxjs';
import { apiErrorCode } from '../api/api-types';
import { CALLER_HANDLES_401 } from './http-context';
import { KeyringService } from './keyring.service';
import { SessionService } from './session.service';
import { SessionTokenStore } from './session-token.store';

/**
 * When a protected call (`/api/v1/*` or `/auth/session`) answers
 * `401 unauthenticated` (session expired or closed elsewhere), forgets the
 * token, wipes the keys and starts a new login that comes back to the
 * current page. The error is still propagated to the caller. Other 401s (the
 * login form's invalid credentials) are left alone, and so is
 * `401 step_up_required` (spec fetta-2 §4.2): the session is still valid and
 * `StepUpService` asks the user to re-authenticate.
 */
export const unauthenticatedInterceptor: HttpInterceptorFn = (req, next) => {
  const session = inject(SessionService);
  const keyring = inject(KeyringService);
  const tokens = inject(SessionTokenStore);
  const router = inject(Router);
  return next(req).pipe(
    catchError((error: unknown) => {
      if (
        error instanceof HttpErrorResponse &&
        error.status === 401 &&
        isSessionProtected(req.url) &&
        !req.context.get(CALLER_HANDLES_401) &&
        apiErrorCode(error) !== STEP_UP_REQUIRED
      ) {
        tokens.clear();
        keyring.lock();
        session.forget();
        void session.startLogin(router.url || '/dashboard');
      }
      return throwError(() => error);
    }),
  );
};

/** API error code of a sensitive route that needs a recent authentication. */
export const STEP_UP_REQUIRED = 'step_up_required';

/** Paths whose 401 means that the session is gone. */
function isSessionProtected(url: string): boolean {
  const path = url.split(/[?#]/, 1)[0];
  return path.startsWith('/api/v1/') || path === '/auth/session';
}
