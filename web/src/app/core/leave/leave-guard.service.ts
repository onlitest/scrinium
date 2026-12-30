import { inject, Injectable, signal } from '@angular/core';
import { CanDeactivateFn } from '@angular/router';
import { SessionService } from '../session/session.service';

type WailsWindow = Window & { go?: { main?: { Desktop?: { HoldClose?: unknown } } } };

/**
 * Asks before the user leaves something that would be lost, such as a recovery
 * sheet not verified yet (spec fetta-4 §8.1): another page of the app, the
 * browser tab and the window of the desktop app.
 */
@Injectable({ providedIn: 'root' })
export class LeaveGuardService {
  private holds = 0;
  private answered: Promise<boolean> | null = null;
  private resolve: ((leave: boolean) => void) | null = null;

  private readonly heldState = signal(false);
  /** True while something would be lost. */
  readonly held = this.heldState.asReadonly();
  private readonly askingState = signal(false);
  /** True while the user has to choose; see {@link answer}. */
  readonly asking = this.askingState.asReadonly();

  constructor() {
    // The desktop app outlives a reload of its page.
    this.tellDesktop(false);
  }

  /** Starts the protection; returns the function that ends it. */
  hold(): () => void {
    let active = true;
    if (++this.holds === 1) this.update(true);
    return () => {
      if (!active) return;
      active = false;
      if (--this.holds === 0) this.update(false);
    };
  }

  /** True if the page can be left, asking the user when something is held. */
  confirmLeave(): Promise<boolean> {
    if (!this.held()) return Promise.resolve(true);
    this.answered ??= new Promise((resolve) => {
      this.resolve = resolve;
      this.askingState.set(true);
    });
    return this.answered;
  }

  /** The choice of the user. */
  answer(leave: boolean): void {
    this.askingState.set(false);
    this.resolve?.(leave);
    this.resolve = null;
    this.answered = null;
  }

  private update(held: boolean): void {
    this.heldState.set(held);
    if (held) window.addEventListener('beforeunload', keepTab);
    else window.removeEventListener('beforeunload', keepTab);
    this.tellDesktop(held);
  }

  private tellDesktop(held: boolean): void {
    const holdClose = (window as WailsWindow).go?.main?.Desktop?.HoldClose;
    if (typeof holdClose !== 'function') return;
    Promise.resolve(holdClose(held)).catch((error: unknown) =>
      console.error('Close guard not updated', error),
    );
  }
}

function keepTab(event: BeforeUnloadEvent): void {
  event.preventDefault();
  event.returnValue = true; // Older browsers.
}

/** Route guard of the pages that may show an unverified recovery sheet. */
export const leaveGuard: CanDeactivateFn<unknown> = () =>
  // Once the session is over there is nothing left to stay for.
  inject(SessionService).session() === null || inject(LeaveGuardService).confirmLeave();
