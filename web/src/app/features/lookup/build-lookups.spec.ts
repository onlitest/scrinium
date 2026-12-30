// Spec: docs/specs/fetta-3.md §5.4 (lookups from a pseudonym) and §4.6 (request).
import { type Bytes, formatAiId, generateAiId, generateDataKey } from '../../core/crypto';
import { buildLookups, type LookupInitiative } from './build-lookups';

const enc = new TextEncoder();
const bs = (b: Uint8Array) => new Uint8Array(b) as Uint8Array<ArrayBuffer>;

/** Independent index: HMAC-SHA-256(HKDF(key, "scrinium/ai-id"), raw) in unpadded base64url. */
async function oracleIndex(key: Uint8Array, raw: Uint8Array): Promise<string> {
  const ikm = await crypto.subtle.importKey('raw', bs(key), 'HKDF', false, ['deriveBits']);
  const info = bs(enc.encode('scrinium/ai-id'));
  const derived = await crypto.subtle.deriveBits(
    { name: 'HKDF', hash: 'SHA-256', salt: new Uint8Array(0), info },
    ikm,
    256,
  );
  const hk = await crypto.subtle.importKey(
    'raw',
    derived,
    { name: 'HMAC', hash: 'SHA-256' },
    false,
    ['sign'],
  );
  const mac = new Uint8Array(await crypto.subtle.sign('HMAC', hk, bs(raw)));
  return btoa(String.fromCharCode(...mac))
    .replaceAll('+', '-')
    .replaceAll('/', '_')
    .replaceAll('=', '');
}

const initiative = (id: string, over: Partial<LookupInitiative> = {}): LookupInitiative => ({
  id,
  status: 'active',
  id_format: 'base32',
  id_prefix: '',
  id_suffix: '',
  ...over,
});

