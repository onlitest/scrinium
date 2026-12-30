import { MIN_PASSWORD_LENGTH, MissingCharacter, missingCharacters } from '../../core/crypto';

/** What a new password needs, under its field (spec fetta-1 «Regole della password»). */
export const PASSWORD_RULES = `Almeno ${MIN_PASSWORD_LENGTH} caratteri, con maiuscole, minuscole e numeri`;

const NAMES: Record<MissingCharacter, string> = {
  uppercase: 'una maiuscola',
  lowercase: 'una minuscola',
  digit: 'un numero',
};

/** «manca una maiuscola e un numero»; empty when nothing is missing. */
export function missingText(password: string): string {
  const names = missingCharacters(password).map((kind) => NAMES[kind]);
  const last = names.pop();
  if (!last) return '';
  return `manca ${names.length ? `${names.join(', ')} e ` : ''}${last}`;
}
