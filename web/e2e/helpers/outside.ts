import type { BrowserContext } from '@playwright/test';

/** Records in `outside` every request that leaves the origin and stops it. */
export async function watchOutside(
  context: BrowserContext,
  baseURL: string,
  outside: string[],
): Promise<void> {
  const { origin } = new URL(baseURL);
  const leaves = (url: URL) => /^(https?|wss?):$/.test(url.protocol) && url.origin !== origin;
  context.on('request', (req) => {
    if (leaves(new URL(req.url()))) outside.push(`${req.method()} ${req.url()}`);
  });
  await context.route(leaves, (route) => route.abort());
}
