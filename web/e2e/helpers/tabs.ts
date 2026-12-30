import { expect, type Locator, type Page } from '@playwright/test';

/** Tabs of the initiative detail, for the principal (docs/specs/fetta-2.md §6 «Schede»). */

/** Tabs in order, with the heading of their panel. */
const HEADINGS = {
  Studenti: 'Studenti e credenziali',
  Docenti: 'Docenti abilitati',
  Verbale: 'Verbale di autorizzazione',
  Fascicolo: "Fascicolo dell'iniziativa",
} as const;

export type InitiativeTab = keyof typeof HEADINGS;
export const INITIATIVE_TABS = Object.keys(HEADINGS) as InitiativeTab[];

export const initiativeTabs = (page: Page): Locator =>
  page.getByRole('tablist', { name: "Sezioni dell'iniziativa", exact: true });
export const initiativeTab = (page: Page, name: InitiativeTab): Locator =>
  initiativeTabs(page).getByRole('tab', { name, exact: true });

/** `name` is the selected tab and only its panel is shown; returns the panel. */
export async function expectTab(page: Page, name: InitiativeTab): Promise<Locator> {
  for (const tab of INITIATIVE_TABS) {
    const open = tab === name;
    await expect(initiativeTab(page, tab)).toHaveAttribute('aria-selected', String(open));
    // Hidden panels stay in the DOM: a query by role does not see them.
    await expect(
      page.getByRole('heading', { level: 2, name: HEADINGS[tab], exact: true }),
    ).toHaveCount(open ? 1 : 0);
  }
  const panel = page.getByRole('tabpanel');
  await expect(panel).toHaveCount(1);
  return panel;
}

/** Opens a tab of the initiative on screen; returns its panel. */
export async function openTab(page: Page, name: InitiativeTab): Promise<Locator> {
  await initiativeTab(page, name).click();
  return expectTab(page, name);
}
