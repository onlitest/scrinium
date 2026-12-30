import { normalizeCheckCode } from '../../core/crypto';

/**
 * The check code as sent to the server: canonical when it has the right
 * length, else as typed, and the server answers `check_code_mismatch`.
 */
export function canonicalCheckCode(typed: string): string {
  try {
    return normalizeCheckCode(typed);
  } catch {
    return typed.trim();
  }
}
