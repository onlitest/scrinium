import { expect, test, type ConsoleMessage } from '@playwright/test';

/**
 * Build constraint — docs/specs/fetta-1.md §6 «Vincolo di build».
 * The built SPA runs under the server CSP (`script-src 'self'`): index.html has
 * no inline scripts nor `on*` attributes, and the global stylesheet is loaded
 * with a normal `<link rel="stylesheet">` that actually applies.
 * Read-only: it only loads pages, so it can run before 01-first-run.
 */

test('served index.html has no inline scripts or on* attributes', async ({ request }) => {
  const res = await request.get('/');
  expect(res.status()).toBe(200);
  const html = await res.text();

  const scriptTags = html.match(/<script\b[^>]*>/gi) ?? [];
  const inline = scriptTags.filter((tag) => !/\ssrc\s*=/i.test(tag));
  expect(inline, 'inline <script> elements in index.html').toEqual([]);

  const tags = html.match(/<[a-z][^>]*>/gi) ?? [];
  const withHandlers = tags.filter((tag) => /\son[a-z]+\s*=/i.test(tag));
  expect(withHandlers, 'elements with on* attributes in index.html').toEqual([]);

  expect(html).toMatch(/<link\b[^>]*rel=["']?stylesheet/i);
});

test('the app loads without CSP violations and the stylesheet applies', async ({ page }) => {
  const violations: string[] = [];
  const onConsole = (msg: ConsoleMessage) => {
    if (msg.type() === 'error' && /content security policy/i.test(msg.text())) violations.push(msg.text());
  };
  page.on('console', onConsole);
  page.on('pageerror', (err) => {
    if (/content security policy/i.test(err.message)) violations.push(err.message);
  });

  await page.goto('/');
  // The SPA has bootstrapped (it routes away from "/" or renders a heading).
  await expect(page.getByRole('heading', { level: 1 }).first()).toBeVisible();
  await page.waitForLoadState('load');

  const sheets = await page.evaluate(() =>
    Array.from(document.querySelectorAll<HTMLLinkElement>('link[rel~="stylesheet"]')).map((l) => {
      let rules = -1;
      try {
        rules = l.sheet ? l.sheet.cssRules.length : -1;
      } catch {
        rules = -2; // cross-origin: not expected for the app's own stylesheet
      }
      return { href: l.href, media: l.getAttribute('media'), loaded: !!l.sheet, rules };
    }),
  );
  const applied = sheets.filter((s) => s.loaded && s.rules > 0 && (s.media === null || s.media === '' || s.media === 'all'));
  expect(applied, `no applied global stylesheet among ${JSON.stringify(sheets)}`).not.toHaveLength(0);

  // Without the app's styles the body uses the browser default font (serif, e.g. "Times New Roman").
  const fontFamily = await page.evaluate(() => getComputedStyle(document.body).fontFamily);
  expect(fontFamily.toLowerCase()).not.toMatch(/^\s*("?times new roman"?|times|serif)\s*$/);

  page.off('console', onConsole);
  expect(violations, 'CSP violations reported in the console').toEqual([]);
});
