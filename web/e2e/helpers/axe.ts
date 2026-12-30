import { AxeBuilder } from '@axe-core/playwright';
import { expect, type Locator, type Page } from '@playwright/test';

/** Automatic WCAG 2.1 AA check and focus after a dialog (docs/specs/fetta-8.md §3). */

const TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'];
const THEMES = ['light', 'dark'] as const;

/** What a screen has on it, one readable text per element and rule. */
export interface Audit {
  screen: string;
  violations: string[];
}

/** Waits for the styles of the new theme and for the transitions in progress. */
async function settle(page: Page): Promise<void> {
  await page.evaluate(async () => {
    const frame = () => new Promise((resolve) => requestAnimationFrame(resolve));
    await frame();
    await frame();
    const finite = document
      .getAnimations()
      .filter((a) => Number.isFinite(Number(a.effect?.getComputedTiming().endTime ?? 0)));
    await Promise.all(finite.map((a) => a.finished.catch(() => undefined)));
  });
}

/**
 * Runs axe on what the page shows now, in the light and in the dark theme. No
 * rule is turned off and nothing is excluded.
 */
export async function auditScreen(page: Page, screen: string): Promise<Audit> {
  const violations: string[] = [];
  for (const colorScheme of THEMES) {
    await page.emulateMedia({ colorScheme });
    await settle(page);
    // Legacy mode only gives up cross-origin frames, which the app does not have:
    // otherwise every run opens one more page.
    const result = await new AxeBuilder({ page }).withTags(TAGS).setLegacyMode(true).analyze();
    expect(result.passes.length, `axe has checked «${screen}»`).toBeGreaterThan(0);
    for (const rule of result.violations) {
      for (const node of rule.nodes) {
        violations.push(
          [
            `${screen} [${colorScheme}] ${rule.id} (${node.impact ?? rule.impact})`,
            `  ${node.target.join(' ')}`,
            `  ${(node.failureSummary ?? rule.help).replace(/\s*\n\s*/g, ' ')}`,
          ].join('\n'),
        );
      }
    }
  }
  await page.emulateMedia({ colorScheme: 'light' });
  return { screen, violations };
}

/** Soft: one run lists the violations of every screen. */
export function expectNoViolations({ screen, violations }: Audit): void {
  expect.soft(violations.join('\n'), `accessibility of «${screen}»`).toBe('');
}

export async function expectAccessible(page: Page, screen: string): Promise<void> {
  expectNoViolations(await auditScreen(page, screen));
}

/** The focus is on `target`; otherwise the message says where it is. Soft as well. */
export async function expectFocusOn(target: Locator, when: string): Promise<void> {
  await expect
    .configure({ soft: true, timeout: 5_000 })
    .poll(
      () =>
        target.evaluate((el) => {
          const active = document.activeElement;
          if (active === el) return 'expected element';
          const text = (active?.getAttribute('aria-label') ?? active?.textContent ?? '').trim();
          return !active || active === document.body
            ? 'body'
            : `<${active.tagName.toLowerCase()}> ${text.slice(0, 60)}`;
        }),
      { message: `focus ${when}` },
    )
    .toBe('expected element');
}
