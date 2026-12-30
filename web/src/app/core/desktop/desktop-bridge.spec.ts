// Spec: docs/specs/fetta-1.md §5 (desktop bridge, installDesktopBridge).
import { installDesktopBridge, isDesktopApp, type WailsRuntime } from './desktop-bridge';

type FakeDesktop = {
  Print: () => Promise<unknown>;
  SaveFile: (filename: string, base64: string) => Promise<unknown>;
  OpenLink: (url: string) => Promise<unknown>;
  HoldClose: (held: boolean) => Promise<unknown>;
};
type FakeWin = Record<string, any>;

function fakeWindow(props: FakeWin = {}): Window {
  return { ...props } as unknown as Window;
}

function wailsWindow(extra: FakeWin = {}): Window {
  return fakeWindow({ _wails: { invoke: vi.fn() }, ...extra });
}

function fakeRuntime(byName: (name: string, ...args: unknown[]) => Promise<unknown>) {
  const ByName = vi.fn(byName);
  const runtime: WailsRuntime = { Call: { ByName } };
  return { runtime, ByName, loadRuntime: vi.fn(() => Promise.resolve(runtime)) };
}

function desktopOf(win: Window): FakeDesktop {
  return (win as unknown as FakeWin)['go'].main.Desktop as FakeDesktop;
}

