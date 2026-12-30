// Spec: docs/specs/informazioni.md §2.3 and §3 (OnlitestCardStore).
import { TestBed } from '@angular/core/testing';
import { OnlitestCardStore } from './onlitest-card.store';

const KEY = 'scrinium.onlitest-card-hidden';
const PRINCIPAL = 'user-principal';
const TEACHER = 'user-teacher';

/** Builds a store as a fresh page load would. */
const newStore = () => TestBed.runInInjectionContext(() => new OnlitestCardStore());
const stored = (): unknown => JSON.parse(localStorage.getItem(KEY) ?? 'null');

describe('OnlitestCardStore', () => {
  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({});
  });

  afterEach(() => {
    vi.restoreAllMocks();
    localStorage.clear();
  });

  it('can be injected and is one for the whole app', () => {
    const store = TestBed.inject(OnlitestCardStore);
    expect(store).toBeInstanceOf(OnlitestCardStore);
    expect(TestBed.inject(OnlitestCardStore)).toBe(store);
  });

  it('hides nothing at first and writes nothing', () => {
    expect(newStore().isHidden(PRINCIPAL)).toBe(false);
    expect(localStorage.length).toBe(0);
  });

  it('hides the card at once, for that user only', () => {
    const store = newStore();
    store.hide(PRINCIPAL);
    expect(store.isHidden(PRINCIPAL)).toBe(true);
    expect(store.isHidden(TEACHER)).toBe(false);
  });

  it('remembers only the id of the user, in a JSON array of strings', () => {
    newStore().hide(PRINCIPAL);
    expect(stored()).toEqual([PRINCIPAL]);
    expect(localStorage.length).toBe(1);
  });

  it('is still hidden after a new page load', () => {
    newStore().hide(PRINCIPAL);
    const store = newStore();
    expect(store.isHidden(PRINCIPAL)).toBe(true);
    expect(store.isHidden(TEACHER)).toBe(false);
  });

  it('keeps the users who hid it before', () => {
    localStorage.setItem(KEY, JSON.stringify([PRINCIPAL]));
    const store = newStore();
    store.hide(TEACHER);
    expect(store.isHidden(PRINCIPAL)).toBe(true);
    expect(store.isHidden(TEACHER)).toBe(true);
    expect(stored()).toEqual([PRINCIPAL, TEACHER]);
  });

  it('does not write the same user twice', () => {
    newStore().hide(PRINCIPAL);
    newStore().hide(PRINCIPAL);
    expect(stored()).toEqual([PRINCIPAL]);
  });

  it('compares the whole id', () => {
    newStore().hide(PRINCIPAL);
    expect(newStore().isHidden(PRINCIPAL.slice(0, -1))).toBe(false);
    expect(newStore().isHidden(`${PRINCIPAL}2`)).toBe(false);
  });

  it.each([
    ['empty', ''],
    ['not JSON', '{not json'],
    ['null', 'null'],
    ['a number', '42'],
    ['a string with the id', JSON.stringify(PRINCIPAL)],
    ['an object with the id', JSON.stringify({ [PRINCIPAL]: true })],
  ])('shows the card when the stored value is %s, and can still hide it', (_name, value) => {
    localStorage.setItem(KEY, value);
    const store = newStore();
    expect(store.isHidden(PRINCIPAL)).toBe(false);

    store.hide(PRINCIPAL);

    expect(store.isHidden(PRINCIPAL)).toBe(true);
    expect(store.isHidden(TEACHER)).toBe(false);
  });

  const refuse = () => {
    throw new DOMException('denied', 'SecurityError');
  };

  it.each<[string, () => void]>([
    [
      'its methods throw',
      () => {
        vi.spyOn(Storage.prototype, 'getItem').mockImplementation(refuse);
        vi.spyOn(Storage.prototype, 'setItem').mockImplementation(refuse);
      },
    ],
    [
      'only writing throws',
      () => {
        vi.spyOn(Storage.prototype, 'setItem').mockImplementation(refuse);
      },
    ],
    [
      'reading window.localStorage throws',
      () => {
        vi.spyOn(window, 'localStorage', 'get').mockImplementation(refuse);
      },
    ],
  ])('without localStorage (%s) hides the card while the page stays open', (_name, breakIt) => {
    breakIt();
    const store = newStore();
    expect(store.isHidden(PRINCIPAL)).toBe(false);

    expect(() => store.hide(PRINCIPAL)).not.toThrow();

    expect(store.isHidden(PRINCIPAL)).toBe(true);
    expect(store.isHidden(TEACHER)).toBe(false);
  });
});
