import { HttpContextToken } from '@angular/common/http';

/**
 * Set on a request whose caller handles a 401 itself (for example
 * `SessionService.refresh`, whose callers start the login with the right
 * return path), so that `unauthenticatedInterceptor` leaves it alone.
 */
export const CALLER_HANDLES_401 = new HttpContextToken<boolean>(() => false);
