/** Shown wherever the server answers `423 account_locked` (spec fetta-3 §6 «Login»). */
export const ACCOUNT_LOCKED_MESSAGE =
  'Account bloccato per troppi tentativi. Riprova tra 30 minuti.';

/** Where the 6-digit code comes from: hint under the field. */
export const TOTP_HINT = "Lo trovi nell'app di autenticazione del telefono.";

/**
 * Appended to every error that a wrong 6-digit code can cause. The server
 * accepts a code only once and never says which credential was wrong, so the
 * advice is always shown.
 */
export const TOTP_REUSED_ADVICE =
  'Se hai già usato questo codice, aspetta 30 secondi e inserisci quello nuovo.';

/** Wrong credentials, at the login and in «Conferma la tua identità». */
export const INVALID_CREDENTIALS_MESSAGE = `Credenziali non valide. ${TOTP_REUSED_ADVICE}`;
