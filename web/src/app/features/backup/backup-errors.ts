import { apiErrorCode } from '../../core/api';
import { CryptoError } from '../../core/crypto';
import { accessError } from '../teachers/access-errors';

/** Shown whenever the folder cannot be reached (spec fetta-4 §8.1). */
export const FOLDER_UNAVAILABLE =
  'La cartella non è raggiungibile. Collega la chiavetta o controlla la rete.';

const ERRORS: Record<string, string> = {
  backup_failed: 'Il backup non è riuscito. Controlla lo spazio disponibile e riprova.',
  backup_folder_managed: 'La cartella è impostata da chi gestisce il server.',
  backup_folder_missing: 'Scegli prima una cartella per i backup.',
  backup_folder_unavailable: FOLDER_UNAVAILABLE,
  backup_missing: 'Nella cartella non c’è un backup valido: fanne uno e riprova.',
  key_not_held: 'Non hai questa chiave: chiedi a un altro dirigente di consegnartela.',
  no_open_year: 'Apri un anno scolastico prima di fare un backup.',
  stale_snapshot: 'I dati sono cambiati nel frattempo. Riprova.',
};

/**
 * Italian message for a failed operation of `/backup`, or null when the user
 * cancelled the step-up (no message is shown then).
 */
export function backupError(error: unknown): string | null {
  if (error instanceof CryptoError) {
    return 'Uno dei dati non si apre con la tua chiave: non è stato cambiato nulla.';
  }
  return ERRORS[apiErrorCode(error) ?? ''] ?? accessError(error);
}
