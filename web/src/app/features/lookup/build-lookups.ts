import { type AiIdFormat, aiIdIndex, type Bytes, parseAiId, toBase64Url } from '../../core/crypto';

/** What {@link buildLookups} needs to know about an initiative. */
export interface LookupInitiative {
  id: string;
  status: string;
  id_format: AiIdFormat;
  id_prefix: string;
  id_suffix: string;
}

/**
 * Turns a typed pseudonym into the blind indexes to look up (spec fetta-3
 * §5.4): one entry per active initiative whose key is available and for which
 * the text is a valid pseudonym, in the given order. The pseudonym itself
 * never leaves the browser.
 *
 * @returns an empty list if the text is not a pseudonym of any of them: no
 *   request must be made then.
 */
export async function buildLookups(
  text: string,
  initiatives: LookupInitiative[],
  keyOf: (initiativeId: string) => Bytes | null,
): Promise<{ initiative_id: string; ai_id_index: string }[]> {
  const lookups: { initiative_id: string; ai_id_index: string }[] = [];
  for (const initiative of initiatives) {
    if (initiative.status !== 'active') continue;
    const key = keyOf(initiative.id);
    const raw =
      key && parseAiId(text, initiative.id_format, initiative.id_prefix, initiative.id_suffix);
    if (!raw) continue;
    try {
      lookups.push({
        initiative_id: initiative.id,
        ai_id_index: toBase64Url(await aiIdIndex(key, raw)),
      });
    } finally {
      raw.fill(0);
    }
  }
  return lookups;
}
