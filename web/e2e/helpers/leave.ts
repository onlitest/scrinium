import { expect, type Locator, type Page } from '@playwright/test';
import { stepUpIfAsked, type StepUpIdentity } from './initiatives';
import { answerTo } from './keys';

/**
 * Leaving a page with a recovery sheet not verified yet (docs/specs/fetta-4.md
 * §8.1 «Uscire prima di aver verificato il foglio»).
 */

export const LEAVE_TITLE = 'Il foglio non è ancora verificato';
const LEAVE_TEXT =
  'Scrinium non lo salva e non potrà mostrarlo di nuovo. Se esci senza averlo stampato e verificato, dovrai crearne un altro da «Backup e chiavi».';
export const STAY = 'Resta qui';
export const LEAVE = 'Esci comunque';
/** After the check of a sheet that replaces another one. */
export const NEW_SHEET_VERIFIED =
  "Nuovo foglio verificato. Fai subito un backup, poi distruggi il foglio precedente: serve ancora per recuperare l'accesso dai backup già fatti.";

export const leaveDialog = (page: Page): Locator =>
  page.getByRole('dialog', { name: LEAVE_TITLE, exact: true });

/** The question is open with its texts and buttons; returns the dialog. */
export async function expectLeaveQuestion(page: Page): Promise<Locator> {
  const dialog = leaveDialog(page);
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText(LEAVE_TEXT);
  for (const name of [STAY, LEAVE]) {
    await expect(dialog.getByRole('button', { name, exact: true })).toBeVisible();
  }
  return dialog;
}

/** The check code of the sheet on screen. */
export const sheetCode = (page: Page): Locator =>
  page.getByLabel('Codice di controllo del foglio', { exact: true });

/** «Backup e chiavi»: replaces the sheet of a year; the new one is on screen, not verified. */
export async function createNewSheet(page: Page, year: string, who: StepUpIdentity): Promise<void> {
  await page
    .getByRole('button', { name: `Crea un nuovo foglio per l'anno ${year}`, exact: true })
    .click();
  const dialog = page.getByRole('dialog').filter({ hasText: 'Il foglio precedente non servirà' });
  // The spec does not name the button that confirms.
  const confirm = dialog.getByRole('button').filter({ hasNotText: /^\s*(Annulla|Chiudi)\s*$/ });
  await expect(confirm).toHaveCount(1);
  const replaced = answerTo(page, 'PUT', /^\/api\/v1\/school-years\/[^/]+\/recovery$/);
  await confirm.click();
  expect((await stepUpIfAsked(page, replaced, who)).status()).toBe(204);
  await expect(sheetCode(page)).toBeVisible();
}

/** Closes the tab as a user does: the browser asks first, and the answer is to stay. */
export async function expectCloseAsksFirst(page: Page): Promise<void> {
  const asked = page.waitForEvent('dialog');
  await page.close({ runBeforeUnload: true });
  const dialog = await asked;
  expect(dialog.type()).toBe('beforeunload');
  await dialog.dismiss();
  expect(page.isClosed()).toBe(false);
}

/** The page would let the tab go: checked with an event of its own, so the tab stays open. */
export async function expectCloseIsFree(page: Page): Promise<void> {
  await expect
    .poll(() =>
      page.evaluate(() => {
        const event = new Event('beforeunload', { cancelable: true });
        window.dispatchEvent(event);
        return event.defaultPrevented;
      }),
    )
    .toBe(false);
}
