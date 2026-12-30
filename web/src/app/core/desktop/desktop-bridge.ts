/**
 * Bridge between the Angular app and the Wails v3 desktop runtime.
 *
 * Wails v3 serves its JS runtime at `/wails/runtime.js`, but defines
 * `window._wails.invoke` only once the page has finished loading, after this
 * module has run. The webview is therefore recognised by the message channel of
 * its native host, there from the start of the document. Bound Go methods are
 * called by fully qualified name.
 * This module exposes them at `window.go.main.Desktop`, where `PrintService`,
 * `DownloadService`, `FolderPickerService`, `ExternalLinkDirective` and `LeaveGuardService` look for them.
 */

/** The subset of the Wails v3 JS runtime this app uses. */
export interface WailsRuntime {
  Call: {
    /** Calls a bound Go method by its fully qualified name. */
    ByName: (name: string, ...args: unknown[]) => Promise<unknown>;
  };
}

/** The desktop bindings installed at `window.go.main.Desktop`. */
interface DesktopBindings {
  Print: () => Promise<unknown>;
  SaveFile: (filename: string, base64: string) => Promise<unknown>;
  ChooseFolder: () => Promise<unknown>;
  OpenLink: (url: string) => Promise<unknown>;
  HoldClose: (held: boolean) => Promise<unknown>;
}

/** Channel through which a page talks to the native host of its webview. */
interface HostChannel {
  postMessage?: unknown;
}

type BridgeWindow = Window & {
  _wails?: { invoke?: unknown };
  /** WKWebView (macOS) and WebKitGTK (Linux). */
  webkit?: { messageHandlers?: { external?: HostChannel } };
  /** WebView2 (Windows). */
  chrome?: { webview?: HostChannel };
  go?: Record<string, unknown> & { main?: Record<string, unknown> };
};

/** URL at which the Wails v3 desktop app serves its JS runtime. */
const WAILS_RUNTIME_URL = '/wails/runtime.js';

/**
 * Loads the Wails runtime from the webview's own origin at run time.
 * The URL is held in a variable so the bundler leaves the `import()` alone.
 */
function loadWailsRuntime(): Promise<WailsRuntime> {
  const url: string = WAILS_RUNTIME_URL;
  return import(/* @vite-ignore */ url) as Promise<WailsRuntime>;
}

/** True inside the webview of the desktop app, false in a browser. */
function inDesktopWebview(win: BridgeWindow): boolean {
  return [
    win.webkit?.messageHandlers?.external?.postMessage,
    win.chrome?.webview?.postMessage,
    win._wails?.invoke,
  ].some((entry) => typeof entry === 'function');
}

/**
 * Installs `win.go.main.Desktop` backed by the Wails v3 runtime.
 *
 * Resolves `false` without loading anything outside the desktop webview
 * (browser and server mode), and `false` leaving `win.go` untouched
 * when the runtime cannot be loaded. Otherwise defines `Print`, `SaveFile`,
 * `ChooseFolder`, `OpenLink` and `HoldClose`, keeping any other existing keys of `win.go` and `win.go.main`, and resolves
 * `true`.
 *
 * @param win - The window to install the bindings on.
 * @param loadRuntime - Loads the Wails runtime; defaults to a dynamic import
 *   of `/wails/runtime.js`.
 */
export async function installDesktopBridge(
  win: Window,
  loadRuntime: () => Promise<WailsRuntime> = loadWailsRuntime,
): Promise<boolean> {
  const bridgeWin = win as BridgeWindow;
  if (!inDesktopWebview(bridgeWin)) {
    return false;
  }

  let runtime: WailsRuntime;
  try {
    runtime = await loadRuntime();
  } catch {
    return false;
  }

  const desktop: DesktopBindings = {
    Print: () => runtime.Call.ByName('main.Desktop.Print'),
    SaveFile: (filename, base64) => runtime.Call.ByName('main.Desktop.SaveFile', filename, base64),
    ChooseFolder: () => runtime.Call.ByName('main.Desktop.ChooseFolder'),
    OpenLink: (url) => runtime.Call.ByName('main.Desktop.OpenLink', url),
    HoldClose: (held) => runtime.Call.ByName('main.Desktop.HoldClose', held),
  };
  const go = bridgeWin.go ?? {};
  go.main = { ...go.main, Desktop: desktop };
  bridgeWin.go = go;
  return true;
}

/** True in the desktop app, once {@link installDesktopBridge} has run. */
export function isDesktopApp(win: Window): boolean {
  return (win as BridgeWindow).go?.main?.['Desktop'] !== undefined;
}
