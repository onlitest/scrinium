// Spec: docs/specs/fetta-4.md §8.1, «Uscire prima di aver verificato il foglio».
import { TestBed } from '@angular/core/testing';
import { LeaveGuardService } from './leave-guard.service';

type GoWindow = Window & { go?: unknown };
const win = window as GoWindow;

describe('LeaveGuardService', () => {
  let service: LeaveGuardService;
  let releases: (() => void)[];

  const create = () => (service = TestBed.inject(LeaveGuardService));

  const hold = () => {
    const release = service.hold();
    releases.push(release);
    return release;
  };

  /** Lets effects and promises run. */
  const settle = async () => {
    TestBed.tick();
    await new Promise((resolve) => setTimeout(resolve));
  };

  /** Records the outcome of a confirmLeave, null while it waits. */
  const leave = () => {
    const outcome = { value: null as boolean | null };
    void service.confirmLeave().then((v) => (outcome.value = v));
    return outcome;
  };

  /** Whether the page may be closed without the warning of the browser. */
  const mayUnload = () => window.dispatchEvent(new Event('beforeunload', { cancelable: true }));

  beforeEach(() => {
    delete win.go;
    releases = [];
  });

  afterEach(() => {
    for (const release of releases) release();
    delete win.go;
  });

  describe('hold', () => {
    it('protects until it is released', () => {
      create();
      expect(service.held()).toBe(false);
      const release = hold();
      expect(service.held()).toBe(true);
      release();
      expect(service.held()).toBe(false);
    });

    it('adds up: every protection must be released', () => {
      create();
      const first = hold();
      const second = hold();
      first();
      expect(service.held()).toBe(true);
      second();
      expect(service.held()).toBe(false);
    });

    it('a release called again does nothing, not even to other protections', () => {
      create();
      const first = hold();
      const second = hold();
      first();
      first();
      expect(service.held()).toBe(true);
      second();
      second();
      expect(service.held()).toBe(false);
      hold();
      first();
      expect(service.held()).toBe(true);
    });
  });

  describe('confirmLeave', () => {
    it('is true at once without a protection, and asks nothing', async () => {
      create();
      const outcome = service.confirmLeave();
      expect(service.asking()).toBe(false);
      await expect(outcome).resolves.toBe(true);
      expect(service.asking()).toBe(false);
    });

    it('asks nothing after the release', async () => {
      create();
      hold()();
      await expect(service.confirmLeave()).resolves.toBe(true);
      expect(service.asking()).toBe(false);
    });

    it.each([true, false])('with a protection asks and waits for answer(%s)', async (answer) => {
      create();
      hold();
      expect(service.asking()).toBe(false);
      const outcome = leave();
      await settle();
      expect(service.asking()).toBe(true);
      expect(outcome.value).toBeNull();

      service.answer(answer);
      await settle();
      expect(outcome.value).toBe(answer);
      expect(service.asking()).toBe(false);
    });

    it.each([true, false])('a second call waits for the same answer(%s)', async (answer) => {
      create();
      hold();
      const first = leave();
      const second = leave();
      await settle();
      expect([first.value, second.value]).toEqual([null, null]);

      service.answer(answer);
      await settle();
      expect([first.value, second.value]).toEqual([answer, answer]);
      expect(service.asking()).toBe(false);
    });

    it('staying keeps the protection, and the next call asks again', async () => {
      create();
      hold();
      leave();
      service.answer(false);
      await settle();
      expect(service.held()).toBe(true);

      const again = leave();
      await settle();
      expect(service.asking()).toBe(true);
      expect(again.value).toBeNull();
      service.answer(true);
      await settle();
      expect(again.value).toBe(true);
    });
  });

  describe('beforeunload', () => {
    it('is cancelled only while held', async () => {
      create();
      await settle();
      expect(mayUnload()).toBe(true);
      const first = hold();
      const second = hold();
      await settle();
      expect(mayUnload()).toBe(false);
      first();
      await settle();
      expect(mayUnload()).toBe(false);
      second();
      await settle();
      expect(mayUnload()).toBe(true);
    });

    it('is still cancelled after the choice to stay', async () => {
      create();
      hold();
      leave();
      service.answer(false);
      await settle();
      expect(mayUnload()).toBe(false);
    });
  });

  describe('in the desktop app', () => {
    const install = () => {
      const HoldClose = vi.fn((_held: boolean) => Promise.resolve());
      win.go = { main: { Desktop: { HoldClose } } };
      return HoldClose;
    };

    it('tells HoldClose(false) when it is created', async () => {
      const HoldClose = install();
      create();
      await settle();
      expect(HoldClose.mock.calls).toEqual([[false]]);
    });

    it('tells every change, not every hold', async () => {
      const HoldClose = install();
      create();
      await settle();
      HoldClose.mockClear();

      const first = hold();
      await settle();
      expect(HoldClose.mock.calls).toEqual([[true]]);
      const second = hold();
      await settle();
      first();
      await settle();
      expect(HoldClose.mock.calls).toEqual([[true]]);
      second();
      second();
      await settle();
      expect(HoldClose.mock.calls).toEqual([[true], [false]]);
      hold();
      await settle();
      expect(HoldClose.mock.calls).toEqual([[true], [false], [true]]);
    });
  });
});
