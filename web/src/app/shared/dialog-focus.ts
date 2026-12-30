/**
 * Where the focus goes when a dialog closes (docs/specs/fetta-8.md §3.2): back
 * to the element that opened it or, when that is gone or disabled, to the `h1`
 * of the page; never to `body`.
 *
 * The browser does it for a `<dialog>` closed while it is in the page, but a
 * dialog here is removed together with its component.
 */

/** Opener of every dialog, to go back through dialogs opened by dialogs. */
const openers = new WeakMap<Element, Element | null>();

/** Opener of the dialog that is closing, until the focus is given back. */
let closing: { opener: Element | null } | null = null;

const nothingFocused = (): boolean => {
  const active = document.activeElement;
  return !active || active === document.body || !active.isConnected;
};

/** The element that opens a dialog created now. */
export function currentOpener(): Element | null {
  // A dialog that takes the place of another one inherits its opener.
  if (nothingFocused()) return closing?.opener ?? null;
  return document.activeElement;
}

export function rememberOpener(dialog: Element, opener: Element | null): void {
  openers.set(dialog, opener);
}

const canFocus = (element: Element): element is HTMLElement =>
  element instanceof HTMLElement && element.isConnected && !element.matches(':disabled');

/** The opener or, if it was in a dialog now gone, the opener of that dialog. */
function target(opener: Element | null): HTMLElement | null {
  for (let element = opener; element;) {
    if (canFocus(element)) return element;
    const dialog = element.closest('dialog');
    element = dialog ? (openers.get(dialog) ?? null) : null;
  }
  return null;
}

function focusPageTitle(): void {
  const title = document.querySelector<HTMLElement>('h1');
  if (!title) return;
  title.tabIndex = -1;
  title.focus({ preventScroll: true });
}

/**
 * Gives the focus back after the dialog has left the page, unless the page
 * has already moved it.
 */
export function restoreFocus(dialog: Element): void {
  const pending = { opener: openers.get(dialog) ?? null };
  closing = pending;
  // After the rendering that removes the dialog, and maybe its opener too.
  setTimeout(() => {
    if (closing === pending) closing = null;
    if (!nothingFocused()) return;
    target(pending.opener)?.focus();
    if (nothingFocused()) focusPageTitle();
  });
}
