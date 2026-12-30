/** Records encrypted at the same time: keeps the page responsive with thousands of them. */
const BATCH_SIZE = 50;

/** `Promise.all` over `items`, a batch at a time; stops at the first failure. */
export async function mapInBatches<T, R>(items: T[], map: (item: T) => Promise<R>): Promise<R[]> {
  const results: R[] = [];
  for (let i = 0; i < items.length; i += BATCH_SIZE) {
    results.push(...(await Promise.all(items.slice(i, i + BATCH_SIZE).map(map))));
  }
  return results;
}
