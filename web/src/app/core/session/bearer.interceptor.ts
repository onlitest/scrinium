import { HttpInterceptorFn } from '@angular/common/http';
import { inject } from '@angular/core';
import { SessionTokenStore } from './session-token.store';

/**
 * Adds `Authorization: Bearer <token>` to every request for the app's own
 * origin while a session token is present (spec fetta-1 §5). Requests to
 * other origins never carry it. The 401 handling is in
 * `unauthenticatedInterceptor`, chained after this one.
 */
export const bearerInterceptor: HttpInterceptorFn = (req, next) => {
  const token = inject(SessionTokenStore).get();
  if (!token || !isSameOrigin(req.url)) return next(req);
  return next(req.clone({ setHeaders: { Authorization: `Bearer ${token}` } }));
};

/** True for relative URLs and absolute URLs of the page's own origin. */
export function isSameOrigin(url: string): boolean {
  if (url.startsWith('//') || url.startsWith('/\\')) return false;
  if (!/^[a-z][a-z0-9+.-]*:/i.test(url)) return true;
  try {
    return new URL(url).origin === globalThis.location?.origin;
  } catch {
    return false;
  }
}