describe('installDesktopBridge', () => {
  it('resolves false without loading the runtime when window._wails is missing', async () => {
    const win = fakeWindow();
    const loadRuntime = vi.fn(() => Promise.resolve({ Call: { ByName: vi.fn() } } as WailsRuntime));

    await expect(installDesktopBridge(win, loadRuntime)).resolves.toBe(false);

    expect(loadRuntime).not.toHaveBeenCalled();
    expect((win as unknown as FakeWin)['go']).toBeUndefined();
  });

  it('resolves false without loading the runtime when _wails.invoke is not a function', async () => {
    const win = fakeWindow({ _wails: { invoke: 'nope' } });
    const loadRuntime = vi.fn(() => Promise.resolve({ Call: { ByName: vi.fn() } } as WailsRuntime));

    await expect(installDesktopBridge(win, loadRuntime)).resolves.toBe(false);

    expect(loadRuntime).not.toHaveBeenCalled();
    expect((win as unknown as FakeWin)['go']).toBeUndefined();
  });

  it('resolves false when _wails has no invoke', async () => {
    const win = fakeWindow({ _wails: {} });
    const loadRuntime = vi.fn(() => Promise.resolve({ Call: { ByName: vi.fn() } } as WailsRuntime));

    await expect(installDesktopBridge(win, loadRuntime)).resolves.toBe(false);
    expect(loadRuntime).not.toHaveBeenCalled();
  });

  it('loads the runtime once and resolves true when _wails.invoke is a function', async () => {
    const win = wailsWindow();
    const { loadRuntime } = fakeRuntime(() => Promise.resolve(undefined));

    await expect(installDesktopBridge(win, loadRuntime)).resolves.toBe(true);

    expect(loadRuntime).toHaveBeenCalledTimes(1);
    const desktop = desktopOf(win);
    expect(typeof desktop.Print).toBe('function');
    expect(typeof desktop.SaveFile).toBe('function');
  });

  it('Print calls Call.ByName("main.Desktop.Print") and returns its result', async () => {
    const win = wailsWindow();
    const { loadRuntime, ByName } = fakeRuntime(() => Promise.resolve('printed'));
    await installDesktopBridge(win, loadRuntime);

    await expect(desktopOf(win).Print()).resolves.toBe('printed');

    expect(ByName).toHaveBeenCalledTimes(1);
    expect(ByName).toHaveBeenCalledWith('main.Desktop.Print');
  });

  it('Print propagates a rejection from Call.ByName', async () => {
    const win = wailsWindow();
    const { loadRuntime } = fakeRuntime(() => Promise.reject(new Error('boom')));
    await installDesktopBridge(win, loadRuntime);

    await expect(desktopOf(win).Print()).rejects.toThrow('boom');
  });

  it.each([true, false])(
    'SaveFile calls Call.ByName("main.Desktop.SaveFile", filename, base64) and resolves to %s',
    async (saved) => {
      const win = wailsWindow();
      const { loadRuntime, ByName } = fakeRuntime(() => Promise.resolve(saved));
      await installDesktopBridge(win, loadRuntime);

      await expect(desktopOf(win).SaveFile('a.xlsx', 'QUJD')).resolves.toBe(saved);

      expect(ByName).toHaveBeenCalledTimes(1);
      expect(ByName).toHaveBeenCalledWith('main.Desktop.SaveFile', 'a.xlsx', 'QUJD');
    },
  );

  // Spec: docs/specs/informazioni.md §3.
  it('OpenLink calls Call.ByName("main.Desktop.OpenLink", url)', async () => {
    const win = wailsWindow();
    const { loadRuntime, ByName } = fakeRuntime(() => Promise.resolve(undefined));
    await installDesktopBridge(win, loadRuntime);

    await desktopOf(win).OpenLink('https://www.onlitest.it/scuole/');

    expect(ByName.mock.calls).toEqual([
      ['main.Desktop.OpenLink', 'https://www.onlitest.it/scuole/'],
    ]);
  });

  // Spec: docs/specs/fetta-4.md §8.1.
  it('HoldClose calls Call.ByName("main.Desktop.HoldClose", held)', async () => {
    const win = wailsWindow();
    const { loadRuntime, ByName } = fakeRuntime(() => Promise.resolve(undefined));
    await installDesktopBridge(win, loadRuntime);

    await desktopOf(win).HoldClose(true);
    await desktopOf(win).HoldClose(false);

    expect(ByName.mock.calls).toEqual([
      ['main.Desktop.HoldClose', true],
      ['main.Desktop.HoldClose', false],
    ]);
  });

  it('keeps other existing keys of window.go', async () => {
    const other = { x: 1 };
    const mainOther = vi.fn();
    const win = wailsWindow({ go: { other, main: { Other: mainOther } } });
    const { loadRuntime } = fakeRuntime(() => Promise.resolve(undefined));

    await expect(installDesktopBridge(win, loadRuntime)).resolves.toBe(true);

    const go = (win as unknown as FakeWin)['go'];
    expect(go.other).toBe(other);
    expect(go.main.Other).toBe(mainOther);
    expect(typeof go.main.Desktop.Print).toBe('function');
    expect(typeof go.main.Desktop.SaveFile).toBe('function');
  });

  it('resolves false and leaves window.go undefined when loading the runtime fails', async () => {
    const win = wailsWindow();
    const loadRuntime = vi.fn(() => Promise.reject(new Error('no runtime')));

    await expect(installDesktopBridge(win, loadRuntime)).resolves.toBe(false);

    expect(loadRuntime).toHaveBeenCalledTimes(1);
    expect((win as unknown as FakeWin)['go']).toBeUndefined();
  });

  it('resolves false and leaves an existing window.go unchanged when loading the runtime fails', async () => {
    const main = { Other: vi.fn() };
    const go = { other: { x: 1 }, main };
    const win = wailsWindow({ go });
    const loadRuntime = vi.fn(() => Promise.reject(new Error('no runtime')));

    await expect(installDesktopBridge(win, loadRuntime)).resolves.toBe(false);

    const after = (win as unknown as FakeWin)['go'];
    expect(after).toBe(go);
    expect(after.main).toBe(main);
    expect(Object.keys(after).sort()).toEqual(['main', 'other']);
    expect(Object.keys(after.main)).toEqual(['Other']);
    expect(after.main.Desktop).toBeUndefined();
  });

  // The native message channel is there from the start of the document, while
  // window._wails.invoke appears only after main.ts has run.
  describe.each<{ host: string; channel: () => FakeWin }>([
    {
      host: 'macOS/Linux (webkit.messageHandlers.external)',
      channel: () => ({ webkit: { messageHandlers: { external: { postMessage: vi.fn() } } } }),
    },
    {
      host: 'Windows (chrome.webview)',
      channel: () => ({ chrome: { webview: { postMessage: vi.fn() } } }),
    },
  ])('with only the native channel of $host', ({ channel }) => {
    it('loads the runtime once and resolves true', async () => {
      const win = fakeWindow(channel());
      const { loadRuntime } = fakeRuntime(() => Promise.resolve(undefined));

      await expect(installDesktopBridge(win, loadRuntime)).resolves.toBe(true);

      expect(loadRuntime).toHaveBeenCalledTimes(1);
    });

    it('Print and SaveFile reach Call.ByName', async () => {
      const win = fakeWindow(channel());
      const { loadRuntime, ByName } = fakeRuntime((name) => Promise.resolve(name));
      await installDesktopBridge(win, loadRuntime);

      await expect(desktopOf(win).Print()).resolves.toBe('main.Desktop.Print');
      await expect(desktopOf(win).SaveFile('a.pdf', 'QUJD')).resolves.toBe('main.Desktop.SaveFile');

      expect(ByName.mock.calls).toEqual([
        ['main.Desktop.Print'],
        ['main.Desktop.SaveFile', 'a.pdf', 'QUJD'],
      ]);
    });

    it('resolves false and leaves window.go untouched when loading the runtime fails', async () => {
      const main = { Other: vi.fn() };
      const go = { main };
      const win = fakeWindow({ ...channel(), go });
      const loadRuntime = vi.fn(() => Promise.reject(new Error('no runtime')));

      await expect(installDesktopBridge(win, loadRuntime)).resolves.toBe(false);

      expect(loadRuntime).toHaveBeenCalledTimes(1);
      expect((win as unknown as FakeWin)['go']).toBe(go);
      expect(go.main).toBe(main);
      expect(Object.keys(go)).toEqual(['main']);
      expect(Object.keys(main)).toEqual(['Other']);
    });

    it('does not define window.go when loading the runtime fails', async () => {
      const win = fakeWindow(channel());
      const loadRuntime = vi.fn(() => Promise.reject(new Error('no runtime')));

      await expect(installDesktopBridge(win, loadRuntime)).resolves.toBe(false);

      expect((win as unknown as FakeWin)['go']).toBeUndefined();
    });
  });

  it.each<[string, FakeWin]>([
    ['chrome has no webview', { chrome: { runtime: {} } }],
    ['webkit has no messageHandlers', { webkit: {} }],
    [
      'messageHandlers has no external',
      { webkit: { messageHandlers: { other: { postMessage: () => undefined } } } },
    ],
    ['external has no postMessage', { webkit: { messageHandlers: { external: {} } } }],
    [
      'external.postMessage is not a function',
      { webkit: { messageHandlers: { external: { postMessage: 'nope' } } } },
    ],
    ['webview has no postMessage', { chrome: { webview: {} } }],
    ['webview.postMessage is not a function', { chrome: { webview: { postMessage: 'nope' } } }],
  ])('resolves false without loading the runtime when %s', async (_case, props) => {
    const win = fakeWindow(props);
    const { loadRuntime } = fakeRuntime(() => Promise.resolve(undefined));

    await expect(installDesktopBridge(win, loadRuntime)).resolves.toBe(false);

    expect(loadRuntime).not.toHaveBeenCalled();
    expect((win as unknown as FakeWin)['go']).toBeUndefined();
  });
});

// Spec: docs/specs/fetta-3.md, «Codice di attivazione» (wording of the desktop app).
describe('isDesktopApp', () => {
  it('is false in a browser', async () => {
    const win = fakeWindow();
    const { loadRuntime } = fakeRuntime(() => Promise.resolve(undefined));
    await installDesktopBridge(win, loadRuntime);

    expect(isDesktopApp(win)).toBe(false);
  });

  it('is true only once the bridge is installed', async () => {
    const win = wailsWindow();
    const { loadRuntime } = fakeRuntime(() => Promise.resolve(undefined));
    expect(isDesktopApp(win)).toBe(false);

    await installDesktopBridge(win, loadRuntime);

    expect(isDesktopApp(win)).toBe(true);
  });

  it('is false when the runtime cannot be loaded', async () => {
    const win = wailsWindow();
    await installDesktopBridge(
      win,
      vi.fn(() => Promise.reject(new Error('no runtime'))),
    );

    expect(isDesktopApp(win)).toBe(false);
  });
});
