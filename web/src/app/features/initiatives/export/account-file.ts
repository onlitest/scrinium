/**
 * The file of an export: the generic CSV (spec fetta-2 §5.6) or the one of the
 * initiative's template (docs/specs/modelli-iniziativa.md §6).
 */
import type { ExportScope, Initiative } from '../../../core/api';
import type { AccountRow, AccountsFileOptions } from '../templates/initiative-template';
import { findTemplate } from '../templates/registry';
import { buildExportCsv, checkExportCsv, exportFilename } from './export-csv';

/** True for the scopes of the accounts to suspend on the platform. */
export function isWithdrawal(scope: ExportScope): boolean {
  return scope === 'withdraw' || scope === 'withdraw_all';
}

/**
 * Builds the file and checks it again.
 *
 * @returns the name and the text, or null if the text is not the expected one.
 */
export function accountFile(
  initiative: Initiative,
  scope: ExportScope,
  rows: AccountRow[],
  today: string,
): { name: string; text: string } | null {
  const withdrawal = isWithdrawal(scope);
  const name = exportFilename(initiative.name, today, withdrawal ? 'sospensione' : 'utenze');
  const accounts = {
    format: initiative.id_format,
    prefix: initiative.id_prefix,
    suffix: initiative.id_suffix,
  };
  const template = findTemplate(initiative.template_id);
  if (template) {
    const options: AccountsFileOptions = { ...accounts, params: initiative.template_params };
    const text = withdrawal
      ? template.withdrawalFile(rows, options)
      : template.accountsFile(rows, options);
    const kind = withdrawal ? 'withdrawal' : 'accounts';
    return template.check(text, kind, options).ok ? { name, text } : null;
  }
  const options = {
    ...accounts,
    withPassword: initiative.requires_initial_password && !withdrawal,
  };
  const text = buildExportCsv(rows, options);
  return checkExportCsv(text, options).ok ? { name, text } : null;
}
