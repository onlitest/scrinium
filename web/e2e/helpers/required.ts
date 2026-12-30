import { expect, type Locator, type Page } from '@playwright/test';

/** Required fields of the forms (docs/specs/fetta-1.md §6 «Campi obbligatori»). */

export const REQUIRED_NOTE = "I campi con l'asterisco (*) sono obbligatori.";

export const requiredNote = (scope: Page | Locator): Locator =>
  scope.getByText(REQUIRED_NOTE, { exact: true });

/**
 * The form in `scope` explains the asterisk and marks its required fields; the
 * asterisk is not part of their names. `optional` fields are not marked.
 */
export async function expectRequiredFields(
  scope: Page | Locator,
  required: string[],
  optional: string[] = [],
): Promise<void> {
  await expect(requiredNote(scope)).toHaveCount(1);
  await expect(requiredNote(scope)).toBeVisible();
  for (const name of required) {
    const field = scope.getByLabel(name, { exact: true });
    await expect(field).toHaveAttribute('aria-required', 'true');
    await expect(field).toHaveAccessibleName(name);
  }
  for (const name of optional) {
    await expect(scope.getByLabel(name, { exact: true })).not.toHaveAttribute('aria-required');
  }
}

/** What the style sheet draws after the label of a field. */
export function drawnAfterLabel(field: Locator): Promise<string> {
  return field.evaluate((el) => {
    const label = (el as HTMLInputElement).labels?.[0];
    if (!label) throw new Error('the field has no label');
    return getComputedStyle(label, '::after').content;
  });
}
