import type { Grant, GrantState } from '../../../core/api';
import { isIsoDate } from '../initiative-labels';

/** «Attiva», «Non ancora iniziata», «Terminata». */
const GRANT_STATE_LABELS: Record<GrantState, string> = {
  active: 'Attiva',
  scheduled: 'Non ancora iniziata',
  ended: 'Terminata',
};

/** «Stato» of a grant: the dates of a principal's one do not count (spec fetta-3 §4.4). */
export function grantStateLabel(grant: Pick<Grant, 'role' | 'state' | 'key_missing'>): string {
  if (grant.key_missing) return 'Chiave da riconsegnare';
  return GRANT_STATE_LABELS[grant.role === 'principal' ? 'active' : grant.state];
}

/** First and last day of a grant, as ISO dates. */
export interface GrantPeriod {
  startsOn: string;
  endsOn: string;
}

/** Error text per field; an absent field is valid. */
export type GrantPeriodErrors = Partial<Record<keyof GrantPeriod, string>>;

/**
 * Checks a period like the server does (spec fetta-3 §4.4): real dates, in
 * order, not past, within the initiative. A past start is allowed only if it
 * is the one already recorded.
 *
 * @param limits.storedStart start of the grant being changed, if any.
 */
export function validateGrantPeriod(
  { startsOn, endsOn }: GrantPeriod,
  limits: { today: string; expiresOn: string; storedStart?: string },
): GrantPeriodErrors {
  const errors: GrantPeriodErrors = {};
  // ISO dates compare correctly as text.
  if (!isIsoDate(startsOn)) errors.startsOn = 'Scrivi una data valida.';
  else if (startsOn < limits.today && startsOn !== limits.storedStart) {
    errors.startsOn = 'La data non può essere passata.';
  }
  if (!isIsoDate(endsOn)) errors.endsOn = 'Scrivi una data valida.';
  else if (endsOn > limits.expiresOn) {
    errors.endsOn = "La data non può superare la scadenza dell'iniziativa.";
  } else if (endsOn < limits.today) errors.endsOn = 'La data non può essere passata.';
  else if (!errors.startsOn && endsOn < startsOn) {
    errors.endsOn = 'La data non può precedere quella di inizio.';
  }
  return errors;
}
