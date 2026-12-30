import { Injectable } from '@angular/core';

/** Shape of the Wails bindings the desktop app exposes at `window.go`. */
interface WailsBindings {
  main?: {
    Desktop?: {
      Print?: unknown;
    };
  };
}

type WailsWindow = Window & { go?: WailsBindings };

/**
 * Prints the current page.
 *
 * In the desktop app (Wails) `window.print()` does nothing, so the Go side
 * binds `Desktop.Print()` (exposed as `window.go.main.Desktop.Print`), which
 * opens the native print dialog. In a browser, or when the binding is missing
 * or fails, it falls back to `window.print()`. Components never call
 * `window.print()` directly.
 */
@Injectable({ providedIn: 'root' })
export class PrintService {
  /** Opens the print dialog; resolves once the request has been handled. */
  async print(): Promise<void> {
    const nativePrint = (window as WailsWindow).go?.main?.Desktop?.Print;
    if (typeof nativePrint === 'function') {
      try {
        await (nativePrint as () => Promise<void>)();
        return;
      } catch {
        // Fall through to the browser dialog.
      }
    }
    window.print();
  }
}
