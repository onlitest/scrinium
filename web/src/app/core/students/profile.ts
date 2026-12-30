/**
 * Student profile: the plaintext that is sealed with the registry key and
 * stored by the server as an opaque envelope (spec fetta-1 §3.6, §5).
 */

/**
 * Personal data of a student. Every field is optional, but at least one must
 * be non-empty (see {@link validateProfile}). Field names are snake_case
 * because the object is serialized as JSON inside the envelope.
 */
export interface StudentProfile {
  first_name?: string;
  last_name?: string;
  email?: string;
  /** Code of the student in the school register ("Codice registro"). */
  external_id?: string;
}

/** Validation failure of a single field, or of the whole profile (`'_'`). */
export type ProfileError = 'empty' | 'invalid_email';

/** Result of {@link validateProfile}; `errors` is empty when `ok` is true. */
export interface ProfileValidation {
  ok: boolean;
  errors: Partial<Record<keyof StudentProfile | '_', ProfileError>>;
}

const PROFILE_FIELDS: readonly (keyof StudentProfile)[] = [
  'first_name',
  'last_name',
  'email',
  'external_id',
];

/** The trimmed value of a field, or `''` when absent. */
function field(p: StudentProfile, key: keyof StudentProfile): string {
  return (p[key] ?? '').trim();
}

/**
 * Minimal email check: exactly one `@`, text on both sides, and a dot in the
 * domain part.
 */
function isPlausibleEmail(email: string): boolean {
  const parts = email.split('@');
  if (parts.length !== 2) return false;
  const [local, domain] = parts;
  return local.length > 0 && domain.length > 0 && domain.includes('.');
}

/**
 * Validates a profile:
 * - at least one of the four fields must be non-empty after trimming,
 *   otherwise `errors._ = 'empty'`;
 * - a non-empty email must look like an email, otherwise
 *   `errors.email = 'invalid_email'`.
 */
export function validateProfile(p: StudentProfile): ProfileValidation {
  const errors: ProfileValidation['errors'] = {};
  if (PROFILE_FIELDS.every((key) => field(p, key) === '')) {
    errors._ = 'empty';
  }
  const email = field(p, 'email');
  if (email !== '' && !isPlausibleEmail(email)) {
    errors.email = 'invalid_email';
  }
  return { ok: Object.keys(errors).length === 0, errors };
}

/**
 * The value whose blind index ({@link lookupHmac}) identifies the student for
 * deduplication: `'ext:' + external_id` if present, else `'email:' + email`,
 * else `null` (the student cannot be deduplicated).
 */
export function lookupValue(p: StudentProfile): string | null {
  const externalId = field(p, 'external_id');
  if (externalId !== '') return `ext:${externalId}`;
  const email = field(p, 'email');
  if (email !== '') return `email:${email}`;
  return null;
}

/**
 * Name shown in lists: "Cognome Nome" (last name first), falling back to the
 * email and then to the register code. Empty string if the profile is empty.
 */
export function displayName(p: StudentProfile): string {
  const name = [field(p, 'last_name'), field(p, 'first_name')].filter((s) => s !== '').join(' ');
  return name || field(p, 'email') || field(p, 'external_id');
}
