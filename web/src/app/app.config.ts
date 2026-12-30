import { ApplicationConfig, provideBrowserGlobalErrorListeners } from '@angular/core';
import { provideHttpClient, withFetch, withInterceptors } from '@angular/common/http';
import { provideRouter, withComponentInputBinding, withRouterConfig } from '@angular/router';
import { routes } from './app.routes';
import { bearerInterceptor } from './core/session/bearer.interceptor';
import { unauthenticatedInterceptor } from './core/session/unauthenticated.interceptor';

export const appConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    provideRouter(
      routes,
      withComponentInputBinding(),
      // Refusing «back» on a guarded page keeps the browser history as it was.
      withRouterConfig({ canceledNavigationResolution: 'computed' }),
    ),
    // The session is a bearer token (no cookies, hence no CSRF token): the
    // first interceptor adds it, the second reacts to an expired session.
    provideHttpClient(
      withFetch(),
      withInterceptors([bearerInterceptor, unauthenticatedInterceptor]),
    ),
  ],
};
