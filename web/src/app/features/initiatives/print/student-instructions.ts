/**
 * Instructions for the student printed on the delivery slips (spec fetta-2
 * §5.7): one point per line, per initiative. An empty stored text means the
 * default points. Pure functions; the limits are the same as the API's.
 */

const WITH_PASSWORD: readonly string[] = [
  'Accedi con le credenziali di questo tagliando.',
  'Non condividere la password e cambiala al primo accesso.',
  'Se qualcosa non funziona, avvisa il docente.',
];
const WITHOUT_PASSWORD: readonly string[] = [
  'Accedi con il nome utente di questo tagliando.',
  'Se qualcosa non funziona, avvisa il docente.',
];

/**
 * The points printed when the initiative has no text of its own.
 *
 * @param withPassword - Whether its slips have an initial password.
 */
export function defaultInstructions(withPassword: boolean): readonly string[] {
  return withPassword ? WITH_PASSWORD : WITHOUT_PASSWORD;
}

export const MAX_INSTRUCTION_LINES = 4;
/** Unicode characters per line. */
export const MAX_INSTRUCTION_LENGTH = 60;

/** The points of a text: trimmed lines, without the empty ones. */
export function instructionLines(text: string): string[] {
  return text
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line !== '');
}

/** What the slip shows for a stored text. */
export function printedInstructions(stored: string, withPassword: boolean): readonly string[] {
  const lines = instructionLines(stored);
  return lines.length > 0 ? lines : defaultInstructions(withPassword);
}

/** The normalized text to save; empty when it is the default one. */
export function instructionsToStore(text: string, withPassword: boolean): string {
  const stored = instructionLines(text).join('\n');
  return stored === defaultInstructions(withPassword).join('\n') ? '' : stored;
}

/** The message for a text beyond the limits, or null. */
export function instructionsError(text: string): string | null {
  const lines = instructionLines(text);
  if (lines.length > MAX_INSTRUCTION_LINES) return `Al massimo ${MAX_INSTRUCTION_LINES} righe.`;
  const long = lines.findIndex((line) => [...line].length > MAX_INSTRUCTION_LENGTH);
  return long < 0 ? null : `Riga ${long + 1}: al massimo ${MAX_INSTRUCTION_LENGTH} caratteri.`;
}
