/**
 * Encryption of the validated import rows (spec fetta-1 §8, §5).
 */
import type { ImportRow } from '../../../core/api/students.api';
import { Bytes, lookupHmac, sealJson, toBase64Url } from '../../../core/crypto';
import { lookupValue } from '../../../core/students/profile';
import type { ImportPreview, ParsedStudent } from './parse-import';

/** Seals one student: profile envelope, blind index and class attributes. */
async function buildRow(student: ParsedStudent, registryKey: Bytes): Promise<ImportRow> {
  const lookup = lookupValue(student.profile);
  const c = student.class;
  return {
    encrypted_profile: toBase64Url(await sealJson(registryKey, student.profile)),
    lookup_hmac: lookup === null ? null : toBase64Url(await lookupHmac(registryKey, lookup)),
    class: c === null ? null : { grade: c.grade, section: c.section, track: c.track },
  };
}

/**
 * Turns the valid students of a preview into the rows of
 * `POST /api/v1/students/import`. Each profile is sealed with the registry
 * key; the lookup HMAC is computed from the register code or the email. Class
 * identifiers, extra columns and invalid rows never appear in the result.
 *
 * @param preview the result of `parseImport`; nothing is built when it has file errors.
 * @param registryKey the school's registry key (32 bytes).
 * @returns one row per valid student, in file order.
 */
export async function buildImportRows(
  preview: ImportPreview,
  registryKey: Bytes,
): Promise<ImportRow[]> {
  if (preview.fileErrors.length > 0) return [];
  return Promise.all(preview.students.map((s) => buildRow(s, registryKey)));
}
