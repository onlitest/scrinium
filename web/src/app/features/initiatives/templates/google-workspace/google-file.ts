/**
 * CSV files of the Google admin console (docs/specs/modelli-iniziativa.md
 * §6). Pure functions: a file only ever holds pseudonyms, initial passwords
 * and texts equal for the whole initiative.
 */
import { aiIdPattern } from '../../../../core/crypto';
import { CRLF, csvLines, type ExportCheck, PASSWORD_RE } from '../../export/export-csv';
import type { AccountRow, AccountsFileKind, AccountsFileOptions } from '../initiative-template';
import {
  accountLabelError,
  orgUnitError,
  readGoogleParams,
  recoveryEmailError,
} from './google-params';

const BOM = '\uFEFF';

/** The columns of the template downloaded from the console, in its order. */
const COLUMNS = [
  'First Name [Required]',
  'Last Name [Required]',
  'Email Address [Required]',
  'Password [Required]',
  'Password Hash Function [UPLOAD ONLY]',
  'Org Unit Path [Required]',
  'New Primary Email [UPLOAD ONLY]',
  'Recovery Email',
  'Home Secondary Email',
  'Work Secondary Email',
  'Recovery Phone [MUST BE IN THE E.164 FORMAT]',
  'Work Phone',
  'Home Phone',
  'Mobile Phone',
  'Work Address',
  'Home Address',
  'Employee ID',
  'Employee Type',
  'Employee Title',
  'Manager Email',
  'Department',
  'Cost Center',
  'Building ID',
  'Floor Name',
  'Floor Section',
  'Change Password at Next Sign-In',
  'New Status [UPLOAD ONLY]',
  'New Licenses [UPLOAD ONLY]',
  'Advanced Protection Program enrollment',
] as const;

type Column = (typeof COLUMNS)[number];

export const GOOGLE_HEADER = COLUMNS.join(',');

/** Google keeps the current password of an account that exists. */
const KEEP_PASSWORD = '****';

/** First group of a pseudonym, without the prefix: the first name of the account. */
export function firstGroup(aiId: string, prefix: string): string {
  return aiId.slice(prefix.length).split('-')[0];
}

/** The only line a file can have for an account. */
function line(row: AccountRow, kind: AccountsFileKind, o: AccountsFileOptions): string {
  const params = readGoogleParams(o.params);
  const values: Partial<Record<Column, string>> = {
    'First Name [Required]': firstGroup(row.aiId, o.prefix),
    'Last Name [Required]': params.account_label,
    'Email Address [Required]': row.aiId,
    'Org Unit Path [Required]': params.org_unit,
    ...(kind === 'accounts'
      ? {
          'Password [Required]': row.password ?? '',
          'Recovery Email': params.recovery_email,
          'Change Password at Next Sign-In': 'TRUE',
        }
      : { 'Password [Required]': KEEP_PASSWORD, 'New Status [UPLOAD ONLY]': 'Suspended' }),
  };
  return COLUMNS.map((c) => values[c] ?? '').join(',');
}

const isAscii = (text: string) => !/[^\u0000-\u007f]/.test(text);

/** Builds a file: header, one line per account, CRLF; a BOM only if needed. */
export function buildGoogleFile(
  rows: AccountRow[],
  kind: AccountsFileKind,
  o: AccountsFileOptions,
): string {
  const text = [GOOGLE_HEADER, ...rows.map((r) => line(r, kind, o))].join(CRLF) + CRLF;
  return isAscii(text) ? text : BOM + text;
}

/**
 * Checks a file before it is saved (§6.3): the shared values follow the rules,
 * every address is a pseudonym of the initiative, every password is valid, and
 * each line is exactly the one expected for its address and password.
 */
export function checkGoogleFile(
  csv: string,
  kind: AccountsFileKind,
  o: AccountsFileOptions,
): ExportCheck {
  const params = readGoogleParams(o.params);
  const problems: string[] = [];
  if (
    orgUnitError(params.org_unit) ||
    accountLabelError(params.account_label) ||
    recoveryEmailError(params.recovery_email, o)
  ) {
    problems.push('invalid parameters');
  }
  const text = csv.startsWith(BOM) ? csv.slice(BOM.length) : csv;
  if (csv.startsWith(BOM) === isAscii(text)) problems.push('missing or unneeded BOM');
  const lines = csvLines(text, problems);
  if (lines[0] !== GOOGLE_HEADER) problems.push('unexpected header');
  const pseudonym = aiIdPattern(o.format, o.prefix, o.suffix);
  lines.slice(1).forEach((actual, i) => {
    const values = actual.split(',');
    const aiId = values[COLUMNS.indexOf('Email Address [Required]')] ?? '';
    const password = values[COLUMNS.indexOf('Password [Required]')] ?? '';
    const at = `line ${i + 2}`;
    if (values.length !== COLUMNS.length) problems.push(`${at}: ${values.length} fields`);
    if (!pseudonym.test(aiId)) problems.push(`${at}: unexpected user name`);
    if (kind === 'accounts' && !PASSWORD_RE.test(password))
      problems.push(`${at}: unexpected password`);
    if (actual !== line({ aiId, password }, kind, o)) problems.push(`${at}: unexpected values`);
  });
  return { ok: problems.length === 0, problems };
}
