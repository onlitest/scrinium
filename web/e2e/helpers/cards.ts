import { expect, type Locator, type Page } from '@playwright/test';

/** Helpers for the pages of one student and one teacher (docs/specs/fetta-3.md §6). */

export const NO_CREDENTIALS = 'Nessuna credenziale per questo anno.';
export const NO_GRANTS = 'Nessuna abilitazione per questo anno.';

/**
 * Follows «Cognome Nome» in the table of the current list page and returns the
 * path of the page it opens.
 */
export async function openCard(page: Page, fullName: string): Promise<string> {
  await page.getByRole('table').getByRole('link', { name: fullName, exact: true }).click();
  await expect(page.getByRole('heading', { level: 1, name: fullName, exact: true })).toBeVisible();
  return new URL(page.url()).pathname;
}

/** Opens a student's page from «Studenti e classi» (no reload: the keys stay in memory). */
export async function openStudent(page: Page, fullName: string): Promise<string> {
  await page
    .getByRole('navigation', { name: 'Sezioni' })
    .getByRole('link', { name: 'Studenti e classi', exact: true })
    .click();
  await expect(
    page.getByRole('heading', { level: 1, name: 'Studenti e classi', exact: true }),
  ).toBeVisible();
  const path = await openCard(page, fullName);
  expect(path).toMatch(/^\/studenti\/[^/]+$/);
  return path;
}

/** Opens a student's page looking for the last name first: the list may have several pages. */
export async function findStudent(page: Page, lastName: string, fullName: string): Promise<void> {
  await page
    .getByRole('navigation', { name: 'Sezioni' })
    .getByRole('link', { name: 'Studenti e classi', exact: true })
    .click();
  await expect(
    page.getByRole('heading', { level: 1, name: 'Studenti e classi', exact: true }),
  ).toBeVisible();
  await page.getByLabel('Cognome', { exact: true }).fill(lastName);
  await openCard(page, fullName);
}

/** The same path with another well-formed id that nobody has. */
export function withUnknownId(path: string): string {
  return path.replace(/[0-9a-f]{6}$/i, (end) =>
    (parseInt(end, 16) ^ 0xffffff).toString(16).padStart(6, '0'),
  );
}

/** The table with one row per initiative, on both pages. */
export const cardTable = (page: Page): Locator =>
  page
    .getByRole('table')
    .filter({ has: page.getByRole('columnheader', { name: 'Stato iniziativa', exact: true }) });

/** The row of an initiative, found by its link. */
export const cardRow = (page: Page, initiative: string): Locator =>
  cardTable(page)
    .getByRole('row')
    .filter({ has: page.getByRole('link', { name: initiative, exact: true }) });

/** Initiatives listed on the page, in order. */
export async function expectCardInitiatives(page: Page, names: string[]): Promise<void> {
  await expect(cardTable(page).getByRole('link')).toHaveText(names);
}
