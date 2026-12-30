/**
 * Blind index for student deduplication (spec fetta-1 §5).
 */
import { Bytes, utf8 } from './encoding';
import { hkdf, hmacSha256 } from './primitives';

/**
 * Canonical form of a lookup value: NFC, trimmed, lowercase, inner
 * whitespace runs collapsed to a single space.
 */
export function normalizeLookupValue(value: string): string {
  return value.normalize('NFC').trim().toLowerCase().replace(/\s+/g, ' ');
}

/**
 * Computes the blind index of a value (e.g. `"ext:R0001"`):
 * `HMAC-SHA-256(HKDF-SHA-256(registryKey, salt = empty, info "scrinium/lookup", 32), normalize(value))`.
 * Deterministic for a given registry key; 32 bytes.
 */
export async function lookupHmac(registryKey: Bytes, value: string): Promise<Bytes> {
  const hmacKey = await hkdf(registryKey, 'scrinium/lookup');
  try {
    return await hmacSha256(hmacKey, utf8(normalizeLookupValue(value)));
  } finally {
    hmacKey.fill(0);
  }
}
