/**
 * Values and client-side rules of the initiative form (spec fetta-2 §4.3).
 * Pure functions; the limits are the same as the API's.
 */
import type { AiIdFormat } from '../../core/crypto';
import { isIsoDate, todayRome } from './initiative-labels';
import { instructionsError } from './print/student-instructions';

/** Values of the form, as typed. */
export interface FormValues {
  name: string;
  ai_system: string;
  ai_partner: string;
  purpose: string;
  cohorts: string;
  description: string;
  student_instructions: string;
  expires_on: string;
  expiry_override_reason: string;
  requires_initial_password: boolean;
  id_format: AiIdFormat;
  id_prefix: string;
  id_suffix: string;
}

export type TextField = Exclude<keyof FormValues, 'requires_initial_password' | 'id_format'>;

/** Field → error message. */
export type FieldErrors = Partial<Record<TextField, string>>;

/** Message of an empty required field. */
export const REQUIRED = 'Compila questo campo.';

/** Text limits of spec fetta-2 §4.3 (Unicode characters, after trim). */
const LIMITS: Record<
  Exclude<TextField, 'expires_on' | 'id_prefix' | 'id_suffix' | 'student_instructions'>,
  [number, number]
> = {
  name: [1, 120],
  ai_system: [1, 120],
  ai_partner: [1, 120],
  purpose: [1, 2000],
  cohorts: [1, 2000],
  description: [0, 4000],
  expiry_override_reason: [1, 500],
};

const PREFIX_RE = /^[A-Za-z0-9_.-]{0,16}$/;
/** One `@` at most, followed by a domain; same rule as the API. */
const SUFFIX_RE = /^[A-Za-z0-9_.-]*(@[A-Za-z0-9.-]+)?$/;
const SUFFIX_MAX = 64;

/** Unicode characters of a text, after trim. */
export function length(text: string): number {
  return [...text.trim()].length;
}

/** Client-side validation; `yearEnd` is the `ends_on` of the initiative's school year. */
export function validate(v: FormValues, yearEnd: string, creating: boolean): FieldErrors {
  const errors: FieldErrors = {};
  for (const [field, [min, max]] of Object.entries(LIMITS) as [
    keyof typeof LIMITS,
    [number, number],
  ][]) {
    if (field === 'expiry_override_reason' && !(v.expires_on > yearEnd)) continue;
    const n = length(v[field]);
    if (n < min) {
      errors[field] =
        field === 'expiry_override_reason'
          ? 'Spiega perché la scadenza supera la fine dell’anno scolastico.'
          : REQUIRED;
    } else if (n > max) {
      errors[field] = `Al massimo ${max} caratteri.`;
    }
  }
  const instructions = instructionsError(v.student_instructions);
  if (instructions) errors.student_instructions = instructions;
  if (!isIsoDate(v.expires_on)) {
    errors.expires_on = 'Scegli una data valida.';
  } else if (v.expires_on < todayRome()) {
    errors.expires_on = 'La scadenza non può essere nel passato.';
  }
  if (creating && !PREFIX_RE.test(v.id_prefix.trim())) {
    errors.id_prefix = 'Solo lettere, cifre e i simboli _ . -, al massimo 16 caratteri.';
  }
  const suffix = v.id_suffix.trim();
  if (creating && (suffix.length > SUFFIX_MAX || !SUFFIX_RE.test(suffix))) {
    errors.id_suffix = `Solo lettere, cifre e i simboli _ . -, con al massimo una @ seguita dal dominio; al massimo ${SUFFIX_MAX} caratteri.`;
  }
  return errors;
}
