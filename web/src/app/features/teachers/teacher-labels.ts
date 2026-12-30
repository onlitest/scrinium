/** Italian labels and derived states of the «Utenti» page (spec fetta-3 §6). */
import type { User, UserStatus } from '../../core/api';

const USER_STATUS_LABELS: Record<UserStatus, string> = {
  invited: 'Invitato',
  active: 'Attivo',
  locked: 'Bloccato',
  revoked: 'Revocato',
};

/** «Stato» of a user: an invited account with a username is being reactivated (US-38). */
export function userStatusLabel(user: User): string {
  return user.status === 'invited' && user.username !== null
    ? 'In riattivazione'
    : USER_STATUS_LABELS[user.status];
}

/** Whether a user can read the data of a school year. */
export type AccessState = 'delivered' | 'to_deliver' | 'none';

export const ACCESS_LABELS: Record<AccessState, string> = {
  delivered: 'Consegnato',
  to_deliver: 'Da consegnare',
  none: '—',
};

/** True if the user holds the registry key and the key of the year. */
export function hasKeysFor(user: User, schoolYearId: string | undefined): boolean {
  return user.has_registry_key && !!schoolYearId && user.school_year_ids.includes(schoolYearId);
}

/** «Accesso ai dati» for the year; `none` for invited and revoked users. */
export function accessState(user: User, schoolYearId: string | undefined): AccessState {
  if (user.status === 'invited' || user.status === 'revoked') return 'none';
  return hasKeysFor(user, schoolYearId) ? 'delivered' : 'to_deliver';
}

/** «Cognome Nome». */
export function fullName(person: { first_name: string; last_name: string }): string {
  return `${person.last_name} ${person.first_name}`;
}

/** An activation code in groups of 4 characters, easier to read and copy. */
export function activationCodeGroups(code: string): string {
  return (code.replace(/[\s-]/g, '').match(/.{1,4}/g) ?? []).join('-');
}
