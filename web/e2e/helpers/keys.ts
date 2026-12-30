import { expect, type Locator, type Page, type Response } from '@playwright/test';
import { stepUpIfAsked, type StepUpIdentity } from './initiatives';

/** «Rotazione delle chiavi» on «Backup e chiavi» (docs/specs/fetta-4.md §6, §8.1). */

export const KEYS_PAGE = 'Backup e chiavi';
export const REGISTRY_KEY = 'Anagrafica degli studenti';
export const REGISTRY_ROTATE = /^\/api\/v1\/keys\/registry\/rotate$/;
export const INITIATIVE_ROTATE = /^\/api\/v1\/keys\/initiatives\/[^/]+\/rotate$/;

export interface RotationResult {
  records: number;
  backup: { file_name: string } | null;
}

/** The row of a key, found by the name of the key. */
export const keyRow = (page: Page, name: string): Locator =>
  page
    .getByRole('table')
    .filter({ has: page.getByRole('columnheader', { name: 'Motivo', exact: true }) })
    .getByRole('row')
    .filter({ hasText: name });

/** The final answer to a request: a 401 asks for the step-up and the request is repeated. */
export const answerTo = (page: Page, method: string, pathname: RegExp): Promise<Response> =>
  page.waitForResponse(
    (r) =>
      r.request().method() === method &&
      pathname.test(new URL(r.url()).pathname) &&
      r.status() !== 401,
    { timeout: 120_000 },
  );

/** Opens «Cambia la chiave» for a key and returns the dialog with its confirmation button. */
export async function openKeyChange(
  page: Page,
  name: string,
  who?: StepUpIdentity,
): Promise<{ dialog: Locator; confirm: Locator }> {
  await keyRow(page, name).getByRole('button', { name: 'Cambia chiave', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: 'Cambia la chiave', exact: true });
  const confirm = dialog.getByRole('button', { name: 'Cambia chiave', exact: true });
  await stepUpIfAsked(page, confirm.waitFor({ state: 'visible', timeout: 120_000 }), who);
  return { dialog, confirm };
}

/** The question about the previous backups, after a successful change. */
export async function previousBackupsQuestion(page: Page): Promise<Locator> {
  await expect(page.getByText('Chiave cambiata. Backup aggiornato.').first()).toBeVisible();
  const question = page.getByRole('dialog').filter({
    hasText:
      'I backup precedenti si aprono ancora con la vecchia chiave. Vuoi cancellarli dalla cartella? Le copie salvate altrove vanno cancellate a mano.',
  });
  await expect(question).toBeVisible();
  return question;
}
