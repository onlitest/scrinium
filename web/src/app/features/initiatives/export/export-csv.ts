/**
 * CSV of the accounts to create on the AI platform (spec fetta-2 §5.6).
 * Pure functions: the CSV only ever contains pseudonyms and, if the
 * initiative uses them, initial passwords; never names, classes, emails or
 * register codes.
 */
import {
  type AiIdFormat,
  aiIdPattern,
  INITIAL_PASSWORD_LENGTH,
  PASSWORD_ALPHABET,
} from '../../../core/crypto';

/** Shape of the CSV of an initiative. */
export interface ExportOptions {
  format: AiIdFormat;
  prefix: string;
  suffix: string;
  withPassword: boolean;
}

/** Result of {@link checkExportCsv}. */
export interface ExportCheck {
  ok: boolean;
  /** One line per problem found (English, for diagnostics only). */
  problems: string[];
}

export const CRLF = '\r\n';
/** An initial password. */
export const PASSWORD_RE = new RegExp(`^[${PASSWORD_ALPHABET}]{${INITIAL_PASSWORD_LENGTH}}$`);

function header(o: ExportOptions): string {
  return o.withPassword ? 'NOME_UTENTE_IA,PASSWORD_INIZIALE' : 'NOME_UTENTE_IA';
}

/**
 * Builds the CSV: header `NOME_UTENTE_IA` (or
 * `NOME_UTENTE_IA,PASSWORD_INIZIALE`), one line per row in the given order,
 * CRLF line ends including the last line. Values
 * never contain `,`, `"` or newlines, so nothing is quoted.
 */
export function buildExportCsv(
  rows: { aiId: string; password?: string }[],
  o: ExportOptions,
): string {
  const lines = [header(o)];
  for (const row of rows)
    lines.push(o.withPassword ? `${row.aiId},${row.password ?? ''}` : row.aiId);
  return lines.join(CRLF) + CRLF;
}

/** The lines of a CSV without the final one; wrong line ends go to `problems`. */
export function csvLines(csv: string, problems: string[]): string[] {
  if (!csv.endsWith(CRLF)) problems.push('missing final CRLF');
  const body = csv.endsWith(CRLF) ? csv.slice(0, -CRLF.length) : csv;
  if (/\r(?!\n)|(?<!\r)\n/.test(body)) problems.push('line ends other than CRLF');
  return body.split(CRLF);
}

/**
 * Checks a CSV before it is saved: exact header, exact number of fields,
 * every username a pseudonym of `(format, prefix, suffix)`, every password (if
 * expected) 12 symbols of the password alphabet, no empty line except the
 * final one.
 */
export function checkExportCsv(csv: string, o: ExportOptions): ExportCheck {
  const problems: string[] = [];
  const lines = csvLines(csv, problems);
  if (lines[0] !== header(o)) problems.push('unexpected header');
  const pseudonym = aiIdPattern(o.format, o.prefix, o.suffix);
  const fields = o.withPassword ? 2 : 1;
  lines.slice(1).forEach((line, i) => {
    const n = i + 2;
    if (line === '') {
      problems.push(`line ${n}: empty`);
      return;
    }
    const values = line.split(',');
    if (values.length !== fields) {
      problems.push(`line ${n}: ${values.length} fields instead of ${fields}`);
      return;
    }
    if (!pseudonym.test(values[0])) problems.push(`line ${n}: unexpected username`);
    if (o.withPassword && !PASSWORD_RE.test(values[1]))
      problems.push(`line ${n}: unexpected password`);
  });
  return { ok: problems.length === 0, problems };
}

/**
 * `<kind>-<slug>-<today>.csv`: the slug keeps the lowercase ASCII letters and
 * digits of the name (accents removed), turns every other run into `-`, is
 * trimmed of dashes and cut to 40 characters; `iniziativa` if empty.
 */
export function exportFilename(
  initiativeName: string,
  today: string,
  kind: 'utenze' | 'sospensione' = 'utenze',
): string {
  const slug =
    initiativeName
      .normalize('NFD')
      .replace(/\p{M}/gu, '')
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-+|-+$/g, '')
      .slice(0, 40)
      .replace(/-+$/, '') || 'iniziativa';
  return `${kind}-${slug}-${today}.csv`;
}
