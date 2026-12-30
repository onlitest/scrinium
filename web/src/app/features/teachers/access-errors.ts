import { apiErrorCode } from '../../core/api';
import { ACCOUNT_LOCKED_MESSAGE } from '../../core/session/messages';
import { StepUpCancelled } from '../../core/session/step-up.service';

const ERRORS: Record<string, string> = {
  account_locked: ACCOUNT_LOCKED_MESSAGE,
  already_revoked: 'L’account è già stato revocato: ricarica la pagina.',
  cannot_revoke_self: 'Non puoi revocare il tuo account.',
  initiative_not_active: "L'iniziativa non è attiva.",
  invalid_request: 'Alcuni dati non sono validi.',
  last_key_holder:
    "È l'unico dirigente ad avere una delle chiavi. Prima consegna le chiavi a un altro dirigente.",
  not_found: 'L’elemento non esiste più: ricarica la pagina.',
  not_a_teacher: 'Un dirigente recupera l’accesso con il foglio di recupero.',
  public_key_mismatch:
    'La chiave dell’utente è cambiata: ricarica la pagina e ripeti il confronto.',
  stale_snapshot: 'Le abilitazioni sono cambiate nel frattempo: riprova.',
  user_not_active: 'L’account non è attivo o non ha ancora le chiavi: ricarica la pagina.',
  user_not_invited: 'L’account è già stato attivato: ricarica la pagina.',
  year_not_open: 'L’anno scolastico non è aperto.',
};

/**
 * Italian message for a failed operation on accounts, keys or grants, or null
 * when the user cancelled the step-up (no message is shown then).
 */
export function accessError(error: unknown): string | null {
  if (error instanceof StepUpCancelled) return null;
  const code = apiErrorCode(error);
  if (code && ERRORS[code]) return ERRORS[code];
  if (error instanceof Error && /^No .*key available|^Keyring is locked/.test(error.message)) {
    return 'Le chiavi necessarie non sono disponibili: esci e accedi di nuovo.';
  }
  return 'Operazione non riuscita: riprova tra poco.';
}