describe('buildLookups', () => {
  const raw = generateAiId();
  const keys = new Map<string, Bytes>(
    ['a', 'b', 'c', 'd'].map((id): [string, Bytes] => [id, generateDataKey()]),
  );
  const keyOf = (id: string): Bytes | null => keys.get(id) ?? null;
  const expected = async (id: string, value: Uint8Array = raw) => ({
    initiative_id: id,
    ai_id_index: await oracleIndex(keys.get(id)!, value),
  });

  it('returns the index computed with the initiative key, in unpadded base64url', async () => {
    const result = await buildLookups(formatAiId(raw, 'base32', ''), [initiative('a')], keyOf);
    expect(result).toEqual([await expected('a')]);
    expect(result[0].ai_id_index).toMatch(/^[A-Za-z0-9_-]{43}$/);
  });

  it('returns one entry per initiative, each with its own key, in the given order', async () => {
    const text = formatAiId(raw, 'base32', '');
    const list = ['c', 'a', 'd', 'b'].map((id) => initiative(id));
    const result = await buildLookups(text, list, keyOf);
    expect(result).toEqual([
      await expected('c'),
      await expected('a'),
      await expected('d'),
      await expected('b'),
    ]);
    expect(new Set(result.map((r) => r.ai_id_index)).size).toBe(4);
  });

  it('skips the initiatives that are not active', async () => {
    const list = [
      initiative('a', { status: 'suspended' }),
      initiative('b'),
      initiative('c', { status: 'closed' }),
    ];
    const result = await buildLookups(formatAiId(raw, 'base32', ''), list, keyOf);
    expect(result).toEqual([await expected('b')]);
  });

  it('skips the initiatives whose key is not available', async () => {
    const list = [initiative('no-key'), initiative('b')];
    const result = await buildLookups(formatAiId(raw, 'base32', ''), list, keyOf);
    expect(result).toEqual([await expected('b')]);
  });

  it('reads the text with the format of each initiative', async () => {
    const list = [initiative('a', { id_format: 'hex' }), initiative('b', { id_format: 'base32' })];
    expect(await buildLookups(formatAiId(raw, 'hex', ''), list, keyOf)).toEqual([
      await expected('a'),
    ]);
    expect(await buildLookups(formatAiId(raw, 'base32', ''), list, keyOf)).toEqual([
      await expected('b'),
    ]);
  });

  it('reads syllables next to the other formats', async () => {
    const list = [
      initiative('a', { id_format: 'hex' }),
      initiative('b', { id_format: 'syllables' }),
      initiative('c', { id_format: 'base32' }),
      initiative('d', {
        id_format: 'syllables',
        id_prefix: 'lab-',
        id_suffix: '@scuola.example.org',
      }),
    ];
    const text = formatAiId(raw, 'syllables', '');
    const both = [await expected('b'), await expected('d')];
    expect(await buildLookups(text, list, keyOf)).toEqual(both);
    const typed = ` ${text.toUpperCase().replaceAll('-', ' ')} `;
    expect(await buildLookups(typed, list, keyOf)).toEqual(both);
    const full = formatAiId(raw, 'syllables', 'lab-', '@scuola.example.org');
    expect(await buildLookups(full, list, keyOf)).toEqual([await expected('d')]);

    expect(await buildLookups(formatAiId(raw, 'hex', ''), list, keyOf)).toEqual([
      await expected('a'),
    ]);
    expect(await buildLookups(formatAiId(raw, 'base32', ''), list, keyOf)).toEqual([
      await expected('c'),
    ]);
  });

  it('reads the text with the prefix of each initiative', async () => {
    const list = [
      initiative('a', { id_prefix: 'lab3_' }),
      initiative('b', { id_prefix: 'Ai.Lab-' }),
      initiative('c'),
    ];
    expect(await buildLookups(formatAiId(raw, 'base32', 'lab3_'), list, keyOf)).toEqual([
      await expected('a'),
    ]);
    // Without a prefix the text is valid for all of them.
    expect(await buildLookups(formatAiId(raw, 'base32', ''), list, keyOf)).toEqual([
      await expected('a'),
      await expected('b'),
      await expected('c'),
    ]);
  });

  it('reads the text with the suffix of each initiative', async () => {
    const list = [
      initiative('a', { id_suffix: '@scuola.example.org' }),
      initiative('b', { id_suffix: '@altra.example.org' }),
      initiative('c', { id_prefix: 'lab-', id_suffix: '@scuola.example.org' }),
      initiative('d'),
    ];
    // The prefix is optional: «c» reads it too.
    const text = formatAiId(raw, 'base32', '', '@scuola.example.org');
    expect(await buildLookups(text, list, keyOf)).toEqual([
      await expected('a'),
      await expected('c'),
    ]);
    const both = formatAiId(raw, 'base32', 'lab-', '@scuola.example.org');
    expect(await buildLookups(both, list, keyOf)).toEqual([await expected('c')]);
    // Without a suffix the text is valid for all of them.
    expect(await buildLookups(formatAiId(raw, 'base32', ''), list, keyOf)).toEqual([
      await expected('a'),
      await expected('b'),
      await expected('c'),
      await expected('d'),
    ]);
  });

  it('gives the same index however the pseudonym is typed', async () => {
    const list = [initiative('a', { id_prefix: 'Lab-' })];
    const typed = `  lab-${formatAiId(raw, 'base32', '').toLowerCase().replaceAll('-', ' ')} `;
    expect(await buildLookups(typed, list, keyOf)).toEqual([await expected('a')]);
  });

  it('returns an empty list for a text that is not a pseudonym', async () => {
    const list = [initiative('a'), initiative('b', { id_format: 'hex' })];
    for (const text of ['', '   ', 'mario.rossi', formatAiId(raw, 'base32', '').slice(1)]) {
      expect(await buildLookups(text, list, keyOf)).toEqual([]);
    }
  });

  it('returns an empty list without initiatives', async () => {
    expect(await buildLookups(formatAiId(raw, 'base32', ''), [], keyOf)).toEqual([]);
  });

  it('does not modify the list of initiatives', async () => {
    const list = [initiative('b'), initiative('a', { status: 'suspended' })];
    const before = structuredClone(list);
    await buildLookups(formatAiId(raw, 'base32', ''), list, keyOf);
    expect(list).toEqual(before);
  });
});
