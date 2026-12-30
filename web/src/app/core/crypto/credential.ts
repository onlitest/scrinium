/** New credentials of an AI initiative (spec fetta-2 §5). */
import { aiIdIndex, generateAiId } from './ai-id';
import { Bytes, utf8 } from './encoding';
import { seal } from './envelope';
import { generateInitialPassword } from './initial-password';

/** A pseudonym and, if used, its initial password, sealed with the initiative key. */
export interface SealedCredential {
  aiIdEnc: Bytes;
  aiIdIndex: Bytes;
  initialPasswordEnc: Bytes | null;
}

/** Draws a new pseudonym (and a new initial password) and seals it with `key`. */
export async function newCredential(key: Bytes, withPassword: boolean): Promise<SealedCredential> {
  const aiId = generateAiId();
  const password = withPassword ? utf8(generateInitialPassword()) : null;
  try {
    return {
      aiIdEnc: await seal(key, aiId),
      aiIdIndex: await aiIdIndex(key, aiId),
      initialPasswordEnc: password && (await seal(key, password)),
    };
  } finally {
    aiId.fill(0);
    password?.fill(0);
  }
}
