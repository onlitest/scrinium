import { Injectable } from '@angular/core';

/** sessionStorage key of the bearer token. */
const STORAGE_KEY = 'scrinium.session';

/**
 * Holds the bearer session token (spec fetta-1 §5 «Servizi con stato»): in
 * memory and in sessionStorage under `scrinium.session`, so that it survives
 * a reload of the same tab but is never shared across tabs and disappears
 * when the tab closes. Never in localStorage or cookies.
 */
@Injectable({ providedIn: 'root' })
export class SessionTokenStore {
  private token: string | null = readStorage();

  /** The current token, or null without a session. */
  get(): string | null {
    return this.token;
  }

  /** Stores a new token (replacing the previous one). */
  set(token: string): void {
    this.token = token;
    try {
      sessionStorage.setItem(STORAGE_KEY, token);
    } catch {
      // Storage disabled or full: the token still lives in memory.
    }
  }

  /** Forgets the token, in memory and in sessionStorage. */
  clear(): void {
    this.token = null;
    try {
      sessionStorage.removeItem(STORAGE_KEY);
    } catch {
      // Storage disabled: nothing was stored.
    }
  }
}

function readStorage(): string | null {
  try {
    return sessionStorage.getItem(STORAGE_KEY) || null;
  } catch {
    return null;
  }
}
