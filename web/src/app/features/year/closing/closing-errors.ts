import { HttpErrorResponse } from '@angular/common/http';
import { apiErrorCode } from '../../../core/api';
import { CryptoError } from '../../../core/crypto';
import { accessError } from '../../teachers/access-errors';

const ERRORS: Record<string, string> = {
  ai_id_collision: 'Non è stato possibile creare pseudonimi univoci: riprova.',
  // The decisions no longer match the initiatives.
  invalid_request: 'I dati sono cambiati nel frattempo. Riprova.',
  key_not_held:
    "Ti manca la chiave del nuovo anno o di un'iniziativa da prorogare: chiedi a un altro dirigente di consegnartela.",
  stale_snapshot: 'I dati sono cambiati nel frattempo. Riprova.',
  year_not_open: 'Questo anno scolastico non è più aperto.',
};

/** True if the preview has to be read again before another attempt. */
export function isStale(error: unknown): boolean {
  return ['stale_snapshot', 'invalid_request'].includes(apiErrorCode(error) ?? '');
}

/** Italian message for a failed closing, or null when the user cancelled the step-up. */
export function closingError(error: unknown): string | null {
  if (error instanceof CryptoError) {
    return "Uno dei dati non si apre con la tua chiave: l'anno non è stato chiuso.";
  }
  const code = apiErrorCode(error);
  if (error instanceof HttpErrorResponse && code === null) {
    return (
      'Il server non ha risposto: controlla nella pagina «Anno scolastico» se l’anno è stato ' +
      'chiuso, prima di riprovare.'
    );
  }
  return ERRORS[code ?? ''] ?? accessError(error);
}
