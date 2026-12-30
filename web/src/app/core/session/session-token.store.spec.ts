// Spec: docs/specs/fetta-1.md §5 «Servizi con stato» (SessionTokenStore) and §3.4 (bearer session).
import { TestBed } from '@angular/core/testing';
import { SessionTokenStore } from './session-token.store';

const KEY = 'scrinium.session';
const TOKEN = 'dGVzdC10b2tlbi0yNTYtYml0cy1iYXNlNjR1cmwtYWJjZGVm';

/** Builds a store as a fresh page load would (works whether or not it uses inject()). */
const newStore = () => TestBed.runInInjectionContext(() => new SessionTokenStore());

describe('SessionTokenStore', () => {
  beforeEach(() => {
    sessionStorage.clear();
    localStorage.clear();
    TestBed.configureTestingModule({});
  });

  afterEach(() => {
    vi.restoreAllMocks();
    sessionStorage.clear();
    localStorage.clear();
  });

  it('starts empty', () => {
    expect(newStore().get()).toBeNull();
  });

  it('set keeps the token in memory and in sessionStorage under scrinium.session', () => {
    const store = newStore();
    store.set(TOKEN);
    expect(store.get()).toBe(TOKEN);
    expect(sessionStorage.getItem(KEY)).toBe(TOKEN);
  });

  it('survives a reload of the same tab (a new instance reads sessionStorage)', () => {
    newStore().set(TOKEN);
    expect(newStore().get()).toBe(TOKEN);
  });

  it('picks up a token already in sessionStorage', () => {
    sessionStorage.setItem(KEY, TOKEN);
    expect(newStore().get()).toBe(TOKEN);
  });

  it('set replaces the previous token', () => {
    const store = newStore();
    store.set(TOKEN);
    store.set('other-token');
    expect(store.get()).toBe('other-token');
    expect(sessionStorage.getItem(KEY)).toBe('other-token');
  });

  it('clear empties memory and sessionStorage', () => {
    const store = newStore();
    store.set(TOKEN);
    store.clear();
    expect(store.get()).toBeNull();
    expect(sessionStorage.getItem(KEY)).toBeNull();
    // A reload after clear finds nothing.
    expect(newStore().get()).toBeNull();
  });

  it('clear without a token is harmless', () => {
    const store = newStore();
    expect(() => store.clear()).not.toThrow();
    expect(store.get()).toBeNull();
  });

  it('never writes to localStorage or cookies', () => {
    const setItem = vi.spyOn(Storage.prototype, 'setItem');
    const store = newStore();
    store.set(TOKEN);
    store.get();
    store.clear();
    store.set(TOKEN);
    expect(localStorage.length).toBe(0);
    for (let i = 0; i < localStorage.length; i++) {
      expect(localStorage.getItem(localStorage.key(i)!)).not.toContain(TOKEN);
    }
    for (const call of setItem.mock.contexts) {
      expect(call).not.toBe(localStorage);
    }
    expect(document.cookie).not.toContain(TOKEN);
  });

  it('does not read a token left in localStorage', () => {
    localStorage.setItem(KEY, TOKEN);
    expect(newStore().get()).toBeNull();
  });
});
