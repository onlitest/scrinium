import type { Page } from '@playwright/test';

/**
 * Watches the page from the inside: a timer that should tick every TICK_MS and,
 * at each tick, whether a text is on screen. A blocked main thread shows as a
 * long gap between two ticks.
 */
const TICK_MS = 20;

export interface PageWatch {
  /** Ticks with the text on screen. */
  ticksWithText: number;
  /** Longest gap between two ticks, in milliseconds. */
  longestGapMs: number;
  /** Whole time watched, in milliseconds. */
  watchedMs: number;
}

type Watcher = PageWatch & { stop(): void };
type WatchedWindow = Window & { e2eWatch?: Watcher };

/** Starts watching; the returned function stops and gives the figures. */
export async function watchPage(page: Page, text: string): Promise<() => Promise<PageWatch>> {
  await page.evaluate(
    ({ text, tickMs }) => {
      const start = performance.now();
      let last = start;
      const tick = () => {
        const now = performance.now();
        watch.longestGapMs = Math.max(watch.longestGapMs, now - last);
        watch.watchedMs = now - start;
        last = now;
        // innerText leaves out what is not rendered.
        if (document.body.innerText.includes(text)) watch.ticksWithText++;
      };
      const timer = setInterval(tick, tickMs);
      const watch: Watcher = {
        ticksWithText: 0,
        longestGapMs: 0,
        watchedMs: 0,
        stop: () => {
          clearInterval(timer);
          tick();
        },
      };
      (window as WatchedWindow).e2eWatch = watch;
    },
    { text, tickMs: TICK_MS },
  );
  return () =>
    page.evaluate(() => {
      const watch = (window as WatchedWindow).e2eWatch!;
      watch.stop();
      const { ticksWithText, longestGapMs, watchedMs } = watch;
      return { ticksWithText, longestGapMs, watchedMs };
    });
}
