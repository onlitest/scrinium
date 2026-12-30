import { expect, type Page } from '@playwright/test';
import { SCHOOL, currentSchoolYearLabel, expectShell } from './app';
import { readTotpSecret } from './recovery';
import { choosePassword, submitLoginAs, type StaffAccount } from './teachers';

/**
 * First run on another, empty server by the shortest route: school, principal,
 * recovery sheet. Ends on the dashboard. The steps are checked one by one in
 * 01-first-run; nothing is written to the shared state.
 */
export async function setUpSchool(page: Page, principal: StaffAccount): Promise<void> {
  const button = (name: string) => page.getByRole('button', { name, exact: true });
  const field = (name: string) => page.getByLabel(name, { exact: true });

  await page.goto('/');
  await expect(page).toHaveURL(/\/primo-avvio/);
  await field('Ho letto e compreso').check();
  await button('Avanti').click();

  await field('Codice meccanografico').fill(SCHOOL.code);
  await field('Denominazione').fill(SCHOOL.name);
  await button('Avanti').click();

  await field('Cognome').fill(principal.lastName);
  await field('Nome').fill(principal.firstName);
  await field('Username').fill(principal.username);
  await choosePassword(page, principal.password);

  principal.setTotpSecret(await readTotpSecret(page));
  await field('Codice a 6 cifre').fill(await principal.nextCode());
  await button('Attiva').click();
  await expect(page.getByText('Accedi per continuare')).toBeVisible();
  await button('Accedi').click();
  await submitLoginAs(page, principal);

  await expect(field('Anno scolastico')).toHaveValue(currentSchoolYearLabel());
  await button('Genera il foglio').click();
  const shown = field('Codice di controllo del foglio');
  await expect(shown).toBeVisible({ timeout: 60_000 });
  await field('Codice di controllo').fill(
    ((await shown.textContent()) ?? '').replace(/[^0-9A-Za-z]/g, ''),
  );
  await button('Verifica').click();
  await page.getByRole('link', { name: 'Vai alla dashboard', exact: true }).click();
  await expectShell(page);
}
