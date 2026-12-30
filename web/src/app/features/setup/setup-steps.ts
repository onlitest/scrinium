import { SetupStatus } from '../../core/api';

/**
 * Steps of the first-run wizard (spec §6 «Primo avvio»). `login` is the
 * pause between activation and step 5, `interrupted` covers a school created
 * whose principal never completed the activation.
 */
export type SetupStep =
  'notice' | 'school' | 'account' | 'totp' | 'login' | 'recovery' | 'done' | 'interrupted';

/** Number shown as «Passo N di 6» for each step. */
export const STEP_NUMBER: Record<SetupStep, number> = {
  notice: 1,
  school: 2,
  account: 3,
  totp: 4,
  login: 4,
  interrupted: 4,
  recovery: 5,
  done: 6,
};

/** Total number of steps shown to the user. */
export const STEP_COUNT = 6;

/**
 * The step to show when the wizard is opened, from the server status, the
 * session and the keyring.
 */
export function initialStep(
  status: SetupStatus,
  hasSession: boolean,
  unlocked: boolean,
): SetupStep {
  if (!status.configured) return 'notice';
  if (!status.principal_active) return 'interrupted';
  if (status.school_year_exists) return 'done';
  if (!hasSession || !unlocked) return 'login';
  return 'recovery';
}

/** Trims and uppercases a ministry school code. */
export function normalizeSchoolCode(code: string): string {
  return code.trim().toUpperCase();
}

/** Ministry school code («codice meccanografico»): 4 letters and 6 letters or digits. */
export function isValidSchoolCode(code: string): boolean {
  return /^[A-Z]{4}[A-Z0-9]{6}$/.test(normalizeSchoolCode(code));
}

/** Trims and lowercases a username. */
export function normalizeUsername(username: string): string {
  return username.trim().toLowerCase();
}

/** Username rule of the API: 3–32 characters, lowercase letters, digits, `.`, `_`, `-`. */
export function isValidUsername(username: string): boolean {
  return /^[a-z0-9][a-z0-9._-]{2,31}$/.test(normalizeUsername(username));
}
